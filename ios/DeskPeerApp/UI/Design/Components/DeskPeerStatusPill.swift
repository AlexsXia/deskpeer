import SwiftUI

/// Compact semantic status badge. Tone drives foreground, fill, border and dot;
/// legacy wrappers may override individual colors while keeping the layout.
struct DeskPeerStatusPill: View {
    @Environment(\.deskPeerThemeStyle) private var theme

    let label: String
    var tone: DeskPeerTone = .neutral
    var showDot: Bool = true
    var foreground: Color?
    var background: Color?
    var borderColor: Color?
    var dotColor: Color?
    var spacing: CGFloat?
    var fontWeight: Int?
    var fixedSize: Bool = true

    private var palette: DeskPeerTonePalette {
        theme.tone(tone)
    }

    private var recipe: DeskPeerPillRecipe {
        theme.recipes.pill
    }

    private var textStyle: DeskPeerTextStyle {
        guard let fontWeight else {
            return theme.text[recipe.textRole].weighted(recipe.fontWeight)
        }
        return theme.text[recipe.textRole].weighted(fontWeight)
    }

    var body: some View {
        HStack(spacing: showDot ? (spacing ?? theme.spacing.xs + 1) : 0) {
            if showDot {
                Circle()
                    .fill(dotColor ?? palette.dot)
                    .frame(width: recipe.dotSize, height: recipe.dotSize)
            }
            Text(label)
                .deskPeerFont(textStyle)
                .foregroundStyle(foreground ?? palette.foreground)
                .lineLimit(1)
        }
        .padding(.horizontal, recipe.paddingX)
        .padding(.vertical, recipe.paddingY)
        .background(background ?? palette.background, in: Capsule())
        .overlay(Capsule().stroke(borderColor ?? palette.border, lineWidth: 1))
        .fixedSize(horizontal: fixedSize, vertical: false)
    }
}
