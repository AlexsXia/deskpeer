import SwiftUI

@main
struct DeskPeerApp: App {
    @StateObject private var vm = AppViewModel()

    var body: some Scene {
        WindowGroup {
            RootContentView()
                .environmentObject(vm)
                .environment(\.deskPeerPalette, vm.palette)
                .preferredColorScheme(vm.colorMode.lowercased() == "light" ? .light : .dark)
                .task {
                    await vm.bootstrap()
                }
        }
    }
}

private struct RootContentView: View {
    @Environment(\.deskPeerPalette) private var p
    @EnvironmentObject private var vm: AppViewModel

    var body: some View {
        ZStack(alignment: .bottom) {
            if let engine = vm.activeSessionEngine {
                SessionView(engine: engine)
            } else if vm.user == nil {
                WelcomeView()
            } else {
                TabView {
                    HomeView()
                        .tabItem {
                            Label("设备", systemImage: "desktopcomputer")
                        }
                    GuestCodeView()
                        .tabItem {
                            Label("远控码", systemImage: "link")
                        }
                    SettingsView()
                        .tabItem {
                            Label("设置", systemImage: "gearshape")
                        }
                }
                .tint(p.accent)
            }

            if let toast = vm.toastMessage, !toast.isEmpty {
                Text(toast)
                    .font(.caption.bold())
                    .padding(.horizontal, 14)
                    .padding(.vertical, 9)
                    .background(p.surface)
                    .foregroundStyle(p.textPrimary)
                    .clipShape(Capsule())
                    .overlay(Capsule().stroke(p.accentBorder, lineWidth: 1))
                    .padding(.bottom, 64)
            }
        }
    }
}
