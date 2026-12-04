import DeskPeerCore
import SwiftUI

struct N4WelcomeView: View {
    @EnvironmentObject private var vm: AppViewModel
    @Environment(\.n4Palette) private var n4
    @Environment(\.accessibilityReduceMotion) private var reducedMotion
    let onOpenGuest: () -> Void

    @State private var modeIndex = 0 // 0=Login, 1=Register (top-anchored per L-022)
    @State private var email = ""
    @State private var password = ""
    @State private var confirm = ""
    @State private var showPassword = false
    @State private var localError: String?
    @State private var showServerSheet = false
    @State private var serverInput = ""
    @FocusState private var focusedField: Field?

    private enum Field { case email, password, confirm }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: N4TokensGen.spaceS4) {
                HStack {
                    HStack(spacing: N4TokensGen.spaceS3) {
                        N4BrandMark(size: 38)
                        VStack(alignment: .leading, spacing: 2) {
                            Text("DeskPeer")
                                .font(.system(size: N4TokensGen.textLg, weight: .bold))
                                .foregroundStyle(n4.textPrimary)
                            Text("SELF-HOSTED · P2P ENCRYPTED")
                                .font(.system(size: N4TokensGen.textXs))
                                .foregroundStyle(n4.textMuted)
                        }
                    }
                    Spacer()
                    let rttLabel = vm.signalRTTMs.map { ApiClient.formatRttBadge(rttMs: $0, edgePop: vm.signalEdgePop) } ?? "未连接"
                    Button {
                        serverInput = ApiClient.editableServerURL(vm.serverURL)
                        showServerSheet = true
                    } label: {
                        N4StatusPill(
                            text: rttLabel,
                            fg: vm.signalRTTMs != nil ? n4.success : n4.textMuted,
                            bg: vm.signalRTTMs != nil ? n4.successSoft : n4.grooveStart,
                            dotColor: vm.signalRTTMs != nil ? n4.successIndicator : n4.textMuted
                        )
                    }
                    .buttonStyle(.plain)
                }

                // Top-anchored auth card (L-022)
                N4HeroCard(padding: N4TokensGen.spaceS5) {
                    Text(modeIndex == 0 ? "欢迎回来" : "创建账号")
                        .font(.system(size: N4TokensGen.textXl, weight: .bold))
                        .foregroundStyle(n4.textPrimary)
                    Spacer().frame(height: 4)
                    Text("登录后管理你的受控电脑，或直接使用远控码协助他人。")
                        .font(.system(size: N4TokensGen.textSm))
                        .foregroundStyle(n4.textSecondary)
                    Spacer().frame(height: N4TokensGen.spaceS4)

                    N4SegmentedRow(items: ["登录", "注册账号"], selectedIndex: modeIndex) { idx in
                        withAnimation(N4Motion.soft(reduced: reducedMotion)) {
                            modeIndex = idx
                            localError = nil
                        }
                    }
                    Spacer().frame(height: N4TokensGen.spaceS4)

                    VStack(spacing: N4TokensGen.spaceS3) {
                        N4FieldBox(label: "邮箱", focused: focusedField == .email) {
                            TextField("name@example.com", text: $email)
                                .textInputAutocapitalization(.never)
                                .keyboardType(.emailAddress)
                                .autocorrectionDisabled()
                                .focused($focusedField, equals: .email)
                        }

                        N4FieldBox(label: "密码", focused: focusedField == .password) {
                            HStack {
                                if showPassword {
                                    TextField("至少 6 位，不含空格", text: $password)
                                        .textInputAutocapitalization(.never)
                                        .autocorrectionDisabled()
                                        .focused($focusedField, equals: .password)
                                } else {
                                    SecureField("至少 6 位，不含空格", text: $password)
                                        .focused($focusedField, equals: .password)
                                }
                                Button {
                                    showPassword.toggle()
                                } label: {
                                    Image(systemName: showPassword ? "eye.slash" : "eye")
                                        .foregroundStyle(n4.textMuted)
                                }
                                .buttonStyle(.plain)
                            }
                        }

                        if modeIndex == 1 {
                            N4FieldBox(label: "确认密码", focused: focusedField == .confirm) {
                                SecureField("再次输入密码", text: $confirm)
                                    .focused($focusedField, equals: .confirm)
                            }
                            .transition(.move(edge: .top).combined(with: .opacity))
                        }
                    }
                    .animation(N4Motion.soft(reduced: reducedMotion), value: modeIndex)

                    if let err = localError ?? vm.errorMessage, !err.isEmpty {
                        Spacer().frame(height: N4TokensGen.spaceS2)
                        Text(err)
                            .font(.system(size: N4TokensGen.textXs, weight: .medium))
                            .foregroundStyle(n4.danger)
                    }

                    Spacer().frame(height: N4TokensGen.spaceS4)
                    N4PrimaryButton(
                        title: modeIndex == 0 ? "登录" : "创建账号",
                        icon: "arrow.right",
                        loading: vm.isBusy
                    ) {
                        submit()
                    }
                }

                N4RaisedCard(padding: N4TokensGen.spaceS4) {
                    Text("已有远控码？")
                        .font(.system(size: N4TokensGen.textMd, weight: .semibold))
                        .foregroundStyle(n4.textPrimary)
                    Spacer().frame(height: 4)
                    Text("无需账号即可通过 9 位远控码或固定设备码发起远程协助。")
                        .font(.system(size: N4TokensGen.textSm))
                        .foregroundStyle(n4.textSecondary)
                    Spacer().frame(height: N4TokensGen.spaceS3)
                    N4SecondaryButton(title: "使用远控码连接", icon: "qrcode.viewfinder", action: onOpenGuest)
                }
            }
            .padding(.horizontal, N4TokensGen.spaceS4)
            .padding(.vertical, N4TokensGen.spaceS3)
        }
        .background(n4.canvasBg.ignoresSafeArea())
        .onAppear {
            if email.isEmpty { email = vm.lastEmail }
        }
        .sheet(isPresented: $showServerSheet) {
            serverConfigSheet
                .presentationDetents([.medium])
        }
    }

    private func submit() {
        let trimmed = email.trimmingCharacters(in: .whitespacesAndNewlines)
        guard trimmed.contains("@"), trimmed.contains(".") else {
            localError = "请输入有效的邮箱地址。"
            return
        }
        guard !password.isEmpty else {
            localError = "请输入密码。"
            return
        }
        if modeIndex == 1 {
            if password.contains(where: { $0.isWhitespace }) {
                localError = "密码不能包含空格。"
                return
            }
            if password.count < 6 {
                localError = "密码至少需要 6 个字符。"
                return
            }
            if confirm != password {
                localError = "两次输入的密码不一致。"
                return
            }
        }
        localError = nil
        Task { await vm.signIn(email: trimmed, password: password, isRegister: modeIndex == 1) }
    }

    private var serverConfigSheet: some View {
        VStack(alignment: .leading, spacing: N4TokensGen.spaceS3) {
            Text("信令服务器地址")
                .font(.system(size: N4TokensGen.textLg, weight: .bold))
                .foregroundStyle(n4.textPrimary)
            Text("留空使用默认官方节点，或填写你的自建 HTTPS 端点。")
                .font(.system(size: N4TokensGen.textSm))
                .foregroundStyle(n4.textSecondary)
            N4FieldBox(label: "服务器地址", focused: true) {
                TextField("https://signal.example.com:8443", text: $serverInput)
                    .textInputAutocapitalization(.never)
                    .autocorrectionDisabled()
            }
            HStack(spacing: N4TokensGen.spaceS2) {
                N4SecondaryButton(title: "测速") {
                    Task { await vm.pingServer(manual: true) }
                }
                N4PrimaryButton(title: "保存") {
                    Task {
                        await vm.updateServerURL(serverInput)
                        showServerSheet = false
                    }
                }
            }
            Spacer()
        }
        .padding(N4TokensGen.spaceS5)
        .background(n4.canvasBg.ignoresSafeArea())
    }
}
