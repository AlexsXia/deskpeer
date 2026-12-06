package top.syngnat.deskpeer.core.session

import top.syngnat.deskpeer.core.model.AgentDescriptor
import top.syngnat.deskpeer.core.model.AgentDirEntry
import top.syngnat.deskpeer.core.model.AgentDiscoveredWorkspace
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
    val agentId: String = "",
    val agentName: String = "",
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

data class AgentSessionSnapshot(
    val selectedAgentId: String = "",
    val selectedCwd: String = "",
    val selectedMode: String = "",
    val conversationId: String = "",
    val messages: List<AgentChatMessage> = emptyList(),
    val interactionMode: AgentInteractionMode = AgentInteractionMode.CHAT,
)

data class AgentSessionState(
    val catalogLoaded: Boolean = false,
    val catalogLoading: Boolean = false,
    val catalogError: String? = null,
    val agents: List<AgentDescriptor> = emptyList(),
    val allowedRoots: List<String> = emptyList(),
    val discoveredWorkspaces: List<AgentDiscoveredWorkspace> = emptyList(),
    val canManageRoots: Boolean = false,
    val addingRootPath: String? = null,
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
    val ptyOpening: Boolean = false,
    val ptyReady: Boolean = false,
    val ptyExited: Boolean = false,
    val ptyExitCode: Int? = null,
    val ptyLines: List<String> = emptyList(),
    val ptyTitle: String = "",
) {
    val selectedAgent: AgentDescriptor?
        get() = agents.firstOrNull { it.id == selectedAgentId }

    val hasSelectableAgent: Boolean
        get() = selectedAgent?.isSelectable == true

    val canSend: Boolean
        get() = hasSelectableAgent && selectedCwd.isNotBlank() && !isRunning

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

    fun fromSnapshot(snapshot: AgentSessionSnapshot?): AgentSessionState {
        if (snapshot == null) return AgentSessionState()
        val settledMessages = snapshot.messages.map { msg ->
            if (msg.streaming) {
                msg.copy(
                    streaming = false,
                    statusText = "",
                    tools = msg.tools.map { t ->
                        if (t.status == AgentToolStatus.RUNNING) t.copy(status = AgentToolStatus.ERROR) else t
                    },
                )
            } else {
                msg
            }
        }
        return AgentSessionState(
            selectedAgentId = snapshot.selectedAgentId,
            selectedCwd = snapshot.selectedCwd,
            browsingDir = snapshot.selectedCwd,
            selectedMode = snapshot.selectedMode,
            conversationId = snapshot.conversationId,
            messages = settledMessages,
            interactionMode = snapshot.interactionMode,
        )
    }

    fun toSnapshot(state: AgentSessionState): AgentSessionSnapshot = AgentSessionSnapshot(
        selectedAgentId = state.selectedAgentId,
        selectedCwd = state.selectedCwd,
        selectedMode = state.selectedMode,
        conversationId = state.conversationId,
        messages = state.messages,
        interactionMode = state.interactionMode,
    )

    fun reduce(
        state: AgentSessionState,
        message: AgentMessage,
        defaultErrorMessage: String = "",
        resolveErrorCode: (String?) -> String? = { null },
        preferredAddedRoot: String? = null,
    ): AgentSessionState {
        return when (message.type.trim().lowercase()) {
            Wire.AGENT_MSG_CATALOG -> reduceCatalog(state, message, preferredAddedRoot)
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
                ptyOpening = false,
                ptyReady = true,
                ptyExited = false,
                ptyExitCode = null,
                error = null,
                status = "",
            )
            Wire.AGENT_MSG_PTY_EXIT -> state.copy(
                ptyOpening = false,
                ptyReady = false,
                ptyExited = true,
                ptyExitCode = message.exitCode ?: 0,
            )
            Wire.AGENT_MSG_ERROR -> reduceError(state, message, defaultErrorMessage, resolveErrorCode)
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
        val agentId = state.selectedAgentId
        val agentName = state.selectedAgent?.name?.ifBlank { agentId } ?: agentId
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
            agentId = agentId,
            agentName = agentName,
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
        if (!target.isSelectable) return state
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
        val changed = !pathsEqual(trimmed, state.selectedCwd)
        val base = if (changed) discardActiveRun(state) else state
        return base.copy(
            selectedCwd = trimmed,
            browsingDir = trimmed,
            conversationId = if (changed) "" else base.conversationId,
            error = null,
        )
    }

    fun onRequestListDirs(state: AgentSessionState, cwd: String): AgentSessionState {
        val target = cwd.trim().ifEmpty { state.browsingDir }
        val changed = !pathsEqual(target, state.browsingDir)
        return state.copy(
            browsingDir = target,
            dirs = if (changed) emptyList() else state.dirs,
            dirsLoading = true,
            error = null,
        )
    }

    fun onOpenConversation(
        state: AgentSessionState,
        item: AgentHistoryItem,
        unavailableError: String = "",
    ): AgentSessionState {
        val targetAgent = if (item.agentId.isNotBlank()) {
            state.agents.firstOrNull { it.id == item.agentId }
        } else {
            state.selectedAgent
        }
        if (targetAgent == null || !targetAgent.isSelectable) {
            val err = targetAgent?.statusReason?.takeIf { it.isNotBlank() }
                ?: unavailableError.takeIf { it.isNotBlank() }
                ?: state.error
            return state.copy(error = err)
        }
        val base = discardActiveRun(state)
        val nextMode = targetAgent.defaultMode.ifBlank { targetAgent.modes.firstOrNull().orEmpty() }
            .ifBlank { base.selectedMode }
        val nextInteractionMode = when {
            !targetAgent.supportsStream && targetAgent.supportsPty -> AgentInteractionMode.PTY
            targetAgent.supportsStream && !targetAgent.supportsPty -> AgentInteractionMode.CHAT
            else -> AgentInteractionMode.CHAT
        }
        return base.copy(
            selectedAgentId = targetAgent.id,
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
            ptyOpening = false,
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
                ptyOpening = false,
                ptyReady = false,
                ptyExited = false,
                ptyExitCode = null,
                error = null,
            )
        } else {
            state.copy(
                interactionMode = mode,
                ptyOpening = false,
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
    ): AgentSessionState =
        state.copy(
            ptyLines = snap.lines,
            ptyTitle = snap.title,
        )

    private fun discardActiveRun(state: AgentSessionState): AgentSessionState {
        val active = state.activeRunId?.takeIf { it.isNotBlank() } ?: return state
        val updated = state.messages.map { msg ->
            if (msg.runId == active && msg.streaming) {
                msg.copy(
                    streaming = false,
                    statusText = "",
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

    private fun reduceCatalog(
        state: AgentSessionState,
        message: AgentMessage,
        preferredAddedRoot: String?,
    ): AgentSessionState {
        val catalog = message.catalog ?: return state
        val agents = catalog.agents
        val prevAgentId = state.selectedAgentId
        val chosenAgent = agents.firstOrNull { it.id == prevAgentId && it.isSelectable }
            ?: agents.firstOrNull { it.id == catalog.defaultAgentId && it.isSelectable }
            ?: agents.firstOrNull { it.isSelectable }
            ?: agents.firstOrNull { it.id == prevAgentId }
            ?: agents.firstOrNull { it.id == catalog.defaultAgentId }
            ?: agents.firstOrNull()
        val nextAgentId = chosenAgent?.id.orEmpty()
        val agentChanged = prevAgentId.isNotBlank() && nextAgentId != prevAgentId

        val roots = catalog.allowedRoots
        val trimmedAdded = preferredAddedRoot?.trim().orEmpty()
        val nextCwd = when {
            roots.isEmpty() -> ""
            trimmedAdded.isNotEmpty() && isPathWithinAnyRoot(trimmedAdded, roots) ->
                roots.firstOrNull { pathsEqual(it, trimmedAdded) } ?: trimmedAdded
            state.selectedCwd.isNotBlank() && isPathWithinAnyRoot(state.selectedCwd, roots) ->
                state.selectedCwd
            catalog.defaultCwd.isNotBlank() && isPathWithinAnyRoot(catalog.defaultCwd, roots) ->
                catalog.defaultCwd
            else -> roots.firstOrNull().orEmpty()
        }
        val cwdChanged = state.selectedCwd.isNotBlank() && !pathsEqual(state.selectedCwd, nextCwd)
        val nextBrowsingDir = when {
            roots.isEmpty() -> ""
            trimmedAdded.isNotEmpty() && nextCwd.isNotBlank() -> nextCwd
            state.browsingDir.isNotBlank() && isPathWithinAnyRoot(state.browsingDir, roots) -> state.browsingDir
            else -> nextCwd
        }
        val nextMode = when {
            chosenAgent == null -> ""
            !agentChanged && state.selectedMode.isNotBlank() && state.selectedMode in chosenAgent.modes -> state.selectedMode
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
            catalogLoading = false,
            catalogError = null,
            agents = agents,
            allowedRoots = roots,
            discoveredWorkspaces = catalog.discoveredWorkspaces,
            canManageRoots = catalog.canManageRoots,
            addingRootPath = null,
            history = catalog.recentSessions,
            selectedAgentId = nextAgentId,
            selectedCwd = nextCwd,
            browsingDir = nextBrowsingDir,
            selectedMode = nextMode,
            conversationId = if (agentChanged || cwdChanged) "" else state.conversationId,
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
        val fallbackAgentId = message.agentId?.takeIf { it.isNotBlank() } ?: state.selectedAgentId
        val fallbackAgentName = state.agents.firstOrNull { it.id == fallbackAgentId }?.name?.ifBlank { fallbackAgentId }
            ?: fallbackAgentId

        return when (event.kind.trim().lowercase()) {
            Wire.AGENT_EVENT_SESSION_INIT -> {
                val updated = updateOrAppendAssistant(state.messages, runId, fallbackAgentId, fallbackAgentName) { msg ->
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
                val updated = updateOrAppendAssistant(state.messages, runId, fallbackAgentId, fallbackAgentName) { msg ->
                    msg.copy(
                        thinking = msg.thinking + event.text,
                        streaming = true,
                    )
                }
                state.copy(conversationId = nextConvId, messages = updated)
            }
            Wire.AGENT_EVENT_TEXT_DELTA -> {
                val updated = updateOrAppendAssistant(state.messages, runId, fallbackAgentId, fallbackAgentName) { msg ->
                    msg.copy(
                        text = msg.text + event.text,
                        streaming = true,
                    )
                }
                state.copy(conversationId = nextConvId, messages = updated)
            }
            Wire.AGENT_EVENT_TOOL_START -> {
                val updated = updateOrAppendAssistant(state.messages, runId, fallbackAgentId, fallbackAgentName) { msg ->
                    msg.copy(
                        tools = upsertToolStart(msg.tools, event),
                        streaming = true,
                    )
                }
                state.copy(conversationId = nextConvId, messages = updated)
            }
            Wire.AGENT_EVENT_TOOL_UPDATE -> {
                val updated = updateOrAppendAssistant(state.messages, runId, fallbackAgentId, fallbackAgentName) { msg ->
                    msg.copy(
                        tools = updateToolProgress(msg.tools, event),
                        streaming = true,
                    )
                }
                state.copy(conversationId = nextConvId, messages = updated)
            }
            Wire.AGENT_EVENT_TOOL_END -> {
                val updated = updateOrAppendAssistant(state.messages, runId, fallbackAgentId, fallbackAgentName) { msg ->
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
                    updateOrAppendAssistant(state.messages, runId, fallbackAgentId, fallbackAgentName) { msg ->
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
                val updated = updateOrAppendAssistant(state.messages, runId, fallbackAgentId, fallbackAgentName) { msg ->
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
                val nextDiscarded = if (!runId.isNullOrBlank()) {
                    recordDiscardedRun(state.discardedRunIds, runId)
                } else {
                    state.discardedRunIds
                }
                state.copy(
                    conversationId = nextConvId,
                    messages = updated,
                    activeRunId = nextActiveRun,
                    discardedRunIds = nextDiscarded,
                    status = "",
                    error = turnError ?: state.error,
                )
            }
            Wire.AGENT_EVENT_ERROR -> {
                val errText = event.error.ifBlank { event.text }.ifBlank { defaultErrorMessage }
                val updated = updateOrAppendAssistant(state.messages, runId, fallbackAgentId, fallbackAgentName) { msg ->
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
                val nextDiscarded = if (!runId.isNullOrBlank()) {
                    recordDiscardedRun(state.discardedRunIds, runId)
                } else {
                    state.discardedRunIds
                }
                state.copy(
                    conversationId = nextConvId,
                    messages = updated,
                    activeRunId = nextActiveRun,
                    discardedRunIds = nextDiscarded,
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
        resolveErrorCode: (String?) -> String?,
    ): AgentSessionState {
        val incomingRunId = message.runId?.takeIf { it.isNotBlank() }
        if (incomingRunId != null && incomingRunId in state.discardedRunIds) {
            return state
        }
        val errText = resolveErrorCode(message.errorCode)?.takeIf { it.isNotBlank() }
            ?: message.error?.takeIf { it.isNotBlank() }
            ?: message.errorCode?.takeIf { it.isNotBlank() }
            ?: defaultErrorMessage
        val resolvedErr = errText.ifBlank { state.error }
        val matchesActive = incomingRunId != null &&
            state.activeRunId != null &&
            incomingRunId == state.activeRunId
        if (matchesActive) {
            val fallbackAgentId = message.agentId?.takeIf { it.isNotBlank() } ?: state.selectedAgentId
            val fallbackAgentName = state.agents.firstOrNull { it.id == fallbackAgentId }?.name?.ifBlank { fallbackAgentId }
                ?: fallbackAgentId
            val updatedMessages = updateOrAppendAssistant(
                state.messages,
                state.activeRunId,
                fallbackAgentId,
                fallbackAgentName,
            ) { msg ->
                msg.copy(
                    error = errText.ifBlank { msg.error },
                    statusText = "",
                    streaming = false,
                    tools = msg.tools.map { t ->
                        if (t.status == AgentToolStatus.RUNNING) t.copy(status = AgentToolStatus.ERROR) else t
                    },
                )
            }
            return state.copy(
                messages = updatedMessages,
                activeRunId = null,
                discardedRunIds = recordDiscardedRun(state.discardedRunIds, incomingRunId!!),
                status = "",
                error = resolvedErr,
            )
        }
        val isRunLess = incomingRunId == null
        val ptyInactive = message.errorCode.equals("pty_not_active", ignoreCase = true)
        return state.copy(
            dirsLoading = if (isRunLess) false else state.dirsLoading,
            addingRootPath = if (isRunLess) null else state.addingRootPath,
            catalogLoading = if (isRunLess) false else state.catalogLoading,
            catalogError = if (isRunLess && !state.catalogLoaded) resolvedErr else state.catalogError,
            ptyOpening = if (isRunLess) false else state.ptyOpening,
            ptyReady = if (ptyInactive) false else state.ptyReady,
            error = resolvedErr,
        )
    }

    private fun updateOrAppendAssistant(
        messages: List<AgentChatMessage>,
        runId: String?,
        agentId: String,
        agentName: String,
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
                agentId = agentId,
                agentName = agentName,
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
        val name = event.toolName.trim()
        val existingIdx = if (event.toolId.isNotBlank()) tools.indexOfLast { it.id == id } else -1
        if (existingIdx >= 0) {
            val mutable = tools.toMutableList()
            val cur = mutable[existingIdx]
            mutable[existingIdx] = cur.copy(
                name = name.ifBlank { cur.name },
                summary = event.toolSummary.ifBlank { cur.summary },
                output = mergeToolOutput(cur.output, event.toolOutput, isEnd = false),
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
            name = event.toolName.trim().ifBlank { cur.name },
            summary = event.toolSummary.ifBlank { cur.summary },
            output = mergeToolOutput(cur.output, event.toolOutput, isEnd = false),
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
                name = event.toolName.trim(),
                summary = event.toolSummary,
                output = capOutput(event.toolOutput),
                status = nextStatus,
            )
        }
        val mutable = tools.toMutableList()
        val cur = mutable[idx]
        mutable[idx] = cur.copy(
            name = event.toolName.trim().ifBlank { cur.name },
            summary = event.toolSummary.ifBlank { cur.summary },
            output = mergeToolOutput(cur.output, event.toolOutput, isEnd = true),
            status = nextStatus,
        )
        return mutable
    }

    private fun findToolIndex(tools: List<AgentToolCard>, toolId: String): Int {
        if (toolId.isNotBlank()) {
            return tools.indexOfLast { it.id == toolId }
        }
        return tools.indexOfLast { it.status == AgentToolStatus.RUNNING }
    }

    private fun mergeToolOutput(existing: String, incoming: String, isEnd: Boolean): String {
        if (incoming.isEmpty()) return existing
        if (existing.isEmpty()) return capOutput(incoming)
        if (isEnd) {
            if (incoming == existing) return existing
            if (incoming.startsWith(existing)) return capOutput(incoming)
            return capOutput(existing + incoming)
        }
        if (incoming.length > existing.length && incoming.startsWith(existing)) {
            return capOutput(incoming)
        }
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
    if (cleanRoots.any { pathsEqual(it, cleanCurrent) }) {
        return null
    }
    if (cleanCurrent == "/" || isWindowsDriveRoot(cleanCurrent)) {
        return null
    }
    val sepIdx = maxOf(cleanCurrent.lastIndexOf('/'), cleanCurrent.lastIndexOf('\\'))
    val parent = when {
        sepIdx < 0 -> return null
        sepIdx == 0 && cleanCurrent.startsWith("/") -> "/"
        sepIdx == 0 -> return null
        else -> {
            val raw = cleanCurrent.substring(0, sepIdx)
            if (isWindowsPath(raw) && raw.length == 2) {
                raw + cleanCurrent[sepIdx]
            } else {
                trimTrailingSep(raw)
            }
        }
    }
    if (parent.isEmpty()) return null
    val withinRoot = cleanRoots.any { root ->
        isPathWithinRoot(parent, root)
    }
    return if (withinRoot) parent else null
}

fun shortPathLabel(path: String): String {
    val trimmed = path.trim()
    if (trimmed.isEmpty()) return ""
    val clean = trimTrailingSep(trimmed)
    if (clean == "/" || isWindowsDriveRoot(clean)) return clean
    val sep = maxOf(clean.lastIndexOf('/'), clean.lastIndexOf('\\'))
    return if (sep >= 0 && sep + 1 < clean.length) clean.substring(sep + 1) else clean
}

fun isPathWithinAnyRoot(candidate: String, allowedRoots: List<String>): Boolean {
    val cleanCandidate = trimTrailingSep(candidate.trim())
    if (cleanCandidate.isEmpty()) return false
    return allowedRoots.any { root ->
        val cleanRoot = trimTrailingSep(root.trim())
        cleanRoot.isNotEmpty() && isPathWithinRoot(cleanCandidate, cleanRoot)
    }
}

internal fun pathsEqual(a: String, b: String): Boolean {
    val ca = trimTrailingSep(a.trim())
    val cb = trimTrailingSep(b.trim())
    if (ca.isEmpty() || cb.isEmpty()) return ca == cb
    val ignoreCase = isWindowsPath(ca) || isWindowsPath(cb)
    return ca.replace('\\', '/').equals(cb.replace('\\', '/'), ignoreCase = ignoreCase)
}

private fun isWindowsPath(path: String): Boolean =
    path.length >= 2 && path[1] == ':' && path[0].isLetter()

private fun isWindowsDriveRoot(path: String): Boolean =
    path.length == 3 && isWindowsPath(path) && (path[2] == '\\' || path[2] == '/')

private fun trimTrailingSep(path: String): String {
    if (path.isEmpty()) return ""
    val stripped = path.trimEnd('/', '\\')
    if (stripped.isEmpty()) {
        return if (path.startsWith("/")) "/" else ""
    }
    if (isWindowsPath(stripped) && stripped.length == 2) {
        val sep = if (path.length >= 3 && (path[2] == '\\' || path[2] == '/')) path[2] else '\\'
        return "$stripped$sep"
    }
    return stripped
}

private fun isPathWithinRoot(candidate: String, root: String): Boolean {
    val ignoreCase = isWindowsPath(root) || isWindowsPath(candidate)
    if (pathsEqual(candidate, root)) return true
    val normalizedCand = candidate.replace('\\', '/')
    val normalizedRoot = root.replace('\\', '/')
    if (normalizedRoot == "/") {
        return normalizedCand.startsWith("/")
    }
    val prefix = normalizedRoot.trimEnd('/') + "/"
    return normalizedCand.startsWith(prefix, ignoreCase = ignoreCase)
}
