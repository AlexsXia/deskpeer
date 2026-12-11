import SwiftUI

enum DeskPeerButtonVariant: String, CaseIterable, Sendable {
    case primary
    case secondary
    case danger
    case dangerSolid
}

enum DeskPeerButtonLoadingMode: Sendable {
    /// Spinner centered over a width-preserving, hidden label.
    case overlay
    /// Spinner replaces the leading icon while the label stays visible.
    case inline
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
    var iconSize: CGFloat?
    var textStyleOverride: DeskPeerTextStyle?
    var textMinimumScale: CGFloat = 0.85
    var iconForeground: Color?
    var foregroundOverride: Color?
    var disabledForeground: Color?
    var surfaceStyleOverride: DeskPeerSurfaceStyle?
    var disabledSurfaceStyle: DeskPeerSurfaceStyle?
    var disabledOpacity: Double?
    var disabledFillOpacity: Double = 1
    var disabledHidesShadow: Bool = false
    var loadingMode: DeskPeerButtonLoadingMode = .overlay
    var loadingScale: CGFloat = 0.82
    var loadingBox: CGFloat?
    var pressScale: CGFloat = 1
    var pressOffsetY: CGFloat = 0
    var pressOpacity: Double = 1
    var pressRespectsReduceMotion: Bool = true
    var pressAnimation: Animation?
    var isSelected: Bool = false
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
        textStyleOverride ?? theme.text[recipe.textRole].weighted(recipe.fontWeight)
    }

    private var foreground: Color {
        if disabled, let disabledForeground { return disabledForeground }
        return foregroundOverride ?? theme.foreground(recipe.foreground)
    }

    private var resolvedIconSize: CGFloat {
        iconSize ?? recipe.iconSize
    }

    private var surfaceState: DeskPeerSurfaceState {
        var state: DeskPeerSurfaceState = []
        if hovered && !disabled && !loading { state.insert(.hovered) }
        return state
    }

    private var overallOpacity: Double {
        guard disabled, !loading else { return 1 }
        return disabledOpacity ?? theme.recipes.disabledOpacity
    }

    var body: some View {
        Button(action: action) {
            DeskPeerSurface(
                role: recipe.surfaceRole,
                radius: radius ?? recipe.radius,
                state: surfaceState,
                styleOverride: disabled ? (disabledSurfaceStyle ?? surfaceStyleOverride) : surfaceStyleOverride,
                decorOpacity: disabled ? disabledFillOpacity : 1,
                shadowsEnabled: !(disabled && disabledHidesShadow)
            ) {
                labelContent
            }
        }
        .buttonStyle(
            DeskPeerPressButtonStyle(
                scale: pressScale,
                offsetY: pressOffsetY,
                pressedOpacity: pressOpacity,
                reducedMotion: reduceMotion,
                respectsReduceMotion: pressRespectsReduceMotion,
                animation: pressAnimation
            )
        )
        .disabled(disabled || loading)
        .opacity(overallOpacity)
        .onHover { inside in
            hovered = inside
        }
        .animation(DeskPeerMotion.feedback(reduced: reduceMotion), value: hovered)
        .accessibilityLabel(label)
        .accessibilityAddTraits(isSelected ? .isSelected : [])
    }

    private var labelContent: some View {
        HStack(spacing: recipe.gap) {
            if loading && loadingMode == .inline {
                loadingIndicator
            } else if let icon {
                Image(systemName: icon)
                    .font(.system(size: resolvedIconSize, weight: textStyle.fontWeight))
                    .foregroundStyle(iconForeground ?? foreground)
                    .opacity(loading ? 0 : 1)
            }
            Text(label)
                .deskPeerFont(textStyle)
                .lineLimit(1)
                .minimumScaleFactor(textMinimumScale)
                .opacity(loading && loadingMode == .overlay ? 0 : 1)
            if let trailingIcon, !(loading && loadingMode == .inline) {
                Image(systemName: trailingIcon)
                    .font(.system(size: max(resolvedIconSize - 2, 8), weight: textStyle.fontWeight))
                    .opacity(loading && loadingMode == .overlay ? 0 : 1)
            }
        }
        .foregroundStyle(foreground)
        .frame(maxWidth: fullWidth ? .infinity : nil)
        .frame(minHeight: height ?? recipe.height)
        .padding(.horizontal, padding ?? recipe.paddingX)
        .overlay {
            if loading && loadingMode == .overlay {
                loadingIndicator
            }
        }
    }

    private var loadingIndicator: some View {
        ProgressView()
            .progressViewStyle(.circular)
            .tint(foreground)
            .scaleEffect(loadingScale)
            .frame(width: loadingBox, height: loadingBox)
    }
}

/// Button press feedback shared by the button and bottom bar. Defaults are
/// inert so flat themes keep their previous press behavior.
struct DeskPeerPressButtonStyle: ButtonStyle {
    var scale: CGFloat = 1
    var offsetY: CGFloat = 0
    var pressedOpacity: Double = 1
    var reducedMotion: Bool
    var respectsReduceMotion: Bool = true
    var animation: Animation?

    func makeBody(configuration: Configuration) -> some View {
        let animatePress = configuration.isPressed && !(respectsReduceMotion && reducedMotion)
        return configuration.label
            .scaleEffect(animatePress ? scale : 1)
            .offset(y: animatePress ? offsetY : 0)
            .opacity(configuration.isPressed ? pressedOpacity : 1)
            .animation(
                animation ?? DeskPeerMotion.feedback(reduced: reducedMotion),
                value: configuration.isPressed
            )
    }
}
