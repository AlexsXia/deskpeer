package top.syngnat.deskpeer.core.session

import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.flow.updateAndGet
import kotlinx.serialization.decodeFromString
import top.syngnat.deskpeer.core.model.AgentHistoryItem
import top.syngnat.deskpeer.core.model.AgentMessage
import top.syngnat.deskpeer.core.model.TerminalMessage
import top.syngnat.deskpeer.core.model.Wire
import kotlin.math.min

internal class AgentSessionController(
    private val isClosed: () -> Boolean,
    private val isChannelOpen: () -> Boolean = { !isClosed() },
    private val sendRaw: (ByteArray) -> Boolean,
    private val postDelayedMain: (Long, () -> Unit) -> Unit,
    private val genericErrorMessage: () -> String = { "Agent CLI error." },
    private val channelClosedErrorMessage: () -> String = { "Agent channel is not ready." },
    private val promptTooLargeErrorMessage: () -> String = { "Message exceeds the single-frame limit (58 KB)." },
) {
    private val lock = Any()
    private val stateFlow = MutableStateFlow(AgentSessionState())
    val state: StateFlow<AgentSessionState> = stateFlow

    private val terminalScreen = TerminalScreen(initialCols = 80, initialRows = 28)
    private var ptyCols = 80
    private var ptyRows = 28
    private var ptyOpenActive = false
    private var ptyGeneration = 0L
    private var ptyPublishScheduledGen = -1L
    private var catalogRequested = false

    fun onChannelOpen() {
        if (isClosed() || !isChannelOpen()) return
        val shouldRequestCatalog = synchronized(lock) {
            if (!stateFlow.value.catalogLoaded && !catalogRequested) {
                catalogRequested = true
                true
            } else {
                false
            }
        }
        if (shouldRequestCatalog) {
            val sent = sendMessage(AgentMessage(type = Wire.AGENT_MSG_CATALOG, requestId = Wire.newId()))
            if (!sent) {
                synchronized(lock) { catalogRequested = false }
            }
        }
        val cur = stateFlow.value
        val shouldOpenPty = synchronized(lock) {
            cur.interactionMode == AgentInteractionMode.PTY &&
                cur.selectedAgentId.isNotBlank() &&
                !ptyOpenActive
        }
        if (shouldOpenPty) {
            openPtyInternal(cur)
        }
    }

    fun handleRawMessage(raw: String) {
        if (isClosed()) return
        val msg = runCatching {
            Wire.json.decodeFromString<AgentMessage>(raw)
        }.getOrNull() ?: return

        when (msg.type.trim().lowercase()) {
            Wire.AGENT_MSG_PTY_OUTPUT -> {
                val bytes = runCatching { AgentMessage.decodePtyData(msg.data) }.getOrNull() ?: return
                if (bytes.isEmpty()) return
                val gen = synchronized(lock) { if (ptyOpenActive) ptyGeneration else -1L }
                if (gen < 0L) return
                terminalScreen.write(bytes)
                schedulePtySnapshotPublish(gen)
            }
            Wire.AGENT_MSG_PTY_READY -> {
                val active = synchronized(lock) { ptyOpenActive }
                if (!active) return
                stateFlow.update { AgentStreamReducer.reduce(it, msg, genericErrorMessage()) }
            }
            Wire.AGENT_MSG_PTY_EXIT -> {
                val wasActive = synchronized(lock) {
                    if (!ptyOpenActive) {
                        false
                    } else {
                        ptyOpenActive = false
                        ptyGeneration++
                        ptyPublishScheduledGen = -1L
                        true
                    }
                }
                if (!wasActive) return
                val snap = terminalScreen.snapshot()
                stateFlow.update { cur ->
                    AgentStreamReducer.reduce(cur, msg, genericErrorMessage()).copy(
                        ptyLines = snap.lines,
                        ptyTitle = snap.title,
                    )
                }
            }
            Wire.AGENT_MSG_CATALOG -> {
                val next = stateFlow.updateAndGet { AgentStreamReducer.reduce(it, msg, genericErrorMessage()) }
                if (next.interactionMode == AgentInteractionMode.PTY && next.selectedAgentId.isNotBlank()) {
                    val shouldOpen = synchronized(lock) { !ptyOpenActive }
                    if (shouldOpen && isChannelOpen()) {
                        openPtyInternal(next)
                    }
                }
            }
            Wire.AGENT_MSG_EVENT -> {
                val prev = stateFlow.value
                val incomingRunId = msg.runId?.takeIf { it.isNotBlank() }
                val ignored = incomingRunId != null &&
                    (incomingRunId in prev.discardedRunIds || (prev.activeRunId != null && incomingRunId != prev.activeRunId))
                if (ignored) return
                stateFlow.update { AgentStreamReducer.reduce(it, msg, genericErrorMessage()) }
                if (msg.event?.kind?.trim()?.lowercase() == Wire.AGENT_EVENT_TURN_DONE) {
                    refreshHistory()
                }
            }
            else -> {
                stateFlow.update { AgentStreamReducer.reduce(it, msg, genericErrorMessage()) }
            }
        }
    }

    fun selectAgent(agentId: String) {
        if (isClosed()) return
        val prev = stateFlow.value
        val target = prev.agents.firstOrNull { it.id == agentId } ?: return
        val changed = target.id != prev.selectedAgentId
        if (changed && prev.isRunning) {
            cancelAgentRun()
        }
        val wasPty = synchronized(lock) { ptyOpenActive }
        val next = stateFlow.updateAndGet { AgentStreamReducer.onSelectAgent(it, agentId) }
        if (changed && wasPty) {
            closePtyInternal()
            terminalScreen.reset()
            stateFlow.update { it.copy(ptyLines = emptyList(), ptyTitle = "", ptyReady = false, ptyExited = false, ptyExitCode = null) }
        }
        if (next.interactionMode == AgentInteractionMode.PTY && next.selectedAgentId.isNotBlank()) {
            val needOpen = synchronized(lock) { !ptyOpenActive }
            if (needOpen) {
                terminalScreen.reset()
                openPtyInternal(next)
            }
        }
    }

    fun selectAgentMode(mode: String) {
        if (isClosed()) return
        stateFlow.update { AgentStreamReducer.onSelectAgentMode(it, mode) }
    }

    fun selectAgentWorkspace(cwd: String) {
        if (isClosed()) return
        val prev = stateFlow.value
        val trimmed = cwd.trim()
        if (trimmed.isEmpty()) return
        val changed = trimmed != prev.selectedCwd
        if (changed && prev.isRunning) {
            cancelAgentRun()
        }
        val next = stateFlow.updateAndGet { AgentStreamReducer.onSelectWorkspace(it, trimmed) }
        if (changed && next.interactionMode == AgentInteractionMode.PTY && next.selectedAgentId.isNotBlank()) {
            closePtyInternal()
            terminalScreen.reset()
            stateFlow.update { it.copy(ptyLines = emptyList(), ptyTitle = "", ptyReady = false, ptyExited = false, ptyExitCode = null) }
            openPtyInternal(next)
        }
    }

    fun listAgentDirs(cwd: String) {
        if (isClosed()) return
        if (!isChannelOpen()) {
            stateFlow.update { it.copy(dirsLoading = false, error = channelClosedErrorMessage()) }
            return
        }
        val target = cwd.trim().ifEmpty {
            stateFlow.value.browsingDir.ifEmpty {
                stateFlow.value.selectedCwd.ifEmpty {
                    stateFlow.value.allowedRoots.firstOrNull().orEmpty()
                }
            }
        }
        stateFlow.update { AgentStreamReducer.onRequestListDirs(it, target) }
        val sent = sendMessage(
            AgentMessage(
                type = Wire.AGENT_MSG_LIST_DIRS,
                requestId = Wire.newId(),
                cwd = target.ifEmpty { null },
            ),
        )
        if (!sent) {
            stateFlow.update { it.copy(dirsLoading = false, error = channelClosedErrorMessage()) }
        }
    }

    fun refreshHistory() {
        if (isClosed() || !isChannelOpen()) return
        sendMessage(
            AgentMessage(
                type = Wire.AGENT_MSG_HISTORY_LIST,
                requestId = Wire.newId(),
            ),
        )
    }

    fun sendAgentPrompt(prompt: String) {
        if (isClosed()) return
        val trimmed = prompt.trim()
        if (trimmed.isEmpty()) return
        val cur = stateFlow.value
        if (cur.isRunning || cur.selectedAgentId.isBlank()) return
        val runId = Wire.newId()
        val msg = AgentMessage(
            type = Wire.AGENT_MSG_RUN,
            requestId = Wire.newId(),
            runId = runId,
            agentId = cur.selectedAgentId,
            cwd = cur.selectedCwd.ifEmpty { null },
            prompt = trimmed,
            conversationId = cur.conversationId.ifEmpty { null },
            mode = cur.selectedMode.ifEmpty { null },
        )
        val payload = encodeChecked(msg)
        if (payload == null) {
            stateFlow.update { it.copy(error = promptTooLargeErrorMessage()) }
            return
        }
        if (!isChannelOpen()) {
            stateFlow.update { it.copy(error = channelClosedErrorMessage()) }
            return
        }
        stateFlow.update { AgentStreamReducer.onPromptSubmitted(it, runId, trimmed) }
        if (!sendRaw(payload)) {
            stateFlow.update { cur.copy(error = channelClosedErrorMessage()) }
        }
    }

    fun cancelAgentRun() {
        if (isClosed()) return
        val activeRun = stateFlow.value.activeRunId ?: return
        stateFlow.update { AgentStreamReducer.onCancelRequested(it) }
        sendMessage(
            AgentMessage(
                type = Wire.AGENT_MSG_CANCEL,
                requestId = Wire.newId(),
                runId = activeRun,
            ),
        )
    }

    fun switchAgentMode(mode: AgentInteractionMode) {
        if (isClosed()) return
        val prev = stateFlow.value
        if (mode == AgentInteractionMode.CHAT && !prev.supportsStream) return
        if (mode == AgentInteractionMode.PTY && !prev.supportsPty) return

        if (prev.interactionMode == mode) {
            if (mode == AgentInteractionMode.PTY && prev.selectedAgentId.isNotBlank()) {
                val shouldOpen = synchronized(lock) { !ptyOpenActive }
                if (shouldOpen) openPtyInternal(prev)
            }
            return
        }

        if (mode == AgentInteractionMode.PTY) {
            if (prev.isRunning) {
                cancelAgentRun()
            }
            terminalScreen.reset()
            val next = stateFlow.updateAndGet {
                AgentStreamReducer.onSwitchInteractionMode(it, mode).copy(
                    ptyLines = emptyList(),
                    ptyTitle = "",
                )
            }
            if (next.selectedAgentId.isNotBlank()) {
                openPtyInternal(next)
            }
        } else {
            closePtyInternal()
            stateFlow.update { AgentStreamReducer.onSwitchInteractionMode(it, mode) }
            refreshHistory()
        }
    }

    fun openAgentConversation(item: AgentHistoryItem) {
        if (isClosed()) return
        if (stateFlow.value.isRunning) {
            cancelAgentRun()
        }
        closePtyInternal()
        terminalScreen.reset()
        val next = stateFlow.updateAndGet {
            AgentStreamReducer.onOpenConversation(it, item).copy(
                ptyLines = emptyList(),
                ptyTitle = "",
            )
        }
        if (next.interactionMode == AgentInteractionMode.PTY && next.selectedAgentId.isNotBlank()) {
            openPtyInternal(next)
        }
    }

    fun newAgentConversation() {
        if (isClosed()) return
        if (stateFlow.value.isRunning) {
            cancelAgentRun()
        }
        closePtyInternal()
        terminalScreen.reset()
        val next = stateFlow.updateAndGet {
            AgentStreamReducer.onNewConversation(it).copy(
                ptyLines = emptyList(),
                ptyTitle = "",
            )
        }
        if (next.interactionMode == AgentInteractionMode.PTY && next.selectedAgentId.isNotBlank()) {
            openPtyInternal(next)
        }
    }

    fun sendAgentPtyText(text: String) {
        if (text.isEmpty()) return
        sendAgentPtyBytes(text.toByteArray(Charsets.UTF_8))
    }

    fun sendAgentPtyBytes(bytes: ByteArray) {
        if (isClosed() || bytes.isEmpty()) return
        if (!isChannelOpen()) {
            stateFlow.update { it.copy(error = channelClosedErrorMessage()) }
            return
        }
        var offset = 0
        val maxStep = min(16 * 1024, Wire.AGENT_MAX_PTY_CHUNK)
        while (offset < bytes.size) {
            val end = min(bytes.size, offset + maxStep)
            val slice = bytes.copyOfRange(offset, end)
            sendMessage(
                AgentMessage(
                    type = Wire.AGENT_MSG_PTY_INPUT,
                    data = AgentMessage.encodePtyData(slice),
                ),
            )
            offset = end
        }
    }

    fun resizeAgentPty(cols: Int, rows: Int) {
        val (clampedCols, clampedRows) = TerminalMessage.clampSize(cols, rows)
        val (changed, isOpen) = synchronized(lock) {
            if (ptyCols == clampedCols && ptyRows == clampedRows) {
                false to ptyOpenActive
            } else {
                ptyCols = clampedCols
                ptyRows = clampedRows
                true to ptyOpenActive
            }
        }
        if (!changed) return
        terminalScreen.resize(clampedCols, clampedRows)
        val snap = terminalScreen.snapshot()
        stateFlow.update { AgentStreamReducer.onPtySnapshot(it, snap, markReady = false) }
        if (isOpen && isChannelOpen()) {
            sendMessage(
                AgentMessage(
                    type = Wire.AGENT_MSG_PTY_RESIZE,
                    cols = clampedCols,
                    rows = clampedRows,
                ),
            )
        }
    }

    fun clearAgentPty() {
        terminalScreen.clear()
        val snap = terminalScreen.snapshot()
        stateFlow.update { AgentStreamReducer.onPtySnapshot(it, snap, markReady = false) }
    }

    fun restartAgentPty() {
        if (isClosed()) return
        closePtyInternal()
        terminalScreen.reset()
        val cur = stateFlow.updateAndGet {
            it.copy(
                ptyReady = false,
                ptyExited = false,
                ptyExitCode = null,
                ptyLines = emptyList(),
                ptyTitle = "",
                error = null,
            )
        }
        if (cur.selectedAgentId.isNotBlank()) {
            openPtyInternal(cur)
        }
    }

    fun buildClosePtyFrameIfOpen(): ByteArray? {
        val wasOpen = synchronized(lock) {
            val active = ptyOpenActive
            ptyOpenActive = false
            ptyGeneration++
            ptyPublishScheduledGen = -1L
            active
        }
        if (!wasOpen) return null
        return encodeChecked(AgentMessage(type = Wire.AGENT_MSG_PTY_CLOSE))
    }

    private fun openPtyInternal(cur: AgentSessionState) {
        val agentId = cur.selectedAgentId.trim()
        if (agentId.isEmpty() || isClosed()) return
        if (!isChannelOpen()) {
            stateFlow.update { it.copy(ptyReady = false, error = channelClosedErrorMessage()) }
            return
        }
        val (cols, rows, gen) = synchronized(lock) {
            ptyOpenActive = true
            ptyGeneration++
            ptyPublishScheduledGen = -1L
            Triple(ptyCols, ptyRows, ptyGeneration)
        }
        val sent = sendMessage(
            AgentMessage(
                type = Wire.AGENT_MSG_PTY_OPEN,
                requestId = Wire.newId(),
                agentId = agentId,
                cwd = cur.selectedCwd.ifEmpty { null },
                conversationId = cur.conversationId.ifEmpty { null },
                mode = cur.selectedMode.ifEmpty { null },
                cols = cols,
                rows = rows,
            ),
        )
        if (!sent) {
            synchronized(lock) {
                if (ptyGeneration == gen) {
                    ptyOpenActive = false
                    ptyGeneration++
                    ptyPublishScheduledGen = -1L
                }
            }
            stateFlow.update { it.copy(ptyReady = false, error = channelClosedErrorMessage()) }
        }
    }

    private fun closePtyInternal() {
        val wasOpen = synchronized(lock) {
            val active = ptyOpenActive
            ptyOpenActive = false
            ptyGeneration++
            ptyPublishScheduledGen = -1L
            active
        }
        if (wasOpen) {
            sendMessage(AgentMessage(type = Wire.AGENT_MSG_PTY_CLOSE))
        }
    }

    private fun schedulePtySnapshotPublish(gen: Long) {
        val shouldSchedule = synchronized(lock) {
            if (!ptyOpenActive || ptyGeneration != gen || ptyPublishScheduledGen == gen) {
                false
            } else {
                ptyPublishScheduledGen = gen
                true
            }
        }
        if (!shouldSchedule) return
        postDelayedMain(33L) {
            val stillCurrent = synchronized(lock) {
                if (ptyPublishScheduledGen == gen) {
                    ptyPublishScheduledGen = -1L
                }
                ptyOpenActive && ptyGeneration == gen
            }
            if (!stillCurrent || isClosed()) return@postDelayedMain
            val snap = terminalScreen.snapshot()
            stateFlow.update { AgentStreamReducer.onPtySnapshot(it, snap, markReady = true) }
        }
    }

    private fun sendMessage(msg: AgentMessage): Boolean {
        if (isClosed() || !isChannelOpen()) return false
        val payload = encodeChecked(msg) ?: return false
        return sendRaw(payload)
    }

    private fun encodeChecked(msg: AgentMessage): ByteArray? {
        val encoded = Wire.json.encodeToString(AgentMessage.serializer(), msg)
        val bytes = encoded.toByteArray(Charsets.UTF_8)
        if (bytes.size > Wire.AGENT_MAX_MESSAGE_BYTES) return null
        return bytes
    }
}
