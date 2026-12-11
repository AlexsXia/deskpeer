import SwiftUI

enum DeskPeerCardVariant: String, CaseIterable, Sendable {
    case base
    case hero
    case inset
}

/// Shared card surface. `base` is a standard raised card, `hero` is the focal
/// card, and `inset` is a recessed groove used for grouped content.
struct DeskPeerCard<Content: View>: View {
    @Environment(\.deskPeerThemeStyle) private var theme
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @State private var hovered = false

    var variant: DeskPeerCardVariant = .base
    var padding: CGFloat?
    var gap: CGFloat?
    var interactive: Bool = false
    var selected: Bool = false
    var onTap: (() -> Void)?
    private let content: () -> Content

    init(
        variant: DeskPeerCardVariant = .base,
        padding: CGFloat? = nil,
        gap: CGFloat? = nil,
        interactive: Bool = false,
        selected: Bool = false,
        onTap: (() -> Void)? = nil,
        @ViewBuilder content: @escaping () -> Content
    ) {
        self.variant = variant
        self.padding = padding
        self.gap = gap
        self.interactive = interactive
        self.selected = selected
        self.onTap = onTap
        self.content = content
    }

    private var role: DeskPeerSurfaceRole {
        switch variant {
        case .base: return .card
        case .hero: return .hero
        case .inset: return .groove
        }
    }

    private var radius: CGFloat {
        switch variant {
        case .base: return theme.radii.lg
        case .hero: return theme.radii.xl
        case .inset: return theme.radii.md
        }
    }

    private var resolvedPadding: CGFloat {
        if let padding { return padding }
        switch variant {
        case .base: return theme.recipes.cardBasePadding
        case .hero: return theme.recipes.cardHeroPadding
        case .inset: return theme.recipes.cardInsetPadding
        }
    }

    private var state: DeskPeerSurfaceState {
        var state: DeskPeerSurfaceState = []
        if interactive && hovered { state.insert(.hovered) }
        if selected { state.insert(.selected) }
        return state
    }

    var body: some View {
        Group {
            if interactive {
                surfaceView
                    .onTapGesture { onTap?() }
            } else {
                surfaceView
            }
        }
        .onHover { inside in
            hovered = interactive && inside
        }
        .animation(DeskPeerMotion.feedback(reduced: reduceMotion), value: hovered)
    }

    private var surfaceView: some View {
        DeskPeerSurface(role: role, radius: radius, state: state) {
            VStack(alignment: .leading, spacing: gap ?? 0) {
                content()
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(resolvedPadding)
            .contentShape(RoundedRectangle(cornerRadius: radius, style: .continuous))
        }
    }
}
