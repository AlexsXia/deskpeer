import DeskPeerCore
import SwiftUI

struct BrandLockup: View {
    @Environment(\.deskPeerPalette) private var p
    var compact: Bool = false

    var body: some View {
        HStack(spacing: 9) {
            DeskPeerMark(size: compact ? 28 : 32)
            VStack(alignment: .leading, spacing: 1) {
                Text("DeskPeer")
                    .font(.system(size: compact ? 16 : 18, weight: .semibold))
                    .tracking(-0.2)
                    .foregroundStyle(p.textPrimary)
                    .lineLimit(1)
                if !compact {
                    Text("12T OPTICAL")
                        .font(.system(size: 9.5, weight: .bold))
                        .tracking(1.2)
                        .foregroundStyle(p.accent)
                        .lineLimit(1)
                }
            }
        }
    }
}

struct Tactile12TButtonStyle: ButtonStyle {
    @Environment(\.accessibilityReduceMotion) private var reducedMotion

    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .scaleEffect(configuration.isPressed && !reducedMotion ? N4MotionTokensGen.pressScale : 1.0)
            .opacity(configuration.isPressed ? 0.92 : 1.0)
            .animation(N4Motion.snappy(reduced: reducedMotion), value: configuration.isPressed)
    }
}

struct PaperPanel<Content: View>: View {
    @Environment(\.deskPeerPalette) private var p
    @Environment(\.accessibilityReduceMotion) private var reducedMotion
    var highlighted: Bool = false
    var padding: CGFloat = 18
    @ViewBuilder var content: () -> Content

    var body: some View {
        DeskPeerCard(
            padding: padding,
            radius: 18,
            surfaceStyle: DeskPeerSurfaceStyle(
                fill: highlighted ? p.surfaceAlt : p.surface,
                border: highlighted ? p.accentBorder : p.border,
                borderWidth: 1,
                content: p.textPrimary
            ),
            clipsContent: true
        ) {
            content()
                .foregroundStyle(p.textPrimary)
        }
        .environment(\.deskPeerThemeStyle, .twelveT(dark: p.dark, highContrast: false))
        .animation(N4Motion.feedback(reduced: reducedMotion), value: highlighted)
    }
}

struct PrimaryActionButton: View {
    @Environment(\.deskPeerPalette) private var p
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
            radius: 14,
            iconSize: 15,
            textStyleOverride: DeskPeerTextStyle(size: 14.5, weight: 600),
            foregroundOverride: p.accentText,
            disabledForeground: p.textMuted,
            surfaceStyleOverride: DeskPeerSurfaceStyle(
                fill: p.accent,
                border: p.accent,
                borderWidth: 0,
                content: p.accentText
            ),
            disabledSurfaceStyle: DeskPeerSurfaceStyle(
                fill: p.surfaceAlt,
                border: .clear,
                borderWidth: 0,
                content: p.textMuted
            ),
            disabledOpacity: 1,
            loadingMode: .inline,
            loadingScale: 0.85,
            pressScale: N4MotionTokensGen.pressScale,
            pressOpacity: 0.92,
            pressAnimation: N4Motion.snappy(reduced: reducedMotion),
            action: action
        )
        .environment(\.deskPeerThemeStyle, .twelveT(dark: p.dark, highContrast: false))
        .animation(N4Motion.feedback(reduced: reducedMotion), value: disabled)
    }
}

struct SecondaryActionButton: View {
    @Environment(\.deskPeerPalette) private var p
    @Environment(\.accessibilityReduceMotion) private var reducedMotion
    let title: String
    var icon: String? = nil
    var disabled: Bool = false
    let action: () -> Void

    var body: some View {
        DeskPeerButton(
            label: title,
            variant: .secondary,
            icon: icon,
            disabled: disabled,
            height: 48,
            padding: 16,
            radius: 14,
            iconSize: 15,
            textStyleOverride: DeskPeerTextStyle(size: 14, weight: 500),
            iconForeground: p.accent,
            foregroundOverride: disabled ? p.textMuted : p.textPrimary,
            surfaceStyleOverride: DeskPeerSurfaceStyle(
                fill: p.surfaceAlt,
                border: p.controlBorder.opacity(0.65),
                borderWidth: 1,
                content: p.textPrimary
            ),
            disabledOpacity: 1,
            pressScale: N4MotionTokensGen.pressScale,
            pressOpacity: 0.92,
            pressAnimation: N4Motion.snappy(reduced: reducedMotion),
            action: action
        )
        .environment(\.deskPeerThemeStyle, .twelveT(dark: p.dark, highContrast: false))
        .animation(N4Motion.feedback(reduced: reducedMotion), value: disabled)
    }
}

struct StatusPill: View {
    @Environment(\.deskPeerPalette) private var p
    @Environment(\.accessibilityReduceMotion) private var reducedMotion
    let text: String
    let color: Color

    var body: some View {
        DeskPeerStatusPill(
            label: text,
            foreground: color,
            background: color.opacity(0.14),
            borderColor: color.opacity(0.35),
            dotColor: color,
            spacing: 6,
            fontWeight: 500
        )
        .environment(\.deskPeerThemeStyle, .twelveT(dark: p.dark, highContrast: false))
        .animation(N4Motion.feedback(reduced: reducedMotion), value: text)
    }
}

struct SectionLabel: View {
    @Environment(\.deskPeerPalette) private var p
    let text: String

    var body: some View {
        Text(text)
            .font(.caption.weight(.semibold))
            .foregroundStyle(p.textMuted)
            .lineLimit(1)
    }
}

struct OptionPillChip: View {
    @Environment(\.deskPeerPalette) private var p
    @Environment(\.accessibilityReduceMotion) private var reducedMotion
    let label: String
    let selected: Bool
    var filledAccent: Bool = true
    var disabled: Bool = false
    let action: () -> Void

    private var foreground: Color {
        selected
            ? (filledAccent ? p.accentText : p.accent)
            : p.textSecondary
    }

    private var fill: Color {
        selected
            ? (filledAccent ? p.accent : p.accentSoft)
            : p.surface
    }

    private var border: Color {
        selected
            ? (filledAccent ? p.accent : p.accentBorder)
            : p.border
    }

    var body: some View {
        DeskPeerButton(
            label: label,
            variant: .secondary,
            disabled: disabled,
            height: 44,
            padding: 10,
            radius: 999,
            textStyleOverride: DeskPeerTextStyle(size: 12, weight: 600),
            textMinimumScale: 0.82,
            foregroundOverride: foreground,
            surfaceStyleOverride: DeskPeerSurfaceStyle(
                fill: fill,
                border: border,
                borderWidth: 1,
                content: p.textPrimary
            ),
            disabledOpacity: 0.45,
            pressScale: N4MotionTokensGen.pressScale,
            pressOpacity: 0.92,
            pressAnimation: N4Motion.snappy(reduced: reducedMotion)
        ) {
            withAnimation(N4Motion.snappy(reduced: reducedMotion)) {
                action()
            }
        }
        .environment(\.deskPeerThemeStyle, .twelveT(dark: p.dark, highContrast: false))
        .animation(N4Motion.feedback(reduced: reducedMotion), value: selected)
    }
}

struct DeskPeerFieldBox<Content: View>: View {
    @Environment(\.deskPeerPalette) private var p
    @Environment(\.accessibilityReduceMotion) private var reducedMotion
    let label: String
    var error: String? = nil
    @ViewBuilder var content: () -> Content

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(label)
                .font(.caption.weight(.semibold))
                .foregroundStyle(error != nil ? p.danger : p.textSecondary)
            DeskPeerSurface(
                role: .groove,
                radius: 13,
                styleOverride: DeskPeerSurfaceStyle(
                    fill: p.surfaceAlt,
                    border: error != nil ? p.danger : p.controlBorder.opacity(0.85),
                    borderWidth: 1,
                    content: p.textPrimary
                )
            ) {
                HStack(spacing: 8) {
                    content()
                }
                .padding(.horizontal, 13)
                .frame(minHeight: 48)
                .foregroundStyle(p.textPrimary)
            }
            if let error, !error.isEmpty {
                Text(error)
                    .font(.caption)
                    .foregroundStyle(p.danger)
                    .padding(.leading, 4)
                    .transition(.opacity.combined(with: .move(edge: .top)))
            }
        }
        .environment(\.deskPeerThemeStyle, .twelveT(dark: p.dark, highContrast: false))
        .animation(N4Motion.feedback(reduced: reducedMotion), value: error)
    }
}

struct SessionKindGridPicker: View {
    @Binding var selection: SessionKind

    private let columns = [
        GridItem(.flexible(), spacing: 8),
        GridItem(.flexible(), spacing: 8),
    ]

    var body: some View {
        LazyVGrid(columns: columns, spacing: 8) {
            OptionPillChip(label: L10n.t("远程桌面"), selected: selection == .desktop, filledAccent: true) {
                selection = .desktop
            }
            OptionPillChip(label: L10n.t("文件管理"), selected: selection == .files, filledAccent: true) {
                selection = .files
            }
            OptionPillChip(label: "Agent CLI", selected: selection == .agent, filledAccent: true) {
                selection = .agent
            }
            OptionPillChip(label: L10n.t("远程 Shell"), selected: selection == .shell, filledAccent: true) {
                selection = .shell
            }
        }
    }
}
