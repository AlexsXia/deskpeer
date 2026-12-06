import DeskPeerCore
import SwiftUI
import UIKit

private struct N4AgentSoftKey: Identifiable {
    let id: String
    let label: String
    let sequence: String
    let isDanger: Bool

    static let defaults: [N4AgentSoftKey] = [
        N4AgentSoftKey(id: "esc", label: "Esc", sequence: "\u{1B}", isDanger: false),
        N4AgentSoftKey(id: "tab", label: "Tab", sequence: "\t", isDanger: false),
        N4AgentSoftKey(id: "ctrl-c", label: "Ctrl+C", sequence: "\u{03}", isDanger: true),
        N4AgentSoftKey(id: "ctrl-d", label: "Ctrl+D", sequence: "\u{04}", isDanger: false),
        N4AgentSoftKey(id: "up", label: "↑", sequence: "\u{1B}[A", isDanger: false),
        N4AgentSoftKey(id: "down", label: "↓", sequence: "\u{1B}[B", isDanger: false),
        N4AgentSoftKey(id: "left", label: "←", sequence: "\u{1B}[D", isDanger: false),
        N4AgentSoftKey(id: "right", label: "→", sequence: "\u{1B}[C", isDanger: false),
    ]
}

struct N4AgentPtyView: View {
    @ObservedObject var agentStore: SessionAgentStore
    let activeAgentName: String
    let workspaceLabel: String

    @Environment(\.n4Palette) private var n4
    @State private var inputText: String = ""
    @State private var copiedFeedback: Bool = false
    @State private var lastMeasuredCols: Int = 0
    @State private var lastMeasuredRows: Int = 0
    @FocusState private var inputFocused: Bool

    private var st: AgentSessionState { agentStore.state }
    private var inputDisabled: Bool { st.ptyExited || !st.ptyReady || st.ptyError != nil }
    private var renderedOutput: String { st.ptyLines.joined(separator: "\n") }
    private var scrollToken: String { "\(st.ptyLines.count):\(st.ptyLines.last ?? "")" }

    private var subtitleText: String {
        let t = st.ptyTitle.trimmingCharacters(in: .whitespacesAndNewlines)
        if !t.isEmpty { return t }
        if st.ptyReady {
            return "\(activeAgentName) · \(workspaceLabel)"
        }
        return L10n.t("正在启动远程 Agent 终端…")
    }

    var body: some View {
        VStack(spacing: 0) {
            subHeaderBar
            ptyBanner
            terminalCanvas
            softKeyStrip
            commandBar
        }
    }

    private var subHeaderBar: some View {
        HStack(spacing: 6) {
            Text(subtitleText)
                .font(.system(size: N4TokensGen.textXs, design: .monospaced))
                .foregroundStyle(n4.stageMuted)
                .lineLimit(1)

            Spacer(minLength: 4)

            if st.canUseChat {
                actionChip(icon: "bubble.left.and.bubble.right", label: L10n.t("返回对话"), tint: n4.stageAccent) {
                    agentStore.switchMode(.chat)
                }
            }
            actionChip(icon: copiedFeedback ? "checkmark" : "doc.on.doc", label: copiedFeedback ? L10n.t("已复制") : L10n.t("复制"), tint: copiedFeedback ? n4.stageAccent : n4.stageText) {
                copyOutput()
            }
            actionChip(icon: "arrow.clockwise", label: L10n.t("重启"), tint: n4.stageText) {
                agentStore.restartPty()
            }
        }
        .padding(.horizontal, N4TokensGen.spaceS3)
        .padding(.vertical, 6)
        .background(n4.stageSurface)
        .overlay(alignment: .bottom) {
            Rectangle().fill(n4.stageBorder).frame(height: 1)
        }
    }

    @ViewBuilder
    private var ptyBanner: some View {
        if let err = st.ptyError, !err.isEmpty {
            ptyBannerRow(icon: "exclamationmark.triangle.fill", text: err, tint: n4.stageDanger, actionTitle: L10n.t("重试")) {
                agentStore.restartPty()
            }
        } else if st.ptyExited {
            ptyBannerRow(
                icon: "terminal",
                text: L10n.f("Agent 进程已退出（退出码 %ld）", st.ptyExitCode ?? 0),
                tint: n4.warning,
                actionTitle: L10n.t("重启 Agent")
            ) {
                agentStore.restartPty()
            }
        }
    }

    private func ptyBannerRow(icon: String, text: String, tint: Color, actionTitle: String, action: @escaping () -> Void) -> some View {
        HStack(spacing: N4TokensGen.spaceS2) {
            Image(systemName: icon)
                .font(.system(size: 13, weight: .semibold))
                .foregroundStyle(tint)
            Text(text)
                .font(.system(size: N4TokensGen.textXs, weight: .medium))
                .foregroundStyle(n4.stageText)
                .lineLimit(2)
            Spacer(minLength: 4)
            Button(action: action) {
                Text(actionTitle)
                    .font(.system(size: N4TokensGen.textXs, weight: .bold))
                    .foregroundStyle(tint)
                    .padding(.horizontal, 10)
                    .padding(.vertical, 6)
                    .background(n4.stageRaised, in: Capsule())
                    .overlay(Capsule().stroke(n4.stageBorder, lineWidth: 1))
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

    private var terminalCanvas: some View {
        ScrollViewReader { proxy in
            ScrollView([.vertical, .horizontal], showsIndicators: true) {
                VStack(alignment: .leading, spacing: 0) {
                    if renderedOutput.isEmpty {
                        Text(st.ptyReady ? L10n.t("Agent 终端已连接，输入指令开始交互。") : L10n.t("正在等待远程 Agent 终端输出…"))
                            .font(.system(size: N4TokensGen.textSm, design: .monospaced))
                            .foregroundStyle(n4.stageMuted)
                            .padding(.vertical, N4TokensGen.spaceS1)
                    } else {
                        Text(renderedOutput)
                            .font(.system(size: N4TokensGen.textSm, design: .monospaced))
                            .foregroundStyle(n4.stageText)
                            .lineSpacing(3)
                            .textSelection(.enabled)
                            .fixedSize(horizontal: true, vertical: true)
                    }
                    Color.clear
                        .frame(height: 1)
                        .id("n4-agent-pty-bottom")
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(.horizontal, N4TokensGen.spaceS3)
                .padding(.vertical, N4TokensGen.spaceS3)
            }
            .scrollDismissesKeyboard(.interactively)
            .background(
                GeometryReader { geo in
                    Color.clear
                        .onAppear { applyCanvasSize(geo.size) }
                        .onChange(of: geo.size) { newSize in
                            applyCanvasSize(newSize)
                        }
                }
            )
            .onChange(of: scrollToken) { _ in
                proxy.scrollTo("n4-agent-pty-bottom", anchor: .bottom)
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(n4.stageBg)
    }

    private var softKeyStrip: some View {
        let shape = RoundedRectangle(cornerRadius: N4TokensGen.radiusSm, style: .continuous)
        return ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 6) {
                ForEach(N4AgentSoftKey.defaults) { key in
                    Button {
                        agentStore.sendPtyText(key.sequence)
                    } label: {
                        Text(key.label)
                            .font(.system(size: N4TokensGen.textXs, weight: .semibold, design: .monospaced))
                            .foregroundStyle(key.isDanger ? n4.stageDanger : n4.stageText)
                            .padding(.horizontal, 11)
                            .frame(minWidth: 44, minHeight: 36)
                            .background(n4.stageRaised, in: shape)
                            .overlay(shape.stroke(key.isDanger ? n4.stageDanger.opacity(0.45) : n4.stageBorder, lineWidth: 1))
                    }
                    .buttonStyle(.plain)
                    .disabled(inputDisabled)
                    .opacity(inputDisabled ? 0.45 : 1.0)
                }

                softActionButton(label: L10n.t("粘贴"), disabled: inputDisabled) {
                    if let clip = UIPasteboard.general.string, !clip.isEmpty {
                        agentStore.sendPtyText(clip)
                    }
                }
                softActionButton(label: L10n.t("清空"), disabled: false) {
                    agentStore.clearPty()
                }
                softActionButton(label: L10n.t("重启"), disabled: false) {
                    agentStore.restartPty()
                }
            }
            .padding(.horizontal, N4TokensGen.spaceS3)
            .padding(.vertical, N4TokensGen.spaceS2)
        }
        .background(n4.stageSurface)
        .overlay(alignment: .top) {
            Rectangle().fill(n4.stageBorder).frame(height: 1)
        }
    }

    private func softActionButton(label: String, disabled: Bool, action: @escaping () -> Void) -> some View {
        let shape = RoundedRectangle(cornerRadius: N4TokensGen.radiusSm, style: .continuous)
        return Button(action: action) {
            Text(label)
                .font(.system(size: N4TokensGen.textXs, weight: .semibold))
                .foregroundStyle(n4.stageText)
                .padding(.horizontal, 11)
                .frame(minWidth: 44, minHeight: 36)
                .background(n4.stageRaised, in: shape)
                .overlay(shape.stroke(n4.stageBorder, lineWidth: 1))
        }
        .buttonStyle(.plain)
        .disabled(disabled)
        .opacity(disabled ? 0.45 : 1.0)
    }

    private var commandBar: some View {
        let fieldShape = RoundedRectangle(cornerRadius: N4TokensGen.radiusMd, style: .continuous)
        return HStack(spacing: N4TokensGen.spaceS2) {
            Text(">")
                .font(.system(size: N4TokensGen.textBase, weight: .bold, design: .monospaced))
                .foregroundStyle(n4.stageAccent)

            TextField(L10n.t("输入终端内容后回车发送…"), text: $inputText)
                .font(.system(size: N4TokensGen.textBase, design: .monospaced))
                .foregroundStyle(n4.stageText)
                .autocorrectionDisabled(true)
                .textInputAutocapitalization(.never)
                .submitLabel(.send)
                .focused($inputFocused)
                .disabled(inputDisabled)
                .opacity(inputDisabled ? 0.55 : 1.0)
                .onSubmit {
                    submitLine()
                }
                .padding(.horizontal, N4TokensGen.spaceS3)
                .frame(minHeight: 44)
                .background(n4.stageBg, in: fieldShape)
                .overlay(fieldShape.stroke(inputFocused ? n4.stageAccent : n4.stageBorder, lineWidth: 1))

            Button {
                submitLine()
            } label: {
                Text(L10n.t("发送"))
                    .font(.system(size: N4TokensGen.textSm, weight: .bold))
                    .foregroundStyle(n4.stageBg)
                    .padding(.horizontal, N4TokensGen.spaceS4)
                    .frame(minHeight: 44)
                    .background(n4.stageAccent, in: fieldShape)
            }
            .buttonStyle(.plain)
            .disabled(inputDisabled)
            .opacity(inputDisabled ? 0.45 : 1.0)
        }
        .padding(.horizontal, N4TokensGen.spaceS3)
        .padding(.vertical, N4TokensGen.spaceS2)
        .background(n4.stageSurface)
        .overlay(alignment: .top) {
            Rectangle().fill(n4.stageBorder).frame(height: 1)
        }
    }

    private func actionChip(icon: String, label: String, tint: Color, action: @escaping () -> Void) -> some View {
        let shape = RoundedRectangle(cornerRadius: N4TokensGen.radiusSm, style: .continuous)
        return Button(action: action) {
            HStack(spacing: 4) {
                Image(systemName: icon).font(.system(size: 11, weight: .semibold))
                Text(label).font(.system(size: N4TokensGen.textXs, weight: .semibold))
            }
            .foregroundStyle(tint)
            .padding(.horizontal, 8)
            .frame(minHeight: 30)
            .background(n4.stageRaised, in: shape)
            .overlay(shape.stroke(n4.stageBorder, lineWidth: 1))
        }
        .buttonStyle(.plain)
    }

    private func submitLine() {
        guard !inputDisabled else { return }
        let payload = inputText
        inputText = ""
        agentStore.sendPtyText(payload + "\r")
    }

    private func copyOutput() {
        let text = renderedOutput
        guard !text.isEmpty else { return }
        UIPasteboard.general.string = text
        copiedFeedback = true
        Task {
            try? await Task.sleep(nanoseconds: 1_500_000_000)
            copiedFeedback = false
        }
    }

    private func applyCanvasSize(_ size: CGSize) {
        guard size.width > 80, size.height > 80 else { return }
        let cols = max(TerminalPolicy.minCols, min(TerminalPolicy.maxCols, Int((size.width - 24) / 7.8)))
        let rows = max(TerminalPolicy.minRows, min(TerminalPolicy.maxRows, Int((size.height - 24) / 17.5)))
        guard cols != lastMeasuredCols || rows != lastMeasuredRows else { return }
        lastMeasuredCols = cols
        lastMeasuredRows = rows
        agentStore.resizePty(cols: cols, rows: rows)
    }
}
