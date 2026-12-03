import DeskPeerCore
import SwiftUI
import UIKit

struct GuestCodeView: View {
    @Environment(\.deskPeerPalette) private var p
    @EnvironmentObject private var vm: AppViewModel

    var onBack: (() -> Void)? = nil

    @State private var digits = ""
    @State private var connectMode = 0 // 0=人工确认, 1=无人值守
    @State private var unattendedPin = ""
    @State private var showPin = false
    @State private var permMode = 0 // 0=full, 1=view, 2=files
    @State private var forceTurn = false

    private var selectedPermissions: Permissions {
        switch permMode {
        case 1:
            return Permissions(screen: true, mouse: false, keyboard: false, clipboard: false, files: false)
        case 2:
            return Permissions(screen: true, mouse: false, keyboard: false, clipboard: true, files: true)
        default:
            return Permissions(screen: true, mouse: true, keyboard: true, clipboard: true, clipboardFiles: true, files: true, audioSystem: true)
        }
    }

    private func pressKey(_ key: String) {
        if vm.hapticFeedback {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
        }
        switch key {
        case "CLEAR":
            digits = ""
        case "DEL":
            if !digits.isEmpty { digits.removeLast() }
        default:
            if digits.count < 9 { digits.append(key) }
        }
    }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 0) {
                HStack {
                    if let onBack {
                        Button(action: onBack) {
                            Image(systemName: "chevron.left")
                                .font(.headline)
                                .foregroundStyle(p.textPrimary)
                                .frame(width: 44, height: 44)
                        }
                        .buttonStyle(.plain)
                    }
                    Spacer()
                    StatusPill(text: "临时访问", color: p.accent)
                }
                .padding(.top, 4)

                Text("输入远控码")
                    .font(.system(size: 26, weight: .semibold))
                    .foregroundStyle(p.textPrimary)
                Spacer().frame(height: 4)
                Text("选“人工确认”适合临时协助（对方点同意后连入）；选“无人值守”用永久设备码 + 6 位 PIN 直接连。")
                    .font(.subheadline)
                    .foregroundStyle(p.textSecondary)

                Spacer().frame(height: 16)

                // 3x3 Segmented 9-slot Optical Display + 3x4 Keypad matching Android A03
                PaperPanel(highlighted: true, padding: 16) {
                    HStack(spacing: 8) {
                        OptionPillChip(label: "人工确认", selected: connectMode == 0, filledAccent: true) {
                            connectMode = 0
                        }
                        OptionPillChip(label: "无人值守", selected: connectMode == 1, filledAccent: true) {
                            connectMode = 1
                        }
                    }

                    Spacer().frame(height: 6)

                    Text(
                        connectMode == 0
                            ? "填对方的临时访客码或永久设备码，发起后需对方在电脑上点同意。"
                            : "填对方的永久设备码（不能填 10 分钟临时码）和 6 位 PIN，免确认直连。"
                    )
                    .font(.caption)
                    .foregroundStyle(p.textMuted)

                    Spacer().frame(height: 12)
                    HStack(spacing: 8) {
                        ForEach(0..<3, id: \.self) { group in
                            HStack(spacing: 4) {
                                ForEach(0..<3, id: \.self) { pos in
                                    let idx = group * 3 + pos
                                    let filled = idx < digits.count
                                    let ch: String = {
                                        guard filled else { return "•" }
                                        let i = digits.index(digits.startIndex, offsetBy: idx)
                                        return String(digits[i])
                                    }()
                                    ZStack {
                                        RoundedRectangle(cornerRadius: 8, style: .continuous)
                                            .fill(filled ? p.accentSoft : p.surfaceAlt)
                                            .overlay(
                                                RoundedRectangle(cornerRadius: 8, style: .continuous)
                                                    .stroke(filled ? p.accentBorder : p.border, lineWidth: 1)
                                            )
                                        Text(ch)
                                            .font(.system(size: 20, weight: .bold, design: .monospaced))
                                            .foregroundStyle(filled ? p.accent : p.textMuted)
                                    }
                                    .frame(maxWidth: .infinity, minHeight: 38, maxHeight: 38)
                                }
                            }
                            .padding(.horizontal, 6)
                            .padding(.vertical, 10)
                            .frame(maxWidth: .infinity)
                            .background(p.surface)
                            .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
                            .overlay(RoundedRectangle(cornerRadius: 12, style: .continuous).stroke(p.border, lineWidth: 1))
                        }
                    }

                    Spacer().frame(height: 10)

                    DeskPeerFieldBox(label: "远控码（可直接粘贴）") {
                        TextField("000-000-000", text: $digits)
                            .keyboardType(.numberPad)
                            .onChange(of: digits) { newVal in
                                let norm = RemoteCodeFormatter.normalize(newVal)
                                if norm != newVal {
                                    digits = norm
                                }
                            }
                    }

                    Spacer().frame(height: 12)

                    let rows = [
                        ["1", "2", "3"],
                        ["4", "5", "6"],
                        ["7", "8", "9"],
                        ["CLEAR", "0", "DEL"],
                    ]
                    VStack(spacing: 8) {
                        ForEach(rows, id: \.self) { row in
                            HStack(spacing: 8) {
                                ForEach(row, id: \.self) { key in
                                    let isAction = (key == "CLEAR" || key == "DEL")
                                    let label: String = {
                                        switch key {
                                        case "CLEAR": return "清空"
                                        case "DEL": return "⌫"
                                        default: return key
                                        }
                                    }()
                                    Button {
                                        pressKey(key)
                                    } label: {
                                        Text(label)
                                            .font(.system(size: isAction ? 13.5 : 19, weight: isAction ? .medium : .semibold))
                                            .foregroundStyle(isAction ? p.textSecondary : p.textPrimary)
                                            .frame(maxWidth: .infinity, minHeight: 48, maxHeight: 48)
                                            .background(isAction ? p.surface : p.surfaceAlt)
                                            .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
                                            .overlay(RoundedRectangle(cornerRadius: 12, style: .continuous).stroke(p.border, lineWidth: 1))
                                    }
                                    .buttonStyle(.plain)
                                    .disabled(vm.isBusy)
                                }
                            }
                        }
                    }

                    if connectMode == 1 {
                        Spacer().frame(height: 14)

                        VStack(alignment: .leading, spacing: 4) {
                            Text("在对方电脑“设置 → 安全与托管”里设置，输入后免确认直接连入。")
                                .font(.caption)
                                .foregroundStyle(p.textMuted)
                            DeskPeerFieldBox(label: "对方 6 位无人值守 PIN") {
                                Group {
                                    if showPin {
                                        TextField("输入 6 位数字 PIN", text: $unattendedPin)
                                    } else {
                                        SecureField("输入 6 位数字 PIN", text: $unattendedPin)
                                    }
                                }
                                .keyboardType(.numberPad)
                                .onChange(of: unattendedPin) { newVal in
                                    let filtered = String(newVal.filter { $0 >= "0" && $0 <= "9" }.prefix(6))
                                    if filtered != newVal {
                                        unattendedPin = filtered
                                    }
                                }
                                Button {
                                    showPin.toggle()
                                } label: {
                                    Image(systemName: showPin ? "eye.slash" : "eye")
                                        .foregroundStyle(p.textMuted)
                                        .frame(width: 32, height: 32)
                                }
                                .buttonStyle(.plain)
                            }
                        }
                    }

                    Spacer().frame(height: 14)

                    HStack(spacing: 8) {
                        OptionPillChip(label: "完整控制", selected: permMode == 0, filledAccent: false) { permMode = 0 }
                        OptionPillChip(label: "仅观看", selected: permMode == 1, filledAccent: false) { permMode = 1 }
                        OptionPillChip(label: "文件传输", selected: permMode == 2, filledAccent: false) { permMode = 2 }
                    }

                    Spacer().frame(height: 10)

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
                    .padding(.horizontal, 12)
                    .padding(.vertical, 10)
                    .background(p.surface)
                    .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
                    .overlay(RoundedRectangle(cornerRadius: 12, style: .continuous).stroke(p.border, lineWidth: 1))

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

                    PrimaryActionButton(
                        title: connectMode == 0 ? "发起连接（需对方同意）" : "免确认直接连接",
                        icon: "arrow.right",
                        loading: vm.isBusy,
                        disabled: vm.isBusy || digits.count != 9 || (connectMode == 1 && unattendedPin.count != 6)
                    ) {
                        Task {
                            await vm.connectGuestCode(
                                digits,
                                pin: connectMode == 1 ? unattendedPin : "",
                                forceTurn: forceTurn,
                                permissions: selectedPermissions
                            )
                        }
                    }
                }

                if !vm.recentCodes.isEmpty {
                    Spacer().frame(height: 16)
                    SectionLabel(text: "最近拨号记录")
                    Spacer().frame(height: 8)
                    ScrollView(.horizontal, showsIndicators: false) {
                        HStack(spacing: 8) {
                            ForEach(vm.recentCodes, id: \.self) { code in
                                Button {
                                    digits = code
                                } label: {
                                    Text(RemoteCodeFormatter.format(code))
                                        .font(.caption.monospaced().weight(.semibold))
                                        .foregroundStyle(p.accent)
                                        .padding(.horizontal, 13)
                                        .padding(.vertical, 8)
                                        .background(p.surface)
                                        .clipShape(Capsule())
                                        .overlay(Capsule().stroke(p.border, lineWidth: 1))
                                }
                                .buttonStyle(.plain)
                            }
                        }
                    }
                }

                Spacer().frame(height: 16)

                HStack(spacing: 7) {
                    Image(systemName: "lock")
                        .font(.caption)
                        .foregroundStyle(p.textMuted)
                    Text("临时访客码每 10 分钟失效且不暴露永久设备码；此次连接不会获得对方账号权限。")
                        .font(.caption)
                        .foregroundStyle(p.textMuted)
                }
                .frame(maxWidth: .infinity)
                .padding(.horizontal, 14)
                .padding(.vertical, 10)
                .background(p.surface)
                .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
                .overlay(RoundedRectangle(cornerRadius: 14, style: .continuous).stroke(p.border, lineWidth: 1))

                Spacer().frame(height: 24)
            }
            .padding(.horizontal, 20)
        }
        .background(p.bg.ignoresSafeArea())
        .onAppear {
            forceTurn = vm.defaultTurn
        }
    }
}
