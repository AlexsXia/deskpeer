import DeskPeerCore
import SwiftUI

struct SessionView: View {
    @Environment(\.deskPeerPalette) private var p
    @EnvironmentObject private var vm: AppViewModel
    let engine: WebRTCSessionEngine

    @State private var trackpadMode = true
    @State private var hudVisible = true
    @State private var keyboardOpen = false
    @State private var textBuffer = ""

    private var state: SessionUiState {
        vm.activeSessionState ?? engine.state
    }

    var body: some View {
        ZStack {
            p.stageBg.ignoresSafeArea()

            MetalVideoView(
                engine: engine,
                trackpadMode: trackpadMode,
                onThreeFingerDown: { withAnimation { hudVisible = false } },
                onThreeFingerUp: { withAnimation { hudVisible = true } }
            )
            .ignoresSafeArea()

            if state.phase != .connected {
                VStack(spacing: 12) {
                    if state.phase == .error || state.phase == .ended {
                        Image(systemName: "exclamationmark.triangle.fill")
                            .font(.largeTitle)
                            .foregroundStyle(state.phase == .error ? p.danger : p.warning)
                    } else {
                        ProgressView()
                            .tint(p.accent)
                    }
                    Text(state.targetName)
                        .font(.headline.bold())
                        .foregroundStyle(p.textPrimary)
                    Text(state.statusDetail)
                        .font(.caption)
                        .multilineTextAlignment(.center)
                        .foregroundStyle(p.textSecondary)
                    HStack(spacing: 12) {
                        if state.phase == .error && state.canRetryWithTurn {
                            Button("切换 TURN 重试") {
                                Task { await vm.retrySessionWithTurn() }
                            }
                            .padding(.horizontal, 18)
                            .padding(.vertical, 10)
                            .background(p.accent)
                            .foregroundStyle(p.accentText)
                            .clipShape(Capsule())
                        }
                        Button("退出会话") {
                            vm.disconnectSession()
                        }
                        .padding(.horizontal, 18)
                        .padding(.vertical, 10)
                        .background(p.dangerSoft)
                        .foregroundStyle(p.danger)
                        .clipShape(Capsule())
                    }
                }
                .padding(24)
                .background(p.surface.opacity(0.94))
                .clipShape(RoundedRectangle(cornerRadius: 18))
                .overlay(RoundedRectangle(cornerRadius: 18).stroke(p.border, lineWidth: 1))
                .padding()
            }

            // Floating HUD & Keyboard Toolbar
            VStack {
                if hudVisible {
                    HStack(spacing: 10) {
                        Circle()
                            .fill(state.phase == .connected ? p.success : p.warning)
                            .frame(width: 8, height: 8)
                        Text(state.targetName)
                            .font(.caption.bold())
                            .foregroundStyle(.white)
                            .lineLimit(1)
                        Text(state.pathLabel)
                            .font(.caption2.bold())
                            .padding(.horizontal, 7)
                            .padding(.vertical, 3)
                            .background(Color.white.opacity(0.14))
                            .foregroundStyle(.white)
                            .clipShape(Capsule())
                        Spacer()
                        Menu {
                            Button {
                                engine.selectCodec(.auto)
                            } label: {
                                if state.selectedCodecPreference == .auto {
                                    Label("自动 (AV1/VP9/VP8)", systemImage: "checkmark")
                                } else {
                                    Text("自动 (AV1/VP9/VP8)")
                                }
                            }
                            ForEach([VideoCodec.av1, .vp9, .vp8], id: \.rawValue) { codec in
                                Button {
                                    engine.selectCodec(codec)
                                } label: {
                                    if state.selectedCodecPreference == codec {
                                        Label(codec.hudLabel, systemImage: "checkmark")
                                    } else {
                                        Text(codec.hudLabel)
                                    }
                                }
                                .disabled(!state.negotiatedVideoCodecs.contains(codec))
                            }
                        } label: {
                            HStack(spacing: 4) {
                                Image(systemName: "film")
                                Text(state.videoCodec.hudLabel)
                            }
                            .font(.caption2.bold())
                            .padding(.horizontal, 8)
                            .padding(.vertical, 4)
                            .background(Color.white.opacity(0.14))
                            .foregroundStyle(.white)
                            .clipShape(Capsule())
                        }
                        if state.monitors.count > 1 {
                            Menu {
                                ForEach(state.monitors) { mon in
                                    Button(mon.name) {
                                        engine.switchMonitor(mon.id)
                                    }
                                }
                            } label: {
                                Label("切屏", systemImage: "display.2")
                                    .font(.caption.bold())
                                    .foregroundStyle(.white)
                            }
                        }
                        Button {
                            trackpadMode.toggle()
                        } label: {
                            Text(trackpadMode ? "触控板" : "直触")
                                .font(.caption2.bold())
                                .padding(.horizontal, 9)
                                .padding(.vertical, 5)
                                .background(p.accent)
                                .foregroundStyle(p.accentText)
                                .clipShape(Capsule())
                        }
                        Button {
                            withAnimation { keyboardOpen.toggle() }
                        } label: {
                            Image(systemName: "keyboard")
                                .padding(7)
                                .background(Color.white.opacity(0.14))
                                .foregroundStyle(.white)
                                .clipShape(Circle())
                        }
                        Button {
                            vm.disconnectSession()
                        } label: {
                            Image(systemName: "xmark")
                                .padding(7)
                                .background(p.danger.opacity(0.85))
                                .foregroundStyle(.white)
                                .clipShape(Circle())
                        }
                    }
                    .padding(.horizontal, 14)
                    .padding(.vertical, 9)
                    .background(.ultraThinMaterial)
                    .clipShape(Capsule())
                    .padding(.horizontal, 12)
                    .padding(.top, 8)

                    if let warning = state.warning, !warning.isEmpty {
                        Text(warning)
                            .font(.caption2.bold())
                            .padding(.horizontal, 10)
                            .padding(.vertical, 5)
                            .background(p.warningSoft)
                            .foregroundStyle(p.warning)
                            .clipShape(Capsule())
                            .padding(.top, 4)
                    }
                }

                Spacer()

                if keyboardOpen {
                    VStack(spacing: 8) {
                        ScrollView(.horizontal, showsIndicators: false) {
                            HStack(spacing: 6) {
                                ForEach(InputMappings.shortcuts) { sc in
                                    Button(sc.label) {
                                        for m in sc.modifiers {
                                            engine.sendInput(InputEvent(type: "key", action: "down", key: m))
                                        }
                                        engine.sendInput(InputEvent(type: "key", action: "down", key: sc.key))
                                        engine.sendInput(InputEvent(type: "key", action: "up", key: sc.key))
                                        for m in sc.modifiers.reversed() {
                                            engine.sendInput(InputEvent(type: "key", action: "up", key: m))
                                        }
                                    }
                                    .font(.caption2.bold())
                                    .padding(.horizontal, 10)
                                    .padding(.vertical, 6)
                                    .background(p.surfaceAlt)
                                    .foregroundStyle(p.textPrimary)
                                    .clipShape(RoundedRectangle(cornerRadius: 7))
                                }
                            }
                        }
                        HStack(spacing: 8) {
                            TextField("输入文本发送至远端…", text: $textBuffer)
                                .textInputAutocapitalization(.never)
                                .autocorrectionDisabled()
                                .padding(9)
                                .background(p.surfaceAlt)
                                .foregroundStyle(p.textPrimary)
                                .clipShape(RoundedRectangle(cornerRadius: 8))
                            Button("发送") {
                                let payload = textBuffer
                                textBuffer = ""
                                if !payload.isEmpty {
                                    engine.sendInput(InputEvent(type: "text", text: payload))
                                }
                            }
                            .font(.caption.bold())
                            .padding(.horizontal, 14)
                            .padding(.vertical, 9)
                            .background(p.accent)
                            .foregroundStyle(p.accentText)
                            .clipShape(RoundedRectangle(cornerRadius: 8))
                        }
                    }
                    .padding(12)
                    .background(p.surface.opacity(0.95))
                    .clipShape(RoundedRectangle(cornerRadius: 14))
                    .overlay(RoundedRectangle(cornerRadius: 14).stroke(p.border, lineWidth: 1))
                    .padding(.horizontal, 12)
                    .padding(.bottom, 10)
                }
            }
        }
    }
}
