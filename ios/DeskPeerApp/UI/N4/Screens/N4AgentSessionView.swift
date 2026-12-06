import DeskPeerCore
import SwiftUI
import UIKit

struct N4AgentSessionView: View {
    let engine: WebRTCSessionEngine
    @ObservedObject var chromeStore: SessionChromeStore
    @ObservedObject var agentStore: SessionAgentStore
    @ObservedObject var telemetry: SessionTelemetryStore
    let onRetryWithTurn: () -> Void
    let onDisconnect: () -> Void

    @Environment(\.n4Palette) private var n4
    @Environment(\.scenePhase) private var scenePhase
    @State private var promptText: String = ""
    @State private var showWorkspaceSheet: Bool = false

    private var chrome: SessionChromeSnapshot {
        chromeStore.chrome ?? SessionChromeSnapshot(from: engine.state)
    }

    private var agentState: AgentSessionState {
        agentStore.state
    }

    private var activeAgentTitle: String {
        if let agent = agentState.selectedAgent, !agent.name.isEmpty {
            return agent.name
        }
        if !agentState.selectedAgentId.isEmpty {
            return agentState.selectedAgentId
        }
        return "Agent CLI"
    }

    private var activeWorkspaceShort: String {
        let cwd = agentState.selectedCwd.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cwd.isEmpty else { return L10n.t("未选择工作目录") }
        let last = AgentPathHelper.lastComponent(of: cwd)
        return last.isEmpty ? cwd : last
    }

    private var scrollToken: String {
        let last = agentState.messages.last
        return "\(agentState.messages.count):\(last?.text.count ?? 0):\(last?.thinking.count ?? 0):\(last?.tools.count ?? 0):\(last?.isStreaming ?? false)"
    }

    var body: some View {
        let snapshot = chrome
        ZStack {
            n4.stageBg.ignoresSafeArea()
            if snapshot.phase == .connected {
                VStack(spacing: 0) {
                    topBar(targetName: snapshot.targetName)
                    if let banner = resolvedBanner(warning: snapshot.warning) {
                        bannerView(text: banner.text, isError: banner.isError)
                    }
                    if agentState.interactionMode == .pty {
                        N4AgentPtyView(
                            agentStore: agentStore,
                            activeAgentName: activeAgentTitle,
                            workspaceLabel: activeWorkspaceShort
                        )
                    } else {
                        chatTimeline
                        N4AgentChatComposer(
                            promptText: $promptText,
                            modes: agentState.selectedAgent?.modes ?? [],
                            selectedMode: agentState.selectedMode,
                            hasAgent: !agentState.selectedAgentId.isEmpty,
                            isRunning: agentState.isRunning,
                            onSelectMode: { agentStore.selectModeOption($0) },
                            onSend: { submitPrompt() },
                            onCancel: { agentStore.cancelRun() }
                        )
                    }
                }
            } else {
                N4SessionLifecycleOverlay(
                    chrome: snapshot,
                    onRetryWithTurn: onRetryWithTurn,
                    onExit: onDisconnect
                )
            }
        }
        .preferredColorScheme(.dark)
        .sheet(isPresented: $showWorkspaceSheet) {
            N4AgentWorkspaceSheet(agentStore: agentStore)
                .presentationDetents([.medium, .large])
        }
        .onAppear {
            UIApplication.shared.isIdleTimerDisabled = true
            AppOrientationController.shared.resetToDefault()
        }
        .onDisappear {
            UIApplication.shared.isIdleTimerDisabled = false
            AppOrientationController.shared.resetToDefault()
        }
        .onChange(of: scenePhase) { newPhase in
            engine.setBackgrounded(newPhase != .active)
        }
    }

    private func topBar(targetName: String) -> some View {
        VStack(alignment: .leading, spacing: N4TokensGen.spaceS2) {
            HStack(spacing: 6) {
                Circle()
                    .fill(agentState.isRunning ? n4.warning : (agentState.catalogLoaded ? n4.stageAccent : n4.stageMuted))
                    .frame(width: 8, height: 8)

                Text(targetName)
                    .font(.system(size: N4TokensGen.textBase, weight: .bold))
                    .foregroundStyle(n4.stageText)
                    .lineLimit(1)

                let rtt = telemetry.rttMs.map { " \($0)ms" } ?? ""
                Text("\(telemetry.pathLabel)\(rtt)")
                    .font(.system(size: N4TokensGen.textXs, weight: .semibold, design: .monospaced))
                    .foregroundStyle(n4.stageText)
                    .padding(.horizontal, 7)
                    .padding(.vertical, 3)
                    .background(n4.stageRaised, in: Capsule())

                Spacer(minLength: 4)

                Button {
                    onDisconnect()
                } label: {
                    let shape = RoundedRectangle(cornerRadius: N4TokensGen.radiusSm, style: .continuous)
                    HStack(spacing: 4) {
                        Image(systemName: "power").font(.system(size: 12, weight: .semibold))
                        Text(L10n.t("断开")).font(.system(size: N4TokensGen.textXs, weight: .semibold))
                    }
                    .foregroundStyle(n4.stageDanger)
                    .padding(.horizontal, N4TokensGen.spaceS2)
                    .frame(minHeight: 32)
                    .background(n4.stageDanger.opacity(0.18), in: shape)
                    .overlay(shape.stroke(n4.stageDanger.opacity(0.4), lineWidth: 1))
                }
                .buttonStyle(.plain)
            }

            HStack(spacing: N4TokensGen.spaceS2) {
                Button {
                    showWorkspaceSheet = true
                    let dir = agentState.selectedCwd.isEmpty ? (agentState.allowedRoots.first ?? "") : agentState.selectedCwd
                    if !dir.isEmpty {
                        agentStore.listDirs(cwd: dir)
                    }
                    agentStore.requestHistory()
                } label: {
                    let shape = RoundedRectangle(cornerRadius: N4TokensGen.radiusSm, style: .continuous)
                    HStack(spacing: 5) {
                        Image(systemName: "cpu")
                            .font(.system(size: 12, weight: .semibold))
                            .foregroundStyle(n4.stageAccent)
                        Text(activeAgentTitle)
                            .font(.system(size: N4TokensGen.textXs, weight: .semibold))
                            .foregroundStyle(n4.stageText)
                            .lineLimit(1)
                        Text("·")
                            .foregroundStyle(n4.stageMuted)
                        Text(activeWorkspaceShort)
                            .font(.system(size: N4TokensGen.textXs, design: .monospaced))
                            .foregroundStyle(n4.stageMuted)
                            .lineLimit(1)
                        Image(systemName: "chevron.down")
                            .font(.system(size: 10, weight: .semibold))
                            .foregroundStyle(n4.stageMuted)
                    }
                    .padding(.horizontal, N4TokensGen.spaceS2)
                    .frame(minHeight: 32)
                    .background(n4.stageRaised, in: shape)
                    .overlay(shape.stroke(n4.stageBorder, lineWidth: 1))
                }
                .buttonStyle(.plain)

                Spacer(minLength: 4)

                modeSwitcher

                if agentState.interactionMode == .chat && (!agentState.messages.isEmpty || !agentState.conversationId.isEmpty) {
                    Button {
                        agentStore.newConversation()
                    } label: {
                        let shape = RoundedRectangle(cornerRadius: N4TokensGen.radiusSm, style: .continuous)
                        Image(systemName: "square.and.pencil")
                            .font(.system(size: 13, weight: .semibold))
                            .foregroundStyle(n4.stageText)
                            .frame(width: 32, height: 32)
                            .background(n4.stageRaised, in: shape)
                            .overlay(shape.stroke(n4.stageBorder, lineWidth: 1))
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel(L10n.t("新对话"))
                }
            }
        }
        .padding(.horizontal, N4TokensGen.spaceS3)
        .padding(.vertical, N4TokensGen.spaceS2)
        .background(n4.stageSurface)
        .overlay(alignment: .bottom) {
            Rectangle().fill(n4.stageBorder).frame(height: 1)
        }
    }

    private var modeSwitcher: some View {
        let grooveShape = RoundedRectangle(cornerRadius: N4TokensGen.radiusSm, style: .continuous)
        return HStack(spacing: 2) {
            modeSegmentButton(title: L10n.t("对话"), active: agentState.interactionMode == .chat, enabled: agentState.canUseChat) {
                agentStore.switchMode(.chat)
            }
            modeSegmentButton(title: L10n.t("终端"), active: agentState.interactionMode == .pty, enabled: agentState.canUsePty) {
                agentStore.switchMode(.pty)
            }
        }
        .padding(2)
        .background(n4.stageBg, in: grooveShape)
        .overlay(grooveShape.stroke(n4.stageBorder, lineWidth: 1))
    }

    private func modeSegmentButton(title: String, active: Bool, enabled: Bool, action: @escaping () -> Void) -> some View {
        let pillShape = RoundedRectangle(cornerRadius: N4TokensGen.radiusSm - 2, style: .continuous)
        return Button(action: action) {
            Text(title)
                .font(.system(size: N4TokensGen.textXs, weight: .semibold))
                .foregroundStyle(active ? n4.stageBg : (enabled ? n4.stageMuted : n4.stageMuted.opacity(0.4)))
                .padding(.horizontal, 10)
                .frame(minHeight: 28)
                .background(active ? n4.stageAccent : Color.clear, in: pillShape)
        }
        .buttonStyle(.plain)
        .disabled(!enabled)
    }

    private func resolvedBanner(warning: String?) -> (text: String, isError: Bool)? {
        if let err = agentState.errorBanner, !err.isEmpty {
            return (err, true)
        }
        if let warn = warning, !warn.isEmpty {
            return (warn, false)
        }
        return nil
    }

    private func bannerView(text: String, isError: Bool) -> some View {
        HStack(spacing: N4TokensGen.spaceS2) {
            Image(systemName: isError ? "exclamationmark.triangle.fill" : "exclamationmark.circle")
                .font(.system(size: 13, weight: .semibold))
                .foregroundStyle(isError ? n4.stageDanger : n4.warning)
            Text(text)
                .font(.system(size: N4TokensGen.textXs, weight: .medium))
                .foregroundStyle(n4.stageText)
                .lineLimit(3)
            Spacer(minLength: 4)
            Button {
                if isError { agentStore.clearError() } else { engine.clearWarning() }
            } label: {
                Image(systemName: "xmark")
                    .font(.system(size: 11, weight: .bold))
                    .foregroundStyle(n4.stageMuted)
                    .frame(width: 26, height: 26)
            }
            .buttonStyle(.plain)
        }
        .padding(.horizontal, N4TokensGen.spaceS3)
        .padding(.vertical, N4TokensGen.spaceS2)
        .background(n4.stageRaised)
        .overlay(alignment: .bottom) {
            Rectangle().fill(n4.stageBorder).frame(height: 1)
        }
    }

    private var chatTimeline: some View {
        ScrollViewReader { proxy in
            ScrollView {
                LazyVStack(alignment: .leading, spacing: N4TokensGen.spaceS3) {
                    if agentState.messages.isEmpty {
                        chatEmptyState
                    } else {
                        ForEach(agentState.messages) { msg in
                            N4AgentMessageRow(message: msg)
                        }
                    }
                    Color.clear
                        .frame(height: 1)
                        .id("n4-agent-chat-bottom")
                }
                .padding(.horizontal, N4TokensGen.spaceS3)
                .padding(.vertical, N4TokensGen.spaceS3)
            }
            .scrollDismissesKeyboard(.interactively)
            .onChange(of: scrollToken) { _ in
                withAnimation(.easeOut(duration: 0.16)) {
                    proxy.scrollTo("n4-agent-chat-bottom", anchor: .bottom)
                }
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(n4.stageBg)
    }

    private var chatEmptyState: some View {
        let shape = RoundedRectangle(cornerRadius: N4TokensGen.radiusLg, style: .continuous)
        return VStack(alignment: .leading, spacing: N4TokensGen.spaceS2) {
            HStack(spacing: N4TokensGen.spaceS2) {
                Image(systemName: "sparkles")
                    .font(.system(size: 16, weight: .semibold))
                    .foregroundStyle(n4.stageAccent)
                Text(activeAgentTitle)
                    .font(.system(size: N4TokensGen.textMd, weight: .bold))
                    .foregroundStyle(n4.stageText)
                if !agentState.conversationId.isEmpty {
                    Text(L10n.t("已续接会话"))
                        .font(.system(size: N4TokensGen.textXs, weight: .semibold))
                        .foregroundStyle(n4.stageAccent)
                        .padding(.horizontal, 8)
                        .padding(.vertical, 2)
                        .background(n4.stageAccent.opacity(0.16), in: Capsule())
                }
            }
            if !agentState.catalogLoaded {
                HStack(spacing: N4TokensGen.spaceS2) {
                    ProgressView().tint(n4.stageAccent).controlSize(.small)
                    Text(L10n.t("正在获取远程 Agent 列表…"))
                        .font(.system(size: N4TokensGen.textSm))
                        .foregroundStyle(n4.stageMuted)
                }
            } else if agentState.agents.isEmpty {
                Text(L10n.t("被控端暂未启用可用的 Agent CLI，请在电脑端“设置 → 安全与托管”开启并添加允许目录。"))
                    .font(.system(size: N4TokensGen.textSm))
                    .foregroundStyle(n4.stageMuted)
            } else {
                Text(L10n.f("向 %@ 发送第一条指令，开始远程编程与排障。", activeAgentTitle))
                    .font(.system(size: N4TokensGen.textSm))
                    .foregroundStyle(n4.stageMuted)
                if !agentState.selectedCwd.isEmpty {
                    Text(agentState.selectedCwd)
                        .font(.system(size: N4TokensGen.textXs, design: .monospaced))
                        .foregroundStyle(n4.stageAccent)
                        .lineLimit(2)
                }
            }
        }
        .padding(N4TokensGen.spaceS4)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(n4.stageSurface, in: shape)
        .overlay(shape.stroke(n4.stageBorder, lineWidth: 1))
        .padding(.top, N4TokensGen.spaceS4)
    }

    private func submitPrompt() {
        let trimmed = promptText.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty, !agentState.selectedAgentId.isEmpty else { return }
        promptText = ""
        agentStore.sendPrompt(trimmed)
    }
}
