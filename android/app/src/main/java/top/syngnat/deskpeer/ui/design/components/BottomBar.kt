package top.syngnat.deskpeer.ui.design.components

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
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
import androidx.compose.ui.unit.dp
import top.syngnat.deskpeer.ui.design.SurfaceRole
import top.syngnat.deskpeer.ui.design.ThemeStyle

@Immutable
data class BottomBarItem(
    val id: String,
    val label: String,
    val icon: ImageVector,
    val badge: String? = null,
)

@Composable
fun BottomBar(
    items: List<BottomBarItem>,
    selectedId: String,
    onSelect: (String) -> Unit,
    theme: ThemeStyle,
    modifier: Modifier = Modifier,
) {
    if (items.isEmpty()) return
    val bar = theme.surface(SurfaceRole.Card)
    Row(
        modifier = modifier
            .fillMaxWidth()
            .height(60.dp)
            .themeSurface(style = bar, theme = theme, cornerRadius = bar.radius)
            .padding(5.dp),
    ) {
        items.forEach { item ->
            BottomBarCell(
                item = item,
                selected = item.id == selectedId,
                theme = theme,
                onClick = { if (item.id != selectedId) onSelect(item.id) },
            )
        }
    }
}

@Composable
private fun RowScope.BottomBarCell(
    item: BottomBarItem,
    selected: Boolean,
    theme: ThemeStyle,
    onClick: () -> Unit,
) {
    val interaction = remember { MutableInteractionSource() }
    val state = rememberInteractionUiState(interaction)
    val thumb = theme.surface(SurfaceRole.Thumb)
    var cell = Modifier
        .weight(1f)
        .fillMaxHeight()
    if (selected) {
        cell = cell.themeSurface(thumb, theme, hovered = state.hovered, cornerRadius = thumb.radius)
    }
    cell = cell.clickable(
        interactionSource = interaction,
        indication = null,
        role = Role.Tab,
        onClick = onClick,
    )
    Column(
        modifier = cell.padding(vertical = theme.spacing.xs),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Icon(
                imageVector = item.icon,
                contentDescription = null,
                tint = if (selected) theme.colors.textPrimary else theme.colors.textMuted,
                modifier = Modifier.size(20.dp),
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
            color = if (selected) theme.colors.textPrimary else theme.colors.textMuted,
            fontSize = theme.text.caption.size,
            fontWeight = FontWeight.SemiBold,
            maxLines = 1,
            softWrap = false,
            overflow = TextOverflow.Ellipsis,
        )
    }
}
