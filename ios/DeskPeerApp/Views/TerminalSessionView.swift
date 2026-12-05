import DeskPeerCore
import SwiftUI
import UIKit

private struct TerminalSoftKey: Identifiable {
    let id: String
    let label: String
    let sequence: String
    let isDanger: Bool

    static let defaults: [TerminalSoftKey] = [
        TerminalSoftKey(id: "esc", label: "Esc", sequence: "\u{1B}", isDanger: false),
        TerminalSoftKey(id: "tab", label: "Tab", sequence: "\t", isDanger: false),
        TerminalSoftKey(id: "ctrl-c", label: "Ctrl+C", sequence: "\u{03}", isDanger: true),
        TerminalSoftKey(id: "ctrl-d", label: "Ctrl+D", sequence: "\u{04}", isDanger: false),
        TerminalSoftKey(id: "up", label: "↑", sequence: "\u{1B}[A", isDanger: false),
        TerminalSoftKey(id: "down", label: "↓", sequence: "\u{1B}[B", isDanger: false),
        TerminalSoftKey(id: "left", label: "←", sequence: "\u{1B}[D", isDanger: false),
        TerminalSoftKey(id: "right", label: "→", sequence: "\u{1B}[C", isDanger: false),
    ]
}

struct TerminalSessionView: View {
    let engine: WebRTCSessionEngine
    let state: SessionUiState
    @ObservedObject var terminalStore: SessionTerminalStore
    @ObservedObject var telemetry: SessionTelemetryStore
    let onDisconnect: () -> Void

    @Environment(\.deskPeerPalette) private var p
    @State private var commandText: String = ""
    @State private var copiedFeedback: Bool = false
    @FocusState private var inputFocused: Bool

    private var subtitleText: String {
        let title = terminalStore.title.trimmingCharacters(in: .whitespacesAndNewlines)
        let shell = terminalStore.shell.trimmingCharacters(in: .whitespacesAndNewlines)
        if !title.isEmpty && !shell.isEmpty && title != shell {
            return "\(title) · \(shell)"
        }
        if !title.isEmpty { return title }
        if !shell.isEmpty { return shell }
        return terminalStore.ready ? "远程命令行已就绪" : "正在启动远程终端…"
    }

    private var renderedOutput: String {
        if terminalStore.lines.isEmpty {
            return ""
        }
        return terminalStore.lines.joined(separator: "\n")
    }

    private var scrollToken: String {
        "\(terminalStore.lines.count):\(terminalStore.lines.last ?? "")"
    }

    var body: some View {
        VStack(spacing: 0) {
            headerBar
            statusBanners
            terminalCanvas
            softKeyStrip
            commandBar
        }
        .background(p.stageBlack.ignoresSafeArea())
        .onAppear {
            AppOrientationController.shared.resetToDefault()
        }
    }

    private var headerBar: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 6) {
                Circle()
                    .fill(terminalStore.exited ? p.warning : (terminalStore.ready ? p.success : p.stageAccent))
                    .frame(width: 8, height: 8)

                Text(state.targetName)
                    .font(.system(size: 15, weight: .bold))
                    .foregroundStyle(p.stageText)
                    .lineLimit(1)

                badge(text: "CLI", fg: p.stageAccent, bg: p.stageAccent.opacity(0.18))
                let rtt = telemetry.rttMs.map { " \($0)ms" } ?? ""
                badge(text: "\(telemetry.pathLabel)\(rtt)", fg: p.stageText, bg: p.stageRaised)

                Spacer(minLength: 4)

                headerButton(icon: "power", label: "断开", tint: p.stageDanger, danger: true) {
                    onDisconnect()
                }
            }

            HStack(spacing: 6) {
                Text(subtitleText)
                    .font(.system(size: 12, design: .monospaced))
                    .foregroundStyle(p.stageMuted)
                    .lineLimit(1)

                Spacer(minLength: 4)

                headerButton(
                    icon: copiedFeedback ? "checkmark" : "doc.on.doc",
                    label: copiedFeedback ? "已复制" : "复制",
                    tint: copiedFeedback ? p.success : p.stageText
                ) {
                    copyOutput()
                }

                headerButton(icon: "trash", label: "清空", tint: p.stageText) {
                    engine.clearTerminal()
                }

                if terminalStore.exited {
                    headerButton(icon: "arrow.clockwise", label: "重启", tint: p.stageAccent) {
                        engine.restartTerminal()
                    }
                }
            }
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 10)
        .background(p.stageSurface)
        .overlay(alignment: .bottom) {
            Rectangle().fill(p.stageBorder).frame(height: 1)
        }
    }

    @ViewBuilder
    private var statusBanners: some View {
        if let err = terminalStore.error, !err.isEmpty {
            bannerRow(
                icon: "exclamationmark.triangle.fill",
                text: err,
                fg: p.stageDanger,
                bg: p.dangerSoft.opacity(0.45),
                actionTitle: "重试",
                action: { engine.restartTerminal() }
            )
        } else if terminalStore.exited {
            let code = terminalStore.exitCode ?? 0
            bannerRow(
                icon: "terminal",
                text: "终端进程已退出（退出码 \(code)）",
                fg: p.warning,
                bg: p.warningSoft.opacity(0.4),
                actionTitle: "重启终端",
                action: { engine.restartTerminal() }
            )
        } else if let warning = state.warning, !warning.isEmpty {
            bannerRow(
                icon: "exclamationmark.circle",
                text: warning,
                fg: p.warning,
                bg: p.warningSoft.opacity(0.35),
                actionTitle: nil,
                action: nil
            )
        }
    }

    private var terminalCanvas: some View {
        ScrollViewReader { proxy in
            ScrollView([.vertical, .horizontal], showsIndicators: true) {
                VStack(alignment: .leading, spacing: 0) {
                    if renderedOutput.isEmpty {
                        Text(terminalStore.ready ? "终端已连接，输入命令开始操作。" : "正在等待远程主机终端输出…")
                            .font(.system(size: 13, design: .monospaced))
                            .foregroundStyle(p.stageMuted)
                            .padding(.vertical, 4)
                    } else {
                        Text(renderedOutput)
                            .font(.system(size: 13, design: .monospaced))
                            .foregroundStyle(p.stageText)
                            .lineSpacing(3)
                            .textSelection(.enabled)
                            .fixedSize(horizontal: true, vertical: true)
                    }
                    Color.clear
                        .frame(height: 1)
                        .id("legacy-terminal-bottom")
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(.horizontal, 12)
                .padding(.vertical, 10)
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
                proxy.scrollTo("legacy-terminal-bottom", anchor: .bottom)
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(p.stageBlack)
    }

    private var softKeyStrip: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 6) {
                ForEach(TerminalSoftKey.defaults) { key in
                    Button {
                        engine.sendTerminalText(key.sequence)
                    } label: {
                        Text(key.label)
                            .font(.system(size: 12, weight: .semibold, design: .monospaced))
                            .foregroundStyle(key.isDanger ? p.stageDanger : p.stageText)
                            .padding(.horizontal, 11)
                            .frame(minWidth: 42, minHeight: 34)
                            .background(p.stageRaised, in: RoundedRectangle(cornerRadius: 8, style: .continuous))
                            .overlay(
                                RoundedRectangle(cornerRadius: 8, style: .continuous)
                                    .stroke(key.isDanger ? p.stageDanger.opacity(0.45) : p.stageBorder, lineWidth: 1)
                            )
                    }
                    .buttonStyle(.plain)
                    .disabled(terminalStore.exited)
                }
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 7)
        }
        .background(p.stageSurface)
        .overlay(alignment: .top) {
            Rectangle().fill(p.stageBorder).frame(height: 1)
        }
    }

    private var commandBar: some View {
        HStack(spacing: 8) {
            Text("$")
                .font(.system(size: 14, weight: .bold, design: .monospaced))
                .foregroundStyle(p.stageAccent)

            TextField("输入命令后回车发送…", text: $commandText)
                .font(.system(size: 14, design: .monospaced))
                .foregroundStyle(p.stageText)
                .autocorrectionDisabled(true)
                .textInputAutocapitalization(.never)
                .submitLabel(.send)
                .focused($inputFocused)
                .disabled(terminalStore.exited)
                .onSubmit {
                    submitCommand()
                }
                .padding(.horizontal, 10)
                .frame(minHeight: 40)
                .background(p.stageBlack, in: RoundedRectangle(cornerRadius: 10, style: .continuous))
                .overlay(
                    RoundedRectangle(cornerRadius: 10, style: .continuous)
                        .stroke(inputFocused ? p.stageAccent : p.stageBorder, lineWidth: 1)
                )

            Button {
                submitCommand()
            } label: {
                Text("发送")
                    .font(.system(size: 13, weight: .bold))
                    .foregroundStyle(p.accentText)
                    .padding(.horizontal, 14)
                    .frame(minHeight: 40)
                    .background(p.stageAccent, in: RoundedRectangle(cornerRadius: 10, style: .continuous))
            }
            .buttonStyle(.plain)
            .disabled(terminalStore.exited)
            .opacity(terminalStore.exited ? 0.45 : 1.0)
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 8)
        .background(p.stageSurface)
        .overlay(alignment: .top) {
            Rectangle().fill(p.stageBorder).frame(height: 1)
        }
    }

    private func badge(text: String, fg: Color, bg: Color) -> some View {
        Text(text)
            .font(.system(size: 12, weight: .semibold, design: .monospaced))
            .foregroundStyle(fg)
            .padding(.horizontal, 7)
            .padding(.vertical, 2)
            .background(bg, in: Capsule())
    }

    private func headerButton(
        icon: String,
        label: String,
        tint: Color,
        danger: Bool = false,
        action: @escaping () -> Void
    ) -> some View {
        Button(action: action) {
            HStack(spacing: 4) {
                Image(systemName: icon)
                    .font(.system(size: 12, weight: .semibold))
                Text(label)
                    .font(.system(size: 12, weight: .semibold))
            }
            .foregroundStyle(tint)
            .padding(.horizontal, 8)
            .frame(minHeight: 34)
            .background(
                danger ? p.stageDanger.opacity(0.18) : p.stageRaised,
                in: RoundedRectangle(cornerRadius: 8, style: .continuous)
            )
            .overlay(
                RoundedRectangle(cornerRadius: 8, style: .continuous)
                    .stroke(danger ? p.stageDanger.opacity(0.4) : p.stageBorder, lineWidth: 1)
            )
        }
        .buttonStyle(.plain)
    }

    private func bannerRow(
        icon: String,
        text: String,
        fg: Color,
        bg: Color,
        actionTitle: String?,
        action: (() -> Void)?
    ) -> some View {
        HStack(spacing: 8) {
            Image(systemName: icon)
                .font(.system(size: 13, weight: .semibold))
                .foregroundStyle(fg)
            Text(text)
                .font(.system(size: 12, weight: .medium))
                .foregroundStyle(p.stageText)
                .lineLimit(2)
            Spacer(minLength: 4)
            if let actionTitle, let action {
                Button(action: action) {
                    Text(actionTitle)
                        .font(.system(size: 12, weight: .bold))
                        .foregroundStyle(fg)
                        .padding(.horizontal, 10)
                        .padding(.vertical, 5)
                        .background(p.stageRaised, in: Capsule())
                }
                .buttonStyle(.plain)
            }
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 8)
        .background(bg)
        .overlay(alignment: .bottom) {
            Rectangle().fill(p.stageBorder).frame(height: 1)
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
        let rows = max(TerminalPolicy.minRows, min(TerminalPolicy.maxRows, Int((size.height - 20) / 17.5)))
        engine.resizeTerminal(cols: cols, rows: rows)
    }
}
