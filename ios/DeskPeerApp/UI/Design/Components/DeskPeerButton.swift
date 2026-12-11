import SwiftUI

enum DeskPeerButtonVariant: String, CaseIterable, Sendable {
    case primary
    case secondary
    case danger
    case dangerSolid
}

/// Semantic button shared by all three themes. Geometry and colors come from
/// the resolved theme style; the component only owns layout and state.
struct DeskPeerButton: View {
    @Environment(\.deskPeerThemeStyle) private var theme
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @State private var hovered = false

    let label: String
    var variant: DeskPeerButtonVariant = .primary
    var icon: String?
    var trailingIcon: String?
    var loading: Bool = false
    var disabled: Bool = false
    var fullWidth: Bool = true
    var height: CGFloat?
    var padding: CGFloat?
    var radius: CGFloat?
    let action: () -> Void

    private var recipe: DeskPeerButtonRecipe {
        switch variant {
        case .primary: return theme.recipes.primaryButton
        case .secondary: return theme.recipes.secondaryButton
        case .danger: return theme.recipes.dangerButton
        case .dangerSolid: return theme.recipes.dangerSolidButton
        }
    }

    private var textStyle: DeskPeerTextStyle {
        theme.text[recipe.textRole].weighted(recipe.fontWeight)
    }

    private var foreground: Color {
        theme.foreground(recipe.foreground)
    }

    private var surfaceState: DeskPeerSurfaceState {
        var state: DeskPeerSurfaceState = []
        if hovered && !disabled { state.insert(.hovered) }
        return state
    }

    var body: some View {
        Button(action: action) {
            DeskPeerSurface(
                role: recipe.surfaceRole,
                radius: radius ?? recipe.radius,
                state: surfaceState
            ) {
                HStack(spacing: recipe.gap) {
                    if let icon {
                        Image(systemName: icon)
                            .font(.system(size: recipe.iconSize, weight: textStyle.fontWeight))
                            .opacity(loading ? 0 : 1)
                    }
                    Text(label)
                        .deskPeerFont(textStyle)
                        .lineLimit(1)
                        .minimumScaleFactor(0.85)
                        .opacity(loading ? 0 : 1)
                    if let trailingIcon {
                        Image(systemName: trailingIcon)
                            .font(.system(size: recipe.iconSize - 2, weight: textStyle.fontWeight))
                            .opacity(loading ? 0 : 1)
                    }
                }
                .foregroundStyle(foreground)
                .frame(maxWidth: fullWidth ? .infinity : nil)
                .frame(minHeight: height ?? recipe.height)
                .padding(.horizontal, padding ?? recipe.paddingX)
                .overlay {
                    if loading {
                        ProgressView()
                            .progressViewStyle(.circular)
                            .tint(foreground)
                            .scaleEffect(0.82)
                    }
                }
            }
        }
        .buttonStyle(.plain)
        .disabled(disabled || loading)
        .opacity((disabled && !loading) ? theme.recipes.disabledOpacity : 1)
        .onHover { inside in
            hovered = inside
        }
        .animation(DeskPeerMotion.feedback(reduced: reduceMotion), value: hovered)
        .accessibilityLabel(label)
    }
}
