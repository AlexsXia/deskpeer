package top.syngnat.deskpeer.ui.design.components

import androidx.compose.animation.core.FiniteAnimationSpec
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.core.spring
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import top.syngnat.deskpeer.ui.design.LocalThemeStyle
import top.syngnat.deskpeer.ui.design.SurfaceRole
import top.syngnat.deskpeer.ui.design.SurfaceStyle
import top.syngnat.deskpeer.ui.design.TextStyleRole
import top.syngnat.deskpeer.ui.design.ThemeStyle

@Immutable
data class BottomBarItem(
    val id: String,
    val label: String,
    val icon: ImageVector,
    val badge: String? = null,
)

/**
 * Navigation bar shared by every theme. [floating] renders the ceramic dock
 * with a spring-gliding thumb; the flat layout renders an attached bar with an
 * optional divider. Presets adjust colors, geometry and label weights through
 * the override parameters.
 */
@Composable
fun BottomBar(
    items: List<BottomBarItem>,
    selectedId: String,
    onSelect: (String) -> Unit,
    theme: ThemeStyle = LocalThemeStyle.current,
    modifier: Modifier = Modifier,
    floating: Boolean? = null,
    height: Dp? = null,
    containerStyle: SurfaceStyle? = null,
    thumbStyle: SurfaceStyle? = null,
    containerColor: Color? = null,
    dividerColor: Color? = null,
    selectedColor: Color? = null,
    inactiveColor: Color? = null,
    iconSize: Dp? = null,
    labelStyle: TextStyleRole? = null,
    selectedLabelWeight: FontWeight? = null,
    unselectedLabelWeight: FontWeight? = null,
    itemMinHeight: Dp? = null,
    itemPaddingVertical: Dp? = null,
    contentPadding: Dp? = null,
    horizontalPadding: Dp? = null,
    verticalPadding: Dp? = null,
    showDivider: Boolean? = null,
    showThumb: Boolean? = null,
    selectionAnimationSpec: FiniteAnimationSpec<Dp>? = null,
) {
    if (items.isEmpty()) return
    val recipe = theme.components.bottomBar
    val reduced = rememberReducedMotion()
    val haptic = LocalHapticFeedback.current
    val isFloating = floating ?: recipe.floating
    val activeIndex = items.indexOfFirst { it.id == selectedId }.coerceAtLeast(0)
    val thumbSurface = thumbStyle ?: recipe.thumbStyle ?: theme.surface(SurfaceRole.Thumb)
    val resolvedIconSize = iconSize ?: recipe.iconSize ?: if (isFloating) 19.dp else 20.dp
    val resolvedLabelStyle = labelStyle ?: recipe.labelStyle
    val resolvedSelectedWeight = selectedLabelWeight ?: recipe.selectedLabelWeight
    val resolvedUnselectedWeight = unselectedLabelWeight ?: recipe.unselectedLabelWeight
    val resolvedItemMinHeight = itemMinHeight ?: recipe.itemMinHeight
    val resolvedItemPadding = itemPaddingVertical ?: recipe.itemPaddingVertical
        ?: if (isFloating) 0.dp else theme.spacing.xs
    val resolvedSelectedColor = selectedColor ?: recipe.selectedColor
    val resolvedInactiveColor = inactiveColor ?: recipe.inactiveColor
    val resolvedShowThumb = showThumb ?: recipe.showThumb ?: true
    val resolvedSelectionSpec = selectionAnimationSpec
        ?: recipe.selectionStiffness?.let { pressSpec<Dp>(it, reduced) }
        ?: spring(stiffness = Spring.StiffnessMediumLow)
    val onItemClick: (BottomBarItem) -> Unit = { item ->
        if (item.id != selectedId) {
            if (recipe.hapticOnSelect) {
                haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
            }
            onSelect(item.id)
        }
    }
    if (isFloating) {
        val dock = containerStyle ?: recipe.containerStyle ?: theme.surface(SurfaceRole.Hero)
        BoxWithConstraints(
            modifier = modifier
                .fillMaxWidth()
                .height(height ?: recipe.height ?: 60.dp)
                .themeSurface(style = dock, theme = theme, cornerRadius = dock.radius)
                .padding(contentPadding ?: recipe.contentPadding ?: 5.dp),
        ) {
            val slotWidth = maxWidth / items.size
            val thumbX by animateDpAsState(
                targetValue = slotWidth * activeIndex,
                animationSpec = resolvedSelectionSpec,
                label = "bottom_bar_thumb",
            )
            if (resolvedShowThumb) {
                Box(
                    modifier = Modifier
                        .offset(x = thumbX)
                        .width(slotWidth)
                        .fillMaxHeight()
                        .themeSurface(style = thumbSurface, theme = theme, cornerRadius = thumbSurface.radius),
                )
            }
            Row(modifier = Modifier.fillMaxWidth().fillMaxHeight()) {
                items.forEach { item ->
                    BottomBarCell(
                        item = item,
                        selected = item.id == selectedId,
                        theme = theme,
                        floating = true,
                        iconSize = resolvedIconSize,
                        labelStyle = resolvedLabelStyle,
                        selectedLabelWeight = resolvedSelectedWeight,
                        unselectedLabelWeight = resolvedUnselectedWeight,
                        itemMinHeight = resolvedItemMinHeight,
                        itemPaddingVertical = resolvedItemPadding,
                        selectedColor = resolvedSelectedColor,
                        inactiveColor = resolvedInactiveColor,
                        showThumb = resolvedShowThumb,
                        thumbSurface = thumbSurface,
                        onClick = { onItemClick(item) },
                    )
                }
            }
        }
        return
    }
    Column(
        modifier = modifier
            .fillMaxWidth()
            .background(containerColor ?: recipe.containerColor ?: theme.colors.surface),
    ) {
        if (showDivider ?: recipe.showDivider ?: false) {
            HorizontalDivider(
                color = dividerColor ?: recipe.dividerColor ?: theme.colors.border,
                thickness = 1.dp,
            )
        }
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(
                    horizontal = horizontalPadding ?: recipe.horizontalPadding ?: theme.spacing.xs,
                    vertical = verticalPadding ?: recipe.verticalPadding ?: theme.spacing.xs,
                ),
        ) {
            items.forEach { item ->
                BottomBarCell(
                    item = item,
                    selected = item.id == selectedId,
                    theme = theme,
                    floating = false,
                    iconSize = resolvedIconSize,
                    labelStyle = resolvedLabelStyle,
                    selectedLabelWeight = resolvedSelectedWeight,
                    unselectedLabelWeight = resolvedUnselectedWeight,
                    itemMinHeight = resolvedItemMinHeight,
                    itemPaddingVertical = resolvedItemPadding,
                    selectedColor = resolvedSelectedColor,
                    inactiveColor = resolvedInactiveColor,
                    showThumb = resolvedShowThumb,
                    thumbSurface = thumbSurface,
                    onClick = { onItemClick(item) },
                )
            }
        }
    }
}

@Composable
private fun RowScope.BottomBarCell(
    item: BottomBarItem,
    selected: Boolean,
    theme: ThemeStyle,
    floating: Boolean,
    iconSize: Dp,
    labelStyle: TextStyleRole?,
    selectedLabelWeight: FontWeight?,
    unselectedLabelWeight: FontWeight?,
    itemMinHeight: Dp?,
    itemPaddingVertical: Dp,
    selectedColor: Color?,
    inactiveColor: Color?,
    showThumb: Boolean,
    thumbSurface: SurfaceStyle,
    onClick: () -> Unit,
) {
    val interaction = remember { MutableInteractionSource() }
    val state = rememberInteractionUiState(interaction)
    var cell = Modifier
        .weight(1f)
        .then(if (floating) Modifier.fillMaxHeight() else Modifier)
    if (!floating && itemMinHeight != null) {
        cell = cell.defaultMinSize(minHeight = itemMinHeight)
    }
    if (selected && showThumb) {
        cell = cell.themeSurface(
            style = thumbSurface,
            theme = theme,
            hovered = state.hovered,
            cornerRadius = thumbSurface.radius,
        )
    }
    cell = cell
        .clickable(
            interactionSource = interaction,
            indication = null,
            role = Role.Tab,
            onClick = onClick,
        )
        .semantics { this.selected = selected }
    val label = labelStyle ?: theme.text.caption
    val labelWeight = if (selected) {
        selectedLabelWeight ?: FontWeight.SemiBold
    } else {
        unselectedLabelWeight ?: FontWeight.SemiBold
    }
    val foreground = if (selected) {
        selectedColor ?: theme.colors.textPrimary
    } else {
        inactiveColor ?: theme.colors.textMuted
    }
    Column(
        modifier = cell.padding(vertical = itemPaddingVertical),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Icon(
                imageVector = item.icon,
                contentDescription = null,
                tint = foreground,
                modifier = Modifier.size(iconSize),
            )
            if (item.badge != null) {
                Box(
                    modifier = Modifier
                        .padding(start = 2.dp)
                        .clip(RoundedCornerShape(theme.radii.pill))
                        .background(theme.colors.danger)
                        .padding(horizontal = theme.spacing.xs),
                ) {
                    Text(
                        text = item.badge,
                        color = theme.colors.textOnPrimary,
                        fontSize = theme.text.caption.size,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1,
                    )
                }
            }
        }
        Text(
            text = item.label,
            color = foreground,
            fontSize = label.size,
            fontWeight = labelWeight,
            maxLines = 1,
            softWrap = false,
            overflow = TextOverflow.Ellipsis,
        )
    }
}
