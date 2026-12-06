import DeskPeerCore
import SwiftUI

struct HomeView: View {
    @Environment(\.deskPeerPalette) private var p
    @EnvironmentObject private var vm: AppViewModel

    let onOpenGuest: () -> Void
    let onOpenSettings: () -> Void

    @State private var query = ""
    @State private var filter = 0 // 0=all, 1=online, 2=favorites
    @State private var selectedDevice: Device?
    @State private var showQrSheet = false

    private var onlineCount: Int {
        vm.devices.filter(\.online).count
    }

    private var filteredDevices: [Device] {
        let q = query.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        return vm.devices
            .filter { dev in
                let matchesFilter: Bool
                switch filter {
                case 1: matchesFilter = dev.online
                case 2: matchesFilter = dev.favorite
                default: matchesFilter = true
                }
                let matchesQuery = q.isEmpty
                    || dev.name.lowercased().contains(q)
                    || dev.groupName.lowercased().contains(q)
                    || dev.platform.lowercased().contains(q)
                    || dev.id.lowercased().contains(q)
                    || dev.lastIp.lowercased().contains(q)
                return matchesFilter && matchesQuery
            }
            .sorted { a, b in
                if a.favorite != b.favorite { return a.favorite }
                if a.online != b.online { return a.online }
                return a.name.localizedCaseInsensitiveCompare(b.name) == .orderedAscending
            }
    }

    var body: some View {
        VStack(spacing: 0) {
            // Top bar matching Android 12T HomeScreen
            HStack(spacing: 6) {
                BrandLockup(compact: true)
                Spacer()
                if let rtt = vm.signalRTTMs {
                    StatusPill(text: ApiClient.formatRttBadge(rttMs: rtt, edgePop: vm.signalEdgePop), color: p.success)
                } else {
                    StatusPill(text: "未连接", color: p.textMuted)
                }
                if vm.user != nil {
                    Button {
                        showQrSheet = true
                    } label: {
                        Image(systemName: "qrcode.viewfinder")
                            .font(.system(size: 18))
                            .foregroundStyle(p.accent)
                            .frame(width: 42, height: 42)
                    }
                    .buttonStyle(.plain)
                    .disabled(vm.isBusy)
                }
                Button {
                    Task { await vm.refreshDevicesAndPreferences() }
                } label: {
                    Image(systemName: "arrow.clockwise")
                        .font(.system(size: 17))
                        .foregroundStyle(p.textSecondary)
                        .frame(width: 42, height: 42)
                }
                .buttonStyle(.plain)
                .disabled(vm.isBusy)
                Button(action: onOpenSettings) {
                    ZStack {
                        Circle()
                            .fill(p.accentSoft)
                            .overlay(Circle().stroke(p.accentBorder, lineWidth: 1))
                        Text(String((vm.user?.email.first ?? "G")).uppercased())
                            .font(.caption.bold())
                            .foregroundStyle(p.accent)
                    }
                    .frame(width: 32, height: 32)
                    .frame(width: 42, height: 42)
                }
                .buttonStyle(.plain)
            }
            .padding(.horizontal, 16)
            .padding(.vertical, 10)

            if vm.isBusy {
                ProgressView()
                    .progressViewStyle(.linear)
                    .tint(p.accent)
            }

            ScrollView {
                VStack(alignment: .leading, spacing: 0) {
                    Text("我的设备")
                        .font(.system(size: 26, weight: .semibold))
                        .foregroundStyle(p.textPrimary)
                    Spacer().frame(height: 4)
                    Text(vm.devices.isEmpty ? "选择一台电脑开始远程控制。" : "\(onlineCount) / \(vm.devices.count) 台在线")
                        .font(.subheadline)
                        .foregroundStyle(p.textSecondary)

                    Spacer().frame(height: 16)

                    // Highlighted QuickCodePanel matching Android
                    Button(action: onOpenGuest) {
                        PaperPanel(highlighted: true, padding: 0) {
                            HStack(spacing: 11) {
                                ZStack {
                                    RoundedRectangle(cornerRadius: 11, style: .continuous)
                                        .fill(p.accentSoft)
                                        .overlay(RoundedRectangle(cornerRadius: 11, style: .continuous).stroke(p.accentBorder, lineWidth: 1))
                                    Image(systemName: "qrcode.viewfinder")
                                        .font(.system(size: 18))
                                        .foregroundStyle(p.accent)
                                }
                                .frame(width: 38, height: 38)
                                VStack(alignment: .leading, spacing: 2) {
                                    Text("输入远控码")
                                        .font(.subheadline.weight(.semibold))
                                        .foregroundStyle(p.textPrimary)
                                    Text("使用电脑上显示的 9 位一次性代码。")
                                        .font(.caption)
                                        .foregroundStyle(p.textSecondary)
                                        .lineLimit(1)
                                }
                                Spacer()
                                Image(systemName: "arrow.right")
                                    .font(.caption.weight(.semibold))
                                    .foregroundStyle(p.accent)
                            }
                            .padding(.horizontal, 14)
                            .padding(.vertical, 13)
                        }
                    }
                    .buttonStyle(.plain)

                    Spacer().frame(height: 16)

                    // Search field + Filter chips
                    DeskPeerFieldBox(label: "搜索设备名、分组或 ID…") {
                        Image(systemName: "magnifyingglass")
                            .foregroundStyle(p.textMuted)
                        TextField("输入关键字筛选", text: $query)
                            .textInputAutocapitalization(.never)
                            .autocorrectionDisabled()
                    }

                    Spacer().frame(height: 10)

                    ScrollView(.horizontal, showsIndicators: false) {
                        HStack(spacing: 8) {
                            filterChip(title: "全部 \(vm.devices.count)", selected: filter == 0) { filter = 0 }
                            filterChip(title: "在线 \(onlineCount)", selected: filter == 1) { filter = 1 }
                            filterChip(title: "常用 \(vm.devices.filter(\.favorite).count)", selected: filter == 2) { filter = 2 }
                        }
                    }

                    if let err = vm.errorMessage, !err.isEmpty {
                        Spacer().frame(height: 12)
                        Text(err)
                            .font(.caption)
                            .foregroundStyle(p.danger)
                            .padding(10)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .background(p.dangerSoft)
                            .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                    }

                    Spacer().frame(height: 14)

                    HStack {
                        SectionLabel(text: "我的电脑")
                        Spacer()
                        if !filteredDevices.isEmpty {
                            Text("\(filteredDevices.count) 台可用")
                                .font(.caption.weight(.medium))
                                .foregroundStyle(p.textMuted)
                        }
                    }

                    Spacer().frame(height: 8)

                    if filteredDevices.isEmpty {
                        PaperPanel(padding: 22) {
                            ZStack {
                                RoundedRectangle(cornerRadius: 14, style: .continuous)
                                    .fill(p.accentSoft)
                                Image(systemName: "desktopcomputer")
                                    .font(.title3)
                                    .foregroundStyle(p.accent)
                            }
                            .frame(width: 46, height: 46)
                            Spacer().frame(height: 16)
                            Text("还没有电脑")
                                .font(.headline.bold())
                                .foregroundStyle(p.textPrimary)
                            Spacer().frame(height: 7)
                            Text("在桌面端安装 DeskPeer 并登录同一账号，它会自动出现在这里。")
                                .font(.subheadline)
                                .foregroundStyle(p.textSecondary)
                        }
                    } else {
                        PaperPanel(padding: 0) {
                            ForEach(Array(filteredDevices.enumerated()), id: \.element.id) { index, device in
                                deviceRow(device)
                                if index < filteredDevices.count - 1 {
                                    Rectangle()
                                        .fill(p.border)
                                        .frame(height: 1)
                                }
                            }
                        }
                    }

                    Spacer().frame(height: 20)
                }
                .padding(.horizontal, 20)
                .padding(.top, 8)
            }
            .refreshable {
                await vm.refreshDevicesAndPreferences()
            }
        }
        .background(p.bg.ignoresSafeArea())
        .sheet(item: $selectedDevice) { device in
            ConnectionSheetView(device: device) { selected, pin, useTurn, kind in
                selectedDevice = nil
                Task {
                    await vm.connectToDevice(selected, pin: pin, forceTurn: useTurn, sessionKind: kind)
                }
            }
            .environment(\.deskPeerPalette, p)
            .environmentObject(vm)
        }
        .sheet(isPresented: $showQrSheet) {
            QrScannerSheet { payload in
                Task { await vm.approveQr(codeOrUri: payload) }
            }
            .environment(\.deskPeerPalette, p)
        }
    }

    private func filterChip(title: String, selected: Bool, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            Text(title)
                .font(.caption.weight(.semibold))
                .lineLimit(1)
                .fixedSize(horizontal: true, vertical: false)
                .padding(.horizontal, 14)
                .frame(minHeight: 40)
                .background(selected ? p.accentSoft : p.surface)
                .foregroundStyle(selected ? p.accent : p.textSecondary)
                .clipShape(Capsule())
                .overlay(Capsule().stroke(selected ? p.accentBorder : p.border, lineWidth: 1))
        }
        .buttonStyle(.plain)
    }

    private func deviceRow(_ device: Device) -> some View {
        let online = device.online
        let fp = device.fingerprintShort()
        let fpDisplay = fp == "UNVERIFIED" ? fp : String(fp.prefix(9))
        let platformLabel = platformName(device.platform)
        let controllable = device.isRemoteControllable

        return HStack(spacing: 11) {
            ZStack {
                RoundedRectangle(cornerRadius: 11, style: .continuous)
                    .fill(online ? p.accentSoft : p.surfaceAlt)
                    .overlay(
                        RoundedRectangle(cornerRadius: 11, style: .continuous)
                            .stroke(online ? p.accentBorder : p.border, lineWidth: 1)
                    )
                Image(systemName: device.isMobilePlatform ? "iphone" : "desktopcomputer")
                    .font(.system(size: 18))
                    .foregroundStyle(online ? p.accent : p.textMuted)
            }
            .frame(width: 40, height: 40)

            VStack(alignment: .leading, spacing: 3) {
                HStack(spacing: 6) {
                    Text(device.name)
                        .font(.subheadline.weight(.semibold))
                        .foregroundStyle(p.textPrimary)
                        .lineLimit(1)
                    if !device.groupName.isEmpty {
                        Text(device.groupName)
                            .font(.caption2.weight(.medium))
                            .foregroundStyle(p.amethyst)
                            .lineLimit(1)
                            .padding(.horizontal, 6)
                            .padding(.vertical, 2)
                            .background(p.amethystSoft)
                            .clipShape(Capsule())
                    }
                }
                HStack(spacing: 6) {
                    Circle()
                        .fill(online ? p.success : p.textMuted)
                        .frame(width: 6, height: 6)
                    Text(online ? "在线" : "离线")
                        .font(.caption.weight(.medium))
                        .foregroundStyle(online ? p.success : p.textMuted)
                    Text(controllable ? "· \(platformLabel) · \(fpDisplay)" : "· \(platformLabel) · 暂不支持远控")
                        .font(.caption)
                        .foregroundStyle(p.textMuted)
                        .lineLimit(1)
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)

            Button {
                Task { await vm.toggleFavorite(device) }
            } label: {
                Image(systemName: device.favorite ? "star.fill" : "star")
                    .font(.system(size: 18))
                    .foregroundStyle(device.favorite ? p.accent : p.textMuted)
                    .frame(width: 42, height: 42)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)

            if controllable {
                Image(systemName: "arrow.right")
                    .font(.caption)
                    .foregroundStyle(p.textMuted)
            }
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 12)
        .contentShape(Rectangle())
        .onTapGesture {
            if controllable {
                selectedDevice = device
            } else {
                vm.showToast("手机/平板暂不支持被远程控制")
            }
        }
    }

    private func platformName(_ raw: String) -> String {
        switch raw.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() {
        case "windows": return "Windows"
        case "darwin", "macos": return "macOS"
        case "linux": return "Linux"
        case "android": return "Android"
        case "ios": return "iOS"
        default: return "电脑"
        }
    }
}

private struct ConnectionSheetView: View {
    @Environment(\.deskPeerPalette) private var p
    @EnvironmentObject private var vm: AppViewModel

    let device: Device
    let onConnect: (Device, String?, Bool, SessionKind) -> Void

    @State private var sessionKind: SessionKind = .desktop
    @State private var pinMode = false
    @State private var pinInput = ""
    @State private var pinError: String?
    @State private var forceTurn = false

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 12) {
                SectionLabel(text: "连接方式")
                Text("连接“\(device.name)”")
                    .font(.title3.weight(.semibold))
                    .foregroundStyle(p.textPrimary)
                let formattedDeviceCode = RemoteCodeFormatter.format(device.deviceCode)
                if !formattedDeviceCode.isEmpty {
                    Text("固定设备码：\(formattedDeviceCode)")
                        .font(.caption.monospaced())
                        .foregroundStyle(p.textSecondary)
                }

                HStack(spacing: 8) {
                    OptionPillChip(label: "远程桌面", selected: sessionKind == .desktop, filledAccent: true) {
                        sessionKind = .desktop
                    }
                    OptionPillChip(label: "Agent CLI", selected: sessionKind == .agent, filledAccent: true) {
                        sessionKind = .agent
                    }
                }
                if sessionKind == .agent {
                    Text("零画面纯加密通道，仅可调用白名单 Agent CLI 与允许目录。")
                        .font(.caption)
                        .foregroundStyle(p.textSecondary)
                }

                // TURN switch card
                HStack(spacing: 12) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text("使用 TURN 中继")
                            .font(.subheadline.weight(.semibold))
                            .foregroundStyle(p.textPrimary)
                        Text("默认关闭，只走 P2P 直连；打开后新会话会手动走 TURN 中继。")
                            .font(.caption)
                            .foregroundStyle(p.textMuted)
                    }
                    Spacer()
                    Toggle("", isOn: $forceTurn)
                        .labelsHidden()
                        .tint(p.accent)
                }
                .padding(.horizontal, 14)
                .padding(.vertical, 10)
                .background(p.surfaceAlt)
                .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
                .overlay(RoundedRectangle(cornerRadius: 14, style: .continuous).stroke(p.border, lineWidth: 1))

                connectionOption(
                    icon: sessionKind == .agent ? "terminal" : "desktopcomputer",
                    title: sessionKind == .agent ? "直接连接 Agent CLI" : "直接控制",
                    bodyText: "与电脑登录同一账号，连接时无需电脑端确认。",
                    actionTitle: sessionKind == .agent ? "连接 Agent CLI" : "立即连接",
                    selected: false
                ) {
                    onConnect(device, nil, forceTurn, sessionKind)
                }

                connectionOption(
                    icon: "key.fill",
                    title: "无人值守 PIN",
                    bodyText: "电脑已开启 6 位无人值守 PIN 时，可直接连接。",
                    actionTitle: "使用 PIN 连接",
                    selected: pinMode
                ) {
                    pinMode = true
                }

                if pinMode {
                    DeskPeerFieldBox(label: "无人值守 PIN", error: pinError) {
                        SecureField("6 位数字", text: $pinInput)
                            .keyboardType(.numberPad)
                            .onChange(of: pinInput) { newVal in
                                let filtered = String(newVal.filter { $0 >= "0" && $0 <= "9" }.prefix(6))
                                if filtered != newVal {
                                    pinInput = filtered
                                }
                                pinError = nil
                            }
                    }
                    Text("6 位数字（端到端 X25519 加密验证）")
                        .font(.caption)
                        .foregroundStyle(p.textMuted)

                    PrimaryActionButton(title: sessionKind == .agent ? "使用 PIN 连接 Agent CLI" : "使用 PIN 连接") {
                        if pinInput.count != 6 {
                            pinError = "请输入正好 6 位数字。"
                        } else {
                            onConnect(device, pinInput, forceTurn, sessionKind)
                        }
                    }
                }
            }
            .padding(22)
        }
        .background(p.surface.ignoresSafeArea())
        .onAppear {
            forceTurn = vm.defaultTurn
            if device.authPolicy.lowercased() == "pin" {
                pinMode = true
            }
        }
        .presentationDetents([.medium, .large])
    }

    private func connectionOption(
        icon: String,
        title: String,
        bodyText: String,
        actionTitle: String,
        selected: Bool,
        action: @escaping () -> Void
    ) -> some View {
        let shape = RoundedRectangle(cornerRadius: 16, style: .continuous)
        return Button(action: action) {
            HStack(spacing: 12) {
                ZStack {
                    RoundedRectangle(cornerRadius: 12, style: .continuous)
                        .fill(p.surface)
                    Image(systemName: icon)
                        .font(.system(size: 18))
                        .foregroundStyle(p.accent)
                }
                .frame(width: 38, height: 38)

                VStack(alignment: .leading, spacing: 4) {
                    Text(title)
                        .font(.subheadline.weight(.semibold))
                        .foregroundStyle(p.textPrimary)
                    Text(bodyText)
                        .font(.caption)
                        .foregroundStyle(p.textSecondary)
                        .multilineTextAlignment(.leading)
                    Text(actionTitle)
                        .font(.caption.weight(.semibold))
                        .foregroundStyle(p.accent)
                        .padding(.top, 2)
                }
                Spacer()
                Image(systemName: "arrow.right")
                    .font(.caption)
                    .foregroundStyle(p.textMuted)
            }
            .padding(15)
            .background(selected ? p.accentSoft : p.surfaceAlt)
            .clipShape(shape)
            .overlay(shape.stroke(selected ? p.accentBorder : p.border, lineWidth: 1))
        }
        .buttonStyle(.plain)
    }
}
