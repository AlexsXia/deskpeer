import DeskPeerCore
import SwiftUI
import UIKit

private struct N4TerminalSoftKey: Identifiable {
    let id: String
    let label: String
    let sequence: String
    let isDanger: Bool

    static let defaults: [N4TerminalSoftKey] = [
        N4TerminalSoftKey(id: "esc", label: "Esc", sequence: "\u{1B}", isDanger: false),
        N4TerminalSoftKey(id: "tab", label: "Tab", sequence: "\t", isDanger: false),
        N4TerminalSoftKey(id: "ctrl-c", label: "Ctrl+C", sequence: "\u{03}", isDanger: true),
        N4TerminalSoftKey(id: "ctrl-d", label: "Ctrl+D", sequence: "\u{04}", isDanger: false),
        N4TerminalSoftKey(id: "up", label: "↑", sequence: "\u{1B}[A", isDanger: false),
        N4TerminalSoftKey(id: "down", label: "↓", sequence: "\u{1B}[B", isDanger: false),
        N4TerminalSoftKey(id: "left", label: "←", sequence: "\u{1B}[D", isDanger: false),
        N4TerminalSoftKey(id: "right", label: "→", sequence: "\u{1B}[C", isDanger: false),
    ]
}

struct N4TerminalSessionView: View {
    let engine: WebRTCSessionEngine
    @ObservedObject var chromeStore: SessionChromeStore
    @ObservedObject var terminalStore: SessionTerminalStore
    @ObservedObject var telemetry: SessionTelemetryStore
    let onRetryWithTurn: () -> Void
    let onDisconnect: () -> Void

    @Environment(\.n4Palette) private var n4
    @Environment(\.scenePhase) private var scenePhase
    @State private var commandText: String = ""
    @State private var copiedFeedback: Bool = false
    @FocusState private var inputFocused: Bool

    private var chrome: SessionChromeSnapshot {
        chromeStore.chrome ?? SessionChromeSnapshot(from: engine.state)
    }

    private var subtitleText: String {
        let t = terminalStore.title.trimmingCharacters(in: .whitespacesAndNewlines)
        let s = terminalStore.shell.trimmingCharacters(in: .whitespacesAndNewlines)
        if !t.isEmpty && !s.isEmpty && t != s { return "\(t) · \(s)" }
        if !t.isEmpty { return t }
        if !s.isEmpty { return s }
        return terminalStore.ready ? L10n.t("远程命令行已就绪") : L10n.t("正在启动远程终端…")
    }

    private var renderedOutput: String { terminalStore.lines.joined(separator: "\n") }
    private var scrollToken: String { "\(terminalStore.lines.count):\(terminalStore.lines.last ?? "")" }

    var body: some View {
        let snapshot = chrome
        ZStack {
            n4.stageBg.ignoresSafeArea()
            if snapshot.phase == .connected {
                VStack(spacing: 0) {
                    headerBar(targetName: snapshot.targetName)
                    statusBanner(warning: snapshot.warning)
                    terminalCanvas
                    softKeyStrip
                    commandBar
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

    private func headerBar(targetName: String) -> some View {
        VStack(alignment: .leading, spacing: N4TokensGen.spaceS2) {
            HStack(spacing: 6) {
                Circle()
                    .fill(terminalStore.exited ? n4.warning : (terminalStore.ready ? n4.stageAccent : n4.stageMuted))
                    .frame(width: 8, height: 8)

                Text(targetName)
                    .font(.system(size: N4TokensGen.textBase, weight: .bold))
                    .foregroundStyle(n4.stageText)
                    .lineLimit(1)

                pillBadge(text: "CLI", fg: n4.stageAccent, bg: n4.stageAccent.opacity(0.16))
                let rtt = telemetry.rttMs.map { " \($0)ms" } ?? ""
                pillBadge(text: "\(telemetry.pathLabel)\(rtt)", fg: n4.stageText, bg: n4.stageRaised)

                Spacer(minLength: 4)

                headerAction(icon: "power", label: L10n.t("断开"), tint: n4.stageDanger, danger: true) {
                    onDisconnect()
                }
            }

            HStack(spacing: 6) {
                Text(subtitleText)
                    .font(.system(size: N4TokensGen.textXs, design: .monospaced))
                    .foregroundStyle(n4.stageMuted)
                    .lineLimit(1)

                Spacer(minLength: 4)

                headerAction(icon: copiedFeedback ? "checkmark" : "doc.on.doc", label: copiedFeedback ? L10n.t("已复制") : L10n.t("复制"), tint: copiedFeedback ? n4.stageAccent : n4.stageText) { copyOutput() }
                headerAction(icon: "trash", label: L10n.t("清空"), tint: n4.stageText) { engine.clearTerminal() }
                if terminalStore.exited {
                    headerAction(icon: "arrow.clockwise", label: L10n.t("重启"), tint: n4.stageAccent) { engine.restartTerminal() }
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

    @ViewBuilder
    private func statusBanner(warning: String?) -> some View {
        if let err = terminalStore.error, !err.isEmpty {
            bannerBar(icon: "exclamationmark.triangle.fill", text: err, tint: n4.stageDanger, actionTitle: L10n.t("重试"), action: { engine.restartTerminal() })
        } else if terminalStore.exited {
            bannerBar(icon: "terminal", text: L10n.f("终端进程已退出（退出码 %ld）", terminalStore.exitCode ?? 0), tint: n4.warning, actionTitle: L10n.t("重启终端"), action: { engine.restartTerminal() })
        } else if let warning, !warning.isEmpty {
            bannerBar(icon: "exclamationmark.circle", text: warning, tint: n4.warning, actionTitle: nil, action: nil)
        }
    }

    private var terminalCanvas: some View {
        ScrollViewReader { proxy in
            ScrollView([.vertical, .horizontal], showsIndicators: true) {
                VStack(alignment: .leading, spacing: 0) {
                    if renderedOutput.isEmpty {
                        Text(terminalStore.ready ? L10n.t("终端已连接，输入命令开始操作。") : L10n.t("正在等待远程主机终端输出…"))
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
                        .id("n4-terminal-bottom")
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
                proxy.scrollTo("n4-terminal-bottom", anchor: .bottom)
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(n4.stageBg)
    }

    private var softKeyStrip: some View {
        let shape = RoundedRectangle(cornerRadius: N4TokensGen.radiusSm, style: .continuous)
        return ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 6) {
                ForEach(N4TerminalSoftKey.defaults) { key in
                    Button {
                        engine.sendTerminalText(key.sequence)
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
                    .disabled(terminalStore.exited)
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

    private var commandBar: some View {
        let fieldShape = RoundedRectangle(cornerRadius: N4TokensGen.radiusMd, style: .continuous)
        return HStack(spacing: N4TokensGen.spaceS2) {
            Text("$")
                .font(.system(size: N4TokensGen.textBase, weight: .bold, design: .monospaced))
                .foregroundStyle(n4.stageAccent)

            TextField(L10n.t("输入命令后回车发送…"), text: $commandText)
                .font(.system(size: N4TokensGen.textBase, design: .monospaced))
                .foregroundStyle(n4.stageText)
                .autocorrectionDisabled(true)
                .textInputAutocapitalization(.never)
                .submitLabel(.send)
                .focused($inputFocused)
                .disabled(terminalStore.exited)
                .onSubmit {
                    submitCommand()
                }
                .padding(.horizontal, N4TokensGen.spaceS3)
                .frame(minHeight: 44)
                .background(n4.stageBg, in: fieldShape)
                .overlay(fieldShape.stroke(inputFocused ? n4.stageAccent : n4.stageBorder, lineWidth: 1))

            Button {
                submitCommand()
            } label: {
                Text(L10n.t("发送"))
                    .font(.system(size: N4TokensGen.textSm, weight: .bold))
                    .foregroundStyle(n4.stageBg)
                    .padding(.horizontal, N4TokensGen.spaceS4)
                    .frame(minHeight: 44)
                    .background(n4.stageAccent, in: fieldShape)
            }
            .buttonStyle(.plain)
            .disabled(terminalStore.exited)
            .opacity(terminalStore.exited ? 0.45 : 1.0)
        }
        .padding(.horizontal, N4TokensGen.spaceS3)
        .padding(.vertical, N4TokensGen.spaceS2)
        .background(n4.stageSurface)
        .overlay(alignment: .top) {
            Rectangle().fill(n4.stageBorder).frame(height: 1)
        }
    }

    private func pillBadge(text: String, fg: Color, bg: Color) -> some View {
        Text(text)
            .font(.system(size: N4TokensGen.textXs, weight: .semibold, design: .monospaced))
            .foregroundStyle(fg)
            .padding(.horizontal, 7)
            .padding(.vertical, 2)
            .background(bg, in: Capsule())
    }

    private func headerAction(icon: String, label: String, tint: Color, danger: Bool = false, action: @escaping () -> Void) -> some View {
        let shape = RoundedRectangle(cornerRadius: N4TokensGen.radiusSm, style: .continuous)
        return Button(action: action) {
            HStack(spacing: 4) {
                Image(systemName: icon).font(.system(size: 12, weight: .semibold))
                Text(label).font(.system(size: N4TokensGen.textXs, weight: .semibold))
            }
            .foregroundStyle(tint)
            .padding(.horizontal, N4TokensGen.spaceS2)
            .frame(minHeight: 36)
            .background(danger ? n4.stageDanger.opacity(0.18) : n4.stageRaised, in: shape)
            .overlay(shape.stroke(danger ? n4.stageDanger.opacity(0.4) : n4.stageBorder, lineWidth: 1))
        }
        .buttonStyle(.plain)
    }

    private func bannerBar(icon: String, text: String, tint: Color, actionTitle: String?, action: (() -> Void)?) -> some View {
        HStack(spacing: N4TokensGen.spaceS2) {
            Image(systemName: icon)
                .font(.system(size: 13, weight: .semibold))
                .foregroundStyle(tint)
            Text(text)
                .font(.system(size: N4TokensGen.textXs, weight: .medium))
                .foregroundStyle(n4.stageText)
                .lineLimit(2)
            Spacer(minLength: 4)
            if let actionTitle, let action {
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
        }
        .padding(.horizontal, N4TokensGen.spaceS3)
        .padding(.vertical, N4TokensGen.spaceS2)
        .background(n4.stageRaised)
        .overlay(alignment: .bottom) {
            Rectangle().fill(n4.stageBorder).frame(height: 1)
        }
    }

    private func submitCommand() {
        guard !terminalStore.exited else { return }
        let payload = commandText
        commandText = ""
        engine.sendTerminalText(payload + "\r")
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
        engine.resizeTerminal(cols: cols, rows: rows)
    }
}
