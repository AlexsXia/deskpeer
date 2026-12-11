import DeskPeerCore
import SwiftUI
import UIKit

/// Tactile N4 press physics ButtonStyle (spring scale + vertical dip + light haptic).
struct N4TactileButtonStyle: ButtonStyle {
    @Environment(\.accessibilityReduceMotion) private var reducedMotion

    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .scaleEffect(configuration.isPressed ? N4MotionTokensGen.pressScale : 1.0)
            .offset(y: configuration.isPressed ? 1.5 : 0.0)
            .animation(N4Motion.snappy(reduced: reducedMotion), value: configuration.isPressed)
    }
}

struct N4HeroCard<Content: View>: View {
    @Environment(\.n4Palette) private var n4
    var padding: CGFloat = N4TokensGen.spaceS5
    @ViewBuilder var content: () -> Content

    var body: some View {
        DeskPeerCard(variant: .hero, padding: padding) {
            content()
        }
        .environment(\.deskPeerThemeStyle, .n4(dark: n4.dark, highContrast: false))
    }
}

struct N4RaisedCard<Content: View>: View {
    @Environment(\.n4Palette) private var n4
    var padding: CGFloat = N4TokensGen.spaceS4
    @ViewBuilder var content: () -> Content

    var body: some View {
        DeskPeerCard(variant: .base, padding: padding) {
            content()
        }
        .environment(\.deskPeerThemeStyle, .n4(dark: n4.dark, highContrast: false))
    }
}

struct N4PrimaryButton: View {
    @Environment(\.n4Palette) private var n4
    @Environment(\.accessibilityReduceMotion) private var reducedMotion
    let title: String
    var icon: String? = nil
    var loading: Bool = false
    var disabled: Bool = false
    let action: () -> Void

    var body: some View {
        DeskPeerButton(
            label: title,
            variant: .primary,
            icon: icon,
            loading: loading,
            disabled: disabled,
            height: 48,
            padding: 16,
            radius: N4TokensGen.radiusMd,
            iconSize: 15,
            textStyleOverride: DeskPeerTextStyle(size: N4TokensGen.textBase, weight: 600),
            textMinimumScale: 1,
            disabledHidesShadow: true,
            loadingScale: 1,
            pressScale: N4MotionTokensGen.pressScale,
            pressOffsetY: 1.5,
            pressRespectsReduceMotion: false,
            pressAnimation: N4Motion.snappy(reduced: reducedMotion)
        ) {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            action()
        }
        .environment(\.deskPeerThemeStyle, .n4(dark: n4.dark, highContrast: false))
    }
}

struct N4SecondaryButton: View {
    @Environment(\.n4Palette) private var n4
    @Environment(\.accessibilityReduceMotion) private var reducedMotion
    let title: String
    var icon: String? = nil
    var danger: Bool = false
    var disabled: Bool = false
    let action: () -> Void

    var body: some View {
        DeskPeerButton(
            label: title,
            variant: danger ? .danger : .secondary,
            icon: icon,
            disabled: disabled,
            height: 44,
            padding: 16,
            radius: N4TokensGen.radiusMd,
            iconSize: 14,
            textStyleOverride: DeskPeerTextStyle(size: N4TokensGen.textBase, weight: 600),
            textMinimumScale: 1,
            disabledHidesShadow: true,
            pressScale: N4MotionTokensGen.pressScale,
            pressOffsetY: 1.5,
            pressRespectsReduceMotion: false,
            pressAnimation: N4Motion.snappy(reduced: reducedMotion),
            action: action
        )
        .environment(\.deskPeerThemeStyle, .n4(dark: n4.dark, highContrast: false))
    }
}

/// Signature Desktop-grade N4 SegmentedGroove with carved inner shadow and SwiftUI matchedGeometryEffect sliding thumb.
struct N4SegmentedRow: View {
    @Environment(\.n4Palette) private var n4
    @Environment(\.accessibilityReduceMotion) private var reducedMotion
    let items: [String]
    let selectedIndex: Int
    var disabledIndices: Set<Int> = []
    let onSelect: (Int) -> Void

    var body: some View {
        DeskPeerSegmented(
            items: items.map { DeskPeerSegmentItem($0) },
            selected: selectedIndex,
            disabledIndices: disabledIndices,
            disabledOpacity: 0.45,
            highlightOnHover: false,
            selectionAnimation: N4Motion.snappy(reduced: reducedMotion)
        ) { idx in
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            onSelect(idx)
        }
        .environment(\.deskPeerThemeStyle, .n4(dark: n4.dark, highContrast: false))
    }
}

struct N4StatusPill: View {
    @Environment(\.n4Palette) private var n4
    let text: String
    let fg: Color
    let bg: Color
    var dotColor: Color? = nil

    var body: some View {
        DeskPeerStatusPill(
            label: text,
            showDot: dotColor != nil,
            foreground: fg,
            background: bg,
            borderColor: fg.opacity(0.22),
            dotColor: dotColor,
            spacing: 6,
            fontWeight: 600,
            fixedSize: false
        )
        .environment(\.deskPeerThemeStyle, .n4(dark: n4.dark, highContrast: false))
    }
}

struct N4SectionLabel: View {
    @Environment(\.n4Palette) private var n4
    let text: String

    var body: some View {
        Text(text)
            .font(.system(size: N4TokensGen.textXs, weight: .semibold))
            .foregroundStyle(n4.textMuted)
            .padding(.leading, 4)
            .padding(.bottom, N4TokensGen.spaceS1)
    }
}

struct N4BottomBar: View {
    @Environment(\.n4Palette) private var n4
    @Environment(\.accessibilityReduceMotion) private var reducedMotion
    @Binding var selectedTab: AppTab
    let isLoggedIn: Bool

    private var items: [DeskPeerBarItem] {
        [
            DeskPeerBarItem(
                id: AppTab.devices.navigationID,
                label: isLoggedIn ? L10n.t("设备") : L10n.t("登录"),
                icon: isLoggedIn ? "desktopcomputer" : "person.crop.circle"
            ),
            DeskPeerBarItem(id: AppTab.guestCode.navigationID, label: L10n.t("远控码"), icon: "qrcode.viewfinder"),
            DeskPeerBarItem(id: AppTab.settings.navigationID, label: L10n.t("设置"), icon: "gearshape"),
        ]
    }

    private var floatingStyle: DeskPeerSurfaceStyle {
        DeskPeerSurfaceStyle(
            gradient: [n4.heroStart, n4.heroEnd],
            borderGradient: n4.chamferHero,
            borderWidth: n4.rimWidth,
            content: n4.textPrimary,
            shadow: DeskPeerShadow(color: n4.heroDropNear, radius: 10, x: 0, y: 4)
        )
    }

    var body: some View {
        DeskPeerBottomBarView(
            items: items,
            selected: selectedTab.navigationID,
            selectionAnimation: N4Motion.snappy(reduced: reducedMotion),
            selectedColor: n4.textPrimary,
            inactiveColor: n4.textMuted,
            floatingSurfaceStyle: floatingStyle
        ) { id in
            guard let tab = AppTab(navigationID: id), tab != selectedTab else { return }
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            selectedTab = tab
        }
        .padding(.horizontal, N4TokensGen.spaceS4)
        .padding(.vertical, N4TokensGen.spaceS2)
        .background(n4.canvasBg.ignoresSafeArea(edges: .bottom))
        .environment(\.deskPeerThemeStyle, .n4(dark: n4.dark, highContrast: false))
    }
}

/// 2x2 Ceramic mode selector for Desktop / File Transfer / Agent CLI / Remote Shell without cramped clipping.
struct N4SessionKindPicker: View {
    @Environment(\.n4Palette) private var n4
    @Environment(\.accessibilityReduceMotion) private var reducedMotion
    @Binding var selection: SessionKind

    private var modes: [(kind: SessionKind, title: String, icon: String)] {
        [
            (.desktop, L10n.t("远程桌面"), "desktopcomputer"),
            (.files, L10n.t("文件管理"), "folder.badge.gearshape"),
            (.agent, "Agent CLI", "sparkles"),
            (.shell, L10n.t("远程 Shell"), "terminal"),
        ]
    }

    var body: some View {
        let grooveShape = RoundedRectangle(cornerRadius: N4TokensGen.radiusMd, style: .continuous)
        let tileShape = RoundedRectangle(cornerRadius: N4TokensGen.radiusSm, style: .continuous)
        let columns = [GridItem(.flexible(), spacing: 6), GridItem(.flexible(), spacing: 6)]

        LazyVGrid(columns: columns, spacing: 6) {
            ForEach(modes, id: \.kind) { mode in
                let selected = (selection == mode.kind)
                Button {
                    if selection != mode.kind {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        withAnimation(N4Motion.snappy(reduced: reducedMotion)) {
                            selection = mode.kind
                        }
                    }
                } label: {
                    HStack(spacing: 6) {
                        Image(systemName: mode.icon)
                            .font(.system(size: 13, weight: .semibold))
                        Text(mode.title)
                            .font(.system(size: N4TokensGen.textSm, weight: .semibold))
                            .lineLimit(1)
                            .minimumScaleFactor(0.85)
                    }
                    .foregroundStyle(selected ? n4.textPrimary : n4.textMuted)
                    .frame(maxWidth: .infinity, minHeight: 38)
                    .padding(.horizontal, N4TokensGen.spaceS2)
                    .background {
                        if selected {
                            tileShape
                                .fill(n4.thumbGradient)
                                .overlay(tileShape.stroke(n4.chamferGradient(n4.chamferThumb), lineWidth: n4.rimWidth))
                                .shadow(color: n4.thumbDrop, radius: 2, x: 0, y: 1)
                        }
                    }
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
            }
        }
        .padding(4)
        .background(n4.grooveGradient, in: grooveShape)
        .overlay(grooveShape.stroke(n4.chamferGradient(n4.chamferGroove), lineWidth: n4.rimWidth))
    }
}
