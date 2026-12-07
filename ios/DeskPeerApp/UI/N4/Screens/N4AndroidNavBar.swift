import DeskPeerCore
import SwiftUI
import UIKit

/// Expanded Android system navigation & hardware control bar shown inside N4 session controls.
struct N4AndroidNavBar: View {
    @Environment(\.n4Palette) private var n4
    let chrome: SessionChromeSnapshot
    let hapticEnabled: Bool
    let onSystemAction: (String) -> Void
    let onToggleScreenOff: () -> Void

    var body: some View {
        let actions = InputMappings.androidNavActions(
            supportedActions: chrome.supportedSystemActions,
            screenOffSupported: chrome.screenOffSupported
        )
        let shape = RoundedRectangle(cornerRadius: N4TokensGen.radiusLg, style: .continuous)
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: N4TokensGen.spaceS1) {
                ForEach(actions) { item in
                    let isActive = item.isScreenOffToggle && chrome.screenOffActive
                    let label = isActive ? L10n.t("息屏中") : item.label
                    let icon = item.isScreenOffToggle
                        ? (chrome.screenOffActive ? "moon.fill" : "moon")
                        : item.systemImage
                    navButton(
                        title: label,
                        icon: icon,
                        active: isActive,
                        disabled: !chrome.permissions.screen || (!chrome.permissions.mouse && !chrome.permissions.keyboard)
                    ) {
                        if hapticEnabled {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        }
                        if item.isScreenOffToggle {
                            onToggleScreenOff()
                        } else {
                            onSystemAction(item.action)
                        }
                    }
                }
            }
            .padding(.horizontal, N4TokensGen.spaceS2)
            .padding(.vertical, 6)
        }
        .background(n4.stageSurface.opacity(0.94), in: shape)
        .overlay(shape.stroke(n4.stageBorder, lineWidth: 1))
        .padding(.horizontal, N4TokensGen.spaceS3)
    }

    private func navButton(
        title: String,
        icon: String,
        active: Bool,
        disabled: Bool,
        action: @escaping () -> Void
    ) -> some View {
        let shape = RoundedRectangle(cornerRadius: N4TokensGen.radiusSm, style: .continuous)
        return Button(action: action) {
            VStack(spacing: 3) {
                Image(systemName: icon)
                    .font(.system(size: 15, weight: .semibold))
                Text(title)
                    .font(.system(size: N4TokensGen.textXs, weight: active ? .bold : .medium))
                    .lineLimit(1)
            }
            .foregroundStyle(active ? n4.stageAccentText : n4.stageText)
            .frame(minWidth: 52, minHeight: 44)
            .padding(.horizontal, 6)
            .background(active ? n4.stageAccent : n4.stageRaised, in: shape)
            .overlay(shape.stroke(active ? n4.stageAccent : n4.stageBorder, lineWidth: 1))
        }
        .buttonStyle(.plain)
        .disabled(disabled)
        .opacity(disabled ? 0.42 : 1)
        .accessibilityLabel(title)
        .accessibilityAddTraits(active ? [.isSelected] : [])
    }
}

/// Compact always-reachable Android Back / Home / Recents capsule (plus Screen Off indicator when active).
struct N4AndroidQuickNavPill: View {
    @Environment(\.n4Palette) private var n4
    let chrome: SessionChromeSnapshot
    let hapticEnabled: Bool
    let onSystemAction: (String) -> Void
    let onToggleScreenOff: () -> Void

    var body: some View {
        let canAct = chrome.permissions.screen && (chrome.permissions.mouse || chrome.permissions.keyboard)
        HStack(spacing: 4) {
            quickButton(icon: "chevron.backward", label: L10n.t("返回"), disabled: !canAct) {
                fireAction(InputMappings.systemActionNavBack)
            }
            quickButton(icon: "house", label: L10n.t("主页"), disabled: !canAct) {
                fireAction(InputMappings.systemActionNavHome)
            }
            quickButton(icon: "square.on.square", label: L10n.t("最近"), disabled: !canAct) {
                fireAction(InputMappings.systemActionNavRecents)
            }
            if chrome.screenOffActive {
                Button {
                    if hapticEnabled {
                        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                    }
                    onToggleScreenOff()
                } label: {
                    HStack(spacing: 4) {
                        Image(systemName: "moon.fill")
                            .font(.system(size: 12, weight: .semibold))
                        Text(L10n.t("息屏中"))
                            .font(.system(size: N4TokensGen.textXs, weight: .bold))
                            .lineLimit(1)
                    }
                    .foregroundStyle(n4.stageAccentText)
                    .padding(.horizontal, 10)
                    .frame(height: 32)
                    .background(n4.stageAccent, in: Capsule())
                }
                .buttonStyle(.plain)
                .disabled(!canAct)
                .opacity(canAct ? 1 : 0.42)
                .accessibilityLabel(L10n.t("息屏中"))
                .accessibilityAddTraits(.isSelected)
            }
        }
        .padding(.horizontal, 6)
        .padding(.vertical, 4)
        .background(n4.stageSurface.opacity(0.92), in: Capsule())
        .overlay(Capsule().stroke(n4.stageBorder, lineWidth: 1))
    }

    private func fireAction(_ action: String) {
        if hapticEnabled {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
        }
        onSystemAction(action)
    }

    private func quickButton(
        icon: String,
        label: String,
        disabled: Bool,
        action: @escaping () -> Void
    ) -> some View {
        Button(action: action) {
            Image(systemName: icon)
                .font(.system(size: 14, weight: .semibold))
                .foregroundStyle(n4.stageText)
                .frame(width: 40, height: 32)
                .background(n4.stageRaised, in: Capsule())
        }
        .buttonStyle(.plain)
        .disabled(disabled)
        .opacity(disabled ? 0.42 : 1)
        .accessibilityLabel(label)
    }
}

/// Positions N4AndroidQuickNavPill at the bottom of the video stage when controls are collapsed.
struct N4AndroidQuickNavOverlay: View {
    let chrome: SessionChromeSnapshot
    let hapticEnabled: Bool
    let onSystemAction: (String) -> Void
    let onToggleScreenOff: () -> Void

    var body: some View {
        VStack {
            Spacer()
            N4AndroidQuickNavPill(
                chrome: chrome,
                hapticEnabled: hapticEnabled,
                onSystemAction: onSystemAction,
                onToggleScreenOff: onToggleScreenOff
            )
            .padding(.bottom, 12)
        }
    }
}

/// Chooses Android nav bar or desktop keyboard shortcut strip above N4SessionToolRail.
struct N4SessionActionStrip: View {
    let chrome: SessionChromeSnapshot
    let hapticEnabled: Bool
    let onSystemAction: (String) -> Void
    let onToggleScreenOff: () -> Void
    let onSendShortcut: ([String], String) -> Void

    var body: some View {
        if chrome.hasMobileNav {
            N4AndroidNavBar(
                chrome: chrome,
                hapticEnabled: hapticEnabled,
                onSystemAction: onSystemAction,
                onToggleScreenOff: onToggleScreenOff
            )
        } else if chrome.permissions.keyboard {
            N4SessionShortcutStrip(targetPlatform: chrome.targetPlatform, onSendShortcut: onSendShortcut)
        }
    }
}
