import DeskPeerCore
import SwiftUI

struct GuestCodeView: View {
    @Environment(\.deskPeerPalette) private var p
    @EnvironmentObject private var vm: AppViewModel

    @State private var codeInput = ""
    @State private var permMode = 0 // 0=full, 1=view, 2=files
    @State private var forceTurn = false

    private var normalizedDigits: String {
        RemoteCodeFormatter.normalize(codeInput)
    }

    private var selectedPermissions: Permissions {
        switch permMode {
        case 1:
            return Permissions(screen: true, mouse: false, keyboard: false, clipboard: false, files: false)
        case 2:
            return Permissions(screen: true, mouse: false, keyboard: false, clipboard: true, files: true)
        default:
            return Permissions(screen: true, mouse: true, keyboard: true, clipboard: true, files: true)
        }
    }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 16) {
                VStack(alignment: .leading, spacing: 12) {
                    Text("使用 9 位远控码快速接入")
                        .font(.headline.bold())
                        .foregroundStyle(p.textPrimary)
                    Text("无需登录同账号，被控端在弹出的零信任授权窗点击同意后立即建立 DTLS-SRTP P2P 加密隧道。")
                        .font(.caption)
                        .foregroundStyle(p.textSecondary)

                    // Segmented 3-group digit readout
                    HStack(spacing: 8) {
                        ForEach(0..<3, id: \.self) { g in
                            let chars = (0..<3).map { idx -> String in
                                let pos = g * 3 + idx
                                if pos < normalizedDigits.count {
                                    let i = normalizedDigits.index(normalizedDigits.startIndex, offsetBy: pos)
                                    return String(normalizedDigits[i])
                                }
                                return "•"
                            }.joined(separator: " ")
                            VStack(spacing: 2) {
                                Text(chars)
                                    .font(.title3.monospacedDigit().bold())
                                    .foregroundStyle(p.accent)
                                Text("SEG-\(g + 1)")
                                    .font(.caption2)
                                    .foregroundStyle(p.textSecondary)
                            }
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 12)
                            .background(p.stageBg)
                            .clipShape(RoundedRectangle(cornerRadius: 10))
                            .overlay(RoundedRectangle(cornerRadius: 10).stroke(p.border, lineWidth: 1))
                        }
                    }

                    TextField("输入 9 位数字远控码 (如 482 910 374)", text: $codeInput)
                        .keyboardType(.numberPad)
                        .padding(12)
                        .background(p.surfaceAlt)
                        .foregroundStyle(p.textPrimary)
                        .clipShape(RoundedRectangle(cornerRadius: 10))
                        .overlay(RoundedRectangle(cornerRadius: 10).stroke(p.border, lineWidth: 1))
                        .onChange(of: codeInput) { newVal in
                            let norm = RemoteCodeFormatter.normalize(newVal)
                            let formatted = RemoteCodeFormatter.formatSpaced(norm)
                            if formatted != newVal {
                                codeInput = formatted
                            }
                        }

                    Picker("权限预设", selection: $permMode) {
                        Text("完整控制").tag(0)
                        Text("仅查看").tag(1)
                        Text("文件传输").tag(2)
                    }
                    .pickerStyle(.segmented)

                    Toggle("手动启用 ONIE TURN 中继（仅当 P2P 失败）", isOn: $forceTurn)
                        .font(.caption)
                        .foregroundStyle(p.textSecondary)
                        .tint(p.accent)

                    if let err = vm.errorMessage, !err.isEmpty {
                        Text(err)
                            .font(.caption)
                            .foregroundStyle(p.danger)
                            .padding(10)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .background(p.dangerSoft)
                            .clipShape(RoundedRectangle(cornerRadius: 8))
                    }

                    Button {
                        Task { await vm.connectGuestCode(normalizedDigits, forceTurn: forceTurn, permissions: selectedPermissions) }
                    } label: {
                        HStack {
                            if vm.isBusy { ProgressView().tint(p.accentText) }
                            Text("建立安全远程连接 (P2P)")
                                .fontWeight(.bold)
                        }
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 13)
                        .background(normalizedDigits.count == 9 ? p.accent : p.surfaceAlt)
                        .foregroundStyle(normalizedDigits.count == 9 ? p.accentText : p.textSecondary)
                        .clipShape(RoundedRectangle(cornerRadius: 11))
                    }
                    .disabled(vm.isBusy || normalizedDigits.count != 9)
                }
                .padding(16)
                .background(p.surface)
                .clipShape(RoundedRectangle(cornerRadius: 16))
                .overlay(RoundedRectangle(cornerRadius: 16).stroke(p.border, lineWidth: 1))

                if !vm.recentCodes.isEmpty {
                    VStack(alignment: .leading, spacing: 10) {
                        Text("最近拨号记录")
                            .font(.subheadline.bold())
                            .foregroundStyle(p.textPrimary)
                        ForEach(vm.recentCodes, id: \.self) { code in
                            Button {
                                codeInput = RemoteCodeFormatter.formatSpaced(code)
                            } label: {
                                HStack {
                                    Circle().fill(p.success).frame(width: 7, height: 7)
                                    Text(RemoteCodeFormatter.format(code))
                                        .font(.subheadline.monospaced().bold())
                                        .foregroundStyle(p.accent)
                                    Spacer()
                                    Text("填入")
                                        .font(.caption.bold())
                                        .foregroundStyle(p.textSecondary)
                                }
                                .padding(12)
                                .background(p.surface)
                                .clipShape(RoundedRectangle(cornerRadius: 10))
                                .overlay(RoundedRectangle(cornerRadius: 10).stroke(p.border, lineWidth: 1))
                            }
                        }
                    }
                }
            }
            .padding(16)
        }
        .background(p.bg.ignoresSafeArea())
    }
}
