import DeskPeerCore
import SwiftUI
import UIKit

struct UpdatePromptSheet: View {
    @Environment(\.deskPeerPalette) private var p
    @Environment(\.openURL) private var openURL
    @EnvironmentObject private var vm: AppViewModel

    let release: AppReleaseInfo

    private var formattedSize: String {
        guard release.size > 0 else { return "" }
        return ByteCountFormatter.string(fromByteCount: release.size, countStyle: .file)
    }

    private var versionSubtitle: String {
        if formattedSize.isEmpty {
            return "v\(vm.currentAppVersion) → v\(release.version)"
        }
        return "v\(vm.currentAppVersion) → v\(release.version) · \(formattedSize)"
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: 12) {
                ZStack {
                    RoundedRectangle(cornerRadius: 14, style: .continuous)
                        .fill(p.accentSoft)
                    Image(systemName: "arrow.down.circle.fill")
                        .font(.system(size: 22))
                        .foregroundStyle(p.accent)
                }
                .frame(width: 44, height: 44)

                VStack(alignment: .leading, spacing: 3) {
                    Text(L10n.f("发现新版本 v%@", release.version))
                        .font(.title3.weight(.semibold))
                        .foregroundStyle(p.textPrimary)
                    Text(versionSubtitle)
                        .font(.caption)
                        .foregroundStyle(p.textMuted)
                }
                Spacer()
            }

            Spacer().frame(height: 16)
            SectionLabel(text: L10n.t("更新内容"))
            Spacer().frame(height: 8)

            ScrollView {
                Text(release.releaseNotes.isEmpty ? L10n.t("此版本暂无更新说明。") : release.releaseNotes)
                    .font(.subheadline)
                    .foregroundStyle(release.releaseNotes.isEmpty ? p.textMuted : p.textPrimary)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(14)
            }
            .frame(minHeight: 88, maxHeight: 240)
            .background(p.surfaceAlt)
            .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
            .overlay(RoundedRectangle(cornerRadius: 14, style: .continuous).stroke(p.border, lineWidth: 1))

            Spacer().frame(height: 10)
            Text(L10n.t("下载完成后将自动打开系统分享/安装菜单，可选择 TrollStore、AltStore、SideStore 或“存储到文件”安装。"))
                .font(.caption)
                .foregroundStyle(p.textMuted)

            if vm.updateState.downloading {
                Spacer().frame(height: 12)
                VStack(alignment: .leading, spacing: 6) {
                    HStack {
                        Text(L10n.t("正在下载安装包…"))
                            .font(.caption)
                            .foregroundStyle(p.textSecondary)
                        Spacer()
                        Text("\(Int((vm.updateState.downloadProgress * 100).rounded()))%")
                            .font(.caption.weight(.semibold))
                            .foregroundStyle(p.accent)
                    }
                    ProgressView(value: vm.updateState.downloadProgress, total: 1.0)
                        .tint(p.accent)
                }
            }

            if let err = vm.updateState.errorMessage, !err.isEmpty {
                Spacer().frame(height: 10)
                Text(err)
                    .font(.caption)
                    .foregroundStyle(p.danger)
                    .padding(10)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(p.dangerSoft)
                    .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
            }

            Spacer().frame(height: 18)
            if vm.updateState.downloading {
                HStack(spacing: 10) {
                    SecondaryActionButton(title: L10n.t("取消下载")) {
                        vm.cancelUpdateDownload()
                    }
                    .frame(maxWidth: 132)

                    PrimaryActionButton(
                        title: L10n.t("后台下载"),
                        icon: "arrow.down.circle"
                    ) {
                        vm.skipUpdate()
                    }
                }
            } else {
                HStack(spacing: 10) {
                    SecondaryActionButton(title: L10n.t("跳过")) {
                        vm.skipUpdate()
                    }
                    .frame(maxWidth: 132)

                    PrimaryActionButton(
                        title: vm.updateState.downloadedFileURL != nil ? L10n.t("打开安装包") : L10n.t("下载并安装"),
                        icon: "arrow.down.circle"
                    ) {
                        Task { await vm.downloadAndInstallUpdate() }
                    }
                }
            }

            if let releaseUrl = release.releaseUrl ?? URL(string: release.ipaUrl.absoluteString) {
                Spacer().frame(height: 10)
                Button {
                    openURL(releaseUrl)
                } label: {
                    Text(L10n.t("在浏览器打开下载页"))
                        .font(.caption.weight(.medium))
                        .foregroundStyle(p.accent)
                        .frame(maxWidth: .infinity, minHeight: 32)
                }
                .buttonStyle(.plain)
            }
        }
        .padding(20)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .background(p.bg.ignoresSafeArea())
    }
}

struct ActivityShareView: UIViewControllerRepresentable {
    let fileURL: URL

    func makeUIViewController(context: Context) -> UIActivityViewController {
        let controller = UIActivityViewController(activityItems: [fileURL], applicationActivities: nil)
        if let popover = controller.popoverPresentationController {
            let rootView = UIApplication.shared.connectedScenes
                .compactMap { $0 as? UIWindowScene }
                .flatMap { $0.windows }
                .first { $0.isKeyWindow }?
                .rootViewController?
                .view
            popover.sourceView = rootView
            if let rootView {
                popover.sourceRect = CGRect(x: rootView.bounds.midX, y: rootView.bounds.midY, width: 0, height: 0)
            }
            popover.permittedArrowDirections = []
        }
        return controller
    }

    func updateUIViewController(_ uiViewController: UIActivityViewController, context: Context) {}
}
