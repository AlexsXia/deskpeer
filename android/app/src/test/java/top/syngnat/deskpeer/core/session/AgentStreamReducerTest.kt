package top.syngnat.deskpeer.core.session

import kotlinx.serialization.decodeFromString
import kotlinx.serialization.encodeToString
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import top.syngnat.deskpeer.core.model.AgentCatalog
import top.syngnat.deskpeer.core.model.AgentDescriptor
import top.syngnat.deskpeer.core.model.AgentDirEntry
import top.syngnat.deskpeer.core.model.AgentHistoryItem
import top.syngnat.deskpeer.core.model.AgentMessage
import top.syngnat.deskpeer.core.model.AgentStreamEvent
import top.syngnat.deskpeer.core.model.Device
import top.syngnat.deskpeer.core.model.Permissions
import top.syngnat.deskpeer.core.model.SessionAcceptPayload
import top.syngnat.deskpeer.core.model.SessionKind
import top.syngnat.deskpeer.core.model.Wire

class AgentStreamReducerTest {
    private val agyAgent = AgentDescriptor(
        id = "agy",
        name = "Antigravity CLI",
        kind = "agy",
        version = "1.2.3",
        available = true,
        supportsStream = true,
        supportsPty = true,
        modes = listOf("accept-edits", "plan", "auto"),
        defaultMode = "accept-edits",
    )
    private val customPtyOnly = AgentDescriptor(
        id = "custom-tui",
        name = "Custom TUI",
        kind = "custom",
        available = true,
        supportsStream = false,
        supportsPty = true,
    )

    @Test fun catalogSelectsDefaultAgentWorkspaceAndModes() {
        val catalogMsg = AgentMessage(
            type = Wire.AGENT_MSG_CATALOG,
            catalog = AgentCatalog(
                agents = listOf(agyAgent, customPtyOnly),
                allowedRoots = listOf("/Users/dev/WorkSpace", "/Users/dev/Projects"),
                defaultAgentId = "agy",
                defaultCwd = "/Users/dev/WorkSpace/deskpeer",
                recentSessions = listOf(
                    AgentHistoryItem(
                        agentId = "agy",
                        cwd = "/Users/dev/WorkSpace/deskpeer",
                        conversationId = "conv-1",
                        title = "Fix Android UI",
                        updatedAt = 1796520000L,
                    ),
                ),
            ),
        )
        val state = AgentStreamReducer.reduce(AgentSessionState(), catalogMsg)
        assertTrue(state.catalogLoaded)
        assertEquals("agy", state.selectedAgentId)
        assertEquals("/Users/dev/WorkSpace/deskpeer", state.selectedCwd)
        assertEquals("accept-edits", state.selectedMode)
        assertEquals(AgentInteractionMode.CHAT, state.interactionMode)
        assertEquals(1, state.history.size)

        // Switching to a PTY-only agent auto-switches interactionMode to PTY and resets conversationId.
        val withConv = state.copy(conversationId = "conv-old")
        val ptySelected = AgentStreamReducer.onSelectAgent(withConv, "custom-tui")
        assertEquals("custom-tui", ptySelected.selectedAgentId)
        assertEquals("", ptySelected.conversationId)
        assertEquals(AgentInteractionMode.PTY, ptySelected.interactionMode)
        assertFalse(ptySelected.supportsStream)
        assertTrue(ptySelected.supportsPty)
    }

    @Test fun streamingEventsReduceThinkingToolsTextAndTurnDone() {
        val initial = AgentStreamReducer.reduce(
            AgentSessionState(),
            AgentMessage(
                type = Wire.AGENT_MSG_CATALOG,
                catalog = AgentCatalog(
                    agents = listOf(agyAgent),
                    allowedRoots = listOf("/repo"),
                    defaultAgentId = "agy",
                    defaultCwd = "/repo",
                ),
            ),
        )

        var st = AgentStreamReducer.onPromptSubmitted(initial, runId = "run-1", prompt = "Inspect git status")
        assertEquals("run-1", st.activeRunId)
        assertEquals(2, st.messages.size)
        assertEquals(AgentMessageRole.USER, st.messages[0].role)
        assertEquals("Inspect git status", st.messages[0].text)
        assertTrue(st.messages[1].streaming)

        st = AgentStreamReducer.reduce(
            st,
            AgentMessage(
                type = Wire.AGENT_MSG_EVENT,
                runId = "run-1",
                event = AgentStreamEvent(
                    kind = Wire.AGENT_EVENT_SESSION_INIT,
                    conversationId = "conv-xyz",
                    model = "gemini-2.5-pro",
                ),
            ),
        )
        assertEquals("conv-xyz", st.conversationId)
        assertEquals("gemini-2.5-pro", st.messages[1].model)

        st = AgentStreamReducer.reduce(
            st,
            AgentMessage(
                type = Wire.AGENT_MSG_EVENT,
                runId = "run-1",
                event = AgentStreamEvent(kind = Wire.AGENT_EVENT_THINKING_DELTA, text = "Checking "),
            ),
        )
        st = AgentStreamReducer.reduce(
            st,
            AgentMessage(
                type = Wire.AGENT_MSG_EVENT,
                runId = "run-1",
                event = AgentStreamEvent(kind = Wire.AGENT_EVENT_THINKING_DELTA, text = "repo state"),
            ),
        )
        assertEquals("Checking repo state", st.messages[1].thinking)

        st = AgentStreamReducer.reduce(
            st,
            AgentMessage(
                type = Wire.AGENT_MSG_EVENT,
                runId = "run-1",
                event = AgentStreamEvent(
                    kind = Wire.AGENT_EVENT_TOOL_START,
                    toolId = "t-1",
                    toolName = "shell",
                    toolSummary = "git status",
                ),
            ),
        )
        assertEquals(1, st.messages[1].tools.size)
        assertEquals(AgentToolStatus.RUNNING, st.messages[1].tools[0].status)

        st = AgentStreamReducer.reduce(
            st,
            AgentMessage(
                type = Wire.AGENT_MSG_EVENT,
                runId = "run-1",
                event = AgentStreamEvent(
                    kind = Wire.AGENT_EVENT_TOOL_UPDATE,
                    toolId = "t-1",
                    toolOutput = "M README.md\n",
                ),
            ),
        )
        assertEquals("M README.md\n", st.messages[1].tools[0].output)

        st = AgentStreamReducer.reduce(
            st,
            AgentMessage(
                type = Wire.AGENT_MSG_EVENT,
                runId = "run-1",
                event = AgentStreamEvent(
                    kind = Wire.AGENT_EVENT_TOOL_END,
                    toolId = "t-1",
                    toolOutput = "M README.md\n",
                    toolSuccess = true,
                ),
            ),
        )
        assertEquals(AgentToolStatus.DONE, st.messages[1].tools[0].status)
        assertEquals("M README.md\n", st.messages[1].tools[0].output)

        // Second tool fails
        st = AgentStreamReducer.reduce(
            st,
            AgentMessage(
                type = Wire.AGENT_MSG_EVENT,
                runId = "run-1",
                event = AgentStreamEvent(
                    kind = Wire.AGENT_EVENT_TOOL_START,
                    toolId = "t-2",
                    toolName = "test",
                ),
            ),
        )
        st = AgentStreamReducer.reduce(
            st,
            AgentMessage(
                type = Wire.AGENT_MSG_EVENT,
                runId = "run-1",
                event = AgentStreamEvent(
                    kind = Wire.AGENT_EVENT_TOOL_END,
                    toolId = "t-2",
                    toolOutput = "exit 1",
                    toolSuccess = false,
                ),
            ),
        )
        assertEquals(AgentToolStatus.ERROR, st.messages[1].tools[1].status)

        st = AgentStreamReducer.reduce(
            st,
            AgentMessage(
                type = Wire.AGENT_MSG_EVENT,
                runId = "run-1",
                event = AgentStreamEvent(kind = Wire.AGENT_EVENT_TEXT_DELTA, text = "Repo has 1 modified file."),
            ),
        )
        st = AgentStreamReducer.reduce(
            st,
            AgentMessage(
                type = Wire.AGENT_MSG_EVENT,
                runId = "run-1",
                event = AgentStreamEvent(
                    kind = Wire.AGENT_EVENT_TURN_DONE,
                    durationMs = 1420L,
                    inputTokens = 500,
                    outputTokens = 120,
                ),
            ),
        )
        assertNull(st.activeRunId)
        assertFalse(st.messages[1].streaming)
        assertEquals("Repo has 1 modified file.", st.messages[1].text)
        assertEquals(1420L, st.messages[1].durationMs)
        assertEquals(500, st.messages[1].inputTokens)
        assertEquals(120, st.messages[1].outputTokens)
    }

    @Test fun errorDirsHistoryCancelAndConversationSwitchWork() {
        var st = AgentSessionState(
            catalogLoaded = true,
            agents = listOf(agyAgent),
            allowedRoots = listOf("/work"),
            selectedAgentId = "agy",
            selectedCwd = "/work",
        )
        st = AgentStreamReducer.onRequestListDirs(st, "/work")
        assertTrue(st.dirsLoading)
        st = AgentStreamReducer.reduce(
            st,
            AgentMessage(
                type = Wire.AGENT_MSG_DIRS,
                cwd = "/work",
                dirs = listOf(AgentDirEntry("deskpeer", "/work/deskpeer", hasChildren = true)),
            ),
        )
        assertFalse(st.dirsLoading)
        assertEquals(1, st.dirs.size)

        st = AgentStreamReducer.onPromptSubmitted(st, "run-err", "Do something")
        st = AgentStreamReducer.reduce(
            st,
            AgentMessage(type = Wire.AGENT_MSG_ERROR, runId = "run-err", error = "Workspace outside allowed roots"),
        )
        assertNull(st.activeRunId)
        assertEquals("Workspace outside allowed roots", st.error)
        assertFalse(st.messages.last().streaming)

        val item = AgentHistoryItem(agentId = "agy", cwd = "/work/deskpeer", conversationId = "conv-99", title = "Past chat")
        st = AgentStreamReducer.onOpenConversation(st, item)
        assertEquals("conv-99", st.conversationId)
        assertEquals("/work/deskpeer", st.selectedCwd)
        assertTrue(st.messages.isEmpty())

        st = AgentStreamReducer.onNewConversation(st)
        assertEquals("", st.conversationId)
    }

    @Test fun controllerForwardsConversationIdToPtyAndHandlesPtyOutput() {
        val sentFrames = mutableListOf<AgentMessage>()
        val scheduled = mutableListOf<() -> Unit>()
        val controller = AgentSessionController(
            isClosed = { false },
            sendRaw = { bytes ->
                sentFrames += Wire.json.decodeFromString<AgentMessage>(String(bytes, Charsets.UTF_8))
                true
            },
            postDelayedMain = { _, block -> scheduled += block },
        )

        controller.onChannelOpen()
        assertEquals(Wire.AGENT_MSG_CATALOG, sentFrames.last().type)

        val catalogJson = Wire.json.encodeToString(
            AgentMessage.serializer(),
            AgentMessage(
                type = Wire.AGENT_MSG_CATALOG,
                catalog = AgentCatalog(
                    agents = listOf(agyAgent),
                    allowedRoots = listOf("/work"),
                    defaultAgentId = "agy",
                    defaultCwd = "/work",
                ),
            ),
        )
        controller.handleRawMessage(catalogJson)
        controller.sendAgentPrompt("hello")
        val runFrame = sentFrames.last()
        assertEquals(Wire.AGENT_MSG_RUN, runFrame.type)
        assertEquals("agy", runFrame.agentId)
        assertEquals("/work", runFrame.cwd)
        assertEquals("hello", runFrame.prompt)

        val initJson = Wire.json.encodeToString(
            AgentMessage.serializer(),
            AgentMessage(
                type = Wire.AGENT_MSG_EVENT,
                runId = runFrame.runId,
                event = AgentStreamEvent(kind = Wire.AGENT_EVENT_SESSION_INIT, conversationId = "conv-42"),
            ),
        )
        controller.handleRawMessage(initJson)
        assertEquals("conv-42", controller.state.value.conversationId)

        controller.switchAgentMode(AgentInteractionMode.PTY)
        val ptyOpen = sentFrames.last()
        assertEquals(Wire.AGENT_MSG_PTY_OPEN, ptyOpen.type)
        assertEquals("agy", ptyOpen.agentId)
        assertEquals("/work", ptyOpen.cwd)
        assertEquals("conv-42", ptyOpen.conversationId)

        val ptyOutJson = Wire.json.encodeToString(
            AgentMessage.serializer(),
            AgentMessage(
                type = Wire.AGENT_MSG_PTY_OUTPUT,
                data = AgentMessage.encodePtyData("agy> ready".toByteArray(Charsets.UTF_8)),
            ),
        )
        controller.handleRawMessage(ptyOutJson)
        scheduled.forEach { it() }
        assertEquals(listOf("agy> ready"), controller.state.value.ptyLines)

        controller.switchAgentMode(AgentInteractionMode.CHAT)
        assertTrue(sentFrames.any { it.type == Wire.AGENT_MSG_PTY_CLOSE })
    }

    @Test fun markdownBlocksAndParentDirWithinRootsWork() {
        val md = "Intro line\n```kotlin\nval x = 1\n```\nOutro"
        val blocks = parseAgentMarkdownBlocks(md)
        assertEquals(3, blocks.size)
        assertEquals(AgentContentBlock.Prose("Intro line"), blocks[0])
        assertEquals(AgentContentBlock.Code("kotlin", "val x = 1"), blocks[1])
        assertEquals(AgentContentBlock.Prose("Outro"), blocks[2])

        assertNull(parentDirWithinRoots("/Users/dev/WorkSpace", listOf("/Users/dev/WorkSpace")))
        assertEquals(
            "/Users/dev/WorkSpace",
            parentDirWithinRoots("/Users/dev/WorkSpace/deskpeer", listOf("/Users/dev/WorkSpace")),
        )
        assertNull(parentDirWithinRoots("/Users/dev", listOf("/Users/dev/WorkSpace")))
        assertEquals(
            "C:\\Work",
            parentDirWithinRoots("C:\\Work\\repo", listOf("C:\\Work")),
        )
    }

    @Test fun sessionRequestBuilderSetsAgentKindAndAgentOnlyPermissions() {
        val target = Device(id = "target-1", name = "Mac", platform = "darwin")
        val payload = buildSessionRequestPayload(
            guest = false,
            pin = null,
            target = target,
            sessionId = "sess-agent-1",
            localDeviceId = "ctrl-1",
            capabilities = listOf("screen", "input"),
            videoCodecs = listOf("vp9", "vp8"),
            videoCodec = "auto",
            transport = "p2p",
            sessionKind = SessionKind.AGENT,
        )
        assertEquals(SessionKind.AGENT, payload.sessionKind)
        assertNull(payload.videoCodecs)
        assertNull(payload.videoCodec)
        assertEquals(Permissions.agentOnly(), payload.requestedPermissions)
        assertTrue(Wire.CAPABILITY_AGENT_CLI in payload.capabilities)
    }

    @Test fun staleEventsForCancelledOrSwitchedRunAreIgnored() {
        val sentFrames = mutableListOf<AgentMessage>()
        val controller = AgentSessionController(
            isClosed = { false },
            isChannelOpen = { true },
            sendRaw = { bytes ->
                sentFrames += Wire.json.decodeFromString<AgentMessage>(String(bytes, Charsets.UTF_8))
                true
            },
            postDelayedMain = { _, block -> block() },
        )
        val codexAgent = agyAgent.copy(id = "codex", name = "Codex")
        controller.handleRawMessage(
            Wire.json.encodeToString(
                AgentMessage.serializer(),
                AgentMessage(
                    type = Wire.AGENT_MSG_CATALOG,
                    catalog = AgentCatalog(
                        agents = listOf(agyAgent, codexAgent),
                        allowedRoots = listOf("/work", "/other"),
                        defaultAgentId = "agy",
                        defaultCwd = "/work",
                    ),
                ),
            ),
        )

        // Start a run, then cancel and start a new conversation.
        controller.sendAgentPrompt("first task")
        val firstRunId = controller.state.value.activeRunId!!
        controller.cancelAgentRun()
        controller.newAgentConversation()
        assertNull(controller.state.value.activeRunId)
        assertTrue(controller.state.value.messages.isEmpty())

        // Stale events for firstRunId arriving over SCTP must not create ghost messages or leak conversation_id.
        val staleEvents = listOf(
            AgentMessage(type = Wire.AGENT_MSG_EVENT, runId = firstRunId, event = AgentStreamEvent(kind = Wire.AGENT_EVENT_SESSION_INIT, conversationId = "stale-conv")),
            AgentMessage(type = Wire.AGENT_MSG_EVENT, runId = firstRunId, event = AgentStreamEvent(kind = Wire.AGENT_EVENT_TEXT_DELTA, text = "ghost output")),
            AgentMessage(type = Wire.AGENT_MSG_EVENT, runId = firstRunId, event = AgentStreamEvent(kind = Wire.AGENT_EVENT_TURN_DONE)),
            AgentMessage(type = Wire.AGENT_MSG_ERROR, runId = firstRunId, error = "stale error"),
        )
        staleEvents.forEach { msg ->
            controller.handleRawMessage(Wire.json.encodeToString(AgentMessage.serializer(), msg))
        }
        assertTrue(controller.state.value.messages.isEmpty())
        assertEquals("", controller.state.value.conversationId)
        assertNull(controller.state.value.error)

        // Mid-run agent switch must cancel active run and discard late events from old agent.
        controller.sendAgentPrompt("second task")
        val secondRunId = controller.state.value.activeRunId!!
        controller.selectAgent("codex")
        assertTrue(sentFrames.any { it.type == Wire.AGENT_MSG_CANCEL && it.runId == secondRunId })
        assertNull(controller.state.value.activeRunId)
        assertEquals("codex", controller.state.value.selectedAgentId)
        controller.handleRawMessage(
            Wire.json.encodeToString(
                AgentMessage.serializer(),
                AgentMessage(
                    type = Wire.AGENT_MSG_EVENT,
                    runId = secondRunId,
                    event = AgentStreamEvent(kind = Wire.AGENT_EVENT_SESSION_INIT, conversationId = "agy-conv"),
                ),
            ),
        )
        assertEquals("", controller.state.value.conversationId)

        // Mid-run workspace switch must also cancel active run and discard late events.
        controller.sendAgentPrompt("third task")
        val thirdRunId = controller.state.value.activeRunId!!
        controller.selectAgentWorkspace("/other")
        assertTrue(sentFrames.any { it.type == Wire.AGENT_MSG_CANCEL && it.runId == thirdRunId })
        assertNull(controller.state.value.activeRunId)
        assertEquals("/other", controller.state.value.selectedCwd)
    }

    @Test fun closedChannelAndOversizePromptFailWithoutLockingRunState() {
        var channelOpen = false
        val sentFrames = mutableListOf<AgentMessage>()
        val controller = AgentSessionController(
            isClosed = { false },
            isChannelOpen = { channelOpen },
            sendRaw = { bytes ->
                if (!channelOpen) return@AgentSessionController false
                sentFrames += Wire.json.decodeFromString<AgentMessage>(String(bytes, Charsets.UTF_8))
                true
            },
            postDelayedMain = { _, block -> block() },
            channelClosedErrorMessage = { "CHANNEL_CLOSED_LOCALIZED" },
            promptTooLargeErrorMessage = { "PROMPT_TOO_LARGE_LOCALIZED" },
        )

        // onChannelOpen before channel is open must not poison catalogRequested.
        controller.onChannelOpen()
        assertTrue(sentFrames.isEmpty())

        channelOpen = true
        controller.onChannelOpen()
        assertEquals(1, sentFrames.size)
        assertEquals(Wire.AGENT_MSG_CATALOG, sentFrames.first().type)

        controller.handleRawMessage(
            Wire.json.encodeToString(
                AgentMessage.serializer(),
                AgentMessage(
                    type = Wire.AGENT_MSG_CATALOG,
                    catalog = AgentCatalog(agents = listOf(agyAgent), allowedRoots = listOf("/work"), defaultAgentId = "agy", defaultCwd = "/work"),
                ),
            ),
        )

        // Oversize prompt (>58 KiB) must fail cleanly without mutating messages or activeRunId.
        controller.sendAgentPrompt("x".repeat(Wire.AGENT_MAX_MESSAGE_BYTES + 100))
        assertEquals("PROMPT_TOO_LARGE_LOCALIZED", controller.state.value.error)
        assertNull(controller.state.value.activeRunId)
        assertTrue(controller.state.value.messages.isEmpty())

        // Closed channel must fail cleanly without mutating messages or activeRunId.
        channelOpen = false
        controller.sendAgentPrompt("hello")
        assertEquals("CHANNEL_CLOSED_LOCALIZED", controller.state.value.error)
        assertNull(controller.state.value.activeRunId)
        assertTrue(controller.state.value.messages.isEmpty())
    }

    @Test fun ptyGenerationPreventsPrematureReadyAndStaleQueuedSnapshots() {
        val scheduled = mutableListOf<() -> Unit>()
        val controller = AgentSessionController(
            isClosed = { false },
            isChannelOpen = { true },
            sendRaw = { true },
            postDelayedMain = { _, block -> scheduled += block },
        )
        controller.handleRawMessage(
            Wire.json.encodeToString(
                AgentMessage.serializer(),
                AgentMessage(
                    type = Wire.AGENT_MSG_CATALOG,
                    catalog = AgentCatalog(agents = listOf(agyAgent), allowedRoots = listOf("/work"), defaultAgentId = "agy", defaultCwd = "/work"),
                ),
            ),
        )

        controller.switchAgentMode(AgentInteractionMode.PTY)
        assertFalse(controller.state.value.ptyReady)

        // Resizing or clearing before pty_ready must NOT prematurely mark ptyReady = true.
        controller.resizeAgentPty(100, 32)
        controller.clearAgentPty()
        assertFalse(controller.state.value.ptyReady)

        // Queue a 33ms snapshot publish for generation 1, then restart PTY (generation 2) before timer fires.
        controller.handleRawMessage(
            Wire.json.encodeToString(
                AgentMessage.serializer(),
                AgentMessage(
                    type = Wire.AGENT_MSG_PTY_OUTPUT,
                    data = AgentMessage.encodePtyData("old-gen".toByteArray(Charsets.UTF_8)),
                ),
            ),
        )
        assertEquals(1, scheduled.size)
        controller.restartAgentPty()
        assertFalse(controller.state.value.ptyReady)

        // Firing generation 1's stale timer must be ignored completely.
        scheduled.removeAt(0).invoke()
        assertFalse(controller.state.value.ptyReady)
        assertTrue(controller.state.value.ptyLines.isEmpty())

        // Genuine output for generation 2 marks ptyReady = true once published.
        controller.handleRawMessage(
            Wire.json.encodeToString(
                AgentMessage.serializer(),
                AgentMessage(
                    type = Wire.AGENT_MSG_PTY_OUTPUT,
                    data = AgentMessage.encodePtyData("new-gen".toByteArray(Charsets.UTF_8)),
                ),
            ),
        )
        scheduled.removeAt(0).invoke()
        assertTrue(controller.state.value.ptyReady)
        assertEquals(listOf("new-gen"), controller.state.value.ptyLines)
    }

    @Test fun oldHostAcceptWithoutAgentSessionKindIsRejected() {
        assertFalse(
            isAgentAcceptCompatible(
                requestedAgent = true,
                accept = SessionAcceptPayload(accepted = true, headless = false, sessionKind = null),
            ),
        )
        assertFalse(
            isAgentAcceptCompatible(
                requestedAgent = true,
                accept = SessionAcceptPayload(accepted = true, headless = true, sessionKind = ""),
            ),
        )
        assertTrue(
            isAgentAcceptCompatible(
                requestedAgent = true,
                accept = SessionAcceptPayload(accepted = true, headless = true, sessionKind = SessionKind.AGENT),
            ),
        )
        assertTrue(
            isAgentAcceptCompatible(
                requestedAgent = false,
                accept = SessionAcceptPayload(accepted = true, headless = false, sessionKind = null),
            ),
        )
    }
}
