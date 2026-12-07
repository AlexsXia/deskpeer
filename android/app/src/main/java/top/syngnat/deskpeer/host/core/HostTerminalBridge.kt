package top.syngnat.deskpeer.host.core

import top.syngnat.deskpeer.core.model.ShellProfile
import top.syngnat.deskpeer.core.model.TerminalMessage
import top.syngnat.deskpeer.core.model.Wire
import java.util.concurrent.atomic.AtomicBoolean

/**
 * Bridges DeskPeer's `terminal` DataChannel (`TerminalMessage` JSON + base64 payloads)
 * to [AndroidHostBackend.openShell] for privileged Android hosts.
 */
internal class HostTerminalBridge(
    private val backend: AndroidHostBackend,
    private val isTerminalAllowed: () -> Boolean,
    private val sendRaw: (ByteArray) -> Boolean,
) {
    private val closed = AtomicBoolean(false)
    @Volatile
    private var shellSession: HostShellSession? = null

    fun onChannelOpen() {
        if (!isTerminalAllowed()) return
        sendShellList(requestId = null)
    }

    fun onMessage(raw: ByteArray) {
        if (closed.get() || raw.isEmpty() || raw.size > 128 * 1024) return
        val msg = runCatching {
            Wire.json.decodeFromString(TerminalMessage.serializer(), String(raw, Charsets.UTF_8))
        }.getOrNull() ?: return
        if (!isTerminalAllowed()) {
            sendError(msg.requestId, "terminal_disabled", "Remote shell is disabled")
            return
        }
        when (msg.type) {
            Wire.TERMINAL_MSG_SHELLS -> sendShellList(msg.requestId)
            Wire.TERMINAL_MSG_OPEN -> handleOpen(msg)
            Wire.TERMINAL_MSG_INPUT -> handleInput(msg)
            Wire.TERMINAL_MSG_RESIZE -> handleResize(msg)
            Wire.TERMINAL_MSG_CLOSE -> closeShellOnly()
            Wire.TERMINAL_MSG_SET_DEFAULT -> sendShellList(msg.requestId)
        }
    }

    fun close() {
        if (!closed.compareAndSet(false, true)) return
        closeShellOnly()
    }

    private fun handleOpen(msg: TerminalMessage) {
        closeShellOnly()
        val (cols, rows) = TerminalMessage.clampSize(msg.cols ?: Wire.TERMINAL_DEFAULT_COLS, msg.rows ?: Wire.TERMINAL_DEFAULT_ROWS)
        val session = backend.openShell(
            cols = cols,
            rows = rows,
            onOutput = { chunk ->
                if (!closed.get() && chunk.isNotEmpty()) {
                    sendOutputChunks(chunk)
                }
            },
            onExit = { code ->
                if (!closed.get()) {
                    sendMessage(TerminalMessage(type = Wire.TERMINAL_MSG_EXIT, code = code))
                }
            },
        )
        if (session == null) {
            sendError(msg.requestId, "shell_unavailable", "Privileged shell is unavailable")
            return
        }
        shellSession = session
        sendMessage(
            TerminalMessage(
                type = Wire.TERMINAL_MSG_READY,
                requestId = msg.requestId,
                cols = cols,
                rows = rows,
                shell = DEFAULT_SHELL_PATH,
                shellId = DEFAULT_SHELL_ID,
            ),
        )
    }

    private fun handleInput(msg: TerminalMessage) {
        val active = shellSession ?: return
        val bytes = runCatching { TerminalMessage.decodeData(msg.data) }.getOrNull() ?: return
        if (bytes.isNotEmpty()) {
            runCatching { active.writeInput(bytes) }
        }
    }

    private fun handleResize(msg: TerminalMessage) {
        val active = shellSession ?: return
        val (cols, rows) = TerminalMessage.clampSize(msg.cols ?: Wire.TERMINAL_DEFAULT_COLS, msg.rows ?: Wire.TERMINAL_DEFAULT_ROWS)
        runCatching { active.resize(cols, rows) }
    }

    private fun sendShellList(requestId: String?) {
        val profile = ShellProfile(
            id = DEFAULT_SHELL_ID,
            name = "Android Shell (sh)",
            path = DEFAULT_SHELL_PATH,
            isDefault = true,
        )
        sendMessage(
            TerminalMessage(
                type = Wire.TERMINAL_MSG_SHELLS,
                requestId = requestId,
                defaultShell = DEFAULT_SHELL_ID,
                shells = listOf(profile),
                canManageShells = false,
            ),
        )
    }

    private fun sendOutputChunks(chunk: ByteArray) {
        val maxRaw = 32 * 1024
        var offset = 0
        while (offset < chunk.size) {
            val end = minOf(chunk.size, offset + maxRaw)
            val slice = if (offset == 0 && end == chunk.size) chunk else chunk.copyOfRange(offset, end)
            sendMessage(
                TerminalMessage(
                    type = Wire.TERMINAL_MSG_OUTPUT,
                    data = TerminalMessage.encodeData(slice),
                ),
            )
            offset = end
        }
    }

    private fun sendError(requestId: String?, code: String, message: String) {
        sendMessage(
            TerminalMessage(
                type = Wire.TERMINAL_MSG_ERROR,
                requestId = requestId,
                error = message,
                errorCode = code,
            ),
        )
    }

    private fun sendMessage(msg: TerminalMessage) {
        val raw = Wire.json.encodeToString(TerminalMessage.serializer(), msg).toByteArray(Charsets.UTF_8)
        sendRaw(raw)
    }

    private fun closeShellOnly() {
        val active = shellSession
        shellSession = null
        runCatching { active?.close() }
    }

    private companion object {
        const val DEFAULT_SHELL_ID = "sh"
        const val DEFAULT_SHELL_PATH = "/system/bin/sh"
    }
}
