package top.syngnat.deskpeer.ui.minimal

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import top.syngnat.deskpeer.ui.design.DeskPeerThemeStyle
import top.syngnat.deskpeer.ui.design.SurfaceRole
import top.syngnat.deskpeer.ui.design.TextStyleRole
import top.syngnat.deskpeer.ui.design.components.Button as DesignButton
import top.syngnat.deskpeer.ui.design.components.ButtonLoadingMode
import top.syngnat.deskpeer.ui.design.components.ButtonVariant
import top.syngnat.deskpeer.ui.design.components.Card as DesignCard
import top.syngnat.deskpeer.ui.design.components.StatusPill as DesignStatusPill
import top.syngnat.deskpeer.ui.theme.LocalDeskPeerPalette

@Composable
fun MinimalCard(
    modifier: Modifier = Modifier,
    padding: Dp = 16.dp,
    background: Color? = null,
    borderColor: Color? = null,
    radius: Dp = 16.dp,
    onClick: (() -> Unit)? = null,
    content: @Composable ColumnScope.() -> Unit,
) {
    val p = LocalDeskPeerPalette.current
    val theme = remember(p.id, p.dark) { DeskPeerThemeStyle.resolve(p.id, p.dark) }
    DesignCard(
        theme = theme,
        modifier = modifier,
        padding = padding,
        gap = 0.dp,
        radius = radius,
        fill = background ?: p.surface,
        borderColor = borderColor ?: p.border,
        fillWidth = false,
        showRipple = true,
        showFocusRing = false,
        onClick = onClick,
        content = content,
    )
}

@Composable
fun MinimalSectionHeader(
    title: String,
    modifier: Modifier = Modifier,
    count: Int? = null,
    expanded: Boolean? = null,
    onClick: (() -> Unit)? = null,
    trailing: (@Composable () -> Unit)? = null,
) {
    val p = LocalDeskPeerPalette.current
    var row = modifier.fillMaxWidth()
    if (onClick != null) {
        row = row.clickable(onClick = onClick)
    }
    Row(
        row.padding(horizontal = 2.dp, vertical = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Text(
            text = title,
            color = p.textSecondary,
            fontSize = 12.sp,
            fontWeight = FontWeight.SemiBold,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
        if (count != null) {
            Text(
                text = count.toString(),
                color = p.textMuted,
                fontSize = 12.sp,
                fontWeight = FontWeight.Medium,
            )
        }
        Spacer(Modifier.weight(1f))
        if (trailing != null) {
            trailing()
        } else if (expanded != null) {
            Text(
                text = if (expanded) "▾" else "▸",
                color = p.textMuted,
                fontSize = 12.sp,
            )
        }
    }
}

@Composable
fun MinimalPillButton(
    text: String,
    modifier: Modifier = Modifier,
    icon: ImageVector? = null,
    filled: Boolean = true,
    enabled: Boolean = true,
    loading: Boolean = false,
    onClick: () -> Unit,
) {
    val p = LocalDeskPeerPalette.current
    val theme = remember(p.id, p.dark) { DeskPeerThemeStyle.resolve(p.id, p.dark) }
    val fill = when {
        !filled -> p.surface
        enabled -> p.accent
        else -> p.accent.copy(alpha = 0.35f)
    }
    val border = if (filled) Color.Transparent else p.border
    val foreground = when {
        !filled -> if (enabled) p.textPrimary else p.textMuted
        else -> p.accentText
    }
    val surface = theme.surface(if (filled) SurfaceRole.Primary else SurfaceRole.Keycap).copy(
        fill = fill,
        fillEnd = fill,
        hoverFill = fill,
        hoverFillEnd = fill,
        border = border,
        borderEnd = border,
        hoverBorder = border,
        hoverBorderEnd = border,
        borderStops = emptyList(),
        hoverBorderStops = emptyList(),
        borderWidth = if (filled) 0.dp else 1.dp,
        hoverBorderWidth = if (filled) 0.dp else 1.dp,
        content = foreground,
    )
    DesignButton(
        label = text,
        theme = theme,
        onClick = onClick,
        modifier = modifier,
        variant = if (filled) ButtonVariant.Primary else ButtonVariant.Secondary,
        icon = icon,
        minHeight = 44.dp,
        paddingHorizontal = 18.dp,
        paddingVertical = 10.dp,
        radius = theme.radii.pill,
        textStyle = TextStyleRole(13.sp, FontWeight.SemiBold),
        iconSize = 16.dp,
        gap = 7.dp,
        disabled = !enabled,
        loading = loading,
        loadingSize = 16.dp,
        loadingMode = ButtonLoadingMode.Inline,
        disabledAlpha = 1f,
        focusRing = false,
        surfaceOverride = surface,
        foregroundColor = foreground,
    )
}

@Composable
fun MinimalIconButton(
    icon: ImageVector,
    contentDescription: String,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    onClick: () -> Unit,
) {
    val p = LocalDeskPeerPalette.current
    val theme = remember(p.id, p.dark) { DeskPeerThemeStyle.resolve(p.id, p.dark) }
    val base = theme.surface(SurfaceRole.Keycap)
    val fill = p.surface
    val border = p.border
    val surface = base.copy(
        fill = fill,
        fillEnd = fill,
        hoverFill = fill,
        hoverFillEnd = fill,
        border = border,
        borderEnd = border,
        hoverBorder = border,
        hoverBorderEnd = border,
        borderStops = emptyList(),
        hoverBorderStops = emptyList(),
        borderWidth = 1.dp,
        hoverBorderWidth = 1.dp,
    )
    DesignButton(
        label = "",
        theme = theme,
        onClick = onClick,
        modifier = modifier,
        variant = ButtonVariant.Secondary,
        icon = icon,
        height = 38.dp,
        paddingHorizontal = 10.dp,
        paddingVertical = 10.dp,
        radius = theme.radii.pill,
        iconSize = 18.dp,
        disabled = !enabled,
        disabledAlpha = 1f,
        focusRing = false,
        surfaceOverride = surface,
        foregroundColor = if (enabled) p.textSecondary else p.textMuted,
        contentDescription = contentDescription,
        iconOnly = true,
    )
}

@Composable
fun MinimalStatusPill(
    text: String,
    modifier: Modifier = Modifier,
    dotColor: Color? = null,
    background: Color? = null,
    foreground: Color? = null,
) {
    val p = LocalDeskPeerPalette.current
    val theme = remember(p.id, p.dark) { DeskPeerThemeStyle.resolve(p.id, p.dark) }
    DesignStatusPill(
        text = text,
        theme = theme,
        modifier = modifier,
        dot = dotColor != null,
        backgroundColor = background ?: p.surface,
        borderColor = p.border,
        foregroundColor = foreground ?: p.textPrimary,
        dotColor = dotColor,
        horizontalPadding = 10.dp,
        dotSpacing = 5.dp,
        dotSize = 6.dp,
        labelWeight = FontWeight.Medium,
    )
}

@Composable
fun MinimalChip(
    text: String,
    selected: Boolean,
    modifier: Modifier = Modifier,
    onClick: () -> Unit,
) {
    val p = LocalDeskPeerPalette.current
    val theme = remember(p.id, p.dark) { DeskPeerThemeStyle.resolve(p.id, p.dark) }
    val fill = if (selected) p.accentSoft else p.surfaceAlt
    val border = if (selected) p.accentBorder else p.border
    val foreground = if (selected) p.accent else p.textSecondary
    val surface = theme.surface(SurfaceRole.Keycap).copy(
        fill = fill,
        fillEnd = fill,
        hoverFill = fill,
        hoverFillEnd = fill,
        border = border,
        borderEnd = border,
        hoverBorder = border,
        hoverBorderEnd = border,
        borderStops = emptyList(),
        hoverBorderStops = emptyList(),
        borderWidth = 1.dp,
        hoverBorderWidth = 1.dp,
        content = foreground,
    )
    DesignButton(
        label = text,
        theme = theme,
        onClick = onClick,
        modifier = modifier,
        variant = ButtonVariant.Secondary,
        minHeight = 38.dp,
        paddingHorizontal = 12.dp,
        paddingVertical = 8.dp,
        radius = theme.radii.pill,
        textStyle = TextStyleRole(12.sp, FontWeight.SemiBold),
        focusRing = false,
        surfaceOverride = surface,
        foregroundColor = foreground,
        role = Role.Tab,
        isSelected = selected,
    )
}

@Composable
fun MinimalQuickChip(
    icon: ImageVector,
    label: String,
    modifier: Modifier = Modifier,
    onClick: () -> Unit,
) {
    val p = LocalDeskPeerPalette.current
    val theme = remember(p.id, p.dark) { DeskPeerThemeStyle.resolve(p.id, p.dark) }
    DesignCard(
        theme = theme,
        modifier = modifier,
        padding = 0.dp,
        gap = 0.dp,
        radius = 14.dp,
        fill = p.surface,
        borderColor = p.border,
        fillWidth = false,
        showRipple = true,
        showFocusRing = false,
        onClick = onClick,
    ) {
        Column(
            Modifier
                .height(68.dp)
                .fillMaxWidth()
                .padding(horizontal = 6.dp, vertical = 8.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.Center,
        ) {
            Icon(icon, contentDescription = null, tint = p.accent, modifier = Modifier.size(20.dp))
            Spacer(Modifier.size(5.dp))
            Text(
                text = label,
                color = p.textPrimary,
                fontSize = 12.sp,
                fontWeight = FontWeight.Medium,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
    }
}

