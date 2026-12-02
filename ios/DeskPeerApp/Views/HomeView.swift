import DeskPeerCore
import SwiftUI

struct HomeView: View {
    @Environment(\.deskPeerPalette) private var p
    @EnvironmentObject private var vm: AppViewModel

    @State private var query = ""
    @State private var filter = 0 // 0=all, 1=online, 2=favorites
    @State private var pinTarget: Device?
    @State private var pinInput = ""
    @State private var forceTurnOnConnect = false
    @State private var showQrSheet = false
    @State private var qrInput = ""

    private var filteredDevices: [Device] {
        vm.devices
            .filter { dev in
                if filter == 1 && !dev.online { return false }
                if filter == 2 && !dev.favorite { return false }
                let q = query.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
                if q.isEmpty { return true }
                return dev.name.lowercased().contains(q)
                    || dev.platform.lowercased().contains(q)
                    || dev.groupName.lowercased().contains(q)
                    || dev.lastIp.lowercased().contains(q)
            }
            .sorted { a, b in
                if a.favorite != b.favorite { return a.favorite }
                if a.online != b.online { return a.online }
                return a.name.localizedCaseInsensitiveCompare(b.name) == .orderedAscending
            }
    }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 14) {
                // Header strip
                HStack(spacing: 10) {
                    DeskPeerMark(size: 36)
                    VStack(alignment: .leading, spacing: 2) {
                        Text("我的设备")
                            .font(.headline.bold())
                            .foregroundStyle(p.textPrimary)
                        Text(vm.user?.email ?? "")
                            .font(.caption)
                            .foregroundStyle(p.textSecondary)
                    }
                    Spacer()
                    Button {
                        showQrSheet = true
                    } label: {
                        Label("扫码授权", systemImage: "qrcode")
                            .font(.caption.bold())
                            .padding(.horizontal, 10)
                            .padding(.vertical, 6)
                            .background(p.surfaceAlt)
                            .foregroundStyle(p.accent)
                            .clipShape(Capsule())
                            .overlay(Capsule().stroke(p.border, lineWidth: 1))
                    }
                    Button {
                        Task { await vm.refreshDevicesAndPreferences() }
                    } label: {
                        Image(systemName: "arrow.clockwise")
                            .padding(8)
                            .background(p.surfaceAlt)
                            .foregroundStyle(p.textPrimary)
                            .clipShape(Circle())
                    }
                }

                // Search & Filters
                HStack {
                    Image(systemName: "magnifyingglass")
                        .foregroundStyle(p.textSecondary)
                    TextField("搜索设备名、分组或 IP…", text: $query)
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                        .foregroundStyle(p.textPrimary)
                }
                .padding(10)
                .background(p.surface)
                .clipShape(RoundedRectangle(cornerRadius: 10))
                .overlay(RoundedRectangle(cornerRadius: 10).stroke(p.border, lineWidth: 1))

                Picker("筛选", selection: $filter) {
                    Text("全部 \(vm.devices.count)").tag(0)
                    Text("在线 \(vm.devices.filter(\.online).count)").tag(1)
                    Text("常用 \(vm.devices.filter(\.favorite).count)").tag(2)
                }
                .pickerStyle(.segmented)

                if let err = vm.errorMessage, !err.isEmpty {
                    Text(err)
                        .font(.caption)
                        .foregroundStyle(p.danger)
                        .padding(10)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .background(p.dangerSoft)
                        .clipShape(RoundedRectangle(cornerRadius: 8))
                }

                if filteredDevices.isEmpty {
                    VStack(spacing: 8) {
                        Image(systemName: "desktopcomputer")
                            .font(.largeTitle)
                            .foregroundStyle(p.textSecondary)
                        Text("暂无匹配受控设备")
                            .font(.subheadline.bold())
                            .foregroundStyle(p.textPrimary)
                        Text("请在被控电脑运行 DeskPeer 并登录同一账号。")
                            .font(.caption)
                            .foregroundStyle(p.textSecondary)
                    }
                    .frame(maxWidth: .infinity)
                    .padding(28)
                    .background(p.surface)
                    .clipShape(RoundedRectangle(cornerRadius: 14))
                    .overlay(RoundedRectangle(cornerRadius: 14).stroke(p.border, lineWidth: 1))
                } else {
                    ForEach(filteredDevices) { device in
                        deviceCard(device)
                    }
                }
            }
            .padding(16)
        }
        .background(p.bg.ignoresSafeArea())
        .refreshable {
            await vm.refreshDevicesAndPreferences()
        }
        .sheet(item: $pinTarget) { device in
            NavigationStack {
                VStack(alignment: .leading, spacing: 14) {
                    Text("连接目标：\(device.name)")
                        .font(.headline)
                    Text("若对端开启了无人值守，请输入 6 位 X25519 加密 PIN；否则可留空直连（trusted/弹窗确认）。")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                    SecureField("6 位无人值守 PIN（可选）", text: $pinInput)
                        .keyboardType(.numberPad)
                        .padding(12)
                        .background(Color(.secondarySystemBackground))
                        .clipShape(RoundedRectangle(cornerRadius: 10))
                    Toggle("手动启用 ONIE TURN 中继", isOn: $forceTurnOnConnect)
                    Spacer()
                    Button {
                        let pin = pinInput
                        let turn = forceTurnOnConnect
                        pinTarget = nil
                        pinInput = ""
                        Task {
                            await vm.connectToDevice(device, pin: pin, forceTurn: turn)
                        }
                    } label: {
                        Text("立即发起接入")
                            .fontWeight(.bold)
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 13)
                            .background(p.accent)
                            .foregroundStyle(p.accentText)
                            .clipShape(RoundedRectangle(cornerRadius: 11))
                    }
                }
                .padding(20)
                .navigationTitle("发起远程控制")
                .toolbar {
                    ToolbarItem(placement: .cancellationAction) {
                        Button("取消") { pinTarget = nil }
                    }
                }
            }
        }
        .sheet(isPresented: $showQrSheet) {
            NavigationStack {
                VStack(alignment: .leading, spacing: 14) {
                    Text("输入桌面端登录页展示的授权二维码 ID 或链接（deskpeer://qr-auth?id=...），即可一键授权桌面端免密登录。")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                    TextField("deskpeer://qr-auth?id=...", text: $qrInput)
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                        .padding(12)
                        .background(Color(.secondarySystemBackground))
                        .clipShape(RoundedRectangle(cornerRadius: 10))
                    Button {
                        let code = qrInput
                        showQrSheet = false
                        qrInput = ""
                        Task { await vm.approveQr(codeOrUri: code) }
                    } label: {
                        Text("确认授权桌面端登录")
                            .fontWeight(.bold)
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 12)
                            .background(p.accent)
                            .foregroundStyle(p.accentText)
                            .clipShape(RoundedRectangle(cornerRadius: 10))
                    }
                    Spacer()
                }
                .padding(20)
                .navigationTitle("桌面端扫码授权")
                .toolbar {
                    ToolbarItem(placement: .cancellationAction) {
                        Button("关闭") { showQrSheet = false }
                    }
                }
            }
        }
    }

    private func deviceCard(_ device: Device) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack(spacing: 10) {
                Circle()
                    .fill(device.online ? p.success : p.textSecondary)
                    .frame(width: 9, height: 9)
                VStack(alignment: .leading, spacing: 2) {
                    HStack(spacing: 6) {
                        Text(device.name)
                            .font(.subheadline.bold())
                            .foregroundStyle(p.textPrimary)
                        if device.favorite {
                            Text("★")
                                .font(.caption)
                                .foregroundStyle(p.accent)
                        }
                    }
                    Text([device.platform.uppercased(), device.lastIp, device.groupName].filter { !$0.isEmpty }.joined(separator: " · "))
                        .font(.caption2)
                        .foregroundStyle(p.textSecondary)
                }
                Spacer()
                Button {
                    Task { await vm.toggleFavorite(device) }
                } label: {
                    Image(systemName: device.favorite ? "star.fill" : "star")
                        .foregroundStyle(device.favorite ? p.accent : p.textSecondary)
                }
            }

            HStack(spacing: 8) {
                Text("Ed25519 \(device.fingerprintShort())")
                    .font(.caption2.monospaced())
                    .padding(.horizontal, 8)
                    .padding(.vertical, 4)
                    .background(p.amethystSoft)
                    .foregroundStyle(p.amethyst)
                    .clipShape(RoundedRectangle(cornerRadius: 6))
                Spacer()
                if device.online {
                    Button {
                        forceTurnOnConnect = vm.defaultTurn
                        if device.authPolicy == "pin" {
                            pinTarget = device
                        } else {
                            Task { await vm.connectToDevice(device, pin: nil, forceTurn: vm.defaultTurn) }
                        }
                    } label: {
                        Text("接入")
                            .font(.caption.bold())
                            .padding(.horizontal, 14)
                            .padding(.vertical, 7)
                            .background(p.accent)
                            .foregroundStyle(p.accentText)
                            .clipShape(RoundedRectangle(cornerRadius: 8))
                    }
                    Button {
                        forceTurnOnConnect = vm.defaultTurn
                        pinTarget = device
                    } label: {
                        Image(systemName: "key.fill")
                            .font(.caption)
                            .padding(7)
                            .background(p.surfaceAlt)
                            .foregroundStyle(p.textSecondary)
                            .clipShape(RoundedRectangle(cornerRadius: 8))
                    }
                } else {
                    Text("离线")
                        .font(.caption)
                        .foregroundStyle(p.textSecondary)
                }
            }
        }
        .padding(14)
        .background(p.surface)
        .clipShape(RoundedRectangle(cornerRadius: 14))
        .overlay(RoundedRectangle(cornerRadius: 14).stroke(p.border, lineWidth: 1))
    }
}
