import SwiftUI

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
                    toggleTrack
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

    private var toggleTrack: some View {
        DeskPeerSurface(
            role: isOn ? .primary : .groove,
            radius: theme.radii.pill,
            state: isOn ? [] : (hovered && !disabled ? .hovered : [])
        ) {
            ZStack(alignment: isOn ? .trailing : .leading) {
                Color.clear
                Circle()
                    .fill(isOn ? theme.colors.textOnPrimary : theme.colors.switchKnob)
                    .overlay(
                        Circle().stroke(
                            isOn ? Color.clear : theme.colors.divider,
                            lineWidth: 1
                        )
                    )
                    .frame(width: theme.recipes.toggleKnob, height: theme.recipes.toggleKnob)
                    .padding(3)
                    .shadow(color: knobShadow.color, radius: knobShadow.radius, x: knobShadow.x, y: knobShadow.y)
            }
            .frame(width: theme.recipes.toggleWidth, height: theme.recipes.toggleHeight)
        }
    }

    private var knobShadow: DeskPeerShadow {
        theme.surface(.thumb).shadow
            ?? DeskPeerShadow(color: .clear, radius: 0, x: 0, y: 0)
    }
}
