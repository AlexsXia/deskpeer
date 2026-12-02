import SwiftUI
import UIKit
import DeskPeerCore

struct SessionView: View {
    let engine: WebRTCSessionEngine

    @EnvironmentObject private var vm: AppViewModel
    @Environment(\.deskPeerPalette) private var p
    @Environment(\.scenePhase) private var scenePhase

    @State private var trackpadMode = false
    @State private var controlsVisible = false
    @State private var keyboardOpen = false
    @State private var activeModifiers: Set<String> = []
    @State private var showMonitors = false
    @State private var showQuality = false
    @State private var showGestures = false
    @State private var showGripHint = true

    @State private var dockOnRight = true
    @State private var dockYFraction = 0.42
    @State private var dockIdle = false
    @State private var dockTouchSeq = 0

    var body: some View {
        let state = vm.activeSessionState ?? engine.state
        ZStack {
            p.stageBlack.ignoresSafeArea()

            if state.phase == .connected {
                connectedStage(state: state)
            } else {
                connectingStage(state: state)
            }
        }
        .preferredColorScheme(.dark)
        .statusBarHidden(state.phase == .connected && !controlsVisible)
        .onAppear {
            UIApplication.shared.isIdleTimerDisabled = true
        }
        .onDisappear {
            UIApplication.shared.isIdleTimerDisabled = false
        }
        .onChange(of: scenePhase) { newPhase in
            engine.setBackgrounded(newPhase != .active)
        }
        .task(id: state.phase == .connected) {
            guard state.phase == .connected, showGripHint else { return }
            try? await Task.sleep(nanoseconds: 5_500_000_000)
            if !Task.isCancelled {
                withAnimation(.easeOut(duration: 0.35)) {
                    showGripHint = false
                }
            }
        }
        .onChange(of: state.permissions.keyboard) { canType in
            if !canType {
                keyboardOpen = false
                activeModifiers.removeAll()
            }
        }
        .task(id: "\(dockTouchSeq)-\(controlsVisible)-\(keyboardOpen)-\(state.phase == .connected)") {
            guard state.phase == .connected, !controlsVisible, !keyboardOpen else {
                dockIdle = false
                return
            }
            dockIdle = false
            try? await Task.sleep(nanoseconds: 4_000_000_000)
            if !Task.isCancelled {
                withAnimation(.easeInOut(duration: 0.3)) {
                    dockIdle = true
                }
            }
        }
        .sheet(isPresented: $showMonitors) {
            MonitorSheet(
                monitors: state.monitors,
                selectedMonitor: state.selectedMonitor,
                onSelect: { id in
                    engine.switchMonitor(id)
                    showMonitors = false
                }
            )
            .environment(\.deskPeerPalette, p)
        }
        .sheet(isPresented: $showQuality) {
            QualitySheet(
                selectedCodec: state.selectedCodecPreference,
                activeCodec: state.videoCodec,
                negotiatedCodecs: state.negotiatedVideoCodecs,
                pathLabel: state.pathLabel,
                rttMs: state.rttMs,
                width: state.frameWidth,
                height: state.frameHeight,
                fps: state.fps,
                canRetryWithTurn: state.canRetryWithTurn,
                onSelectCodec: { codec in
                    engine.selectCodec(codec)
                },
                onRetryWithTurn: {
                    showQuality = false
                    keyboardOpen = false
                    Task { await vm.retrySessionWithTurn() }
                }
            )
            .environment(\.deskPeerPalette, p)
        }
        .sheet(isPresented: $showGestures) {
            GestureGuideSheet(
                trackpadMode: $trackpadMode,
                initialSensitivity: vm.trackpadSensitivity,
                hapticsEnabled: $vm.hapticFeedback,
                onSensitivityChange: { vm.setTrackpadSensitivity($0) },
                onHapticsChange: { vm.setHapticFeedback($0) }
            )
            .environment(\.deskPeerPalette, p)
        }
    }

    @ViewBuilder
    private func connectedStage(state: SessionUiState) -> some View {
        ZStack {
            MetalVideoView(
                engine: engine,
                trackpadMode: trackpadMode,
                remoteWidth: state.frameWidth,
                remoteHeight: state.frameHeight,
                canMouse: state.permissions.screen && state.permissions.mouse,
                sensitivity: vm.trackpadSensitivity,
                hapticEnabled: vm.hapticFeedback,
                onThreeFingerDown: {
                    triggerHaptic(.light)
                    bumpDockActivity()
                    withAnimation(.easeOut(duration: 0.2)) {
                        controlsVisible.toggle()
                    }
                },
                onThreeFingerUp: {
                    triggerHaptic(.light)
                    bumpDockActivity()
                    if state.permissions.keyboard {
                        keyboardOpen.toggle()
                    } else {
                        withAnimation(.easeOut(duration: 0.2)) {
                            controlsVisible.toggle()
                        }
                    }
                }
            )
            .ignoresSafeArea()

            if state.permissions.keyboard {
                SystemImeBridgeField(
                    isFocused: $keyboardOpen,
                    onCommitText: { text in
                        commitTypedText(text)
                    },
                    onSpecialKey: { key in
                        sendRemoteKeyWithModifiers(key)
                    }
                )
                .frame(width: 1, height: 1)
            }

            if !state.videoFrameSeen {
                waitingForFramePill(state: state)
            }

            VStack(spacing: 10) {
                if controlsVisible {
                    SessionTopHud(
                        state: state,
                        onCollapse: {
                            withAnimation(.easeOut(duration: 0.2)) {
                                controlsVisible = false
                            }
                        },
                        onDisconnect: {
                            keyboardOpen = false
                            vm.disconnectSession()
                        }
                    )
                    .transition(.move(edge: .top).combined(with: .opacity))
                } else {
                    if let warning = state.warning, !warning.isEmpty {
                        collapsedWarningPill(message: warning)
                    } else if showGripHint {
                        gripHintPill
                            .transition(.opacity)
                    }
                }

                Spacer()

                if keyboardOpen && state.permissions.keyboard {
                    InlineKeyboardAccessoryBar(
                        targetPlatform: state.targetPlatform,
                        activeModifiers: $activeModifiers,
                        onKey: { key in
                            triggerHaptic(.light)
                            sendRemoteKeyWithModifiers(key)
                        },
                        onDismiss: {
                            keyboardOpen = false
                            activeModifiers.removeAll()
                        }
                    )
                    .transition(.move(edge: .bottom).combined(with: .opacity))
                } else if controlsVisible {
                    SessionToolRail(
                        state: state,
                        trackpadMode: trackpadMode,
                        keyboardOpen: keyboardOpen,
                        onToggleTrackpad: {
                            triggerHaptic(.medium)
                            trackpadMode.toggle()
                        },
                        onToggleKeyboard: {
                            guard state.permissions.keyboard else { return }
                            triggerHaptic(.light)
                            keyboardOpen.toggle()
                        },
                        onLeftClick: {
                            guard state.permissions.mouse else { return }
                            triggerHaptic(.light)
                            engine.clickLast(button: "left")
                        },
                        onRightClick: {
                            guard state.permissions.mouse else { return }
                            triggerHaptic(.medium)
                            engine.clickLast(button: "right")
                        },
                        onScrollUp: {
                            guard state.permissions.mouse else { return }
                            engine.wheelLast(delta: 120)
                        },
                        onScrollDown: {
                            guard state.permissions.mouse else { return }
                            engine.wheelLast(delta: -120)
                        },
                        onShortcut: { shortcut in
                            guard state.permissions.keyboard else { return }
                            triggerHaptic(.light)
                            sendShortcut(shortcut)
                        },
                        onOpenMonitors: { showMonitors = true },
                        onOpenQuality: { showQuality = true },
                        onOpenGestures: { showGestures = true },
                        onDisconnect: {
                            keyboardOpen = false
                            vm.disconnectSession()
                        }
                    )
                    .transition(.move(edge: .bottom).combined(with: .opacity))
                }
            }
            .padding(.horizontal, 12)
            .padding(.top, 8)
            .padding(.bottom, 10)

            SessionFloatingDockLayer(
                dockOnRight: $dockOnRight,
                dockYFraction: $dockYFraction,
                controlsVisible: controlsVisible,
                keyboardOpen: keyboardOpen,
                canKeyboard: state.permissions.keyboard,
                idle: dockIdle,
                onToggleControls: {
                    triggerHaptic(.light)
                    bumpDockActivity()
                    withAnimation(.spring(response: 0.28, dampingFraction: 0.85)) {
                        controlsVisible.toggle()
                    }
                },
                onToggleKeyboard: {
                    guard state.permissions.keyboard else { return }
                    triggerHaptic(.light)
                    bumpDockActivity()
                    withAnimation(.easeOut(duration: 0.2)) {
                        keyboardOpen.toggle()
                    }
                },
                onInteract: {
                    bumpDockActivity()
                }
            )
        }
    }

    @ViewBuilder
    private func connectingStage(state: SessionUiState) -> some View {
        let isTerminal = (state.phase == .error || state.phase == .ended)
        VStack(spacing: 20) {
            Spacer()

            VStack(spacing: 16) {
                HStack(spacing: 12) {
                    Circle()
                        .fill(statusColor(for: state.phase))
                        .frame(width: 10, height: 10)

                    VStack(alignment: .leading, spacing: 3) {
                        Text(state.targetName.isEmpty ? "远程桌面会话" : state.targetName)
                            .font(.headline.weight(.semibold))
                            .foregroundColor(p.stageText)
                            .lineLimit(1)
                        Text(state.statusDetail.isEmpty ? phaseSubtitle(state: state) : state.statusDetail)
                            .font(.subheadline)
                            .foregroundColor(p.stageMuted)
                            .fixedSize(horizontal: false, vertical: true)
                    }

                    Spacer()

                    StatusPill(
                        text: state.pathLabel.isEmpty ? "P2P" : state.pathLabel,
                        color: state.pathLabel.uppercased().contains("TURN") ? p.stageAccent : p.stageText
                    )
                }

                if !isTerminal {
                    ProgressView()
                        .tint(p.stageAccent)
                        .frame(maxWidth: .infinity, alignment: .leading)
                }

                if let err = state.error, !err.isEmpty {
                    Text(err)
                        .font(.footnote)
                        .foregroundColor(p.stageDanger)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .padding(12)
                        .background(
                            RoundedRectangle(cornerRadius: 12, style: .continuous)
                                .fill(p.stageDanger.opacity(0.12))
                        )
                }

                HStack(spacing: 10) {
                    if isTerminal && state.canRetryWithTurn {
                        Button {
                            keyboardOpen = false
                            Task { await vm.retrySessionWithTurn() }
                        } label: {
                            HStack(spacing: 6) {
                                Image(systemName: "arrow.triangle.2.circlepath")
                                Text("使用 TURN 中继重试")
                            }
                            .font(.subheadline.weight(.semibold))
                            .foregroundColor(p.stageBlack)
                            .frame(maxWidth: .infinity, minHeight: 46)
                            .background(
                                RoundedRectangle(cornerRadius: 12, style: .continuous)
                                    .fill(p.stageAccent)
                            )
                        }
                        .buttonStyle(.plain)
                    }

                    Button {
                        keyboardOpen = false
                        vm.disconnectSession()
                    } label: {
                        Text(isTerminal ? "返回设备列表" : "取消连接")
                            .font(.subheadline.weight(.medium))
                            .foregroundColor(p.stageText)
                            .frame(maxWidth: .infinity, minHeight: 46)
                            .background(
                                RoundedRectangle(cornerRadius: 12, style: .continuous)
                                    .fill(p.stageRaised)
                                    .overlay(
                                        RoundedRectangle(cornerRadius: 12, style: .continuous)
                                            .stroke(p.stageBorder, lineWidth: 1)
                                    )
                            )
                    }
                    .buttonStyle(.plain)
                }
            }
            .padding(20)
            .background(
                RoundedRectangle(cornerRadius: 20, style: .continuous)
                    .fill(p.stageSurface)
                    .overlay(
                        RoundedRectangle(cornerRadius: 20, style: .continuous)
                            .stroke(p.stageBorder, lineWidth: 1)
                    )
            )
            .padding(.horizontal, 20)
            .frame(maxWidth: 460)

            Spacer()
        }
    }

    private func waitingForFramePill(state: SessionUiState) -> some View {
        HStack(spacing: 10) {
            ProgressView()
                .controlSize(.small)
                .tint(p.stageAccent)
            Text("已建立安全通道，正在等待 \(state.targetName) 首帧画面...")
                .font(.caption.weight(.medium))
                .foregroundColor(p.stageText)
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 9)
        .background(
            Capsule()
                .fill(p.stageSurface.opacity(0.92))
                .overlay(Capsule().stroke(p.stageBorder, lineWidth: 1))
        )
        .allowsHitTesting(false)
    }

    private var gripHintPill: some View {
        HStack(spacing: 6) {
            Image(systemName: "hand.tap")
                .font(.caption.weight(.semibold))
                .foregroundColor(p.stageAccent)
            Text("点右侧悬浮球展开控制栏，点键盘图标直接打字 · 三指手势同样可用")
                .font(.caption2.weight(.medium))
                .foregroundColor(p.stageText)
                .lineLimit(2)
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 7)
        .background(
            Capsule()
                .fill(p.stageSurface.opacity(0.9))
                .overlay(Capsule().stroke(p.stageBorder, lineWidth: 1))
        )
        .allowsHitTesting(false)
    }

    private func collapsedWarningPill(message: String) -> some View {
        HStack(spacing: 6) {
            Image(systemName: "exclamationmark.triangle.fill")
                .font(.caption)
                .foregroundColor(p.stageDanger)
            Text(message)
                .font(.caption2.weight(.medium))
                .foregroundColor(p.stageText)
                .lineLimit(1)
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 6)
        .background(
            Capsule()
                .fill(p.stageSurface.opacity(0.92))
                .overlay(Capsule().stroke(p.stageDanger.opacity(0.45), lineWidth: 1))
        )
        .allowsHitTesting(false)
    }

    private func bumpDockActivity() {
        dockIdle = false
        dockTouchSeq += 1
    }

    private func triggerHaptic(_ style: UIImpactFeedbackGenerator.FeedbackStyle) {
        guard vm.hapticFeedback else { return }
        UIImpactFeedbackGenerator(style: style).impactOccurred()
    }

    private func commitTypedText(_ text: String) {
        let state = vm.activeSessionState ?? engine.state
        guard state.permissions.keyboard else { return }
        if activeModifiers.isEmpty {
            for action in TextInputHelper.splitCommitEvents(text) {
                switch action {
                case .text(let chunk):
                    engine.sendInput(InputEvent(type: "text", text: chunk))
                case .enter:
                    engine.sendInput(InputEvent(type: "key", action: "down", key: "enter"))
                    engine.sendInput(InputEvent(type: "key", action: "up", key: "enter"))
                }
            }
            return
        }
        let mods = activeModifiers.sorted()
        for mod in mods {
            engine.sendInput(InputEvent(type: "key", action: "down", key: mod))
        }
        if text.count == 1, let scalar = text.unicodeScalars.first, scalar.isASCII {
            let keyName: String
            switch scalar {
            case " ":
                keyName = "space"
            case "\n", "\r":
                keyName = "enter"
            case "\t":
                keyName = "tab"
            default:
                keyName = String(scalar).lowercased()
            }
            engine.sendInput(InputEvent(type: "key", action: "down", key: keyName))
            engine.sendInput(InputEvent(type: "key", action: "up", key: keyName))
        } else {
            for action in TextInputHelper.splitCommitEvents(text) {
                switch action {
                case .text(let chunk):
                    engine.sendInput(InputEvent(type: "text", text: chunk))
                case .enter:
                    engine.sendInput(InputEvent(type: "key", action: "down", key: "enter"))
                    engine.sendInput(InputEvent(type: "key", action: "up", key: "enter"))
                }
            }
        }
        for mod in mods.reversed() {
            engine.sendInput(InputEvent(type: "key", action: "up", key: mod))
        }
        activeModifiers.removeAll()
    }

    private func sendRemoteKeyWithModifiers(_ key: String) {
        let state = vm.activeSessionState ?? engine.state
        guard state.permissions.keyboard else { return }
        let mods = activeModifiers.sorted()
        for mod in mods {
            engine.sendInput(InputEvent(type: "key", action: "down", key: mod))
        }
        engine.sendInput(InputEvent(type: "key", action: "down", key: key))
        engine.sendInput(InputEvent(type: "key", action: "up", key: key))
        for mod in mods.reversed() {
            engine.sendInput(InputEvent(type: "key", action: "up", key: mod))
        }
        if !mods.isEmpty {
            activeModifiers.removeAll()
        }
    }

    private func sendShortcut(_ shortcut: InputMappings.Shortcut) {
        for mod in shortcut.modifiers {
            engine.sendInput(InputEvent(type: "key", action: "down", key: mod))
        }
        engine.sendInput(InputEvent(type: "key", action: "down", key: shortcut.key))
        engine.sendInput(InputEvent(type: "key", action: "up", key: shortcut.key))
        for mod in shortcut.modifiers.reversed() {
            engine.sendInput(InputEvent(type: "key", action: "up", key: mod))
        }
    }

    private func statusColor(for phase: SessionPhase) -> Color {
        switch phase {
        case .connected:
            return p.stageAccent
        case .connecting, .waitingApproval, .negotiating:
            return .orange
        case .error, .ended:
            return p.stageDanger
        }
    }

    private func phaseSubtitle(state: SessionUiState) -> String {
        switch state.phase {
        case .connecting: return "正在协商 ICE / WebRTC 媒体通道..."
        case .waitingApproval: return "正在进行零信任设备鉴权..."
        case .negotiating: return "正在建立端到端安全媒体流..."
        case .connected: return "实时远控已就绪"
        case .ended: return "远程会话已结束"
        case .error: return "未能完成远程连接"
        }
    }
}

// MARK: - UU Remote-style Floating Dock Layer

private struct SessionFloatingDockLayer: View {
    @Binding var dockOnRight: Bool
    @Binding var dockYFraction: Double
    let controlsVisible: Bool
    let keyboardOpen: Bool
    let canKeyboard: Bool
    let idle: Bool
    let onToggleControls: () -> Void
    let onToggleKeyboard: () -> Void
    let onInteract: () -> Void

    @Environment(\.deskPeerPalette) private var p

    @State private var dragStartOffset: FloatingDockMath.DockOffset?
    @State private var activeDragOffset: FloatingDockMath.DockOffset?

    private let margin: Double = 10

    var body: some View {
        let dockWidth: Double = 46
        let dockHeight: Double = canKeyboard ? 94 : 50

        GeometryReader { proxy in
            let cw = Double(proxy.size.width)
            let ch = Double(proxy.size.height)

            let anchor = FloatingDockMath.DockAnchor(onRightEdge: dockOnRight, yFraction: dockYFraction)
            let snapped = FloatingDockMath.anchorToOffset(
                anchor: anchor,
                containerWidth: cw,
                containerHeight: ch,
                dockWidth: dockWidth,
                dockHeight: dockHeight,
                insetLeft: 0,
                insetTop: 0,
                insetRight: 0,
                insetBottom: 0,
                margin: margin
            )
            let current = activeDragOffset ?? snapped

            VStack(spacing: 0) {
                Image(systemName: "ellipsis")
                    .font(.system(size: 10, weight: .bold))
                    .foregroundColor(p.stageMuted)
                    .frame(height: 12)

                Button(action: onToggleControls) {
                    Image(systemName: controlsVisible ? "xmark" : "slider.horizontal.3")
                        .font(.system(size: 16, weight: .semibold))
                        .foregroundColor(controlsVisible ? p.stageAccent : p.stageText)
                        .frame(width: 44, height: 34)
                }
                .buttonStyle(.plain)

                if canKeyboard {
                    Rectangle()
                        .fill(p.stageBorder)
                        .frame(width: 24, height: 1)

                    Button(action: onToggleKeyboard) {
                        Image(systemName: keyboardOpen ? "keyboard.chevron.compact.down" : "keyboard")
                            .font(.system(size: 15, weight: .semibold))
                            .foregroundColor(keyboardOpen ? p.stageAccent : p.stageText)
                            .frame(width: 44, height: 38)
                    }
                    .buttonStyle(.plain)
                }
            }
            .padding(.vertical, 4)
            .frame(width: CGFloat(dockWidth))
            .background(
                Capsule()
                    .fill(p.stageSurface.opacity(0.92))
                    .overlay(Capsule().stroke(p.stageBorder, lineWidth: 1))
                    .shadow(color: Color.black.opacity(0.45), radius: 8, y: 4)
            )
            .opacity(idle && activeDragOffset == nil ? 0.72 : 1.0)
            .offset(x: CGFloat(current.x), y: CGFloat(current.y))
            .gesture(
                DragGesture(minimumDistance: 5, coordinateSpace: .named("floatingDockStage"))
                    .onChanged { value in
                        onInteract()
                        let base = dragStartOffset ?? snapped
                        if dragStartOffset == nil {
                            dragStartOffset = snapped
                        }
                        activeDragOffset = FloatingDockMath.clampOffset(
                            x: base.x + Double(value.translation.width),
                            y: base.y + Double(value.translation.height),
                            containerWidth: cw,
                            containerHeight: ch,
                            dockWidth: dockWidth,
                            dockHeight: dockHeight,
                            insetLeft: 0,
                            insetTop: 0,
                            insetRight: 0,
                            insetBottom: 0,
                            margin: margin
                        )
                    }
                    .onEnded { value in
                        let base = dragStartOffset ?? snapped
                        let newAnchor = FloatingDockMath.snapToEdge(
                            x: base.x + Double(value.translation.width),
                            y: base.y + Double(value.translation.height),
                            containerWidth: cw,
                            containerHeight: ch,
                            dockWidth: dockWidth,
                            dockHeight: dockHeight,
                            insetLeft: 0,
                            insetTop: 0,
                            insetRight: 0,
                            insetBottom: 0,
                            margin: margin
                        )
                        withAnimation(.spring(response: 0.26, dampingFraction: 0.82)) {
                            dockOnRight = newAnchor.onRightEdge
                            dockYFraction = newAnchor.yFraction
                            dragStartOffset = nil
                            activeDragOffset = nil
                        }
                    }
            )
        }
        .coordinateSpace(name: "floatingDockStage")
    }
}

// MARK: - Top HUD

private struct SessionTopHud: View {
    let state: SessionUiState
    let onCollapse: () -> Void
    let onDisconnect: () -> Void

    @Environment(\.deskPeerPalette) private var p

    var body: some View {
        HStack(spacing: 10) {
            Circle()
                .fill(p.stageAccent)
                .frame(width: 8, height: 8)

            VStack(alignment: .leading, spacing: 2) {
                Text(state.targetName.isEmpty ? "远程桌面" : state.targetName)
                    .font(.subheadline.weight(.semibold))
                    .foregroundColor(p.stageText)
                    .lineLimit(1)

                Text(metricsSummary)
                    .font(.caption2.monospacedDigit())
                    .foregroundColor(p.stageMuted)
                    .lineLimit(1)
            }

            Spacer(minLength: 4)

            if !state.permissions.mouse && !state.permissions.keyboard {
                Text("仅查看")
                    .font(.caption2.weight(.semibold))
                    .foregroundColor(p.stageAccent)
                    .padding(.horizontal, 8)
                    .padding(.vertical, 4)
                    .background(
                        Capsule().fill(p.stageAccent.opacity(0.15))
                    )
            }

            Text(transportLabel)
                .font(.caption2.weight(.semibold))
                .foregroundColor(state.pathLabel.uppercased().contains("TURN") ? p.stageAccent : p.stageText)
                .padding(.horizontal, 8)
                .padding(.vertical, 4)
                .background(
                    Capsule()
                        .fill(p.stageRaised)
                        .overlay(Capsule().stroke(p.stageBorder, lineWidth: 1))
                )

            Button(action: onCollapse) {
                Image(systemName: "chevron.up")
                    .font(.caption.weight(.bold))
                    .foregroundColor(p.stageMuted)
                    .frame(width: 30, height: 30)
                    .background(Circle().fill(p.stageRaised))
            }
            .buttonStyle(.plain)

            Button(action: onDisconnect) {
                Image(systemName: "power")
                    .font(.caption.weight(.bold))
                    .foregroundColor(.white)
                    .frame(width: 32, height: 32)
                    .background(Circle().fill(p.stageDanger))
            }
            .buttonStyle(.plain)
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 10)
        .background(
            RoundedRectangle(cornerRadius: 18, style: .continuous)
                .fill(p.stageSurface.opacity(0.95))
                .overlay(
                    RoundedRectangle(cornerRadius: 18, style: .continuous)
                        .stroke(p.stageBorder, lineWidth: 1)
                )
                .shadow(color: Color.black.opacity(0.35), radius: 10, y: 4)
        )
    }

    private var transportLabel: String {
        state.pathLabel.isEmpty ? "P2P" : state.pathLabel.uppercased()
    }

    private var metricsSummary: String {
        if !state.videoFrameSeen {
            return "正在准备安全会话"
        }
        let codec = state.videoCodec.hudLabel
        let fpsText = state.fps.map { "\($0) FPS" } ?? "-- FPS"
        let resText: String
        if let w = state.frameWidth, let h = state.frameHeight, w > 0, h > 0 {
            resText = "\(w)×\(h)"
        } else {
            resText = "--"
        }
        let rttText = state.rttMs.map { " · \($0)ms" } ?? ""
        return "\(codec) · \(fpsText) · \(resText)\(rttText)"
    }
}

// MARK: - Bottom Tool Rail

private struct SessionToolRail: View {
    let state: SessionUiState
    let trackpadMode: Bool
    let keyboardOpen: Bool
    let onToggleTrackpad: () -> Void
    let onToggleKeyboard: () -> Void
    let onLeftClick: () -> Void
    let onRightClick: () -> Void
    let onScrollUp: () -> Void
    let onScrollDown: () -> Void
    let onShortcut: (InputMappings.Shortcut) -> Void
    let onOpenMonitors: () -> Void
    let onOpenQuality: () -> Void
    let onOpenGestures: () -> Void
    let onDisconnect: () -> Void

    @Environment(\.deskPeerPalette) private var p

    var body: some View {
        VStack(spacing: 8) {
            if state.permissions.keyboard {
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 8) {
                        ForEach(InputMappings.shortcuts(forPlatform: state.targetPlatform)) { item in
                            Button {
                                onShortcut(item)
                            } label: {
                                Text(item.label)
                                    .font(.caption.weight(.medium))
                                    .foregroundColor(p.stageText)
                                    .padding(.horizontal, 11)
                                    .padding(.vertical, 6)
                                    .background(
                                        Capsule()
                                            .fill(p.stageRaised)
                                            .overlay(Capsule().stroke(p.stageBorder, lineWidth: 1))
                                    )
                            }
                            .buttonStyle(.plain)
                        }
                    }
                    .padding(.horizontal, 2)
                }
            }

            ScrollView(.horizontal, showsIndicators: false) {
                HStack(spacing: 8) {
                    toolTile(
                        title: trackpadMode ? "触控板" : "直触",
                        icon: trackpadMode ? "rectangle.and.hand.point.up.left" : "hand.point.up.left",
                        active: trackpadMode,
                        disabled: !state.permissions.mouse,
                        action: onToggleTrackpad
                    )
                    toolTile(
                        title: "键盘",
                        icon: "keyboard",
                        active: keyboardOpen,
                        disabled: !state.permissions.keyboard,
                        action: onToggleKeyboard
                    )
                    toolTile(
                        title: "左键",
                        icon: "computermouse",
                        active: false,
                        disabled: !state.permissions.mouse,
                        action: onLeftClick
                    )
                    toolTile(
                        title: "右键",
                        icon: "contextualmenu.and.cursorarrow",
                        active: false,
                        disabled: !state.permissions.mouse,
                        action: onRightClick
                    )
                    toolTile(
                        title: "上滑",
                        icon: "arrow.up.circle",
                        active: false,
                        disabled: !state.permissions.mouse,
                        action: onScrollUp
                    )
                    toolTile(
                        title: "下滑",
                        icon: "arrow.down.circle",
                        active: false,
                        disabled: !state.permissions.mouse,
                        action: onScrollDown
                    )
                    toolTile(
                        title: "多屏",
                        icon: "display.2",
                        active: false,
                        disabled: false,
                        action: onOpenMonitors
                    )
                    toolTile(
                        title: "画质",
                        icon: "sparkles.tv",
                        active: false,
                        disabled: false,
                        action: onOpenQuality
                    )
                    toolTile(
                        title: "手势",
                        icon: "hand.draw",
                        active: false,
                        disabled: false,
                        action: onOpenGestures
                    )
                    toolTile(
                        title: "断开",
                        icon: "xmark.circle",
                        active: false,
                        disabled: false,
                        danger: true,
                        action: onDisconnect
                    )
                }
            }
        }
        .padding(10)
        .background(
            RoundedRectangle(cornerRadius: 18, style: .continuous)
                .fill(p.stageSurface.opacity(0.95))
                .overlay(
                    RoundedRectangle(cornerRadius: 18, style: .continuous)
                        .stroke(p.stageBorder, lineWidth: 1)
                )
                .shadow(color: Color.black.opacity(0.35), radius: 10, y: 4)
        )
    }

    private func toolTile(
        title: String,
        icon: String,
        active: Bool,
        disabled: Bool,
        danger: Bool = false,
        action: @escaping () -> Void
    ) -> some View {
        Button(action: action) {
            VStack(spacing: 4) {
                Image(systemName: icon)
                    .font(.system(size: 16, weight: .semibold))
                Text(title)
                    .font(.system(size: 11, weight: .medium))
            }
            .foregroundColor(
                danger ? p.stageDanger :
                    (active ? p.stageBlack : p.stageText)
            )
            .frame(width: 60, height: 52)
            .background(
                RoundedRectangle(cornerRadius: 12, style: .continuous)
                    .fill(
                        danger ? p.stageDanger.opacity(0.14) :
                            (active ? p.stageAccent : p.stageRaised)
                    )
                    .overlay(
                        RoundedRectangle(cornerRadius: 12, style: .continuous)
                            .stroke(active ? p.stageAccent : p.stageBorder, lineWidth: 1)
                    )
            )
        }
        .buttonStyle(.plain)
        .disabled(disabled)
        .opacity(disabled ? 0.42 : 1)
    }
}

// MARK: - Inline OS IME Accessory Strip

private struct InlineKeyboardAccessoryBar: View {
    let targetPlatform: String
    @Binding var activeModifiers: Set<String>
    let onKey: (String) -> Void
    let onDismiss: () -> Void

    @Environment(\.deskPeerPalette) private var p

    var body: some View {
        HStack(spacing: 6) {
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(spacing: 6) {
                    ForEach(InputMappings.modifiers(forPlatform: targetPlatform), id: \.wire) { mod in
                        let selected = activeModifiers.contains(mod.wire)
                        Button {
                            if selected {
                                activeModifiers.remove(mod.wire)
                            } else {
                                activeModifiers.insert(mod.wire)
                            }
                        } label: {
                            Text(mod.label)
                                .font(.caption.weight(.semibold))
                                .foregroundColor(selected ? p.stageBlack : p.stageText)
                                .padding(.horizontal, 10)
                                .padding(.vertical, 6)
                                .background(
                                    RoundedRectangle(cornerRadius: 9, style: .continuous)
                                        .fill(selected ? p.stageAccent : p.stageRaised)
                                        .overlay(
                                            RoundedRectangle(cornerRadius: 9, style: .continuous)
                                                .stroke(selected ? p.stageAccent : p.stageBorder, lineWidth: 1)
                                        )
                                )
                        }
                        .buttonStyle(.plain)
                    }

                    ForEach(InputMappings.specialKeys, id: \.wire) { item in
                        Button {
                            onKey(item.wire)
                        } label: {
                            Text(item.label)
                                .font(.caption.weight(.medium))
                                .foregroundColor(p.stageText)
                                .padding(.horizontal, 10)
                                .padding(.vertical, 6)
                                .background(
                                    RoundedRectangle(cornerRadius: 9, style: .continuous)
                                        .fill(p.stageRaised)
                                        .overlay(
                                            RoundedRectangle(cornerRadius: 9, style: .continuous)
                                                .stroke(p.stageBorder, lineWidth: 1)
                                        )
                                )
                        }
                        .buttonStyle(.plain)
                    }
                }
            }

            Button(action: onDismiss) {
                Text("收起")
                    .font(.caption.weight(.semibold))
                    .foregroundColor(p.stageAccent)
                    .padding(.horizontal, 10)
                    .padding(.vertical, 6)
                    .background(
                        RoundedRectangle(cornerRadius: 9, style: .continuous)
                            .fill(p.stageRaised)
                            .overlay(
                                RoundedRectangle(cornerRadius: 9, style: .continuous)
                                    .stroke(p.stageBorder, lineWidth: 1)
                            )
                    )
            }
            .buttonStyle(.plain)
        }
        .padding(.horizontal, 8)
        .padding(.vertical, 7)
        .background(
            RoundedRectangle(cornerRadius: 14, style: .continuous)
                .fill(p.stageSurface.opacity(0.96))
                .overlay(
                    RoundedRectangle(cornerRadius: 14, style: .continuous)
                        .stroke(p.stageBorder, lineWidth: 1)
                )
        )
    }
}

// MARK: - Modal Sheets (Monitor / Quality / Gesture)

private struct MonitorSheet: View {
    let monitors: [MonitorInfo]
    let selectedMonitor: Int?
    let onSelect: (Int) -> Void

    @Environment(\.deskPeerPalette) private var p
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            ZStack {
                p.stageBlack.ignoresSafeArea()
                ScrollView {
                    VStack(spacing: 10) {
                        if monitors.isEmpty {
                            Text("被控端仅上报单显示器或尚未上报扩展屏列表。")
                                .font(.subheadline)
                                .foregroundColor(p.stageMuted)
                                .frame(maxWidth: .infinity, alignment: .leading)
                                .padding(16)
                                .background(
                                    RoundedRectangle(cornerRadius: 14, style: .continuous)
                                        .fill(p.stageSurface)
                                        .overlay(
                                            RoundedRectangle(cornerRadius: 14, style: .continuous)
                                                .stroke(p.stageBorder, lineWidth: 1)
                                        )
                                )
                        } else {
                            ForEach(monitors) { monitor in
                                let selected = (selectedMonitor ?? monitors.first(where: { $0.primary == true })?.id ?? monitors.first?.id) == monitor.id
                                Button {
                                    onSelect(monitor.id)
                                } label: {
                                    HStack(spacing: 12) {
                                        Image(systemName: "display")
                                            .foregroundColor(selected ? p.stageAccent : p.stageMuted)
                                        VStack(alignment: .leading, spacing: 3) {
                                            Text(monitor.name.isEmpty ? "显示器 \(monitor.id)" : monitor.name)
                                                .font(.subheadline.weight(.semibold))
                                                .foregroundColor(p.stageText)
                                            Text("\(monitor.width)×\(monitor.height)" + (monitor.primary == true ? " · 主显示器" : ""))
                                                .font(.caption.monospacedDigit())
                                                .foregroundColor(p.stageMuted)
                                        }
                                        Spacer()
                                        if selected {
                                            Image(systemName: "checkmark.circle.fill")
                                                .foregroundColor(p.stageAccent)
                                        }
                                    }
                                    .padding(14)
                                    .background(
                                        RoundedRectangle(cornerRadius: 14, style: .continuous)
                                            .fill(p.stageSurface)
                                            .overlay(
                                                RoundedRectangle(cornerRadius: 14, style: .continuous)
                                                    .stroke(selected ? p.stageAccent : p.stageBorder, lineWidth: 1)
                                            )
                                    )
                                }
                                .buttonStyle(.plain)
                            }
                        }
                    }
                    .padding(16)
                }
            }
            .navigationTitle("切换显示器")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("关闭") { dismiss() }
                        .foregroundColor(p.stageAccent)
                }
            }
        }
        .preferredColorScheme(.dark)
        .presentationDetents([.medium])
    }
}

private struct QualitySheet: View {
    let selectedCodec: VideoCodec
    let activeCodec: VideoCodec
    let negotiatedCodecs: [VideoCodec]
    let pathLabel: String
    let rttMs: Int?
    let width: Int?
    let height: Int?
    let fps: Int?
    let canRetryWithTurn: Bool
    let onSelectCodec: (VideoCodec) -> Void
    let onRetryWithTurn: () -> Void

    @Environment(\.deskPeerPalette) private var p
    @Environment(\.dismiss) private var dismiss

    private let codecs: [(VideoCodec, String)] = [
        (.auto, "自动 (AV1 / VP9 / VP8)"),
        (.av1, "AV1 极省带宽"),
        (.vp9, "VP9 高压缩比"),
        (.vp8, "VP8 兼容性优先")
    ]

    var body: some View {
        NavigationStack {
            ZStack {
                p.stageBlack.ignoresSafeArea()
                ScrollView {
                    VStack(alignment: .leading, spacing: 14) {
                        VStack(alignment: .leading, spacing: 8) {
                            Text("当前媒体统计")
                                .font(.caption.weight(.semibold))
                                .foregroundColor(p.stageMuted)

                            HStack {
                                Text("分辨率与帧率")
                                    .font(.subheadline)
                                    .foregroundColor(p.stageMuted)
                                Spacer()
                                if let w = width, let h = height, w > 0, h > 0 {
                                    Text("\(w)×\(h) @ \(fps ?? 0) FPS")
                                        .font(.subheadline.monospacedDigit())
                                        .foregroundColor(p.stageText)
                                } else {
                                    Text("协商中")
                                        .font(.subheadline)
                                        .foregroundColor(p.stageText)
                                }
                            }

                            HStack {
                                Text("当前编码与链路")
                                    .font(.subheadline)
                                    .foregroundColor(p.stageMuted)
                                Spacer()
                                Text("\(activeCodec.hudLabel) · \(pathLabel.isEmpty ? "P2P" : pathLabel)" + (rttMs.map { " (\($0)ms)" } ?? ""))
                                    .font(.subheadline.monospacedDigit())
                                    .foregroundColor(p.stageText)
                            }
                        }
                        .padding(14)
                        .background(
                            RoundedRectangle(cornerRadius: 14, style: .continuous)
                                .fill(p.stageSurface)
                                .overlay(
                                    RoundedRectangle(cornerRadius: 14, style: .continuous)
                                        .stroke(p.stageBorder, lineWidth: 1)
                                )
                        )

                        Text("编码偏好")
                            .font(.caption.weight(.semibold))
                            .foregroundColor(p.stageMuted)

                        VStack(spacing: 8) {
                            ForEach(codecs, id: \.0.rawValue) { codec, label in
                                let available = (codec == .auto || negotiatedCodecs.contains(codec))
                                let selected = selectedCodec == codec
                                Button {
                                    onSelectCodec(codec)
                                } label: {
                                    HStack {
                                        Text(label)
                                            .font(.subheadline.weight(selected ? .semibold : .regular))
                                            .foregroundColor(available ? p.stageText : p.stageMuted)
                                        Spacer()
                                        if selected {
                                            Image(systemName: "checkmark.circle.fill")
                                                .foregroundColor(p.stageAccent)
                                        }
                                    }
                                    .padding(13)
                                    .background(
                                        RoundedRectangle(cornerRadius: 12, style: .continuous)
                                            .fill(p.stageSurface)
                                            .overlay(
                                                RoundedRectangle(cornerRadius: 12, style: .continuous)
                                                    .stroke(selected ? p.stageAccent : p.stageBorder, lineWidth: 1)
                                            )
                                    )
                                }
                                .buttonStyle(.plain)
                                .disabled(!available)
                                .opacity(available ? 1 : 0.45)
                            }
                        }

                        if canRetryWithTurn && !pathLabel.uppercased().contains("TURN") {
                            Button(action: onRetryWithTurn) {
                                HStack {
                                    Image(systemName: "arrow.triangle.2.circlepath")
                                    Text("切换 TURN 中继重新连接")
                                }
                                .font(.subheadline.weight(.semibold))
                                .foregroundColor(p.stageBlack)
                                .frame(maxWidth: .infinity, minHeight: 44)
                                .background(
                                    RoundedRectangle(cornerRadius: 12, style: .continuous)
                                        .fill(p.stageAccent)
                                )
                            }
                            .buttonStyle(.plain)
                        }
                    }
                    .padding(16)
                }
            }
            .navigationTitle("画质与编码")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("关闭") { dismiss() }
                        .foregroundColor(p.stageAccent)
                }
            }
        }
        .preferredColorScheme(.dark)
        .presentationDetents([.medium, .large])
    }
}

private struct GestureGuideSheet: View {
    @Binding var trackpadMode: Bool
    let initialSensitivity: Double
    @Binding var hapticsEnabled: Bool
    let onSensitivityChange: (Double) -> Void
    let onHapticsChange: (Bool) -> Void

    @Environment(\.deskPeerPalette) private var p
    @Environment(\.dismiss) private var dismiss
    @State private var sensitivityDraft: Double = 1.0

    var body: some View {
        NavigationStack {
            ZStack {
                p.stageBlack.ignoresSafeArea()
                ScrollView {
                    VStack(alignment: .leading, spacing: 14) {
                        VStack(alignment: .leading, spacing: 10) {
                            Toggle("触控板相对光标模式", isOn: $trackpadMode)
                                .tint(p.stageAccent)
                                .foregroundColor(p.stageText)

                            VStack(alignment: .leading, spacing: 6) {
                                HStack {
                                    Text("触控板灵敏度")
                                        .font(.subheadline)
                                        .foregroundColor(p.stageText)
                                    Spacer()
                                    Text(String(format: "%.1fx", sensitivityDraft))
                                        .font(.subheadline.monospacedDigit())
                                        .foregroundColor(p.stageAccent)
                                }
                                Slider(
                                    value: $sensitivityDraft,
                                    in: 0.5...2.5,
                                    step: 0.1,
                                    onEditingChanged: { editing in
                                        if !editing {
                                            onSensitivityChange(sensitivityDraft)
                                        }
                                    }
                                )
                                .tint(p.stageAccent)
                            }

                            Toggle("操作触感反馈", isOn: $hapticsEnabled)
                                .tint(p.stageAccent)
                                .foregroundColor(p.stageText)
                                .onChange(of: hapticsEnabled) { val in
                                    onHapticsChange(val)
                                }
                        }
                        .padding(14)
                        .background(
                            RoundedRectangle(cornerRadius: 14, style: .continuous)
                                .fill(p.stageSurface)
                                .overlay(
                                    RoundedRectangle(cornerRadius: 14, style: .continuous)
                                        .stroke(p.stageBorder, lineWidth: 1)
                                )
                        )

                        VStack(alignment: .leading, spacing: 8) {
                            Text("手势说明")
                                .font(.caption.weight(.semibold))
                                .foregroundColor(p.stageMuted)

                            gestureRow("单指轻点", "鼠标左键点击")
                            gestureRow("单指拖拽", "左键按住拖拽或窗口移动（直触）/ 相对移动光标（触控板）")
                            gestureRow("双指轻点", "鼠标右键菜单")
                            gestureRow("双指捏合 / 拖动", "缩放远程画面 / 平移或滚轮滚动")
                            gestureRow("三指下滑", "展开或收起顶部与底部控制栏")
                            gestureRow("三指上滑", "快速唤起系统与第三方输入法")
                        }
                        .padding(14)
                        .background(
                            RoundedRectangle(cornerRadius: 14, style: .continuous)
                                .fill(p.stageSurface)
                                .overlay(
                                    RoundedRectangle(cornerRadius: 14, style: .continuous)
                                        .stroke(p.stageBorder, lineWidth: 1)
                                )
                        )
                    }
                    .padding(16)
                }
            }
            .navigationTitle("触控与手势")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("完成") { dismiss() }
                        .foregroundColor(p.stageAccent)
                }
            }
        }
        .preferredColorScheme(.dark)
        .presentationDetents([.medium, .large])
        .onAppear {
            sensitivityDraft = initialSensitivity
        }
    }

    private func gestureRow(_ gesture: String, _ desc: String) -> some View {
        HStack(alignment: .top, spacing: 10) {
            Text(gesture)
                .font(.caption.weight(.semibold))
                .foregroundColor(p.stageAccent)
                .frame(width: 112, alignment: .leading)
            Text(desc)
                .font(.caption)
                .foregroundColor(p.stageMuted)
                .frame(maxWidth: .infinity, alignment: .leading)
        }
    }
}

// MARK: - Preserved System & 3rd-party IME Bridge

private final class RemoteImeTextField: UITextField {
    var onBackspace: (() -> Void)?

    // Always report text present so third-party iOS IMEs (Gboard, Doubao, Sogou, etc.) still emit deleteBackward().
    override var hasText: Bool {
        true
    }

    override func deleteBackward() {
        if markedTextRange == nil && (text ?? "").isEmpty {
            onBackspace?()
        }
        super.deleteBackward()
    }
}

private struct SystemImeBridgeField: UIViewRepresentable {
    @Binding var isFocused: Bool
    let onCommitText: (String) -> Void
    let onSpecialKey: (String) -> Void

    func makeCoordinator() -> Coordinator {
        Coordinator(self)
    }

    func makeUIView(context: Context) -> RemoteImeTextField {
        let field = RemoteImeTextField(frame: CGRect(x: 0, y: 0, width: 1, height: 1))
        field.delegate = context.coordinator
        field.autocorrectionType = .default
        field.autocapitalizationType = .none
        field.spellCheckingType = .default
        field.returnKeyType = .default
        field.enablesReturnKeyAutomatically = false
        field.tintColor = .clear
        field.textColor = .clear
        field.backgroundColor = .clear
        field.alpha = 0.015
        field.onBackspace = {
            context.coordinator.parent.onSpecialKey("backspace")
        }
        field.addTarget(context.coordinator, action: #selector(Coordinator.editingChanged(_:)), for: .editingChanged)
        return field
    }

    func updateUIView(_ uiView: RemoteImeTextField, context: Context) {
        context.coordinator.parent = self
        uiView.onBackspace = {
            context.coordinator.parent.onSpecialKey("backspace")
        }
        DispatchQueue.main.async {
            if isFocused && !uiView.isFirstResponder {
                uiView.becomeFirstResponder()
            } else if !isFocused && uiView.isFirstResponder {
                uiView.resignFirstResponder()
            }
        }
    }

    final class Coordinator: NSObject, UITextFieldDelegate {
        var parent: SystemImeBridgeField
        private var isClearingText = false
        private var didBecomeActive = false
        private var wasComposing = false
        private var lastCompositionCommitAt: TimeInterval = 0

        init(_ parent: SystemImeBridgeField) {
            self.parent = parent
        }

        func textFieldDidBeginEditing(_ textField: UITextField) {
            didBecomeActive = true
        }

        func textFieldDidEndEditing(_ textField: UITextField) {
            guard didBecomeActive else { return }
            didBecomeActive = false
            wasComposing = false
            if parent.isFocused {
                DispatchQueue.main.async {
                    self.parent.isFocused = false
                }
            }
        }

        @objc func editingChanged(_ sender: UITextField) {
            guard !isClearingText else { return }
            if sender.markedTextRange != nil {
                wasComposing = true
                return
            }
            let committed = sender.text ?? ""
            guard !committed.isEmpty else {
                wasComposing = false
                return
            }
            if wasComposing {
                lastCompositionCommitAt = ProcessInfo.processInfo.systemUptime
                wasComposing = false
            }
            isClearingText = true
            sender.text = ""
            isClearingText = false
            parent.onCommitText(committed)
        }

        func textFieldShouldReturn(_ textField: UITextField) -> Bool {
            if textField.markedTextRange != nil {
                return true
            }
            let now = ProcessInfo.processInfo.systemUptime
            if now - lastCompositionCommitAt < 0.06 {
                return false
            }
            parent.onSpecialKey("enter")
            return false
        }
    }
}
