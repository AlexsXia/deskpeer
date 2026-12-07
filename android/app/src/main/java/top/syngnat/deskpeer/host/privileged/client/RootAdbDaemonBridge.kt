package top.syngnat.deskpeer.host.privileged.client

import android.content.Context
import android.net.LocalSocket
import android.net.LocalSocketAddress
import android.os.Process as AndroidProcess
import org.json.JSONArray
import org.json.JSONObject
import top.syngnat.deskpeer.BuildConfig
import top.syngnat.deskpeer.host.core.EncodedVideoFrame
import top.syngnat.deskpeer.host.core.HostDisplayInfo
import top.syngnat.deskpeer.host.core.HostShellSession
import top.syngnat.deskpeer.host.core.PrivilegedTransport
import java.io.File
import java.util.concurrent.CompletableFuture
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicInteger

/**
 * Pure-Kotlin command builder for Root (`su -c`) and ADB (`adb shell`)
 * privileged daemon launches. Never embeds any shared secret in `su` argv.
 */
object RootAdbCommandBuilder {
    private const val SERVER_CLASS = "top.syngnat.deskpeer.host.privileged.server.PrivilegedHostMain"

    private val SU_PATHS = listOf(
        "/system/bin/su",
        "/system/xbin/su",
        "/sbin/su",
        "/su/bin/su",
        "/vendor/bin/su",
        "/product/bin/su",
    )

    fun findSuBinary(paths: List<String> = SU_PATHS): String? =
        paths.firstOrNull { File(it).canExecute() }

    /**
     * Builds the `su -c ...` command array. The 32-byte shared secret is NEVER
     * passed in argv — it is written to the child process's stdin pipe via
     * `--stdin-secret`.
     */
    fun buildSuCommand(
        apkPath: String,
        applicationId: String,
        appUid: Int,
        suBinary: String = "su",
    ): Array<String> {
        val cleanAppId = applicationId.trim().ifEmpty { "top.syngnat.deskpeer" }
        val socketName = PrivilegedFrameProtocol.abstractSocketName(cleanAppId)
        val quotedApk = shellSingleQuote(apkPath)
        val inner = "CLASSPATH=$quotedApk app_process /system/bin $SERVER_CLASS " +
            "--app-id ${shellSingleQuote(cleanAppId)} --app-uid $appUid --socket ${shellSingleQuote(socketName)} --stdin-secret"
        return arrayOf(suBinary, "-c", inner)
    }

    /**
     * Generates a single copyable `adb shell` activation command tailored to
     * `BuildConfig.APPLICATION_ID` (`top.syngnat.deskpeer` or `.dev`) and
     * the app's exact UID, piping the one-time 32-byte token on stdin.
     */
    fun buildAdbActivationCommand(
        applicationId: String,
        appUid: Int,
        oneTimeTokenHex: String,
    ): String {
        val cleanAppId = applicationId.trim().ifEmpty { "top.syngnat.deskpeer" }
        val socketName = PrivilegedFrameProtocol.abstractSocketName(cleanAppId)
        val cleanToken = oneTimeTokenHex.trim()
        return "adb shell 'APK=\$(pm path $cleanAppId | head -n1 | cut -d: -f2); " +
            "printf \"%s\\n\" \"$cleanToken\" | CLASSPATH=\"\$APK\" app_process /system/bin $SERVER_CLASS " +
            "--app-id $cleanAppId --app-uid $appUid --socket $socketName --stdin-secret'"
    }

    private fun shellSingleQuote(value: String): String =
        "'" + value.replace("'", "'\"'\"'") + "'"
}

/**
 * Client bridge managing Root (`su`) and ADB (`app_process`) privileged
 * daemons over an authenticated abstract Unix `LocalSocket`.
 */
class RootAdbDaemonBridge(private val context: Context) {
    private val appContext = context.applicationContext
    private val seqGen = AtomicInteger(1)
    private val connected = AtomicBoolean(false)
    private val writeLock = Any()
    private val pendingAcks = ConcurrentHashMap<Int, CompletableFuture<JSONObject>>()

    @Volatile private var activeTransport: PrivilegedTransport = PrivilegedTransport.NONE
    @Volatile private var socket: LocalSocket? = null
    @Volatile private var suProcess: Process? = null
    @Volatile private var readerThread: Thread? = null
    @Volatile private var adbTokenSecret: ByteArray = PrivilegedAuthHandshake.generateSecret()

    @Volatile var onEncodedVideoFrame: ((EncodedVideoFrame) -> Unit)? = null
    @Volatile var onAudioPacket: ((ByteArray) -> Unit)? = null
    @Volatile var onDisplayChanged: ((HostDisplayInfo, Boolean) -> Unit)? = null
    @Volatile var onVideoFallback: ((String) -> Unit)? = null
    @Volatile private var onShellOutput: ((ByteArray) -> Unit)? = null
    @Volatile private var onShellExit: ((Int) -> Unit)? = null
    @Volatile private var screenOffCached: Boolean = false

    val transport: PrivilegedTransport get() = activeTransport

    fun isSuAvailable(): Boolean = RootAdbCommandBuilder.findSuBinary() != null

    fun isConnected(): Boolean = connected.get()

    fun currentAdbActivationCommand(): String {
        val hex = PrivilegedAuthHandshake.encodeSecretHex(adbTokenSecret)
        return RootAdbCommandBuilder.buildAdbActivationCommand(
            applicationId = BuildConfig.APPLICATION_ID,
            appUid = AndroidProcess.myUid(),
            oneTimeTokenHex = hex,
        )
    }

    fun rotateAdbToken(): String {
        adbTokenSecret = PrivilegedAuthHandshake.generateSecret()
        return currentAdbActivationCommand()
    }

    /**
     * Probes whether an ADB-started daemon is already listening on the
     * abstract socket and authenticates using the active one-time token.
     */
    fun connectToAdbDaemon(tokenHex: String? = null): Boolean {
        val secret = if (!tokenHex.isNullOrBlank()) {
            PrivilegedAuthHandshake.decodeSecretHex(tokenHex) ?: return false
        } else {
            adbTokenSecret
        }
        return connectSocket(secret, PrivilegedTransport.ADB_DAEMON)
    }

    /**
     * Launches `PrivilegedHostMain` via `su`, pipes the freshly generated
     * 32-byte secret exclusively over stdin (never in argv), and connects.
     */
    fun launchAndConnectViaSu(): Boolean {
        val suBin = RootAdbCommandBuilder.findSuBinary() ?: return false
        val apkPath = appContext.applicationInfo?.sourceDir?.takeIf { it.isNotBlank() } ?: return false
        val secret = PrivilegedAuthHandshake.generateSecret()
        val secretHex = PrivilegedAuthHandshake.encodeSecretHex(secret)

        close()
        val cmd = RootAdbCommandBuilder.buildSuCommand(
            apkPath = apkPath,
            applicationId = BuildConfig.APPLICATION_ID,
            appUid = AndroidProcess.myUid(),
            suBinary = suBin,
        )
        val proc = runCatching { ProcessBuilder(*cmd).redirectErrorStream(true).start() }.getOrNull() ?: return false
        suProcess = proc
        runCatching {
            proc.outputStream.write("$secretHex\n".toByteArray(Charsets.UTF_8))
            proc.outputStream.flush()
            proc.outputStream.close()
        }.onFailure {
            close()
            return false
        }

        val deadline = System.currentTimeMillis() + 3_000L
        while (System.currentTimeMillis() < deadline) {
            if (connectSocket(secret, PrivilegedTransport.ROOT_SU)) {
                return true
            }
            if (!proc.isAlive) break
            runCatching { Thread.sleep(100) }
        }
        close()
        return false
    }

    fun ensureConnected(): Boolean {
        if (connected.get()) return true
        if (isSuAvailable() && launchAndConnectViaSu()) return true
        return connectToAdbDaemon()
    }

    fun sendControlCommand(cmd: String, extras: (JSONObject) -> Unit = {}, awaitReply: Boolean = false): JSONObject? {
        val sock = socket ?: return null
        if (!connected.get()) return null
        val seq = if (awaitReply) seqGen.getAndIncrement() else 0
        val body = JSONObject().put("cmd", cmd).apply(extras)
        val future = if (awaitReply) {
            CompletableFuture<JSONObject>().also { pendingAcks[seq] = it }
        } else {
            null
        }
        val frame = PrivilegedFrameProtocol.Frame(
            type = PrivilegedFrameProtocol.TYPE_CONTROL,
            seq = seq,
            payload = body.toString().toByteArray(Charsets.UTF_8),
        )
        val written = synchronized(writeLock) {
            runCatching {
                PrivilegedFrameProtocol.writeFrame(sock.outputStream, frame)
                true
            }.getOrDefault(false)
        }
        if (!written) {
            if (seq != 0) pendingAcks.remove(seq)
            return null
        }
        if (future == null) return JSONObject().put("ok", true)
        return runCatching { future.get(2_000L, TimeUnit.MILLISECONDS) }
            .also { pendingAcks.remove(seq) }
            .getOrNull()
    }

    fun queryDisplayInfo(): HostDisplayInfo? {
        val reply = sendControlCommand("display_info", awaitReply = true) ?: return null
        if (!reply.optBoolean("ok", false)) return null
        return HostDisplayInfo(
            width = reply.optInt("width", 1080),
            height = reply.optInt("height", 2400),
            dpi = reply.optInt("dpi", 420),
            rotation = reply.optInt("rotation", 0),
            refreshHz = reply.optInt("refresh_hz", 60),
        )
    }

    fun injectTouch(action: Int, count: Int, ids: IntArray, xs: FloatArray, ys: FloatArray, pressures: FloatArray): Boolean {
        val reply = sendControlCommand("touch", { j ->
            j.put("action", action)
            j.put("count", count)
            j.put("ids", JSONArray(ids.toList()))
            j.put("xs", JSONArray(xs.map { it.toDouble() }))
            j.put("ys", JSONArray(ys.map { it.toDouble() }))
            j.put("pressures", JSONArray(pressures.map { it.toDouble() }))
        })
        return reply != null
    }

    fun setScreenOff(enabled: Boolean): Boolean {
        val reply = sendControlCommand("screen_off", { it.put("enabled", enabled) }, awaitReply = true) ?: return false
        val ok = reply.optBoolean("ok", false)
        if (ok) screenOffCached = reply.optBoolean("screen_off", enabled)
        return ok
    }

    fun isScreenOff(): Boolean = screenOffCached

    fun openShell(
        cols: Int,
        rows: Int,
        onOutput: (ByteArray) -> Unit,
        onExit: (Int) -> Unit,
    ): HostShellSession? {
        onShellOutput = onOutput
        onShellExit = onExit
        val reply = sendControlCommand("shell_open", { it.put("cols", cols).put("rows", rows) }, awaitReply = true)
        if (reply == null || !reply.optBoolean("ok", false)) return null
        return object : HostShellSession {
            override fun writeInput(data: ByteArray) {
                val sock = socket ?: return
                if (!connected.get() || data.isEmpty()) return
                synchronized(writeLock) {
                    runCatching {
                        PrivilegedFrameProtocol.writeFrame(
                            sock.outputStream,
                            PrivilegedFrameProtocol.Frame(
                                type = PrivilegedFrameProtocol.TYPE_SHELL_DATA,
                                payload = data,
                            ),
                        )
                    }
                }
            }

            override fun resize(cols: Int, rows: Int) {
                sendControlCommand("shell_resize", { it.put("cols", cols).put("rows", rows) })
            }

            override fun close() {
                sendControlCommand("shell_close")
                onShellOutput = null
                onShellExit = null
            }
        }
    }

    fun close() {
        connected.set(false)
        activeTransport = PrivilegedTransport.NONE
        screenOffCached = false
        for ((_, fut) in pendingAcks) {
            fut.cancel(true)
        }
        pendingAcks.clear()
        runCatching { socket?.close() }
        socket = null
        readerThread?.interrupt()
        readerThread = null
        runCatching { suProcess?.destroyForcibly() }
        suProcess = null
    }

    private fun connectSocket(secret: ByteArray, kind: PrivilegedTransport): Boolean {
        val addr = LocalSocketAddress(
            PrivilegedFrameProtocol.abstractSocketName(BuildConfig.APPLICATION_ID),
            LocalSocketAddress.Namespace.ABSTRACT,
        )
        val sock = LocalSocket()
        return try {
            sock.connect(addr)
            sock.soTimeout = 3_000
            PrivilegedFrameProtocol.writeFrame(
                sock.outputStream,
                PrivilegedFrameProtocol.Frame(type = PrivilegedFrameProtocol.TYPE_AUTH, payload = secret),
            )
            val resp = PrivilegedFrameProtocol.readFrame(sock.inputStream)
            if (resp == null || resp.type != PrivilegedFrameProtocol.TYPE_AUTH || resp.flags != 1) {
                runCatching { sock.close() }
                return false
            }
            sock.soTimeout = 0
            socket = sock
            activeTransport = kind
            connected.set(true)
            startReaderLoop(sock)
            true
        } catch (_: Throwable) {
            runCatching { sock.close() }
            false
        }
    }

    private fun startReaderLoop(sock: LocalSocket) {
        val thread = Thread({
            val input = sock.inputStream
            try {
                while (connected.get()) {
                    val frame = PrivilegedFrameProtocol.readFrame(input) ?: break
                    when (frame.type) {
                        PrivilegedFrameProtocol.TYPE_VIDEO -> {
                            onEncodedVideoFrame?.invoke(
                                EncodedVideoFrame(
                                    codec = frame.codecName,
                                    data = frame.payload,
                                    ptsUs = frame.ptsUs,
                                    isKeyFrame = frame.isKeyFrame,
                                    width = frame.width,
                                    height = frame.height,
                                    rotation = frame.rotationDegrees,
                                ),
                            )
                        }
                        PrivilegedFrameProtocol.TYPE_AUDIO -> onAudioPacket?.invoke(frame.payload)
                        PrivilegedFrameProtocol.TYPE_SHELL_DATA -> onShellOutput?.invoke(frame.payload)
                        PrivilegedFrameProtocol.TYPE_ACK -> {
                            val json = runCatching { JSONObject(String(frame.payload, Charsets.UTF_8)) }.getOrNull()
                            if (json != null) {
                                pendingAcks.remove(frame.seq)?.complete(json)
                            }
                        }
                        PrivilegedFrameProtocol.TYPE_CONTROL -> handleServerEvent(frame.payload)
                    }
                }
            } catch (_: Throwable) {
                // Disconnected.
            } finally {
                connected.set(false)
                for ((_, fut) in pendingAcks) {
                    fut.cancel(true)
                }
                pendingAcks.clear()
            }
        }, "deskpeer-priv-client").apply { isDaemon = true }
        readerThread = thread
        thread.start()
    }

    private fun handleServerEvent(payload: ByteArray) {
        val json = runCatching { JSONObject(String(payload, Charsets.UTF_8)) }.getOrNull() ?: return
        when (json.optString("event")) {
            "display_changed" -> onDisplayChanged?.invoke(
                HostDisplayInfo(
                    width = json.optInt("width", 1080),
                    height = json.optInt("height", 2400),
                    dpi = json.optInt("dpi", 420),
                    rotation = json.optInt("rotation", 0),
                    refreshHz = json.optInt("refresh_hz", 60),
                ),
                json.optBoolean("reconfigured", false),
            )
            "video_fallback" -> onVideoFallback?.invoke(json.optString("reason", "fallback"))
            "shell_exit" -> onShellExit?.invoke(json.optInt("code", 0))
        }
    }
}
