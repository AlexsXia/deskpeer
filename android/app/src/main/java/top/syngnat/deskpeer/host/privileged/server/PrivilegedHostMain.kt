package top.syngnat.deskpeer.host.privileged.server

import android.net.LocalServerSocket
import android.net.LocalSocket
import android.os.Looper
import android.os.Process
import org.json.JSONArray
import org.json.JSONObject
import top.syngnat.deskpeer.host.core.HostShellSession
import top.syngnat.deskpeer.host.privileged.client.PrivilegedAuthHandshake
import top.syngnat.deskpeer.host.privileged.client.PrivilegedFrameProtocol
import java.io.BufferedReader
import java.io.InputStreamReader
import java.io.OutputStream
import java.util.concurrent.atomic.AtomicBoolean

/**
 * Standalone `app_process` privileged daemon entrypoint for Root (`su -c`) and
 * ADB (`adb shell`) modes. Listens on an abstract Unix `LocalServerSocket`,
 * enforces mandatory dual authentication (`SO_PEERCRED` UID + constant-time
 * 32-byte shared secret read from stdin — NEVER argv), and bridges video,
 * audio, input, clipboard, display power, and shell over `PrivilegedFrameProtocol`.
 */
object PrivilegedHostMain {
    private const val AUTH_TIMEOUT_MS = 3_000

    private data class CliConfig(
        val appId: String,
        val expectedAppUid: Int,
        val socketName: String,
        val readStdinSecret: Boolean,
    )

    @JvmStatic
    fun main(args: Array<String>) {
        if (Looper.myLooper() == null) {
            runCatching { Looper.prepareMainLooper() }
        }
        val cfg = parseArgs(args)
        if (cfg.expectedAppUid <= 0) {
            System.err.println("deskpeer-priv: missing valid --app-uid (> 0)")
            return
        }
        val secret = resolveSecret(cfg)
        if (secret == null) {
            System.err.println("deskpeer-priv: missing valid 32-byte secret on stdin")
            return
        }

        val displayCompat = DisplayCompat(null)
        val clipboard = PrivilegedClipboard()
        val inputInjector = PrivilegedInputInjector(clipboard, displayCompat)
        val audioCapturer = PrivilegedAudioCapturer()
        val shutdown = AtomicBoolean(false)

        Runtime.getRuntime().addShutdownHook(Thread({
            shutdown.set(true)
            runCatching { audioCapturer.stop() }
            runCatching { inputInjector.close() }
            runCatching { displayCompat.release() }
        }, "deskpeer-priv-shutdown"))

        val serverSocket = try {
            LocalServerSocket(cfg.socketName)
        } catch (t: Throwable) {
            System.err.println("deskpeer-priv: failed to bind @${cfg.socketName}: ${t.message}")
            return
        }

        System.out.println("DESKPEER_PRIV_READY uid=${Process.myUid()} socket=${cfg.socketName}")
        System.out.flush()

        try {
            while (!shutdown.get()) {
                val client = try {
                    serverSocket.accept()
                } catch (_: Throwable) {
                    break
                }
                handleClientSession(
                    socket = client,
                    expectedAppUid = cfg.expectedAppUid,
                    expectedSecret = secret,
                    displayCompat = displayCompat,
                    clipboard = clipboard,
                    inputInjector = inputInjector,
                    audioCapturer = audioCapturer,
                    shutdown = shutdown,
                )
            }
        } finally {
            runCatching { serverSocket.close() }
            runCatching { audioCapturer.stop() }
            runCatching { inputInjector.close() }
            runCatching { displayCompat.release() }
        }
    }

    private fun handleClientSession(
        socket: LocalSocket,
        expectedAppUid: Int,
        expectedSecret: ByteArray,
        displayCompat: DisplayCompat,
        clipboard: PrivilegedClipboard,
        inputInjector: PrivilegedInputInjector,
        audioCapturer: PrivilegedAudioCapturer,
        shutdown: AtomicBoolean,
    ) {
        val writeLock = Any()
        var videoEncoder: DaemonVideoEncoder? = null
        var shellSession: HostShellSession? = null
        var shellRunner: PrivilegedShellRunner? = null
        try {
            socket.soTimeout = AUTH_TIMEOUT_MS
            val peerUid = runCatching { socket.peerCredentials.uid }.getOrDefault(-1)
            if (PrivilegedAuthHandshake.verifyPeerUid(peerUid, expectedAppUid) != PrivilegedAuthHandshake.Result.ACCEPTED) {
                // Reject unauthorized UIDs immediately before reading any socket bytes.
                return
            }
            val input = socket.inputStream
            val output = socket.outputStream
            val authFrame = PrivilegedFrameProtocol.readAuthFrame(input)
            if (authFrame == null || authFrame.type != PrivilegedFrameProtocol.TYPE_AUTH) {
                sendAuthResult(output, writeLock, ok = false, reason = "missing_auth_frame")
                return
            }
            val authResult = PrivilegedAuthHandshake.verifyPeer(
                peerUid = peerUid,
                expectedAppUid = expectedAppUid,
                receivedSecret = authFrame.payload,
                expectedSecret = expectedSecret,
            )
            if (authResult != PrivilegedAuthHandshake.Result.ACCEPTED) {
                sendAuthResult(output, writeLock, ok = false, reason = authResult.name.lowercase())
                return
            }
            socket.soTimeout = 0
            sendAuthResult(output, writeLock, ok = true, reason = "ok")

            val writeFrameSafe: (PrivilegedFrameProtocol.Frame) -> Unit = { frame ->
                synchronized(writeLock) {
                    runCatching { PrivilegedFrameProtocol.writeFrame(output, frame) }
                }
            }

            videoEncoder = DaemonVideoEncoder(
                displayCompat = displayCompat,
                onEncodedFrame = writeFrameSafe,
                onFallbackNotice = { notice ->
                    val msg = JSONObject().put("event", "video_fallback").put("reason", notice)
                    writeFrameSafe(
                        PrivilegedFrameProtocol.Frame(
                            type = PrivilegedFrameProtocol.TYPE_CONTROL,
                            payload = msg.toString().toByteArray(Charsets.UTF_8),
                        ),
                    )
                },
            )
            val activeEncoder = videoEncoder
            displayCompat.startRotationWatcher { info ->
                val reconfigured = activeEncoder.reconfigureForRotation(info.width, info.height, info.dpi, info.rotation)
                val msg = JSONObject()
                    .put("event", "display_changed")
                    .put("width", info.width)
                    .put("height", info.height)
                    .put("dpi", info.dpi)
                    .put("rotation", info.rotation)
                    .put("refresh_hz", info.refreshHz)
                    .put("reconfigured", reconfigured)
                writeFrameSafe(
                    PrivilegedFrameProtocol.Frame(
                        type = PrivilegedFrameProtocol.TYPE_CONTROL,
                        payload = msg.toString().toByteArray(Charsets.UTF_8),
                    ),
                )
            }

            while (!shutdown.get()) {
                val frame = PrivilegedFrameProtocol.readFrame(input) ?: break
                when (frame.type) {
                    PrivilegedFrameProtocol.TYPE_SHELL_DATA -> {
                        shellSession?.writeInput(frame.payload)
                    }
                    PrivilegedFrameProtocol.TYPE_CONTROL -> {
                        val json = runCatching { JSONObject(String(frame.payload, Charsets.UTF_8)) }.getOrNull() ?: continue
                        val cmd = json.optString("cmd")
                        val reply = JSONObject().put("cmd", cmd).put("ok", true)
                        when (cmd) {
                            "ping" -> reply.put("uid", Process.myUid())
                            "display_info" -> {
                                val info = displayCompat.queryDisplayInfo()
                                reply.put("width", info.width)
                                    .put("height", info.height)
                                    .put("dpi", info.dpi)
                                    .put("rotation", info.rotation)
                                    .put("refresh_hz", info.refreshHz)
                            }
                            "start_video", "reconfigure_video" -> {
                                val info = displayCompat.queryDisplayInfo()
                                val ok = activeEncoder.start(
                                    requestedCodec = json.optString("codec", "vp9"),
                                    width = json.optInt("width", info.width),
                                    height = json.optInt("height", info.height),
                                    fps = json.optInt("fps", 60),
                                    bitrateBps = json.optInt("bitrate_bps", 4_000_000),
                                    dpi = info.dpi,
                                    rotation = info.rotation,
                                )
                                reply.put("ok", ok)
                            }
                            "set_bitrate" -> activeEncoder.updateBitrate(json.optInt("bitrate_bps", 4_000_000))
                            "request_keyframe" -> activeEncoder.requestKeyFrame()
                            "stop_video" -> activeEncoder.stop()
                            "touch" -> {
                                val ids = json.optJSONArray("ids").toIntArray()
                                val xs = json.optJSONArray("xs").toFloatArray()
                                val ys = json.optJSONArray("ys").toFloatArray()
                                val ps = json.optJSONArray("pressures").toFloatArray()
                                val ok = inputInjector.injectTouchRaw(
                                    action = json.optInt("action", 0),
                                    pointerCount = json.optInt("count", ids.size),
                                    ids = ids,
                                    xs = xs,
                                    ys = ys,
                                    pressures = ps,
                                )
                                reply.put("ok", ok)
                            }
                            "key" -> {
                                val ok = inputInjector.injectKey(
                                    action = json.optInt("action", 0),
                                    keyCode = json.optInt("key_code", 0),
                                    metaState = json.optInt("meta_state", 0),
                                )
                                reply.put("ok", ok)
                            }
                            "text" -> reply.put("ok", inputInjector.injectText(json.optString("text")))
                            "system_action" -> reply.put("ok", inputInjector.performSystemAction(json.optString("action")))
                            "screen_off" -> {
                                val enabled = json.optBoolean("enabled", false)
                                val ok = displayCompat.setDisplayPowerMode(enabled)
                                reply.put("ok", ok).put("screen_off", displayCompat.isScreenOff())
                            }
                            "clipboard_get" -> reply.put("text", clipboard.getText() ?: JSONObject.NULL)
                            "clipboard_set" -> reply.put("ok", clipboard.setText(json.optString("text")))
                            "audio_start" -> {
                                val ok = audioCapturer.start { pkt ->
                                    writeFrameSafe(
                                        PrivilegedFrameProtocol.Frame(
                                            type = PrivilegedFrameProtocol.TYPE_AUDIO,
                                            payload = pkt,
                                        ),
                                    )
                                }
                                reply.put("ok", ok)
                            }
                            "audio_stop" -> audioCapturer.stop()
                            "shell_open" -> {
                                shellSession?.close()
                                val runner = PrivilegedShellRunner()
                                shellRunner = runner
                                shellSession = runner.start(
                                    cols = json.optInt("cols", 100),
                                    rows = json.optInt("rows", 30),
                                    onOutput = { chunk ->
                                        writeFrameSafe(
                                            PrivilegedFrameProtocol.Frame(
                                                type = PrivilegedFrameProtocol.TYPE_SHELL_DATA,
                                                payload = chunk,
                                            ),
                                        )
                                    },
                                    onExit = { code ->
                                        val exitMsg = JSONObject().put("event", "shell_exit").put("code", code)
                                        writeFrameSafe(
                                            PrivilegedFrameProtocol.Frame(
                                                type = PrivilegedFrameProtocol.TYPE_CONTROL,
                                                payload = exitMsg.toString().toByteArray(Charsets.UTF_8),
                                            ),
                                        )
                                    },
                                )
                                reply.put("ok", shellSession != null)
                            }
                            "shell_resize" -> shellRunner?.resizeActive(json.optInt("cols", 100), json.optInt("rows", 30))
                            "shell_close" -> {
                                shellSession?.close()
                                shellSession = null
                                shellRunner = null
                            }
                            "shutdown" -> {
                                shutdown.set(true)
                                writeFrameSafe(
                                    PrivilegedFrameProtocol.Frame(
                                        type = PrivilegedFrameProtocol.TYPE_ACK,
                                        seq = frame.seq,
                                        payload = reply.toString().toByteArray(Charsets.UTF_8),
                                    ),
                                )
                                break
                            }
                            else -> reply.put("ok", false).put("error", "unknown_cmd")
                        }
                        if (frame.seq != 0) {
                            writeFrameSafe(
                                PrivilegedFrameProtocol.Frame(
                                    type = PrivilegedFrameProtocol.TYPE_ACK,
                                    seq = frame.seq,
                                    payload = reply.toString().toByteArray(Charsets.UTF_8),
                                ),
                            )
                        }
                    }
                }
            }
        } catch (_: Throwable) {
            // Peer disconnected or invalid stream; always clean up below.
        } finally {
            runCatching { shellSession?.close() }
            runCatching { audioCapturer.stop() }
            runCatching { videoEncoder?.stop() }
            runCatching { displayCompat.stopRotationWatcher() }
            runCatching { displayCompat.restoreScreenOn() }
            runCatching { socket.close() }
        }
    }

    private fun sendAuthResult(out: OutputStream, lock: Any, ok: Boolean, reason: String) {
        val body = JSONObject()
            .put("ok", ok)
            .put("reason", reason)
            .put("uid", Process.myUid())
            .put("capabilities", JSONArray(listOf("mobile_nav", "privileged_input", "screen_off", "multi_touch", "audio", "clipboard", "files", "shell")))
            .toString()
            .toByteArray(Charsets.UTF_8)
        synchronized(lock) {
            runCatching {
                PrivilegedFrameProtocol.writeFrame(
                    out,
                    PrivilegedFrameProtocol.Frame(
                        type = PrivilegedFrameProtocol.TYPE_AUTH,
                        flags = if (ok) 1 else 0,
                        payload = body,
                    ),
                )
            }
        }
    }

    private fun resolveSecret(cfg: CliConfig): ByteArray? {
        if (cfg.readStdinSecret) {
            val line = runCatching { BufferedReader(InputStreamReader(System.`in`, Charsets.UTF_8)).readLine() }.getOrNull()
            return line?.let { PrivilegedAuthHandshake.decodeSecretHex(it) }
        }
        return null
    }

    private fun parseArgs(args: Array<String>): CliConfig {
        var appId = "top.syngnat.deskpeer"
        var appUid = -1
        var socketName = ""
        var readStdinSecret = true
        var i = 0
        while (i < args.size) {
            when (args[i]) {
                "--app-id" -> if (i + 1 < args.size) appId = args[++i]
                "--app-uid" -> if (i + 1 < args.size) appUid = args[++i].toIntOrNull() ?: -1
                "--socket" -> if (i + 1 < args.size) socketName = args[++i]
                "--stdin-secret" -> readStdinSecret = true
            }
            i++
        }
        val finalSocket = socketName.ifBlank { PrivilegedFrameProtocol.abstractSocketName(appId) }
        return CliConfig(appId, appUid, finalSocket, readStdinSecret)
    }

    private fun JSONArray?.toIntArray(): IntArray {
        if (this == null) return IntArray(0)
        return IntArray(length()) { optInt(it) }
    }

    private fun JSONArray?.toFloatArray(): FloatArray {
        if (this == null) return FloatArray(0)
        return FloatArray(length()) { optDouble(it).toFloat() }
    }
}
