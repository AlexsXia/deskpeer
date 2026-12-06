package top.syngnat.deskpeer.core.session

import top.syngnat.deskpeer.core.model.AgentDescriptor
import top.syngnat.deskpeer.core.model.AgentDirEntry
import top.syngnat.deskpeer.core.model.AgentHistoryItem
import top.syngnat.deskpeer.core.model.AgentMessage
import top.syngnat.deskpeer.core.model.AgentStreamEvent
import top.syngnat.deskpeer.core.model.Wire

enum class AgentInteractionMode {
    CHAT,
    PTY,
}

enum class AgentMessageRole {
    USER,
    ASSISTANT,
}

enum class AgentToolStatus {
    RUNNING,
    DONE,
    ERROR,
}

data class AgentToolCard(
    val id: String,
    val name: String,
    val summary: String = "",
    val output: String = "",
    val status: AgentToolStatus = AgentToolStatus.RUNNING,
)

data class AgentChatMessage(
    val id: String,
    val role: AgentMessageRole,
    val runId: String? = null,
    val text: String = "",
    val thinking: String = "",
    val tools: List<AgentToolCard> = emptyList(),
    val model: String = "",
    val statusText: String = "",
    val error: String? = null,
    val durationMs: Long = 0L,
    val inputTokens: Int = 0,
    val outputTokens: Int = 0,
    val streaming: Boolean = false,
)

data class AgentSessionState(
    val catalogLoaded: Boolean = false,
    val agents: List<AgentDescriptor> = emptyList(),
    val allowedRoots: List<String> = emptyList(),
    val dirs: List<AgentDirEntry> = emptyList(),
    val browsingDir: String = "",
    val dirsLoading: Boolean = false,
    val history: List<AgentHistoryItem> = emptyList(),
    val selectedAgentId: String = "",
    val selectedCwd: String = "",
    val selectedMode: String = "",
    val conversationId: String = "",
    val interactionMode: AgentInteractionMode = AgentInteractionMode.CHAT,
    val messages: List<AgentChatMessage> = emptyList(),
    val activeRunId: String? = null,
    val discardedRunIds: Set<String> = emptySet(),
    val status: String = "",
    val error: String? = null,
    val ptyReady: Boolean = false,
    val ptyExited: Boolean = false,
    val ptyExitCode: Int? = null,
    val ptyLines: List<String> = emptyList(),
    val ptyTitle: String = "",
) {
    val selectedAgent: AgentDescriptor?
        get() = agents.firstOrNull { it.id == selectedAgentId }

    val supportsStream: Boolean
        get() = selectedAgent?.supportsStream ?: true

    val supportsPty: Boolean
        get() = selectedAgent?.supportsPty ?: true

    val isRunning: Boolean
        get() = !activeRunId.isNullOrBlank()
}

sealed interface AgentContentBlock {
    data class Prose(val text: String) : AgentContentBlock
    data class Code(val language: String, val code: String) : AgentContentBlock
}

object AgentStreamReducer {
    private const val MAX_TOOL_OUTPUT_CHARS = 64 * 1024
    private const val MAX_DISCARDED_RUN_IDS = 32

    fun reduce(
        state: AgentSessionState,
        message: AgentMessage,
        defaultErrorMessage: String = "",
    ): AgentSessionState {
        return when (message.type.trim().lowercase()) {
            Wire.AGENT_MSG_CATALOG -> reduceCatalog(state, message)
            Wire.AGENT_MSG_DIRS -> state.copy(
                dirs = message.dirs.orEmpty(),
                browsingDir = message.cwd?.takeIf { it.isNotBlank() } ?: state.browsingDir,
                dirsLoading = false,
                error = null,
            )
            Wire.AGENT_MSG_HISTORY -> state.copy(
                history = message.sessions.orEmpty(),
            )
            Wire.AGENT_MSG_EVENT -> reduceEvent(state, message, defaultErrorMessage)
            Wire.AGENT_MSG_PTY_READY -> state.copy(
                ptyReady = true,
                ptyExited = false,
                ptyExitCode = null,
                error = null,
                status = "",
            )
            Wire.AGENT_MSG_PTY_EXIT -> state.copy(
                ptyReady = false,
                ptyExited = true,
                ptyExitCode = message.exitCode ?: 0,
            )
            Wire.AGENT_MSG_ERROR -> reduceError(state, message, defaultErrorMessage)
            else -> state
        }
    }

    fun onPromptSubmitted(
        state: AgentSessionState,
        runId: String,
        prompt: String,
    ): AgentSessionState {
        val trimmed = prompt.trim()
        if (trimmed.isEmpty()) return state
        val userMsg = AgentChatMessage(
            id = "user-$runId",
            role = AgentMessageRole.USER,
            runId = runId,
            text = trimmed,
            streaming = false,
        )
        val assistantMsg = AgentChatMessage(
            id = "assistant-$runId",
            role = AgentMessageRole.ASSISTANT,
            runId = runId,
            streaming = true,
        )
        return state.copy(
            messages = state.messages + userMsg + assistantMsg,
            activeRunId = runId,
            error = null,
            status = "",
        )
    }

    fun onSelectAgent(state: AgentSessionState, agentId: String): AgentSessionState {
        val target = state.agents.firstOrNull { it.id == agentId } ?: return state
        val changed = target.id != state.selectedAgentId
        val nextMode = when {
            !changed && state.selectedMode in target.modes -> state.selectedMode
            target.defaultMode.isNotBlank() -> target.defaultMode
            else -> target.modes.firstOrNull().orEmpty()
        }
        val nextInteractionMode = when {
            !target.supportsStream && target.supportsPty -> AgentInteractionMode.PTY
            target.supportsStream && !target.supportsPty -> AgentInteractionMode.CHAT
            else -> state.interactionMode
        }
        val base = if (changed) discardActiveRun(state) else state
        return base.copy(
            selectedAgentId = target.id,
            selectedMode = nextMode,
            conversationId = if (changed) "" else base.conversationId,
            interactionMode = nextInteractionMode,
            error = null,
        )
    }

    fun onSelectAgentMode(state: AgentSessionState, mode: String): AgentSessionState =
        state.copy(selectedMode = mode.trim())

    fun onSelectWorkspace(state: AgentSessionState, cwd: String): AgentSessionState {
        val trimmed = cwd.trim()
        if (trimmed.isEmpty()) return state
        val changed = trimmed != state.selectedCwd
        val base = if (changed) discardActiveRun(state) else state
        return base.copy(
            selectedCwd = trimmed,
            browsingDir = trimmed,
            conversationId = if (changed) "" else base.conversationId,
            error = null,
        )
    }

    fun onRequestListDirs(state: AgentSessionState, cwd: String): AgentSessionState =
        state.copy(
            browsingDir = cwd.trim().ifEmpty { state.browsingDir },
            dirsLoading = true,
        )

    fun onOpenConversation(state: AgentSessionState, item: AgentHistoryItem): AgentSessionState {
        val base = discardActiveRun(state)
        val targetAgent = base.agents.firstOrNull { it.id == item.agentId }
        val nextMode = targetAgent?.defaultMode?.ifBlank { targetAgent.modes.firstOrNull().orEmpty() }
            ?: base.selectedMode
        val nextInteractionMode = when {
            targetAgent != null && !targetAgent.supportsStream && targetAgent.supportsPty -> AgentInteractionMode.PTY
            targetAgent != null && targetAgent.supportsStream && !targetAgent.supportsPty -> AgentInteractionMode.CHAT
            else -> AgentInteractionMode.CHAT
        }
        return base.copy(
            selectedAgentId = item.agentId.ifBlank { base.selectedAgentId },
            selectedCwd = item.cwd.ifBlank { base.selectedCwd },
            browsingDir = item.cwd.ifBlank { base.browsingDir },
            selectedMode = nextMode,
            conversationId = item.conversationId,
            interactionMode = nextInteractionMode,
            messages = emptyList(),
            activeRunId = null,
            status = "",
            error = null,
        )
    }

    fun onNewConversation(state: AgentSessionState): AgentSessionState {
        val base = discardActiveRun(state)
        return base.copy(
            conversationId = "",
            messages = emptyList(),
            activeRunId = null,
            status = "",
            error = null,
            ptyReady = false,
            ptyExited = false,
            ptyExitCode = null,
        )
    }

    fun onSwitchInteractionMode(
        state: AgentSessionState,
        mode: AgentInteractionMode,
    ): AgentSessionState {
        if (mode == AgentInteractionMode.CHAT && !state.supportsStream) return state
        if (mode == AgentInteractionMode.PTY && !state.supportsPty) return state
        return if (mode == AgentInteractionMode.PTY) {
            state.copy(
                interactionMode = mode,
                ptyReady = false,
                ptyExited = false,
                ptyExitCode = null,
                error = null,
            )
        } else {
            state.copy(
                interactionMode = mode,
                ptyReady = false,
                error = null,
            )
        }
    }

    fun onCancelRequested(state: AgentSessionState): AgentSessionState =
        discardActiveRun(state)

    fun onPtySnapshot(
        state: AgentSessionState,
        snap: TerminalSnapshot,
        markReady: Boolean = false,
    ): AgentSessionState =
        state.copy(
            ptyLines = snap.lines,
            ptyTitle = snap.title,
            ptyReady = if (markReady && !state.ptyExited) true else state.ptyReady,
        )

    private fun discardActiveRun(state: AgentSessionState): AgentSessionState {
        val active = state.activeRunId?.takeIf { it.isNotBlank() } ?: return state
        val updated = state.messages.map { msg ->
            if (msg.runId == active && msg.streaming) {
                msg.copy(
                    streaming = false,
                    tools = msg.tools.map { t ->
                        if (t.status == AgentToolStatus.RUNNING) t.copy(status = AgentToolStatus.ERROR) else t
                    },
                )
            } else {
                msg
            }
        }
        return state.copy(
            messages = updated,
            activeRunId = null,
            discardedRunIds = recordDiscardedRun(state.discardedRunIds, active),
            status = "",
        )
    }

    private fun recordDiscardedRun(existing: Set<String>, runId: String): Set<String> {
        val next = LinkedHashSet<String>(existing.size + 1)
        next.addAll(existing)
        next.remove(runId)
        next.add(runId)
        while (next.size > MAX_DISCARDED_RUN_IDS) {
            val first = next.iterator().next()
            next.remove(first)
        }
        return next
    }

    private fun reduceCatalog(state: AgentSessionState, message: AgentMessage): AgentSessionState {
        val catalog = message.catalog ?: return state
        val agents = catalog.agents
        val chosenAgent = agents.firstOrNull { it.id == state.selectedAgentId }
            ?: agents.firstOrNull { it.id == catalog.defaultAgentId && it.available }
            ?: agents.firstOrNull { it.id == catalog.defaultAgentId }
            ?: agents.firstOrNull { it.available }
            ?: agents.firstOrNull()
        val nextAgentId = chosenAgent?.id.orEmpty()
        val nextCwd = state.selectedCwd.takeIf { it.isNotBlank() }
            ?: catalog.defaultCwd.takeIf { it.isNotBlank() }
            ?: catalog.allowedRoots.firstOrNull().orEmpty()
        val nextMode = when {
            chosenAgent == null -> ""
            state.selectedMode.isNotBlank() && state.selectedMode in chosenAgent.modes -> state.selectedMode
            chosenAgent.defaultMode.isNotBlank() -> chosenAgent.defaultMode
            else -> chosenAgent.modes.firstOrNull().orEmpty()
        }
        val nextInteractionMode = when {
            chosenAgent != null && !chosenAgent.supportsStream && chosenAgent.supportsPty -> AgentInteractionMode.PTY
            chosenAgent != null && chosenAgent.supportsStream && !chosenAgent.supportsPty -> AgentInteractionMode.CHAT
            else -> state.interactionMode
        }
        return state.copy(
            catalogLoaded = true,
            agents = agents,
            allowedRoots = catalog.allowedRoots,
            history = catalog.recentSessions,
            selectedAgentId = nextAgentId,
            selectedCwd = nextCwd,
            browsingDir = state.browsingDir.ifBlank { nextCwd },
            selectedMode = nextMode,
            interactionMode = nextInteractionMode,
            error = null,
        )
    }

    private fun reduceEvent(
        state: AgentSessionState,
        message: AgentMessage,
        defaultErrorMessage: String,
    ): AgentSessionState {
        val event = message.event ?: return state
        val incomingRunId = message.runId?.takeIf { it.isNotBlank() }
        if (incomingRunId != null && incomingRunId in state.discardedRunIds) {
            return state
        }
        if (incomingRunId != null && state.activeRunId != null && incomingRunId != state.activeRunId) {
            return state
        }
        val runId = incomingRunId ?: state.activeRunId
        val nextConvId = event.conversationId.takeIf { it.isNotBlank() }
            ?: message.conversationId?.takeIf { it.isNotBlank() }
            ?: state.conversationId

        return when (event.kind.trim().lowercase()) {
            Wire.AGENT_EVENT_SESSION_INIT -> {
                val updated = updateOrAppendAssistant(state.messages, runId) { msg ->
                    msg.copy(
                        model = event.model.ifBlank { msg.model },
                        statusText = event.status.ifBlank { msg.statusText },
                        streaming = true,
                    )
                }
                state.copy(
                    conversationId = nextConvId,
                    messages = updated,
                    status = event.status.ifBlank { state.status },
                    error = null,
                )
            }
            Wire.AGENT_EVENT_THINKING_DELTA -> {
                val updated = updateOrAppendAssistant(state.messages, runId) { msg ->
                    msg.copy(
                        thinking = msg.thinking + event.text,
                        streaming = true,
                    )
                }
                state.copy(conversationId = nextConvId, messages = updated)
            }
            Wire.AGENT_EVENT_TEXT_DELTA -> {
                val updated = updateOrAppendAssistant(state.messages, runId) { msg ->
                    msg.copy(
                        text = msg.text + event.text,
                        streaming = true,
                    )
                }
                state.copy(conversationId = nextConvId, messages = updated)
            }
            Wire.AGENT_EVENT_TOOL_START -> {
                val updated = updateOrAppendAssistant(state.messages, runId) { msg ->
                    msg.copy(
                        tools = upsertToolStart(msg.tools, event),
                        streaming = true,
                    )
                }
                state.copy(conversationId = nextConvId, messages = updated)
            }
            Wire.AGENT_EVENT_TOOL_UPDATE -> {
                val updated = updateOrAppendAssistant(state.messages, runId) { msg ->
                    msg.copy(
                        tools = updateToolProgress(msg.tools, event),
                        streaming = true,
                    )
                }
                state.copy(conversationId = nextConvId, messages = updated)
            }
            Wire.AGENT_EVENT_TOOL_END -> {
                val updated = updateOrAppendAssistant(state.messages, runId) { msg ->
                    msg.copy(
                        tools = finishTool(msg.tools, event),
                        streaming = true,
                    )
                }
                state.copy(conversationId = nextConvId, messages = updated)
            }
            Wire.AGENT_EVENT_STATUS -> {
                val text = event.status.ifBlank { event.text }
                val updated = if (runId != null) {
                    updateOrAppendAssistant(state.messages, runId) { msg ->
                        msg.copy(statusText = text)
                    }
                } else {
                    state.messages
                }
                state.copy(
                    conversationId = nextConvId,
                    messages = updated,
                    status = text,
                )
            }
            Wire.AGENT_EVENT_TURN_DONE -> {
                val turnError = event.error.takeIf { it.isNotBlank() }
                val failed = event.exitCode != 0 || turnError != null
                val updated = updateOrAppendAssistant(state.messages, runId) { msg ->
                    val settledTools = msg.tools.map { tool ->
                        if (tool.status == AgentToolStatus.RUNNING) {
                            tool.copy(status = if (failed) AgentToolStatus.ERROR else AgentToolStatus.DONE)
                        } else {
                            tool
                        }
                    }
                    msg.copy(
                        text = if (msg.text.isEmpty() && event.text.isNotEmpty()) event.text else msg.text,
                        model = event.model.ifBlank { msg.model },
                        tools = settledTools,
                        durationMs = if (event.durationMs > 0L) event.durationMs else msg.durationMs,
                        inputTokens = if (event.inputTokens > 0) event.inputTokens else msg.inputTokens,
                        outputTokens = if (event.outputTokens > 0) event.outputTokens else msg.outputTokens,
                        error = turnError ?: msg.error,
                        statusText = "",
                        streaming = false,
                    )
                }
                val nextActiveRun = if (state.activeRunId == null || runId == null || state.activeRunId == runId) {
                    null
                } else {
                    state.activeRunId
                }
                state.copy(
                    conversationId = nextConvId,
                    messages = updated,
                    activeRunId = nextActiveRun,
                    status = "",
                    error = turnError ?: state.error,
                )
            }
            Wire.AGENT_EVENT_ERROR -> {
                val errText = event.error.ifBlank { event.text }.ifBlank { defaultErrorMessage }
                val updated = updateOrAppendAssistant(state.messages, runId) { msg ->
                    val settledTools = msg.tools.map { tool ->
                        if (tool.status == AgentToolStatus.RUNNING) {
                            tool.copy(status = AgentToolStatus.ERROR)
                        } else {
                            tool
                        }
                    }
                    msg.copy(
                        tools = settledTools,
                        error = errText.ifBlank { msg.error },
                        statusText = "",
                        streaming = false,
                    )
                }
                val nextActiveRun = if (state.activeRunId == null || runId == null || state.activeRunId == runId) {
                    null
                } else {
                    state.activeRunId
                }
                state.copy(
                    conversationId = nextConvId,
                    messages = updated,
                    activeRunId = nextActiveRun,
                    status = "",
                    error = errText.ifBlank { state.error },
                )
            }
            else -> state.copy(conversationId = nextConvId)
        }
    }

    private fun reduceError(
        state: AgentSessionState,
        message: AgentMessage,
        defaultErrorMessage: String,
    ): AgentSessionState {
        val incomingRunId = message.runId?.takeIf { it.isNotBlank() }
        if (incomingRunId != null && incomingRunId in state.discardedRunIds) {
            return state
        }
        val errText = message.error?.takeIf { it.isNotBlank() }
            ?: message.errorCode?.takeIf { it.isNotBlank() }
            ?: defaultErrorMessage
        val matchesActive = state.activeRunId != null &&
            (incomingRunId == null || incomingRunId == state.activeRunId)
        val updatedMessages = if (matchesActive) {
            updateOrAppendAssistant(state.messages, state.activeRunId) { msg ->
                msg.copy(
                    error = errText.ifBlank { msg.error },
                    streaming = false,
                    tools = msg.tools.map { t ->
                        if (t.status == AgentToolStatus.RUNNING) t.copy(status = AgentToolStatus.ERROR) else t
                    },
                )
            }
        } else {
            state.messages
        }
        return state.copy(
            messages = updatedMessages,
            activeRunId = if (matchesActive) null else state.activeRunId,
            dirsLoading = false,
            status = "",
            error = errText.ifBlank { state.error },
        )
    }

    private fun updateOrAppendAssistant(
        messages: List<AgentChatMessage>,
        runId: String?,
        transform: (AgentChatMessage) -> AgentChatMessage,
    ): List<AgentChatMessage> {
        val idx = when {
            !runId.isNullOrBlank() -> messages.indexOfLast {
                it.role == AgentMessageRole.ASSISTANT && it.runId == runId
            }
            else -> messages.indexOfLast {
                it.role == AgentMessageRole.ASSISTANT && it.streaming
            }
        }
        if (idx >= 0) {
            val mutable = messages.toMutableList()
            mutable[idx] = transform(mutable[idx])
            return mutable
        }
        val created = transform(
            AgentChatMessage(
                id = if (!runId.isNullOrBlank()) "assistant-$runId" else "assistant-${messages.size + 1}",
                role = AgentMessageRole.ASSISTANT,
                runId = runId,
                streaming = true,
            ),
        )
        return messages + created
    }

    private fun upsertToolStart(
        tools: List<AgentToolCard>,
        event: AgentStreamEvent,
    ): List<AgentToolCard> {
        val id = event.toolId.ifBlank { "tool-${tools.size + 1}" }
        val name = event.toolName.ifBlank { "tool" }
        val existingIdx = if (event.toolId.isNotBlank()) tools.indexOfLast { it.id == id } else -1
        if (existingIdx >= 0) {
            val mutable = tools.toMutableList()
            val cur = mutable[existingIdx]
            mutable[existingIdx] = cur.copy(
                name = event.toolName.ifBlank { cur.name },
                summary = event.toolSummary.ifBlank { cur.summary },
                output = mergeToolOutput(cur.output, event.toolOutput),
                status = AgentToolStatus.RUNNING,
            )
            return mutable
        }
        return tools + AgentToolCard(
            id = id,
            name = name,
            summary = event.toolSummary,
            output = capOutput(event.toolOutput),
            status = AgentToolStatus.RUNNING,
        )
    }

    private fun updateToolProgress(
        tools: List<AgentToolCard>,
        event: AgentStreamEvent,
    ): List<AgentToolCard> {
        val idx = findToolIndex(tools, event.toolId)
        if (idx < 0) return upsertToolStart(tools, event)
        val mutable = tools.toMutableList()
        val cur = mutable[idx]
        mutable[idx] = cur.copy(
            name = event.toolName.ifBlank { cur.name },
            summary = event.toolSummary.ifBlank { cur.summary },
            output = mergeToolOutput(cur.output, event.toolOutput),
        )
        return mutable
    }

    private fun finishTool(
        tools: List<AgentToolCard>,
        event: AgentStreamEvent,
    ): List<AgentToolCard> {
        val nextStatus = if (event.toolSuccess == false) AgentToolStatus.ERROR else AgentToolStatus.DONE
        val idx = findToolIndex(tools, event.toolId)
        if (idx < 0) {
            val id = event.toolId.ifBlank { "tool-${tools.size + 1}" }
            return tools + AgentToolCard(
                id = id,
                name = event.toolName.ifBlank { "tool" },
                summary = event.toolSummary,
                output = capOutput(event.toolOutput),
                status = nextStatus,
            )
        }
        val mutable = tools.toMutableList()
        val cur = mutable[idx]
        mutable[idx] = cur.copy(
            name = event.toolName.ifBlank { cur.name },
            summary = event.toolSummary.ifBlank { cur.summary },
            output = mergeToolOutput(cur.output, event.toolOutput),
            status = nextStatus,
        )
        return mutable
    }

    private fun findToolIndex(tools: List<AgentToolCard>, toolId: String): Int {
        if (toolId.isNotBlank()) {
            val exact = tools.indexOfLast { it.id == toolId }
            if (exact >= 0) return exact
        }
        return tools.indexOfLast { it.status == AgentToolStatus.RUNNING }
    }

    private fun mergeToolOutput(existing: String, incoming: String): String {
        if (incoming.isEmpty()) return existing
        if (existing.isEmpty()) return capOutput(incoming)
        if (incoming == existing || existing.endsWith(incoming)) return existing
        if (incoming.startsWith(existing)) return capOutput(incoming)
        return capOutput(existing + incoming)
    }

    private fun capOutput(raw: String): String {
        if (raw.length <= MAX_TOOL_OUTPUT_CHARS) return raw
        return raw.takeLast(MAX_TOOL_OUTPUT_CHARS)
    }
}

fun parseAgentMarkdownBlocks(text: String): List<AgentContentBlock> {
    if (text.isEmpty()) return emptyList()
    val normalized = text.replace("\r\n", "\n")
    val lines = normalized.split('\n')
    val blocks = mutableListOf<AgentContentBlock>()
    val proseBuf = StringBuilder()
    val codeBuf = StringBuilder()
    var inCode = false
    var codeLang = ""

    fun flushProse() {
        val content = proseBuf.toString().trim('\n')
        proseBuf.setLength(0)
        if (content.isNotEmpty()) {
            blocks += AgentContentBlock.Prose(content)
        }
    }

    fun flushCode() {
        val content = codeBuf.toString().trimEnd('\n')
        codeBuf.setLength(0)
        blocks += AgentContentBlock.Code(codeLang, content)
    }

    for (line in lines) {
        val trimmed = line.trimStart()
        if (trimmed.startsWith("```")) {
            if (!inCode) {
                flushProse()
                inCode = true
                codeLang = trimmed.removePrefix("```").trim()
            } else {
                flushCode()
                inCode = false
                codeLang = ""
            }
        } else if (inCode) {
            if (codeBuf.isNotEmpty()) codeBuf.append('\n')
            codeBuf.append(line)
        } else {
            if (proseBuf.isNotEmpty()) proseBuf.append('\n')
            proseBuf.append(line)
        }
    }
    if (inCode) {
        flushCode()
    } else {
        flushProse()
    }
    return blocks
}

fun parentDirWithinRoots(currentDir: String, allowedRoots: List<String>): String? {
    val cleanCurrent = trimTrailingSep(currentDir.trim())
    if (cleanCurrent.isEmpty()) return null
    val cleanRoots = allowedRoots.map { trimTrailingSep(it.trim()) }.filter { it.isNotEmpty() }
    if (cleanRoots.any { it.equals(cleanCurrent, ignoreCase = isWindowsPath(cleanCurrent)) }) {
        return null
    }
    val sepIdx = maxOf(cleanCurrent.lastIndexOf('/'), cleanCurrent.lastIndexOf('\\'))
    if (sepIdx <= 0) return null
    val parent = trimTrailingSep(cleanCurrent.substring(0, sepIdx))
    if (parent.isEmpty()) return null
    val withinRoot = cleanRoots.any { root ->
        isPathWithinRoot(parent, root)
    }
    return if (withinRoot) parent else null
}

private fun isWindowsPath(path: String): Boolean =
    path.length >= 2 && path[1] == ':' && path[0].isLetter()

private fun trimTrailingSep(path: String): String {
    if (path.length <= 1) return path
    if (isWindowsPath(path) && path.length <= 3) return path
    return path.trimEnd('/', '\\')
}

private fun isPathWithinRoot(candidate: String, root: String): Boolean {
    val ignoreCase = isWindowsPath(root) || isWindowsPath(candidate)
    if (candidate.equals(root, ignoreCase = ignoreCase)) return true
    val normalizedCand = candidate.replace('\\', '/')
    val normalizedRoot = root.replace('\\', '/').trimEnd('/')
    val prefix = "$normalizedRoot/"
    return normalizedCand.startsWith(prefix, ignoreCase = ignoreCase)
}
