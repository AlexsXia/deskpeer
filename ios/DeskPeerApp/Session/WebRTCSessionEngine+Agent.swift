import DeskPeerCore
import Foundation
import WebRTC

extension WebRTCSessionEngine {
    public func requestAgentCatalog() {
        _ = sendAgentMessage(AgentMessage(type: AgentMessage.typeCatalog, requestId: Wire.newId()))
    }

    public func listAgentDirs(cwd: String) {
        let trimmed = cwd.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return }
        updateState {
            $0.agentState.browsingDir = trimmed
            $0.agentState.errorBanner = nil
        }
        if case .failure(let err) = sendAgentMessage(
            AgentMessage(
                type: AgentMessage.typeListDirs,
                requestId: Wire.newId(),
                cwd: trimmed
            )
        ) {
            updateState {
                $0.agentState.errorBanner = err.localizedMessage
            }
        }
    }

    public func requestAgentHistory() {
        DispatchQueue.main.async {
            guard !self.isClosed() else { return }
            let agentId = self.state.agentState.selectedAgentId
            let cwd = self.state.agentState.selectedCwd
            _ = self.sendAgentMessage(
                AgentMessage(
                    type: AgentMessage.typeHistoryList,
                    requestId: Wire.newId(),
                    agentId: agentId.isEmpty ? nil : agentId,
                    cwd: cwd.isEmpty ? nil : cwd
                )
            )
        }
    }

    public func selectAgent(_ agentId: String) {
        DispatchQueue.main.async {
            guard !self.isClosed() else { return }
            let previousMode = self.state.agentState.interactionMode
            let previousAgent = self.state.agentState.selectedAgentId
            let trimmed = agentId.trimmingCharacters(in: .whitespacesAndNewlines)
            if !trimmed.isEmpty && previousAgent != trimmed,
               let activeRun = self.state.agentState.activeRunId, !activeRun.isEmpty {
                _ = self.sendAgentMessage(AgentMessage(type: AgentMessage.typeCancel, requestId: Wire.newId(), runId: activeRun))
            }
            let nextAgentState = AgentStreamReducer.selectAgent(state: self.state.agentState, agentId: agentId)
            var next = self.state
            next.agentState = nextAgentState
            self.state = next

            if previousMode == .pty && nextAgentState.interactionMode == .chat {
                self.closeAgentPtyChannelOnMain()
            } else if nextAgentState.interactionMode == .pty && (previousMode != .pty || previousAgent != nextAgentState.selectedAgentId) {
                self.reopenAgentPtyOnMain()
            }
        }
    }

    public func selectAgentWorkspace(_ cwd: String) {
        DispatchQueue.main.async {
            guard !self.isClosed() else { return }
            let previousCwd = self.state.agentState.selectedCwd
            let trimmed = cwd.trimmingCharacters(in: .whitespacesAndNewlines)
            if !trimmed.isEmpty && previousCwd != trimmed,
               let activeRun = self.state.agentState.activeRunId, !activeRun.isEmpty {
                _ = self.sendAgentMessage(AgentMessage(type: AgentMessage.typeCancel, requestId: Wire.newId(), runId: activeRun))
            }
            let nextAgentState = AgentStreamReducer.selectWorkspace(state: self.state.agentState, cwd: cwd)
            var next = self.state
            next.agentState = nextAgentState
            self.state = next

            if nextAgentState.interactionMode == .pty && previousCwd != nextAgentState.selectedCwd {
                self.reopenAgentPtyOnMain()
            }
        }
    }

    public func selectAgentModeOption(_ mode: String) {
        DispatchQueue.main.async {
            guard !self.isClosed() else { return }
            var next = self.state
            next.agentState = AgentStreamReducer.selectMode(state: next.agentState, mode: mode)
            self.state = next
        }
    }

    public func sendAgentPrompt(_ rawPrompt: String) {
        let prompt = rawPrompt.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !prompt.isEmpty else { return }
        DispatchQueue.main.async {
            guard !self.isClosed() else { return }
            let current = self.state.agentState
            guard !current.selectedAgentId.isEmpty else { return }
            let runId = Wire.newId()
            let msg = AgentMessage(
                type: AgentMessage.typeRun,
                requestId: Wire.newId(),
                runId: runId,
                agentId: current.selectedAgentId,
                cwd: current.selectedCwd.isEmpty ? nil : current.selectedCwd,
                prompt: prompt,
                conversationId: current.conversationId.isEmpty ? nil : current.conversationId,
                mode: current.selectedMode.isEmpty ? nil : current.selectedMode
            )
            switch self.sendAgentMessage(msg) {
            case .success:
                var next = self.state
                next.agentState = AgentStreamReducer.appendUserPrompt(state: current, runId: runId, prompt: prompt)
                self.state = next
            case .failure(let err):
                var next = self.state
                next.agentState.errorBanner = err.localizedMessage
                self.state = next
            }
        }
    }

    public func cancelAgentRun() {
        DispatchQueue.main.async {
            guard !self.isClosed(), let activeRunId = self.state.agentState.activeRunId, !activeRunId.isEmpty else {
                return
            }
            let sendResult = self.sendAgentMessage(
                AgentMessage(
                    type: AgentMessage.typeCancel,
                    requestId: Wire.newId(),
                    runId: activeRunId
                )
            )
            let errText: String?
            if case .failure(let err) = sendResult {
                errText = err.localizedMessage
            } else {
                errText = nil
            }
            var next = self.state
            next.agentState = AgentStreamReducer.discardActiveRun(state: next.agentState, error: errText)
            self.state = next
        }
    }

    public func switchAgentInteractionMode(_ mode: AgentInteractionMode) {
        DispatchQueue.main.async {
            guard !self.isClosed() else { return }
            let current = self.state.agentState
            if current.interactionMode == mode {
                if mode == .pty && !current.ptyReady && !self.withStateLock({ self.agentPtyOpenSent }) {
                    self.reopenAgentPtyOnMain()
                }
                return
            }
            if mode == .chat && !current.canUseChat { return }
            if mode == .pty && !current.canUsePty { return }

            if mode == .pty {
                if let activeRun = current.activeRunId, !activeRun.isEmpty {
                    _ = self.sendAgentMessage(AgentMessage(type: AgentMessage.typeCancel, requestId: Wire.newId(), runId: activeRun))
                }
                var next = self.state
                next.agentState = AgentStreamReducer.discardActiveRun(state: current, error: nil)
                next.agentState.interactionMode = .pty
                next.agentState.errorBanner = nil
                self.state = next
                self.reopenAgentPtyOnMain()
            } else {
                self.closeAgentPtyChannelOnMain()
                var next = self.state
                next.agentState.interactionMode = .chat
                next.agentState.ptyReady = false
                next.agentState.ptyExited = false
                next.agentState.ptyError = nil
                self.state = next
            }
        }
    }

    public func openAgentHistory(_ item: AgentHistoryItem) {
        DispatchQueue.main.async {
            guard !self.isClosed() else { return }
            let previousMode = self.state.agentState.interactionMode
            if let activeRun = self.state.agentState.activeRunId, !activeRun.isEmpty {
                _ = self.sendAgentMessage(AgentMessage(type: AgentMessage.typeCancel, requestId: Wire.newId(), runId: activeRun))
            }
            var next = self.state
            next.agentState = AgentStreamReducer.openHistory(state: next.agentState, item: item)
            self.state = next
            if previousMode == .pty && next.agentState.interactionMode == .chat {
                self.closeAgentPtyChannelOnMain()
            } else if next.agentState.interactionMode == .pty {
                self.reopenAgentPtyOnMain()
            }
        }
    }

    public func newAgentConversation() {
        DispatchQueue.main.async {
            guard !self.isClosed() else { return }
            if let activeRun = self.state.agentState.activeRunId, !activeRun.isEmpty {
                _ = self.sendAgentMessage(AgentMessage(type: AgentMessage.typeCancel, requestId: Wire.newId(), runId: activeRun))
            }
            var next = self.state
            next.agentState = AgentStreamReducer.startNewConversation(state: next.agentState)
            self.state = next
            if next.agentState.interactionMode == .pty {
                self.reopenAgentPtyOnMain()
            }
        }
    }

    public func sendAgentPtyText(_ text: String) {
        guard !text.isEmpty else { return }
        sendAgentPtyBytes(Data(text.utf8))
    }

    public func sendAgentPtyBytes(_ data: Data) {
        guard !data.isEmpty else { return }
        let ch = withStateLock { closed ? nil : agentChannel }
        guard let ch, ch.readyState == .open else { return }
        let chunkLimit = min(16 * 1024, AgentPolicy.maxPtyChunk)
        var offset = data.startIndex
        while offset < data.endIndex {
            let nextEnd = data.index(offset, offsetBy: chunkLimit, limitedBy: data.endIndex) ?? data.endIndex
            let slice = Data(data[offset..<nextEnd])
            let encoded = AgentPolicy.encodePtyData(slice)
            _ = sendAgentMessage(
                AgentMessage(type: AgentMessage.typePtyInput, data: encoded),
                on: ch
            )
            offset = nextEnd
        }
    }

    public func resizeAgentPty(cols: Int, rows: Int) {
        let clamped = TerminalPolicy.clampSize(cols: cols, rows: rows)
        let (changed, ch, ptyOpen, gen) = withStateLock { () -> (Bool, RTCDataChannel?, Bool, UInt64) in
            if closed { return (false, nil, false, agentPtyGeneration) }
            if agentPtyCols == clamped.cols && agentPtyRows == clamped.rows {
                return (false, nil, false, agentPtyGeneration)
            }
            agentPtyCols = clamped.cols
            agentPtyRows = clamped.rows
            return (true, agentChannel, agentPtyOpenSent, agentPtyGeneration)
        }
        guard changed else { return }
        agentTerminalScreen.resize(cols: clamped.cols, rows: clamped.rows)
        scheduleAgentPtySnapshotPublish(markReady: false, expectedGeneration: gen)
        if ptyOpen, let ch, ch.readyState == .open {
            _ = sendAgentMessage(
                AgentMessage(type: AgentMessage.typePtyResize, cols: clamped.cols, rows: clamped.rows),
                on: ch
            )
        }
    }

    public func clearAgentPty() {
        agentTerminalScreen.clear()
        DispatchQueue.main.async {
            guard !self.isClosed() else { return }
            var next = self.state
            next.agentState.ptyLines = []
            self.state = next
        }
    }

    public func restartAgentPty() {
        DispatchQueue.main.async {
            guard !self.isClosed() else { return }
            self.reopenAgentPtyOnMain()
        }
    }

    public func clearAgentError() {
        DispatchQueue.main.async {
            guard !self.isClosed() else { return }
            var next = self.state
            next.agentState.errorBanner = nil
            next.agentState.ptyError = nil
            self.state = next
        }
    }

    // MARK: - Internal Agent Channel Hooks

    func onAgentChannelOpen() {
        let chToRequest = withStateLock { () -> RTCDataChannel? in
            guard !closed, !agentCatalogRequested,
                  let ch = agentChannel, ch.readyState == .open else {
                return nil
            }
            agentCatalogRequested = true
            return ch
        }
        if let ch = chToRequest {
            if case .failure = sendAgentMessage(AgentMessage(type: AgentMessage.typeCatalog, requestId: Wire.newId()), on: ch) {
                withStateLock {
                    agentCatalogRequested = false
                }
            }
        }
        DispatchQueue.main.async {
            guard !self.isClosed() else { return }
            let st = self.state.agentState
            if st.interactionMode == .pty && !st.selectedAgentId.isEmpty && !self.withStateLock({ self.agentPtyOpenSent }) {
                self.reopenAgentPtyOnMain()
            }
        }
    }

    func enableAgentModeOnMain() {
        withStateLock {
            agentModeFlag = true
            headlessMode = true
        }
        videoWatchdog?.cancel()
        videoWatchdog = nil
        var next = state
        next.agentMode = true
        next.headlessMode = true
        state = next
        onAgentChannelOpen()
    }

    func handleAgentBuffer(_ data: Data) {
        guard let msg = try? Wire.decoder.decode(AgentMessage.self, from: data) else {
            return
        }
        let msgType = msg.type.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let capturedGen = withStateLock { agentPtyGeneration }
        if msgType == AgentMessage.typePtyOutput {
            guard let encoded = msg.data, !encoded.isEmpty,
                  let raw = try? AgentPolicy.decodePtyData(encoded),
                  !raw.isEmpty else {
                return
            }
            if withStateLock({ closed || agentPtyGeneration != capturedGen }) {
                return
            }
            agentTerminalScreen.write(raw)
            scheduleAgentPtySnapshotPublish(markReady: true, expectedGeneration: capturedGen)
            return
        }

        if msgType == AgentMessage.typePtyReady, let c = msg.cols, let r = msg.rows, c > 0, r > 0 {
            let clamped = TerminalPolicy.clampSize(cols: c, rows: r)
            let genMatches = withStateLock { () -> Bool in
                guard !closed, agentPtyGeneration == capturedGen else { return false }
                agentPtyCols = clamped.cols
                agentPtyRows = clamped.rows
                return true
            }
            if genMatches {
                agentTerminalScreen.resize(cols: clamped.cols, rows: clamped.rows)
            }
        } else if msgType == AgentMessage.typePtyExit {
            withStateLock {
                if agentPtyGeneration == capturedGen {
                    agentPtyOpenSent = false
                }
            }
        }

        let isPtyLifecycle = (msgType == AgentMessage.typePtyReady || msgType == AgentMessage.typePtyExit)
        let snap: TerminalSnapshot? = isPtyLifecycle ? agentTerminalScreen.snapshot() : nil

        DispatchQueue.main.async {
            guard !self.isClosed() else { return }
            if isPtyLifecycle {
                let currentGen = self.withStateLock { self.agentPtyGeneration }
                guard currentGen == capturedGen else { return }
            }
            let previousMode = self.state.agentState.interactionMode
            var reduced = AgentStreamReducer.reduce(state: self.state.agentState, message: msg)
            if let snap {
                reduced = AgentStreamReducer.applyPtySnapshot(
                    state: reduced,
                    generation: capturedGen,
                    lines: snap.lines,
                    title: snap.title,
                    markReady: msgType == AgentMessage.typePtyReady
                )
            }
            var next = self.state
            next.agentMode = true
            next.headlessMode = true
            next.agentState = reduced
            self.state = next

            // Auto-open PTY if catalog selected a PTY-only agent on initial load.
            if msgType == AgentMessage.typeCatalog &&
                reduced.interactionMode == .pty &&
                (previousMode != .pty || !self.withStateLock({ self.agentPtyOpenSent })) {
                self.reopenAgentPtyOnMain()
            }
        }
    }

    private func closeAgentPtyChannelOnMain() {
        let (wasOpen, ch, nextGen) = withStateLock { () -> (Bool, RTCDataChannel?, UInt64) in
            let open = agentPtyOpenSent
            agentPtyOpenSent = false
            agentPtyPendingReady = false
            agentPtyPublishScheduled = false
            agentPtyGeneration &+= 1
            return (open, closed ? nil : agentChannel, agentPtyGeneration)
        }
        var next = state
        next.agentState.ptyGeneration = nextGen
        state = next
        if wasOpen, let ch, ch.readyState == .open {
            _ = sendAgentMessage(AgentMessage(type: AgentMessage.typePtyClose, requestId: Wire.newId()), on: ch)
        }
    }

    private func reopenAgentPtyOnMain() {
        let current = state.agentState
        guard !current.selectedAgentId.isEmpty else { return }
        closeAgentPtyChannelOnMain()
        agentTerminalScreen.clear()

        let (ch, cols, rows, nextGen) = withStateLock { () -> (RTCDataChannel?, Int, Int, UInt64) in
            agentPtyGeneration &+= 1
            agentPtyPendingReady = false
            agentPtyPublishScheduled = false
            let gen = agentPtyGeneration
            guard !closed, let ch = agentChannel, ch.readyState == .open else {
                return (nil, agentPtyCols, agentPtyRows, gen)
            }
            agentPtyOpenSent = true
            return (ch, agentPtyCols, agentPtyRows, gen)
        }
        var next = state
        next.agentState.ptyGeneration = nextGen
        next.agentState.ptyLines = []
        next.agentState.ptyReady = false
        next.agentState.ptyExited = false
        next.agentState.ptyExitCode = nil
        next.agentState.ptyError = nil
        state = next

        guard let ch else { return }
        let msg = AgentMessage(
            type: AgentMessage.typePtyOpen,
            requestId: Wire.newId(),
            agentId: current.selectedAgentId,
            cwd: current.selectedCwd.isEmpty ? nil : current.selectedCwd,
            conversationId: current.conversationId.isEmpty ? nil : current.conversationId,
            cols: cols,
            rows: rows
        )
        if case .failure(let err) = sendAgentMessage(msg, on: ch) {
            withStateLock {
                if agentPtyGeneration == nextGen {
                    agentPtyOpenSent = false
                }
            }
            var failed = state
            failed.agentState.ptyError = err.localizedMessage
            state = failed
        }
    }

    private func scheduleAgentPtySnapshotPublish(markReady: Bool, expectedGeneration: UInt64) {
        let shouldDispatch = withStateLock { () -> Bool in
            if closed || agentPtyGeneration != expectedGeneration { return false }
            if markReady {
                agentPtyPendingReady = true
            }
            if agentPtyPublishScheduled { return false }
            agentPtyPublishScheduled = true
            return true
        }
        guard shouldDispatch else { return }
        DispatchQueue.main.asyncAfter(deadline: .now() + .milliseconds(33)) { [weak self] in
            guard let self else { return }
            let (shouldPublish, currentGen, shouldMarkReady) = self.withStateLock { () -> (Bool, UInt64, Bool) in
                guard !self.closed, self.agentPtyGeneration == expectedGeneration else {
                    return (false, self.agentPtyGeneration, false)
                }
                self.agentPtyPublishScheduled = false
                let ready = self.agentPtyPendingReady
                self.agentPtyPendingReady = false
                return (true, self.agentPtyGeneration, ready)
            }
            guard shouldPublish else { return }
            let snap = self.agentTerminalScreen.snapshot()
            var next = self.state
            next.agentState = AgentStreamReducer.applyPtySnapshot(
                state: next.agentState,
                generation: currentGen,
                lines: snap.lines,
                title: snap.title,
                markReady: shouldMarkReady
            )
            self.state = next
        }
    }

    @discardableResult
    private func sendAgentMessage(_ message: AgentMessage, on channel: RTCDataChannel? = nil) -> Result<Void, AgentSendError> {
        let ch = channel ?? withStateLock { closed ? nil : agentChannel }
        guard let ch, ch.readyState == .open else {
            return .failure(.channelNotOpen)
        }
        guard let data = try? Wire.encoder.encode(message) else {
            return .failure(.encodeFailed)
        }
        guard data.count <= AgentPolicy.maxMessageBytes else {
            return .failure(.payloadTooLarge(maxBytes: AgentPolicy.maxMessageBytes))
        }
        ch.sendData(RTCDataBuffer(data: data, isBinary: false))
        return .success(())
    }
}
