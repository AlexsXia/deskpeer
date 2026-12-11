import SwiftUI

/// Compact semantic status badge. Tone drives foreground, fill, border and dot.
struct DeskPeerStatusPill: View {
    @Environment(\.deskPeerThemeStyle) private var theme

    let label: String
    var tone: DeskPeerTone = .neutral
    var showDot: Bool = true

    private var palette: DeskPeerTonePalette {
        theme.tone(tone)
    }

    private var recipe: DeskPeerPillRecipe {
        theme.recipes.pill
    }

    var body: some View {
        HStack(spacing: showDot ? theme.spacing.xs + 1 : 0) {
            if showDot {
                Circle()
                    .fill(palette.dot)
                    .frame(width: recipe.dotSize, height: recipe.dotSize)
            }
            Text(label)
                .deskPeerFont(theme.text[recipe.textRole].weighted(recipe.fontWeight))
                .foregroundStyle(palette.foreground)
                .lineLimit(1)
        }
        .padding(.horizontal, recipe.paddingX)
        .padding(.vertical, recipe.paddingY)
        .background(palette.background, in: Capsule())
        .overlay(Capsule().stroke(palette.border, lineWidth: 1))
        .fixedSize(horizontal: true, vertical: false)
    }
}
