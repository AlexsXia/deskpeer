import SwiftUI

enum AppTab: Hashable {
    case devices
    case guestCode
    case settings
}

@main
struct DeskPeerApp: App {
    @UIApplicationDelegateAdaptor(DeskPeerAppDelegate.self) private var appDelegate
    @StateObject private var vm = AppViewModel()

    private var overriddenColorScheme: ColorScheme? {
        switch vm.colorMode.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() {
        case "light":
            return .light
        case "dark":
            return .dark
        default:
            return nil
        }
    }

    var body: some Scene {
        WindowGroup {
            RootContentView()
                .environmentObject(vm)
                .preferredColorScheme(overriddenColorScheme)
                .task {
                    await vm.bootstrap()
                }
        }
    }
}

private struct RootContentView: View {
    @Environment(\.colorScheme) private var systemColorScheme
    @Environment(\.scenePhase) private var scenePhase
    @EnvironmentObject private var vm: AppViewModel
    @State private var selectedTab: AppTab = .devices

    private var p: DeskPeerPalette {
        let dark: Bool
        switch vm.colorMode.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() {
        case "light":
            dark = false
        case "dark":
            dark = true
        default:
            dark = (systemColorScheme == .dark)
        }
        return DeskPeerPalette.resolve(preset: vm.themePreset, dark: dark)
    }

    var body: some View {
        ZStack(alignment: .bottom) {
            if let engine = vm.activeSessionEngine {
                SessionView(engine: engine)
                    .id(ObjectIdentifier(engine))
            } else {
                VStack(spacing: 0) {
                    Group {
                        switch selectedTab {
                        case .devices:
                            if vm.user == nil {
                                WelcomeView(onOpenGuest: { selectedTab = .guestCode })
                            } else {
                                HomeView(
                                    onOpenGuest: { selectedTab = .guestCode },
                                    onOpenSettings: { selectedTab = .settings }
                                )
                            }
                        case .guestCode:
                            GuestCodeView()
                        case .settings:
                            SettingsView(
                                onOpenSignIn: { selectedTab = .devices },
                                onSignedOut: { selectedTab = .devices }
                            )
                        }
                    }
                    .frame(maxWidth: .infinity, maxHeight: .infinity)

                    DeskPeerBottomBar(selectedTab: $selectedTab, isLoggedIn: vm.user != nil)
                }
                .background(p.bg.ignoresSafeArea())
            }

            if let toast = vm.toastMessage, !toast.isEmpty {
                Text(toast)
                    .font(.caption.bold())
                    .multilineTextAlignment(.center)
                    .padding(.horizontal, 16)
                    .padding(.vertical, 10)
                    .background(p.surface)
                    .foregroundStyle(p.textPrimary)
                    .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
                    .overlay(RoundedRectangle(cornerRadius: 14, style: .continuous).stroke(p.accentBorder, lineWidth: 1))
                    .padding(.horizontal, 16)
                    .padding(.bottom, vm.activeSessionEngine == nil ? 74 : 24)
                    .allowsHitTesting(false)
            }
        }
        .environment(\.deskPeerPalette, p)
        .onChange(of: scenePhase) { phase in
            if phase == .active {
                vm.presentPendingInstallIfNeeded()
            }
        }
        .sheet(item: $vm.downloadedIpaShareItem) { item in
            ActivityShareView(fileURL: item.fileURL)
        }
    }
}

private struct DeskPeerBottomBar: View {
    @Environment(\.deskPeerPalette) private var p
    @Binding var selectedTab: AppTab
    let isLoggedIn: Bool

    var body: some View {
        VStack(spacing: 0) {
            Rectangle()
                .fill(p.border)
                .frame(height: 1)
            HStack(spacing: 4) {
                bottomItem(
                    title: isLoggedIn ? "设备" : "登录",
                    icon: isLoggedIn ? "desktopcomputer" : "person.crop.circle",
                    tab: .devices
                )
                bottomItem(title: "远控码", icon: "qrcode.viewfinder", tab: .guestCode)
                bottomItem(title: "设置", icon: "gearshape", tab: .settings)
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 6)
        }
        .background(p.surface.ignoresSafeArea(edges: .bottom))
    }

    private func bottomItem(title: String, icon: String, tab: AppTab) -> some View {
        let selected = (selectedTab == tab)
        return Button {
            selectedTab = tab
        } label: {
            VStack(spacing: 3) {
                Capsule()
                    .fill(selected ? p.accent : Color.clear)
                    .frame(width: 20, height: 3)
                Image(systemName: icon)
                    .font(.system(size: 18, weight: selected ? .semibold : .regular))
                Text(title)
                    .font(.caption2.weight(.medium))
                    .lineLimit(1)
            }
            .foregroundStyle(selected ? p.accent : p.textMuted)
            .frame(maxWidth: .infinity, minHeight: 46)
            .padding(.vertical, 4)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityAddTraits(selected ? .isSelected : [])
    }
}
