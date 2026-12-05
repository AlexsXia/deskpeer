import DeskPeerCore
import SwiftUI

struct N4SettingsView: View {
    @EnvironmentObject private var vm: AppViewModel
    @Environment(\.n4Palette) private var n4
    let onOpenSignIn: () -> Void
    let onSignedOut: () -> Void

    @State private var serverInput = ""
    @State private var qrInput = ""
    @State private var showQrSheet = false
    @FocusState private var focusedField: Field?

    private enum Field { case qr, server }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: N4TokensGen.spaceS3) {
                Text("我的与设置")
                    .font(.system(size: N4TokensGen.textLg, weight: .bold))
                    .foregroundStyle(n4.textPrimary)

                // 1. Account
                N4HeroCard(padding: N4TokensGen.spaceS4) {
                    HStack {
                        VStack(alignment: .leading, spacing: 2) {
                            Text(vm.user?.email ?? "访客会话")
                                .font(.system(size: N4TokensGen.textBase, weight: .semibold))
                                .foregroundStyle(n4.textPrimary)
                                .lineLimit(1)
                            Text("DeskPeer iOS v\(vm.currentAppVersion)")
                                .font(.system(size: N4TokensGen.textXs))
                                .foregroundStyle(n4.textMuted)
                        }
                        Spacer()
                        N4StatusPill(
                            text: vm.user != nil ? "已登录" : "未登录",
                            fg: vm.user != nil ? n4.success : n4.textMuted,
                            bg: vm.user != nil ? n4.successSoft : n4.grooveStart
                        )
                    }
                    if vm.user == nil {
                        Spacer().frame(height: N4TokensGen.spaceS3)
                        N4PrimaryButton(title: "登录 / 注册账号", action: onOpenSignIn)
                    }
                }

                // 2. Theme & ColorMode Sync
                N4RaisedCard(padding: N4TokensGen.spaceS4) {
                    N4SectionLabel(text: "主题与外观模式（账号同步）")
                    let presets = ["n4", "12t", "classic"]
                    N4SegmentedRow(
                        items: ["N4 瓷感", "12T", "Classic"],
                        selectedIndex: presets.firstIndex(of: vm.themePreset.lowercased()) ?? 0
                    ) { idx in
                        Task { await vm.setThemePreset(presets[idx]) }
                    }
                    Spacer().frame(height: N4TokensGen.spaceS2)
                    let modes = ["light", "dark", "system"]
                    N4SegmentedRow(
                        items: ["浅色", "深色", "跟随系统"],
                        selectedIndex: modes.firstIndex(of: vm.colorMode.lowercased()) ?? 0
                    ) { idx in
                        Task { await vm.setColorMode(modes[idx]) }
                    }
                }

                // 3. Pointer, Codec & Connection
                N4RaisedCard(padding: N4TokensGen.spaceS4) {
                    N4SectionLabel(text: "控制与画质默认项")
                    Text("默认指针模式")
                        .font(.system(size: N4TokensGen.textXs, weight: .semibold))
                        .foregroundStyle(n4.textSecondary)
                    Spacer().frame(height: 6)
                    N4SegmentedRow(
                        items: ["虚拟鼠标", "直接触控"],
                        selectedIndex: vm.defaultPointerMode == "virtual_mouse" ? 0 : 1
                    ) { idx in
                        vm.setDefaultPointerMode(idx == 0 ? "virtual_mouse" : "direct_touch")
                    }

                    Spacer().frame(height: N4TokensGen.spaceS3)
                    HStack {
                        Text("触控板灵敏度")
                            .font(.system(size: N4TokensGen.textSm, weight: .medium))
                            .foregroundStyle(n4.textPrimary)
                        Spacer()
                        Text(String(format: "%.1fx", vm.trackpadSensitivity))
                            .font(.system(size: N4TokensGen.textXs, weight: .semibold, design: .monospaced))
                            .foregroundStyle(n4.textSecondary)
                    }
                    N4Slider(
                        value: Binding(get: { vm.trackpadSensitivity }, set: { vm.setTrackpadSensitivity($0) }),
                        range: 0.5...2.5,
                        midValue: 1.0
                    )
                    GeometryReader { geo in
                        let pad: CGFloat = 12
                        let trackW = max(geo.size.width - pad * 2, 1)
                        let midX = pad + trackW * 0.25
                        ZStack(alignment: .leading) {
                            HStack {
                                Text("0.5x")
                                Spacer()
                                Text("2.5x")
                            }
                            Text("1.0x")
                                .fontWeight(.semibold)
                                .foregroundStyle(n4.textSecondary)
                                .position(x: midX, y: 8)
                        }
                    }
                    .frame(height: 16)
                    .font(.system(size: N4TokensGen.textXs, design: .monospaced))
                    .foregroundStyle(n4.textMuted)

                    Spacer().frame(height: N4TokensGen.spaceS3)
                    N4ToggleRow(
                        title: "默认强制使用 TURN 中继",
                        isOn: Binding(get: { vm.defaultTurn }, set: { val in Task { await vm.setDefaultTurn(val) } })
                    )
                    Spacer().frame(height: N4TokensGen.spaceS2)
                    N4TurnNodeSelector(
                        preferredHost: vm.preferredTurnNode,
                        nodes: vm.displayTurnNodes,
                        probes: vm.turnProbes,
                        probeBusy: vm.turnProbeBusy,
                        activeHost: vm.activeTurnHost,
                        isTurnActive: false,
                        isSignedIn: vm.user != nil,
                        inSession: false,
                        onSelect: { host in vm.selectTurnNode(host, reconnectSession: false) },
                        onRefresh: { Task { await vm.refreshTurnNodes(force: true) } }
                    )
                    Spacer().frame(height: N4TokensGen.spaceS3)
                    Text("解码方式")
                        .font(.system(size: N4TokensGen.textSm, weight: .semibold))
                        .foregroundStyle(n4.textPrimary)
                    Text("硬件模式只协商本机真实枚举到 VideoToolbox 硬解且 profile 受支持的 AV1/VP9；VP8 始终为软件解码。若当前码流 profile/分辨率不支持，请切回自动或软件。")
                        .font(.system(size: N4TokensGen.textXs))
                        .foregroundStyle(n4.textMuted)
                    Spacer().frame(height: N4TokensGen.spaceS2)
                    let decoderModes = vm.decoderModeChoices
                    N4SegmentedRow(
                        items: decoderModes.map(decoderModeLabel),
                        selectedIndex: decoderModes.firstIndex(of: vm.decoderMode) ?? 0
                    ) { idx in
                        vm.setDecoderMode(decoderModes[idx])
                    }
                    if vm.hardwareDecodeCodecs.isEmpty {
                        Text("本机未枚举到 AV1/VP9 硬件解码器，仅显示自动与软件。")
                            .font(.system(size: N4TokensGen.textXs))
                            .foregroundStyle(n4.textMuted)
                    }
                    Spacer().frame(height: N4TokensGen.spaceS2)
                    N4ToggleRow(
                        title: "触感振动反馈",
                        isOn: Binding(get: { vm.hapticFeedback }, set: { vm.setHapticFeedback($0) })
                    )
                }

                // 3b. Account-Scoped Custom STUN/TURN Relay
                if vm.user != nil {
                    N4CustomIceSection()
                }

                // 4. Desktop QR Approval
                if vm.user != nil {
                    N4RaisedCard(padding: N4TokensGen.spaceS4) {
                        N4SectionLabel(text: "桌面端扫码授权登录")
                        N4PrimaryButton(title: "扫一扫授权登录", icon: "qrcode.viewfinder", disabled: vm.isBusy) {
                            showQrSheet = true
                        }
                        Spacer().frame(height: N4TokensGen.spaceS2)
                        N4FieldBox(label: "或粘贴授权链接 / ID", focused: focusedField == .qr) {
                            TextField("deskpeer://qr-approve?id=…", text: $qrInput)
                                .textInputAutocapitalization(.never)
                                .autocorrectionDisabled()
                                .focused($focusedField, equals: .qr)
                        }
                        Spacer().frame(height: N4TokensGen.spaceS2)
                        N4SecondaryButton(title: "批准桌面端登录", disabled: vm.isBusy || qrInput.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty) {
                            let payload = qrInput
                            Task {
                                await vm.approveQr(codeOrUri: payload)
                                if vm.errorMessage == nil {
                                    qrInput = ""
                                }
                            }
                        }
                    }
                }

                // 5. Server & Updates
                N4RaisedCard(padding: N4TokensGen.spaceS4) {
                    N4SectionLabel(text: "信令服务器与更新")
                    N4FieldBox(label: "服务器地址", focused: focusedField == .server) {
                        TextField("默认官方节点", text: $serverInput)
                            .textInputAutocapitalization(.never)
                            .autocorrectionDisabled()
                            .focused($focusedField, equals: .server)
                    }
                    Spacer().frame(height: N4TokensGen.spaceS2)
                    HStack(spacing: N4TokensGen.spaceS2) {
                        N4SecondaryButton(title: "测速") {
                            Task { await vm.pingServer(manual: true) }
                        }
                        N4PrimaryButton(title: "保存") {
                            Task { await vm.updateServerURL(serverInput) }
                        }
                    }
                    Spacer().frame(height: N4TokensGen.spaceS3)
                    N4SecondaryButton(
                        title: vm.updateState.available != nil ? "查看新版本并安装" : (vm.updateState.checking ? "检查更新中…" : "检查更新"),
                        icon: "arrow.down.circle",
                        disabled: vm.updateState.checking
                    ) {
                        if vm.updateState.available != nil {
                            vm.openUpdatePrompt()
                        } else {
                            Task { await vm.checkForUpdates() }
                        }
                    }
                }

                if vm.user != nil {
                    N4SecondaryButton(title: "退出登录", icon: "rectangle.portrait.and.arrow.right", danger: true) {
                        Task {
                            await vm.signOut()
                            onSignedOut()
                        }
                    }
                }
            }
            .padding(.horizontal, N4TokensGen.spaceS4)
            .padding(.vertical, N4TokensGen.spaceS3)
        }
        .background(n4.canvasBg.ignoresSafeArea())
        .onAppear {
            serverInput = ApiClient.editableServerURL(vm.serverURL)
            Task {
                if vm.user != nil {
                    await vm.refreshCustomIce()
                }
                await vm.refreshTurnNodes(force: false)
            }
        }
        .sheet(isPresented: $showQrSheet) {
            QrScannerSheet { payload in
                Task { await vm.approveQr(codeOrUri: payload) }
            }
        }
        .sheet(isPresented: $vm.showUpdatePrompt) {
            if let release = vm.updateState.available {
                UpdatePromptSheet(release: release)
            }
        }
    }
}

private func decoderModeLabel(_ mode: DecoderMode) -> String {
    switch mode {
    case .auto: return "自动"
    case .hardware: return "硬件"
    case .software: return "软件"
    }
}
