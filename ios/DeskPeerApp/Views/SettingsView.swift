import DeskPeerCore
import SwiftUI

struct SettingsView: View {
    @Environment(\.deskPeerPalette) private var p
    @EnvironmentObject private var vm: AppViewModel

    @State private var serverInput = ""

    var body: some View {
        Form {
            Section {
                HStack(spacing: 12) {
                    DeskPeerMark(size: 40)
                    VStack(alignment: .leading, spacing: 2) {
                        Text("DeskPeer for iOS")
                            .font(.headline.bold())
                        Text("版本 \(Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String ?? "0.0.40") · P2P-first")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                }
            }

            Section("外观与协议（账号同步）") {
                Picker("主题外观", selection: Binding(
                    get: { vm.colorMode },
                    set: { mode in Task { await vm.setColorMode(mode) } }
                )) {
                    Text("暗曜玫金 (Dark)").tag("dark")
                    Text("纸白 (Light)").tag("light")
                }

                Picker("默认视频编码", selection: Binding(
                    get: { vm.preferredCodec },
                    set: { codec in Task { await vm.setPreferredCodec(codec) } }
                )) {
                    Text("自动 (AV1/VP9/VP8)").tag("auto")
                    Text("AV1").tag("av1")
                    Text("VP9").tag("vp9")
                    Text("VP8").tag("vp8")
                }

                Toggle("默认启用 ONIE TURN 中继", isOn: Binding(
                    get: { vm.defaultTurn },
                    set: { v in Task { await vm.setDefaultTurn(v) } }
                ))
            }

            Section("信令服务器") {
                TextField("https://signal.syngnat.top:8443", text: $serverInput)
                    .textInputAutocapitalization(.never)
                    .autocorrectionDisabled()
                HStack {
                    Button("保存并测速") {
                        Task { await vm.updateServerURL(serverInput) }
                    }
                    Spacer()
                    if let rtt = vm.signalRTTMs {
                        Text("\(rtt) ms")
                            .foregroundStyle(p.success)
                    }
                }
            }

            if let user = vm.user {
                Section("账号与安全") {
                    LabeledContent("已登录", value: user.email)
                    LabeledContent("控制器密钥") {
                        Text("Ed25519 + X25519 Keychain")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                    Button("退出账号", role: .destructive) {
                        Task { await vm.signOut() }
                    }
                }
            }
        }
        .onAppear {
            serverInput = vm.serverURL
        }
    }
}
