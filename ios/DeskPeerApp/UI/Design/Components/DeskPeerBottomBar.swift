import SwiftUI

struct DeskPeerBarItem: Sendable {
    let id: String
    let label: String
    let icon: String
    var badge: String?

    init(id: String, label: String, icon: String, badge: String? = nil) {
        self.id = id
        self.label = label
        self.icon = icon
        self.badge = badge
    }
}

/// Bottom navigation bar. Flat themes render a full-width bar with a divider;
/// ceramic themes render the floating N4 bar. Page shells own safe-area insets.
/// The `View` suffix avoids colliding with the legacy private 12T bar type
/// that lives in DeskPeerApp.swift.
struct DeskPeerBottomBarView: View {
    @Environment(\.deskPeerThemeStyle) private var theme
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @Namespace private var thumbNamespace

    let items: [DeskPeerBarItem]
    let selected: String
    let onSelect: (String) -> Void

    private var recipe: DeskPeerBarRecipe {
        theme.recipes.bar
    }

    var body: some View {
        if recipe.kind == .floating {
            barContent
                .padding(5)
                .background {
                    DeskPeerSurface(role: .hero, radius: recipe.radius) {
                        Color.clear
                    }
                }
        } else {
            VStack(spacing: 0) {
                Rectangle()
                    .fill(theme.colors.divider)
                    .frame(height: 1)
                barContent
                    .padding(.horizontal, recipe.paddingX)
                    .padding(.vertical, 6)
            }
            .background(theme.colors.surface)
        }
    }

    private var barContent: some View {
        HStack(spacing: recipe.kind == .floating ? 4 : theme.spacing.sm) {
            ForEach(items, id: \.id) { item in
                itemView(item)
            }
        }
        .frame(minHeight: recipe.height)
    }

    private func itemView(_ item: DeskPeerBarItem) -> some View {
        let isSelected = item.id == selected
        let foreground = isSelected
            ? theme.foreground(recipe.selectedForeground)
            : theme.colors.textMuted

        let iconWeight: Font.Weight = recipe.kind == .floating ? .semibold : .medium
        let textWeight = recipe.kind == .floating ? 600 : 500
        return Button {
            guard !isSelected else { return }
            withAnimation(DeskPeerMotion.selection(reduced: reduceMotion)) {
                onSelect(item.id)
            }
        } label: {
            VStack(spacing: 3) {
                if recipe.kind == .flat {
                    Capsule()
                        .fill(isSelected ? theme.colors.accent : Color.clear)
                        .frame(width: 24, height: 3)
                }
                ZStack(alignment: .topTrailing) {
                    Image(systemName: item.icon)
                        .font(.system(size: recipe.iconSize, weight: iconWeight))
                        .frame(width: 26, height: 20)
                    if let badge = item.badge, !badge.isEmpty {
                        Text(badge)
                            .deskPeerFont(theme.text[.caption].weighted(600))
                            .foregroundStyle(theme.colors.textOnPrimary)
                            .padding(.horizontal, 4)
                            .frame(minWidth: 14, minHeight: 14)
                            .background(theme.colors.danger, in: Capsule())
                            .offset(x: 8, y: -4)
                    }
                }
                Text(item.label)
                    .deskPeerFont(theme.text[.caption].weighted(textWeight))
                    .lineLimit(1)
            }
            .foregroundStyle(foreground)
            .frame(maxWidth: .infinity, minHeight: recipe.itemHeight)
            .background {
                if isSelected && recipe.kind == .floating {
                    DeskPeerSurface(role: .thumb, radius: theme.radii.lg) {
                        Color.clear
                    }
                    .matchedGeometryEffect(id: "deskPeerBarThumb", in: thumbNamespace)
                }
            }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityAddTraits(isSelected ? .isSelected : [])
    }
}
