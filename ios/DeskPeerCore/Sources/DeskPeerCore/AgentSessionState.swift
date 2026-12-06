import Foundation

public enum AgentInteractionMode: String, Equatable, Sendable {
    case chat
    case pty
}

public enum AgentMessageRole: String, Equatable, Sendable {
    case user
    case assistant
    case system
}

public enum AgentToolStatus: String, Equatable, Sendable {
    case running
    case succeeded
    case failed
}

public struct AgentToolItem: Identifiable, Equatable, Sendable {
    public var id: String
    public var name: String
    public var summary: String
    public var output: String
    public var status: AgentToolStatus

    public init(
        id: String,
        name: String,
        summary: String = "",
        output: String = "",
        status: AgentToolStatus = .running
    ) {
        self.id = id
        self.name = name
        self.summary = summary
        self.output = output
        self.status = status
    }
}

public struct AgentChatMessage: Identifiable, Equatable, Sendable {
    public var id: String
    public var runId: String
    public var role: AgentMessageRole
    public var text: String
    public var thinking: String
    public var tools: [AgentToolItem]
    public var statusText: String
    public var model: String
    public var isStreaming: Bool
    public var durationMs: Int64
    public var inputTokens: Int
    public var outputTokens: Int
    public var exitCode: Int?
    public var error: String?

    public init(
        id: String,
        runId: String = "",
        role: AgentMessageRole,
        text: String = "",
        thinking: String = "",
        tools: [AgentToolItem] = [],
        statusText: String = "",
        model: String = "",
        isStreaming: Bool = false,
        durationMs: Int64 = 0,
        inputTokens: Int = 0,
        outputTokens: Int = 0,
        exitCode: Int? = nil,
        error: String? = nil
    ) {
        self.id = id
        self.runId = runId
        self.role = role
        self.text = text
        self.thinking = thinking
        self.tools = tools
        self.statusText = statusText
        self.model = model
        self.isStreaming = isStreaming
        self.durationMs = durationMs
        self.inputTokens = inputTokens
        self.outputTokens = outputTokens
        self.exitCode = exitCode
        self.error = error
    }
}

public enum AgentSendError: Error, Equatable, Sendable {
    case channelNotOpen
    case payloadTooLarge(maxBytes: Int)
    case encodeFailed

    public var localizedMessage: String {
        switch self {
        case .channelNotOpen:
            return CoreL10n.t("Agent 通道未就绪，请稍候重试。")
        case .payloadTooLarge(let maxBytes):
            return CoreL10n.f("消息内容超过单帧上限（%ld KiB），请精简后重试。", max(1, maxBytes / 1024))
        case .encodeFailed:
            return CoreL10n.t("编码 Agent 消息失败。")
        }
    }
}

public struct AgentSessionState: Equatable, Sendable {
    public var catalogLoaded: Bool
    public var agents: [AgentDescriptor]
    public var allowedRoots: [String]
    public var recentSessions: [AgentHistoryItem]
    public var selectedAgentId: String
    public var selectedCwd: String
    public var selectedMode: String
    public var conversationId: String
    public var interactionMode: AgentInteractionMode
    public var dirsByPath: [String: [AgentDirEntry]]
    public var browsingDir: String
    public var messages: [AgentChatMessage]
    public var activeRunId: String?
    public var discardedRunIds: Set<String>
    public var ptyGeneration: UInt64
    public var ptyReady: Bool
    public var ptyExited: Bool
    public var ptyExitCode: Int?
    public var ptyError: String?
    public var ptyLines: [String]
    public var ptyTitle: String
    public var statusBanner: String?
    public var errorBanner: String?

    public init(
        catalogLoaded: Bool = false,
        agents: [AgentDescriptor] = [],
        allowedRoots: [String] = [],
        recentSessions: [AgentHistoryItem] = [],
        selectedAgentId: String = "",
        selectedCwd: String = "",
        selectedMode: String = "",
        conversationId: String = "",
        interactionMode: AgentInteractionMode = .chat,
        dirsByPath: [String: [AgentDirEntry]] = [:],
        browsingDir: String = "",
        messages: [AgentChatMessage] = [],
        activeRunId: String? = nil,
        discardedRunIds: Set<String> = [],
        ptyGeneration: UInt64 = 0,
        ptyReady: Bool = false,
        ptyExited: Bool = false,
        ptyExitCode: Int? = nil,
        ptyError: String? = nil,
        ptyLines: [String] = [],
        ptyTitle: String = "",
        statusBanner: String? = nil,
        errorBanner: String? = nil
    ) {
        self.catalogLoaded = catalogLoaded
        self.agents = agents
        self.allowedRoots = allowedRoots
        self.recentSessions = recentSessions
        self.selectedAgentId = selectedAgentId
        self.selectedCwd = selectedCwd
        self.selectedMode = selectedMode
        self.conversationId = conversationId
        self.interactionMode = interactionMode
        self.dirsByPath = dirsByPath
        self.browsingDir = browsingDir
        self.messages = messages
        self.activeRunId = activeRunId
        self.discardedRunIds = discardedRunIds
        self.ptyGeneration = ptyGeneration
        self.ptyReady = ptyReady
        self.ptyExited = ptyExited
        self.ptyExitCode = ptyExitCode
        self.ptyError = ptyError
        self.ptyLines = ptyLines
        self.ptyTitle = ptyTitle
        self.statusBanner = statusBanner
        self.errorBanner = errorBanner
    }

    public var isRunning: Bool { activeRunId != nil }

    public var selectedAgent: AgentDescriptor? {
        agents.first { $0.id == selectedAgentId }
    }

    public var canUseChat: Bool {
        selectedAgent?.supportsStream ?? true
    }

    public var canUsePty: Bool {
        selectedAgent?.supportsPty ?? true
    }

    public var currentDirEntries: [AgentDirEntry] {
        let key = browsingDir.isEmpty ? selectedCwd : browsingDir
        return dirsByPath[key] ?? []
    }
}

public enum AgentStreamReducer {
    public static func reduce(state: AgentSessionState, message: AgentMessage) -> AgentSessionState {
        var next = state
        let msgType = message.type.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()

        switch msgType {
        case AgentMessage.typeCatalog:
            if let catalog = message.catalog {
                applyCatalog(catalog, to: &next)
            }

        case AgentMessage.typeDirs:
            let dirKey = (message.cwd?.trimmingCharacters(in: .whitespacesAndNewlines)).flatMap { $0.isEmpty ? nil : $0 } ?? next.browsingDir
            if !dirKey.isEmpty {
                next.dirsByPath[dirKey] = message.dirs ?? []
                if next.browsingDir.isEmpty {
                    next.browsingDir = dirKey
                }
            }

        case AgentMessage.typeHistory:
            next.recentSessions = message.sessions ?? []

        case AgentMessage.typeEvent:
            if let ev = message.event {
                applyStreamEvent(ev, runId: message.runId, to: &next)
            }

        case AgentMessage.typePtyReady:
            next.ptyReady = true
            next.ptyExited = false
            next.ptyExitCode = nil
            next.ptyError = nil
            if let cid = message.conversationId?.trimmingCharacters(in: .whitespacesAndNewlines), !cid.isEmpty {
                next.conversationId = cid
            }

        case AgentMessage.typePtyExit:
            next.ptyReady = false
            next.ptyExited = true
            next.ptyExitCode = message.exitCode ?? 0

        case AgentMessage.typeError:
            if let rid = message.runId, !rid.isEmpty, next.discardedRunIds.contains(rid) {
                return next
            }
            let errText = message.error?.trimmingCharacters(in: .whitespacesAndNewlines)
            let resolved = (errText?.isEmpty == false) ? errText! : CoreL10n.t("远程 Agent CLI 发生错误")
            next.errorBanner = resolved
            if next.interactionMode == .pty {
                next.ptyError = resolved
            }
            let targetRunId = (message.runId?.isEmpty == false ? message.runId : next.activeRunId)
            if let rid = targetRunId, let idx = next.messages.lastIndex(where: { $0.role == .assistant && $0.runId == rid }) {
                next.messages[idx].isStreaming = false
                next.messages[idx].error = resolved
                finishRunningTools(in: &next.messages[idx], failed: true)
            }
            if targetRunId != nil && next.activeRunId == targetRunId {
                next.activeRunId = nil
            }

        default:
            break
        }

        return next
    }

    public static func appendUserPrompt(state: AgentSessionState, runId: String, prompt: String) -> AgentSessionState {
        var next = state
        next.discardedRunIds.remove(runId)
        let userMsg = AgentChatMessage(
            id: "\(runId)-user",
            runId: runId,
            role: .user,
            text: prompt,
            isStreaming: false
        )
        let assistantMsg = AgentChatMessage(
            id: runId,
            runId: runId,
            role: .assistant,
            text: "",
            isStreaming: true
        )
        next.messages.append(userMsg)
        next.messages.append(assistantMsg)
        next.activeRunId = runId
        next.errorBanner = nil
        next.statusBanner = nil
        return next
    }

    public static func discardActiveRun(state: AgentSessionState, error: String? = nil) -> AgentSessionState {
        var next = state
        discardActiveRunInPlace(&next, messageError: error)
        if let error, !error.isEmpty {
            next.errorBanner = error
        }
        return next
    }

    public static func applyPtySnapshot(
        state: AgentSessionState,
        generation: UInt64,
        lines: [String],
        title: String,
        markReady: Bool
    ) -> AgentSessionState {
        guard generation == state.ptyGeneration else { return state }
        var next = state
        next.ptyLines = lines
        if !title.isEmpty {
            next.ptyTitle = title
        }
        if markReady && !next.ptyExited {
            next.ptyReady = true
        }
        return next
    }

    public static func selectAgent(state: AgentSessionState, agentId: String) -> AgentSessionState {
        var next = state
        let trimmed = agentId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return next }
        let changed = (next.selectedAgentId != trimmed)
        next.selectedAgentId = trimmed
        if let agent = next.agents.first(where: { $0.id == trimmed }) {
            if changed || next.selectedMode.isEmpty || (!agent.modes.isEmpty && !agent.modes.contains(next.selectedMode)) {
                next.selectedMode = !agent.defaultMode.isEmpty ? agent.defaultMode : (agent.modes.first ?? "")
            }
            enforceInteractionMode(for: agent, state: &next)
        }
        if changed {
            discardActiveRunInPlace(&next, messageError: nil)
            next.conversationId = ""
            next.errorBanner = nil
        }
        return next
    }

    public static func selectWorkspace(state: AgentSessionState, cwd: String) -> AgentSessionState {
        var next = state
        let trimmed = cwd.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return next }
        if next.selectedCwd != trimmed {
            discardActiveRunInPlace(&next, messageError: nil)
            next.selectedCwd = trimmed
            next.browsingDir = trimmed
            next.conversationId = ""
            next.errorBanner = nil
        }
        return next
    }

    public static func selectMode(state: AgentSessionState, mode: String) -> AgentSessionState {
        var next = state
        next.selectedMode = mode.trimmingCharacters(in: .whitespacesAndNewlines)
        return next
    }

    public static func openHistory(state: AgentSessionState, item: AgentHistoryItem) -> AgentSessionState {
        var next = state
        discardActiveRunInPlace(&next, messageError: nil)
        if !item.agentId.isEmpty {
            next.selectedAgentId = item.agentId
            if let agent = next.agents.first(where: { $0.id == item.agentId }) {
                if !agent.defaultMode.isEmpty {
                    next.selectedMode = agent.defaultMode
                } else {
                    next.selectedMode = agent.modes.first ?? ""
                }
                enforceInteractionMode(for: agent, state: &next)
            }
        }
        if !item.cwd.isEmpty {
            next.selectedCwd = item.cwd
            next.browsingDir = item.cwd
        }
        next.conversationId = item.conversationId
        next.messages = []
        next.activeRunId = nil
        next.errorBanner = nil
        next.statusBanner = item.title.isEmpty ? nil : item.title
        return next
    }

    public static func startNewConversation(state: AgentSessionState) -> AgentSessionState {
        var next = state
        discardActiveRunInPlace(&next, messageError: nil)
        next.conversationId = ""
        next.messages = []
        next.activeRunId = nil
        next.errorBanner = nil
        next.statusBanner = nil
        return next
    }

    // MARK: - Private Reducers

    private static func enforceInteractionMode(for agent: AgentDescriptor, state: inout AgentSessionState) {
        if !agent.supportsStream && agent.supportsPty {
            state.interactionMode = .pty
        } else if agent.supportsStream && !agent.supportsPty {
            state.interactionMode = .chat
        }
    }

    private static func discardActiveRunInPlace(_ state: inout AgentSessionState, messageError: String?) {
        guard let active = state.activeRunId, !active.isEmpty else { return }
        state.discardedRunIds.insert(active)
        if let idx = state.messages.lastIndex(where: { $0.role == .assistant && $0.runId == active }) {
            state.messages[idx].isStreaming = false
            state.messages[idx].statusText = ""
            if let messageError, !messageError.isEmpty {
                state.messages[idx].error = messageError
            }
            finishRunningTools(in: &state.messages[idx], failed: true)
        }
        state.activeRunId = nil
    }

    private static func applyCatalog(_ catalog: AgentCatalog, to state: inout AgentSessionState) {
        state.catalogLoaded = true
        state.agents = catalog.agents
        state.allowedRoots = catalog.allowedRoots
        if !catalog.recentSessions.isEmpty || state.recentSessions.isEmpty {
            state.recentSessions = catalog.recentSessions
        }

        let currentValid = !state.selectedAgentId.isEmpty &&
            catalog.agents.contains(where: { $0.id == state.selectedAgentId })
        if !currentValid {
            if !catalog.defaultAgentId.isEmpty,
               catalog.agents.contains(where: { $0.id == catalog.defaultAgentId }) {
                state.selectedAgentId = catalog.defaultAgentId
            } else if let firstAvailable = catalog.agents.first(where: { $0.available }) {
                state.selectedAgentId = firstAvailable.id
            } else if let first = catalog.agents.first {
                state.selectedAgentId = first.id
            }
        }

        if let agent = state.selectedAgent {
            if state.selectedMode.isEmpty || (!agent.modes.isEmpty && !agent.modes.contains(state.selectedMode)) {
                state.selectedMode = !agent.defaultMode.isEmpty ? agent.defaultMode : (agent.modes.first ?? "")
            }
            enforceInteractionMode(for: agent, state: &state)
        }

        if state.selectedCwd.isEmpty {
            if !catalog.defaultCwd.isEmpty {
                state.selectedCwd = catalog.defaultCwd
            } else if let firstRoot = catalog.allowedRoots.first {
                state.selectedCwd = firstRoot
            }
        }
        if state.browsingDir.isEmpty {
            state.browsingDir = state.selectedCwd
        }
    }

    private static func applyStreamEvent(_ ev: AgentStreamEvent, runId rawRunId: String?, to state: inout AgentSessionState) {
        if let rawRunId, !rawRunId.isEmpty, state.discardedRunIds.contains(rawRunId) {
            return
        }
        let resolvedRunId: String
        if let rawRunId, !rawRunId.isEmpty {
            resolvedRunId = rawRunId
        } else if let active = state.activeRunId, !active.isEmpty {
            resolvedRunId = active
        } else {
            resolvedRunId = "run-\(state.messages.count)"
        }
        if state.discardedRunIds.contains(resolvedRunId) {
            return
        }

        let msgIndex: Int
        if let existing = state.messages.lastIndex(where: { $0.role == .assistant && $0.runId == resolvedRunId }) {
            msgIndex = existing
        } else {
            state.messages.append(
                AgentChatMessage(
                    id: resolvedRunId,
                    runId: resolvedRunId,
                    role: .assistant,
                    isStreaming: true
                )
            )
            msgIndex = state.messages.count - 1
        }

        let kind = ev.kind.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        switch kind {
        case AgentStreamEvent.kindSessionInit:
            if !ev.conversationId.isEmpty {
                state.conversationId = ev.conversationId
            }
            if !ev.model.isEmpty {
                state.messages[msgIndex].model = ev.model
            }
            if !ev.status.isEmpty {
                state.messages[msgIndex].statusText = ev.status
            }

        case AgentStreamEvent.kindThinkingDelta:
            state.messages[msgIndex].thinking.append(ev.text)

        case AgentStreamEvent.kindTextDelta:
            state.messages[msgIndex].text.append(ev.text)

        case AgentStreamEvent.kindToolStart:
            let tid = ev.toolId.isEmpty ? "tool-\(state.messages[msgIndex].tools.count + 1)" : ev.toolId
            let tname = ev.toolName.isEmpty ? "tool" : ev.toolName
            if let existingTool = state.messages[msgIndex].tools.firstIndex(where: { $0.id == tid }) {
                state.messages[msgIndex].tools[existingTool].name = tname
                if !ev.toolSummary.isEmpty {
                    state.messages[msgIndex].tools[existingTool].summary = ev.toolSummary
                }
                if !ev.toolOutput.isEmpty {
                    state.messages[msgIndex].tools[existingTool].output = ev.toolOutput
                }
                state.messages[msgIndex].tools[existingTool].status = .running
            } else {
                state.messages[msgIndex].tools.append(
                    AgentToolItem(
                        id: tid,
                        name: tname,
                        summary: ev.toolSummary,
                        output: ev.toolOutput,
                        status: .running
                    )
                )
            }

        case AgentStreamEvent.kindToolUpdate:
            let delta = !ev.toolOutput.isEmpty ? ev.toolOutput : ev.text
            if let idx = findToolIndex(in: state.messages[msgIndex].tools, toolId: ev.toolId) {
                if !ev.toolSummary.isEmpty {
                    state.messages[msgIndex].tools[idx].summary = ev.toolSummary
                }
                if !delta.isEmpty {
                    state.messages[msgIndex].tools[idx].output.append(delta)
                }
            } else {
                let tid = ev.toolId.isEmpty ? "tool-\(state.messages[msgIndex].tools.count + 1)" : ev.toolId
                state.messages[msgIndex].tools.append(
                    AgentToolItem(
                        id: tid,
                        name: ev.toolName.isEmpty ? "tool" : ev.toolName,
                        summary: ev.toolSummary,
                        output: delta,
                        status: .running
                    )
                )
            }

        case AgentStreamEvent.kindToolEnd:
            let finalStatus: AgentToolStatus = (ev.toolSuccess == false) ? .failed : .succeeded
            let finalOut = !ev.toolOutput.isEmpty ? ev.toolOutput : ev.text
            if let idx = findToolIndex(in: state.messages[msgIndex].tools, toolId: ev.toolId) {
                if !ev.toolName.isEmpty {
                    state.messages[msgIndex].tools[idx].name = ev.toolName
                }
                if !ev.toolSummary.isEmpty {
                    state.messages[msgIndex].tools[idx].summary = ev.toolSummary
                }
                if !finalOut.isEmpty {
                    if state.messages[msgIndex].tools[idx].output.isEmpty {
                        state.messages[msgIndex].tools[idx].output = finalOut
                    } else if state.messages[msgIndex].tools[idx].output != finalOut &&
                              !state.messages[msgIndex].tools[idx].output.hasSuffix(finalOut) {
                        state.messages[msgIndex].tools[idx].output.append("\n" + finalOut)
                    }
                }
                state.messages[msgIndex].tools[idx].status = finalStatus
            } else {
                let tid = ev.toolId.isEmpty ? "tool-\(state.messages[msgIndex].tools.count + 1)" : ev.toolId
                state.messages[msgIndex].tools.append(
                    AgentToolItem(
                        id: tid,
                        name: ev.toolName.isEmpty ? "tool" : ev.toolName,
                        summary: ev.toolSummary,
                        output: finalOut,
                        status: finalStatus
                    )
                )
            }

        case AgentStreamEvent.kindStatus:
            let statusLine = !ev.status.isEmpty ? ev.status : ev.text
            state.messages[msgIndex].statusText = statusLine

        case AgentStreamEvent.kindTurnDone:
            state.messages[msgIndex].isStreaming = false
            state.messages[msgIndex].statusText = ""
            if !ev.conversationId.isEmpty {
                state.conversationId = ev.conversationId
            }
            if !ev.model.isEmpty {
                state.messages[msgIndex].model = ev.model
            }
            if ev.durationMs > 0 {
                state.messages[msgIndex].durationMs = ev.durationMs
            }
            if ev.inputTokens > 0 {
                state.messages[msgIndex].inputTokens = ev.inputTokens
            }
            if ev.outputTokens > 0 {
                state.messages[msgIndex].outputTokens = ev.outputTokens
            }
            state.messages[msgIndex].exitCode = ev.exitCode
            if !ev.error.isEmpty {
                state.messages[msgIndex].error = ev.error
            }
            finishRunningTools(in: &state.messages[msgIndex], failed: ev.exitCode != 0 || !ev.error.isEmpty)
            if state.activeRunId == resolvedRunId {
                state.activeRunId = nil
            }

        case AgentStreamEvent.kindError:
            let errText = !ev.error.isEmpty ? ev.error : (!ev.text.isEmpty ? ev.text : CoreL10n.t("远程 Agent CLI 执行失败"))
            state.messages[msgIndex].isStreaming = false
            state.messages[msgIndex].statusText = ""
            state.messages[msgIndex].error = errText
            finishRunningTools(in: &state.messages[msgIndex], failed: true)
            state.errorBanner = errText
            if state.activeRunId == resolvedRunId {
                state.activeRunId = nil
            }

        default:
            break
        }
    }

    private static func findToolIndex(in tools: [AgentToolItem], toolId: String) -> Int? {
        if !toolId.isEmpty, let exact = tools.lastIndex(where: { $0.id == toolId }) {
            return exact
        }
        return tools.lastIndex(where: { $0.status == .running })
    }

    private static func finishRunningTools(in message: inout AgentChatMessage, failed: Bool) {
        for idx in message.tools.indices where message.tools[idx].status == .running {
            message.tools[idx].status = failed ? .failed : .succeeded
        }
    }
}

public enum AgentContentSegment: Equatable, Sendable {
    case text(String)
    case code(language: String, content: String)
}

public enum AgentMarkdownSplitter {
    /// Splits streaming or completed markdown text into prose and fenced code blocks
    /// so mobile chat bubbles can render copyable monospaced code cards cleanly.
    public static func split(_ raw: String) -> [AgentContentSegment] {
        guard !raw.isEmpty else { return [] }
        let normalized = raw.replacingOccurrences(of: "\r\n", with: "\n")
        let lines = normalized.split(separator: "\n", omittingEmptySubsequences: false)
        var segments: [AgentContentSegment] = []
        var textLines: [Substring] = []
        var codeLines: [Substring] = []
        var inCode = false
        var codeLang = ""

        func flushText() {
            guard !textLines.isEmpty else { return }
            let joined = textLines.joined(separator: "\n").trimmingCharacters(in: .newlines)
            if !joined.isEmpty {
                segments.append(.text(joined))
            }
            textLines.removeAll(keepingCapacity: true)
        }

        func flushCode() {
            let joined = codeLines.joined(separator: "\n")
            segments.append(.code(language: codeLang, content: joined))
            codeLines.removeAll(keepingCapacity: true)
            codeLang = ""
        }

        for line in lines {
            let trimmed = line.trimmingCharacters(in: .whitespaces)
            if trimmed.hasPrefix("```") {
                if !inCode {
                    flushText()
                    inCode = true
                    codeLang = String(trimmed.dropFirst(3)).trimmingCharacters(in: .whitespaces)
                } else {
                    flushCode()
                    inCode = false
                }
            } else if inCode {
                codeLines.append(line)
            } else {
                textLines.append(line)
            }
        }
        if inCode {
            flushCode()
        } else {
            flushText()
        }
        return segments
    }
}

public enum AgentPathHelper {
    public static func lastComponent(of rawPath: String) -> String {
        let trimmed = rawPath.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return "" }
        let stripped = trimTrailingSeparators(trimmed)
        guard !stripped.isEmpty else { return trimmed }
        if let idx = stripped.lastIndex(where: { $0 == "/" || $0 == "\\" }) {
            let tail = String(stripped[stripped.index(after: idx)...])
            return tail.isEmpty ? stripped : tail
        }
        return stripped
    }

    public static func isPath(_ rawPath: String, withinRoot rawRoot: String) -> Bool {
        let path = trimTrailingSeparators(rawPath.trimmingCharacters(in: .whitespacesAndNewlines))
        let root = trimTrailingSeparators(rawRoot.trimmingCharacters(in: .whitespacesAndNewlines))
        guard !path.isEmpty, !root.isEmpty else { return false }
        let isWindows = root.contains("\\") || (root.count >= 2 && root[root.index(after: root.startIndex)] == ":")
        let normPath = isWindows ? path.replacingOccurrences(of: "/", with: "\\").lowercased() : path
        let normRoot = isWindows ? root.replacingOccurrences(of: "/", with: "\\").lowercased() : root
        if normPath == normRoot { return true }
        let sep = isWindows ? "\\" : "/"
        if normRoot == sep {
            return normPath.hasPrefix(sep)
        }
        return normPath.hasPrefix(normRoot + sep)
    }

    public static func parentPath(of rawPath: String, withinRoots roots: [String]) -> String? {
        let trimmed = rawPath.trimmingCharacters(in: .whitespacesAndNewlines)
        let stripped = trimTrailingSeparators(trimmed)
        guard !stripped.isEmpty,
              let idx = stripped.lastIndex(where: { $0 == "/" || $0 == "\\" }) else {
            return nil
        }
        let prefix = String(stripped[..<idx])
        let candidate: String
        if prefix.isEmpty {
            candidate = String(stripped[idx])
        } else if prefix.count == 2 && prefix.hasSuffix(":") {
            candidate = prefix + String(stripped[idx])
        } else {
            candidate = prefix
        }
        guard candidate != stripped else { return nil }
        for root in roots {
            if isPath(candidate, withinRoot: root) {
                return candidate
            }
        }
        return nil
    }

    private static func trimTrailingSeparators(_ path: String) -> String {
        var s = path
        while s.count > 1, let last = s.last, (last == "/" || last == "\\") {
            if s.count == 3 && s[s.index(s.startIndex, offsetBy: 1)] == ":" {
                break
            }
            s.removeLast()
        }
        return s
    }
}

