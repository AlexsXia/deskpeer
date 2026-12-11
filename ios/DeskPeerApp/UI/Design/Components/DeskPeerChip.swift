import SwiftUI

/// Standalone selectable chip sharing the button's interaction physics. The
/// theme's chip recipe owns geometry and selected/unselected semantic colors.
struct DeskPeerChip: View {
    @Environment(\.deskPeerThemeStyle) private var theme

    let label: String
    var selected: Bool = false
    var fullWidth: Bool = true
    var disabled: Bool = false
    let action: () -> Void

    private var recipe: DeskPeerChipRecipe? {
        theme.recipes.chip
    }

    private var foreground: Color {
        guard let recipe else { return theme.colors.textPrimary }
        return theme.foreground(selected ? recipe.selectedForeground : recipe.unselectedForeground)
    }

    private var surfaceStyle: DeskPeerSurfaceStyle? {
        guard let recipe else { return nil }
        return DeskPeerSurfaceStyle(
            fill: theme.foreground(selected ? recipe.selectedFill : recipe.unselectedFill),
            border: theme.foreground(selected ? recipe.selectedBorder : recipe.unselectedBorder),
            borderWidth: 1,
            content: theme.colors.textPrimary
        )
    }

    var body: some View {
        Group {
            if let recipe {
                DeskPeerButton(
                    label: label,
                    variant: .secondary,
                    disabled: disabled,
                    fullWidth: fullWidth,
                    height: recipe.height,
                    padding: recipe.paddingX,
                    radius: recipe.radius,
                    textStyleOverride: theme.text[recipe.textRole].weighted(recipe.fontWeight),
                    textMinimumScale: recipe.textMinimumScale,
                    foregroundOverride: foreground,
                    surfaceStyleOverride: surfaceStyle,
                    isSelected: selected,
                    action: action
                )
            } else {
                DeskPeerButton(
                    label: label,
                    variant: .secondary,
                    disabled: disabled,
                    fullWidth: fullWidth,
                    isSelected: selected,
                    action: action
                )
            }
        }
    }
}
