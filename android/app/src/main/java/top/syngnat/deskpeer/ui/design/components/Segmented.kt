package top.syngnat.deskpeer.ui.design.components

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import top.syngnat.deskpeer.ui.design.SurfaceRole
import top.syngnat.deskpeer.ui.design.ThemeStyle

@Immutable
data class SegmentItem(
    val label: String,
    val icon: ImageVector? = null,
    val badge: String? = null,
    val disabled: Boolean = false,
)

@Composable
fun Segmented(
    items: List<SegmentItem>,
    selectedIndex: Int,
    onSelect: (Int) -> Unit,
    theme: ThemeStyle,
    modifier: Modifier = Modifier,
    fullWidth: Boolean = true,
    height: Dp = 44.dp,
    disabled: Boolean = false,
) {
    if (items.isEmpty()) return
    val track = theme.surface(SurfaceRole.Groove)
    val safeIndex = selectedIndex.coerceIn(0, items.lastIndex)
    val widthModifier = if (fullWidth) Modifier.fillMaxWidth() else Modifier
    Row(
        modifier = modifier
            .then(widthModifier)
            .height(height)
            .themeSurface(style = track, theme = theme, cornerRadius = track.radius)
            .padding(4.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        items.forEachIndexed { index, item ->
            SegmentCell(
                item = item,
                selected = index == safeIndex,
                theme = theme,
                enabled = !disabled,
                onClick = { if (index != safeIndex) onSelect(index) },
            )
        }
    }
}

@Composable
private fun RowScope.SegmentCell(
    item: SegmentItem,
    selected: Boolean,
    theme: ThemeStyle,
    enabled: Boolean,
    onClick: () -> Unit,
) {
    val interaction = remember { MutableInteractionSource() }
    val state = rememberInteractionUiState(interaction)
    val itemEnabled = enabled && !item.disabled
    val thumb = theme.surface(SurfaceRole.Thumb)
    val hover = theme.surface(SurfaceRole.ListRow)
    var cell = Modifier
        .weight(1f)
        .fillMaxHeight()
    if (selected) {
        cell = cell.themeSurface(thumb, theme, hovered = state.hovered && itemEnabled, cornerRadius = thumb.radius)
    } else if (state.hovered && itemEnabled) {
        cell = cell.themeSurface(hover, theme, hovered = true, cornerRadius = theme.radii.sm)
    }
    cell = cell.clickable(
        interactionSource = interaction,
        indication = null,
        enabled = itemEnabled,
        role = Role.Tab,
        onClick = onClick,
    )
    Box(
        modifier = cell.padding(horizontal = theme.spacing.sm),
        contentAlignment = Alignment.Center,
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(theme.spacing.xs),
        ) {
            if (item.icon != null) {
                Icon(
                    imageVector = item.icon,
                    contentDescription = null,
                    tint = segmentForeground(theme, selected, state.hovered, itemEnabled),
                    modifier = Modifier.size(16.dp),
                )
            }
            Text(
                text = item.label,
                color = segmentForeground(theme, selected, state.hovered, itemEnabled),
                fontSize = theme.text.label.size,
                fontWeight = FontWeight.SemiBold,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            if (item.badge != null) {
                SegmentBadge(item.badge, selected, theme)
            }
        }
    }
}

private fun segmentForeground(
    theme: ThemeStyle,
    selected: Boolean,
    hovered: Boolean,
    enabled: Boolean,
): androidx.compose.ui.graphics.Color = when {
    !enabled -> theme.colors.textMuted
    selected || hovered -> theme.colors.textPrimary
    else -> theme.colors.textSecondary
}

@Composable
private fun SegmentBadge(text: String, selected: Boolean, theme: ThemeStyle) {
    Box(
        modifier = Modifier
            .clip(RoundedCornerShape(theme.radii.pill))
            .background(if (selected) theme.colors.primaryFill else theme.colors.keycap)
            .padding(PaddingValues(horizontal = theme.spacing.xs, vertical = 1.dp)),
    ) {
        Text(
            text = text,
            color = if (selected) theme.colors.textOnPrimary else theme.colors.textSecondary,
            fontSize = theme.text.caption.size,
            fontWeight = FontWeight.SemiBold,
            maxLines = 1,
        )
    }
}
