package top.syngnat.deskpeer.host.privileged.server

import android.os.ParcelFileDescriptor
import top.syngnat.deskpeer.host.core.HostShellSession
import java.io.File
import java.io.InputStream
import java.io.OutputStream
import java.util.concurrent.atomic.AtomicBoolean

/**
 * Zero-NDK pure-Kotlin privileged shell runner for UID 2000 (`shell`) / UID 0
 * (`root`). Probes `/system/bin/script` for PTY echo support and falls back
 * cleanly to `/system/bin/sh -i`.
 */
class PrivilegedShellRunner {
    private val closed = AtomicBoolean(false)
    private val stdinLock = Any()
    @Volatile private var process: Process? = null
    @Volatile internal var stdin: OutputStream? = null
    @Volatile internal var socketOut: OutputStream? = null
    @Volatile internal var socketIn: InputStream? = null
    @Volatile private var lastCols: Int = 100
    @Volatile private var lastRows: Int = 30
    private var readerThread: Thread? = null
    private var pipeInputThread: Thread? = null

    fun start(
        cols: Int,
        rows: Int,
        onOutput: (ByteArray) -> Unit,
        onExit: (Int) -> Unit,
    ): HostShellSession? {
        val safeCols = cols.coerceIn(20, 300)
        val safeRows = rows.coerceIn(5, 120)
        lastCols = safeCols
        lastRows = safeRows
        val cmd = buildShellCommand()
        val pb = ProcessBuilder(cmd).redirectErrorStream(true)
        pb.environment()["TERM"] = "xterm-256color"
        pb.environment()["COLUMNS"] = safeCols.toString()
        pb.environment()["LINES"] = safeRows.toString()
        val proc = runCatching { pb.start() }.getOrNull() ?: return null
        process = proc
        stdin = proc.outputStream

        readerThread = Thread({
            val buf = ByteArray(4096)
            val stdout: InputStream = proc.inputStream
            try {
                while (!closed.get()) {
                    val n = stdout.read(buf)
                    if (n < 0) break
                    if (n > 0) {
                        onOutput(buf.copyOf(n))
                    }
                }
            } catch (_: Throwable) {
                // Stream closed on shutdown.
            } finally {
                val exitCode = runCatching { proc.waitFor() }.getOrDefault(-1)
                onExit(exitCode)
            }
        }, "deskpeer-priv-shell-out").apply { isDaemon = true }
        readerThread?.start()

        return object : HostShellSession {
            override fun writeInput(data: ByteArray) {
                if (closed.get() || data.isEmpty()) return
                synchronized(stdinLock) {
                    runCatching {
                        stdin?.write(data)
                        stdin?.flush()
                    }
                }
            }

            override fun resize(cols: Int, rows: Int) {
                resizeActive(cols, rows)
            }

            override fun close() {
                this@PrivilegedShellRunner.close()
            }
        }
    }

    /**
     * Bridges shell stdin/stdout over a full-duplex `ParcelFileDescriptor`
     * socket pair for Shizuku AIDL `openShellStream(cols, rows)`.
     */
    fun openBidirectionalSocket(cols: Int, rows: Int): ParcelFileDescriptor? {
        val pair = runCatching { ParcelFileDescriptor.createSocketPair() }.getOrNull() ?: return null
        val clientFd = pair[0]
        val serverFd = pair[1]
        val serverOut = ParcelFileDescriptor.AutoCloseOutputStream(serverFd)
        val serverIn = ParcelFileDescriptor.AutoCloseInputStream(serverFd.dup())
        socketOut = serverOut
        socketIn = serverIn

        val session = start(
            cols = cols,
            rows = rows,
            onOutput = { chunk ->
                runCatching {
                    serverOut.write(chunk)
                    serverOut.flush()
                }.onFailure { close() }
            },
            onExit = {
                runCatching { serverOut.close() }
                runCatching { serverIn.close() }
            },
        )
        if (session == null) {
            socketOut = null
            socketIn = null
            runCatching { serverOut.close() }
            runCatching { serverIn.close() }
            runCatching { clientFd.close() }
            return null
        }

        pipeInputThread = Thread({
            val buf = ByteArray(4096)
            try {
                while (!closed.get()) {
                    val n = serverIn.read(buf)
                    if (n < 0) break
                    if (n > 0) {
                        session.writeInput(buf.copyOf(n))
                    }
                }
            } catch (_: Throwable) {
                // Client disconnected.
            } finally {
                session.close()
                runCatching { serverIn.close() }
            }
        }, "deskpeer-priv-shell-in").apply { isDaemon = true }
        pipeInputThread?.start()
        return clientFd
    }

    fun resizeActive(cols: Int, rows: Int) {
        if (closed.get()) return
        // Record dimensions only — never inject `stty` commands into live stdin,
        // which would corrupt interactive full-screen apps (vim/less/top/prompts).
        lastCols = cols.coerceIn(20, 300)
        lastRows = rows.coerceIn(5, 120)
    }

    fun close() {
        if (!closed.compareAndSet(false, true)) return
        synchronized(stdinLock) {
            runCatching { stdin?.close() }
            stdin = null
        }
        val out = socketOut
        socketOut = null
        val inp = socketIn
        socketIn = null
        runCatching { out?.close() }
        runCatching { inp?.close() }
        runCatching { process?.destroyForcibly() }
        process = null
        readerThread?.interrupt()
        pipeInputThread?.interrupt()
    }

    companion object {
        private val SCRIPT_PATHS = listOf("/system/bin/script", "/system/xbin/script")

        fun hasScriptBinary(): Boolean = SCRIPT_PATHS.any { File(it).canExecute() }

        fun buildShellCommand(): List<String> {
            val scriptBin = SCRIPT_PATHS.firstOrNull { File(it).canExecute() }
            return if (scriptBin != null) {
                listOf(scriptBin, "-qfc", "/system/bin/sh -i", "/dev/null")
            } else {
                listOf("/system/bin/sh", "-i")
            }
        }
    }
}
