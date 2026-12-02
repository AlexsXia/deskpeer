import DeskPeerCore
import SwiftUI

struct WelcomeView: View {
    @Environment(\.deskPeerPalette) private var p
    @EnvironmentObject private var vm: AppViewModel

    @State private var isRegister = false
    @State private var email = ""
    @State private var password = ""
    @State private var showServerSheet = false
    @State private var showGuestSheet = false
    @State private var serverInput = ""

    var body: some View {
        ScrollView {
            VStack(spacing: 18) {
                HStack(spacing: 12) {
                    DeskPeerMark(size: 48)
                    VStack(alignment: .leading, spacing: 2) {
                        Text("DeskPeer")
                            .font(.title2.bold())
                            .foregroundStyle(p.textPrimary)
                        Text("12T · 零信任 P2P 远程控制")
                            .font(.caption)
                            .foregroundStyle(p.textSecondary)
                    }
                    Spacer()
                }
                .padding(.top, 12)

                // Auth Card
                VStack(alignment: .leading, spacing: 14) {
                    Picker("模式", selection: $isRegister) {
                        Text("账号登录").tag(false)
                        Text("创建账号").tag(true)
                    }
                    .pickerStyle(.segmented)

                    VStack(alignment: .leading, spacing: 6) {
                        Text("邮箱")
                            .font(.caption.bold())
                            .foregroundStyle(p.textSecondary)
                        TextField("name@example.com", text: $email)
                            .textInputAutocapitalization(.never)
                            .keyboardType(.emailAddress)
                            .autocorrectionDisabled()
                            .padding(12)
                            .background(p.surfaceAlt)
                            .foregroundStyle(p.textPrimary)
                            .clipShape(RoundedRectangle(cornerRadius: 10))
                            .overlay(RoundedRectangle(cornerRadius: 10).stroke(p.border, lineWidth: 1))
                    }

                    VStack(alignment: .leading, spacing: 6) {
                        Text("密码")
                            .font(.caption.bold())
                            .foregroundStyle(p.textSecondary)
                        SecureField("至少 8 位密码", text: $password)
                            .padding(12)
                            .background(p.surfaceAlt)
                            .foregroundStyle(p.textPrimary)
                            .clipShape(RoundedRectangle(cornerRadius: 10))
                            .overlay(RoundedRectangle(cornerRadius: 10).stroke(p.border, lineWidth: 1))
                    }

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
                        Task { await vm.signIn(email: email, password: password, isRegister: isRegister) }
                    } label: {
                        HStack {
                            if vm.isBusy { ProgressView().tint(p.accentText) }
                            Text(isRegister ? "注册并登录" : "登录控制台")
                                .fontWeight(.bold)
                        }
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 13)
                        .background(p.accent)
                        .foregroundStyle(p.accentText)
                        .clipShape(RoundedRectangle(cornerRadius: 11))
                    }
                    .disabled(vm.isBusy || email.trimmingCharacters(in: .whitespaces).isEmpty || password.isEmpty)
                }
                .padding(18)
                .background(p.surface)
                .clipShape(RoundedRectangle(cornerRadius: 16))
                .overlay(RoundedRectangle(cornerRadius: 16).stroke(p.border, lineWidth: 1))

                // Quick Guest Mode Button
                Button {
                    showGuestSheet = true
                } label: {
                    HStack {
                        Image(systemName: "link")
                        Text("免登录 · 输入 9 位远控码快速接入")
                            .fontWeight(.semibold)
                        Spacer()
                        Image(systemName: "chevron.right")
                    }
                    .padding(15)
                    .background(p.surface)
                    .foregroundStyle(p.accent)
                    .clipShape(RoundedRectangle(cornerRadius: 14))
                    .overlay(RoundedRectangle(cornerRadius: 14).stroke(p.accentBorder, lineWidth: 1))
                }

                // Server Status Row
                Button {
                    serverInput = vm.serverURL
                    showServerSheet = true
                } label: {
                    HStack(spacing: 8) {
                        Circle()
                            .fill(vm.signalRTTMs != nil ? p.success : p.warning)
                            .frame(width: 8, height: 8)
                        Text(vm.serverURL)
                            .font(.caption.monospaced())
                            .foregroundStyle(p.textSecondary)
                            .lineLimit(1)
                        Spacer()
                        if let rtt = vm.signalRTTMs {
                            Text("\(rtt) ms")
                                .font(.caption.bold())
                                .foregroundStyle(p.success)
                        }
                        Text("更改")
                            .font(.caption.bold())
                            .foregroundStyle(p.accent)
                    }
                    .padding(13)
                    .background(p.surface)
                    .clipShape(RoundedRectangle(cornerRadius: 12))
                    .overlay(RoundedRectangle(cornerRadius: 12).stroke(p.border, lineWidth: 1))
                }
            }
            .padding(20)
        }
        .background(p.bg.ignoresSafeArea())
        .onAppear {
            if email.isEmpty { email = vm.lastEmail }
        }
        .sheet(isPresented: $showGuestSheet) {
            NavigationStack {
                GuestCodeView()
                    .navigationTitle("远控码接入")
                    .toolbar {
                        ToolbarItem(placement: .cancellationAction) {
                            Button("关闭") { showGuestSheet = false }
                        }
                    }
            }
        }
        .sheet(isPresented: $showServerSheet) {
            NavigationStack {
                Form {
                    Section("信令服务器地址") {
                        TextField("https://signal.syngnat.top:8443", text: $serverInput)
                            .textInputAutocapitalization(.never)
                            .autocorrectionDisabled()
                    }
                }
                .navigationTitle("服务器配置")
                .toolbar {
                    ToolbarItem(placement: .cancellationAction) {
                        Button("取消") { showServerSheet = false }
                    }
                    ToolbarItem(placement: .confirmationAction) {
                        Button("保存") {
                            Task {
                                await vm.updateServerURL(serverInput)
                                showServerSheet = false
                            }
                        }
                    }
                }
            }
        }
    }
}
