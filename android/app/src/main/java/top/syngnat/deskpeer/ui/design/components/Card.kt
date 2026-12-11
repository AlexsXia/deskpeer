package top.syngnat.deskpeer.ui.design.components

import androidx.compose.foundation.LocalIndication
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.Dp
import top.syngnat.deskpeer.ui.design.LocalThemeStyle
import top.syngnat.deskpeer.ui.design.SurfaceRole
import top.syngnat.deskpeer.ui.design.SurfaceStyle
import top.syngnat.deskpeer.ui.design.ThemeStyle

enum class CardVariant { Base, Hero, Inset }

private fun cardSurface(theme: ThemeStyle, variant: CardVariant): SurfaceStyle = when (variant) {
    CardVariant.Base -> theme.surface(SurfaceRole.Card)
    CardVariant.Hero -> theme.surface(SurfaceRole.Hero)
    CardVariant.Inset -> theme.surface(SurfaceRole.Groove)
}

private fun cardPadding(theme: ThemeStyle, variant: CardVariant): Dp = when (variant) {
    CardVariant.Base -> theme.spacing.lg
    CardVariant.Hero -> theme.spacing.xl
    CardVariant.Inset -> theme.spacing.md
}

/**
 * Themed container. [fill]/[borderColor] are migration overrides so legacy
 * wrappers can keep a palette color that predates the token surface; when both
 * are null the semantic surface recipe is used unchanged.
 */
@Composable
fun Card(
    theme: ThemeStyle = LocalThemeStyle.current,
    modifier: Modifier = Modifier,
    variant: CardVariant = CardVariant.Base,
    padding: Dp? = null,
    gap: Dp = theme.spacing.sm,
    radius: Dp? = null,
    fill: Color? = null,
    borderColor: Color? = null,
    fillWidth: Boolean = true,
    showRipple: Boolean = false,
    showFocusRing: Boolean = true,
    contentModifier: Modifier = Modifier,
    onClick: (() -> Unit)? = null,
    content: @Composable ColumnScope.() -> Unit,
) {
    val base = cardSurface(theme, variant)
    val surface = if (fill == null && borderColor == null) {
        base
    } else {
        base.copy(
            fill = fill ?: base.fill,
            fillEnd = fill ?: base.fillEnd,
            hoverFill = fill ?: base.hoverFill,
            hoverFillEnd = fill ?: base.hoverFillEnd,
            border = borderColor ?: base.border,
            borderEnd = borderColor ?: base.borderEnd,
            hoverBorder = borderColor ?: base.hoverBorder,
            hoverBorderEnd = borderColor ?: base.hoverBorderEnd,
            borderStops = if (borderColor != null) emptyList() else base.borderStops,
            hoverBorderStops = if (borderColor != null) emptyList() else base.hoverBorderStops,
        )
    }
    val interaction = remember { MutableInteractionSource() }
    val state = rememberInteractionUiState(interaction)
    var surfaceModifier = modifier
        .then(if (fillWidth) Modifier.fillMaxWidth() else Modifier)
        .themeSurface(
            style = surface,
            theme = theme,
            hovered = state.hovered && onClick != null,
            pressed = state.pressed && onClick != null,
            focused = showFocusRing && state.focused && onClick != null,
            cornerRadius = radius ?: surface.radius,
        )
    if (onClick != null) {
        surfaceModifier = surfaceModifier.clickable(
            interactionSource = interaction,
            indication = if (showRipple) LocalIndication.current else null,
            role = Role.Button,
            onClick = onClick,
        )
    }
    Column(
        modifier = surfaceModifier
            .then(contentModifier)
            .padding(padding ?: cardPadding(theme, variant)),
        verticalArrangement = Arrangement.spacedBy(gap),
        content = content,
    )
}
