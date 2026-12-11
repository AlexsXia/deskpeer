package top.syngnat.deskpeer.ui.design.components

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
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.Dp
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

@Composable
fun Card(
    theme: ThemeStyle,
    modifier: Modifier = Modifier,
    variant: CardVariant = CardVariant.Base,
    padding: Dp? = null,
    gap: Dp = theme.spacing.sm,
    radius: Dp? = null,
    onClick: (() -> Unit)? = null,
    content: @Composable ColumnScope.() -> Unit,
) {
    val surface = cardSurface(theme, variant)
    val interaction = remember { MutableInteractionSource() }
    val state = rememberInteractionUiState(interaction)
    var surfaceModifier = modifier
        .fillMaxWidth()
        .themeSurface(
            style = surface,
            theme = theme,
            hovered = state.hovered && onClick != null,
            pressed = state.pressed && onClick != null,
            focused = state.focused && onClick != null,
            cornerRadius = radius ?: surface.radius,
        )
    if (onClick != null) {
        surfaceModifier = surfaceModifier.clickable(
            interactionSource = interaction,
            indication = null,
            role = Role.Button,
            onClick = onClick,
        )
    }
    Column(
        modifier = surfaceModifier.padding(padding ?: cardPadding(theme, variant)),
        verticalArrangement = Arrangement.spacedBy(gap),
        content = content,
    )
}
