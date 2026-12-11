import SwiftUI

/// Visual-only switch shared by toggle rows and theme wrappers. Geometry,
/// surfaces, knob colors and animation are overridable so the ceramic N4 kit
/// keeps its spring, groove and shadow recipe.
struct DeskPeerToggleSwitch: View {
    @Environment(\.deskPeerThemeStyle) private var theme
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @Binding var isOn: Bool

    var disabled: Bool = false
    var hovered: Bool = false
    /// When false the track is decorative and the enclosing row owns the tap.
    var interactive: Bool = true
    var onChange: ((Bool) -> Void)?
    var animation: Animation?
    var width: CGFloat?
    var height: CGFloat?
    var knobSize: CGFloat?
    var onSurfaceOverride: DeskPeerSurfaceStyle?
    var offSurfaceOverride: DeskPeerSurfaceStyle?
    var knobOnColor: Color?
    var knobOffColor: Color?
    var knobBorderOnColor: Color?
    var knobBorderOffColor: Color?
    var knobShadow: DeskPeerShadow?

    private var trackWidth: CGFloat { width ?? theme.recipes.toggleWidth }
    private var trackHeight: CGFloat { height ?? theme.recipes.toggleHeight }
    private var knobDiameter: CGFloat { knobSize ?? theme.recipes.toggleKnob }

    private var trackState: DeskPeerSurfaceState {
        (hovered && !disabled && !isOn) ? .hovered : []
    }

    private var resolvedKnobFill: Color {
        isOn ? (knobOnColor ?? theme.colors.textOnPrimary) : (knobOffColor ?? theme.colors.switchKnob)
    }

    private var resolvedKnobBorder: Color {
        isOn ? (knobBorderOnColor ?? .clear) : (knobBorderOffColor ?? theme.colors.divider)
    }

    private var resolvedKnobShadow: DeskPeerShadow? {
        knobShadow ?? theme.surface(.thumb).shadow
    }

    var body: some View {
        Group {
            if interactive {
                Button(action: toggle) {
                    track
                }
                .buttonStyle(.plain)
                .disabled(disabled)
            } else {
                track
            }
        }
        .opacity(disabled ? theme.recipes.disabledOpacity : 1)
        .accessibilityValue(isOn ? "1" : "0")
    }

    private var track: some View {
        DeskPeerSurface(
            role: isOn ? .primary : .groove,
            radius: theme.radii.pill,
            state: trackState,
            styleOverride: isOn ? onSurfaceOverride : offSurfaceOverride
        ) {
            ZStack(alignment: isOn ? .trailing : .leading) {
                Color.clear
                Circle()
                    .fill(resolvedKnobFill)
                    .overlay(Circle().stroke(resolvedKnobBorder, lineWidth: 1))
                    .frame(width: knobDiameter, height: knobDiameter)
                    .padding(3)
                    .shadow(
                        color: resolvedKnobShadow?.color ?? .clear,
                        radius: resolvedKnobShadow?.radius ?? 0,
                        x: resolvedKnobShadow?.x ?? 0,
                        y: resolvedKnobShadow?.y ?? 0
                    )
            }
            .frame(width: trackWidth, height: trackHeight)
        }
    }

    private func toggle() {
        guard !disabled else { return }
        let next = !isOn
        withAnimation(animation ?? DeskPeerMotion.selection(reduced: reduceMotion)) {
            isOn = next
        }
        onChange?(next)
    }
}

/// Switch row. The whole row is the hit target; the track uses the primary
/// surface when on and the groove surface when off so the state is unmistakable
/// (L-029), with the knob and colors coming from the theme.
struct DeskPeerToggleRow: View {
    @Environment(\.deskPeerThemeStyle) private var theme
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @State private var hovered = false

    @Binding var isOn: Bool
    var title: String
    var subtitle: String?
    var disabled: Bool = false
    var onChange: ((Bool) -> Void)?

    private var state: DeskPeerSurfaceState {
        var state: DeskPeerSurfaceState = []
        if hovered && !disabled { state.insert(.hovered) }
        if isOn && !disabled { state.insert(.selected) }
        return state
    }

    var body: some View {
        Button {
            guard !disabled else { return }
            let next = !isOn
            withAnimation(DeskPeerMotion.selection(reduced: reduceMotion)) {
                isOn = next
            }
            onChange?(next)
        } label: {
            DeskPeerSurface(
                role: .listRow,
                radius: theme.recipes.row.radius,
                state: state
            ) {
                HStack(spacing: theme.spacing.md) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(title)
                            .deskPeerFont(theme.text[.label].weighted(500))
                            .foregroundStyle(theme.colors.textPrimary)
                            .lineLimit(1)
                        if let subtitle, !subtitle.isEmpty {
                            Text(subtitle)
                                .deskPeerFont(theme.text[.caption])
                                .foregroundStyle(theme.colors.textMuted)
                                .lineLimit(2)
                        }
                    }
                    Spacer(minLength: theme.spacing.sm)
                    DeskPeerToggleSwitch(
                        isOn: $isOn,
                        disabled: disabled,
                        hovered: hovered,
                        interactive: false
                    )
                }
                .padding(.vertical, theme.spacing.sm)
                .padding(.horizontal, theme.spacing.md)
            }
        }
        .buttonStyle(.plain)
        .disabled(disabled)
        .opacity(disabled ? theme.recipes.disabledOpacity : 1)
        .onHover { inside in
            hovered = inside
        }
        .animation(DeskPeerMotion.feedback(reduced: reduceMotion), value: hovered)
        .accessibilityLabel(title)
        .accessibilityValue(isOn ? "1" : "0")
    }

}
