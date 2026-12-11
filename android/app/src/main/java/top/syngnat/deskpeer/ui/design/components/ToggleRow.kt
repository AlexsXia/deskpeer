package top.syngnat.deskpeer.ui.design.components

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.FiniteAnimationSpec
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import top.syngnat.deskpeer.ui.design.ShadowStyle
import top.syngnat.deskpeer.ui.design.SurfaceRole
import top.syngnat.deskpeer.ui.design.SurfaceStyle
import top.syngnat.deskpeer.ui.design.TextStyleRole
import top.syngnat.deskpeer.ui.design.ThemeStyle

@Composable
fun ToggleRow(
    title: String,
    checked: Boolean,
    onCheckedChange: (Boolean) -> Unit,
    theme: ThemeStyle,
    modifier: Modifier = Modifier,
    subtitle: String? = null,
    disabled: Boolean = false,
    showSurface: Boolean = true,
    paddingHorizontal: Dp? = null,
    paddingVertical: Dp? = null,
    titleStyle: TextStyleRole? = null,
    subtitleStyle: TextStyleRole? = null,
    switchContent: (@Composable () -> Unit)? = null,
) {
    val interaction = remember { MutableInteractionSource() }
    val state = rememberInteractionUiState(interaction)
    val surface = theme.surface(SurfaceRole.ListRow)
    val titleText = titleStyle ?: theme.text.label
    val subtitleText = subtitleStyle ?: theme.text.caption
    var row = modifier
        .fillMaxWidth()
        .alpha(if (disabled) DISABLED_ALPHA else 1f)
    if (showSurface) {
        row = row.themeSurface(
            style = surface,
            theme = theme,
            hovered = state.hovered && !disabled,
            pressed = state.pressed && !disabled,
            focused = state.focused && !disabled,
            cornerRadius = theme.radii.sm,
        )
    }
    row = row
        .clickable(
            interactionSource = interaction,
            indication = null,
            enabled = !disabled,
            role = Role.Switch,
            onClick = { onCheckedChange(!checked) },
        )
        .padding(
            horizontal = paddingHorizontal ?: theme.spacing.md,
            vertical = paddingVertical ?: theme.spacing.sm,
        )
    Row(
        modifier = row,
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(theme.spacing.md),
    ) {
        Column(
            modifier = Modifier.weight(1f),
            verticalArrangement = Arrangement.spacedBy(2.dp),
        ) {
            Text(
                text = title,
                color = theme.colors.textPrimary,
                fontSize = titleText.size,
                fontWeight = if (titleStyle != null) titleStyle.weight else FontWeight.Medium,
                maxLines = 1,
            )
            if (subtitle != null) {
                Text(
                    text = subtitle,
                    color = theme.colors.textMuted,
                    fontSize = subtitleText.size,
                    fontWeight = subtitleText.weight,
                )
            }
        }
        if (switchContent != null) {
            switchContent()
        } else {
            ToggleSwitch(
                checked = checked,
                onCheckedChange = onCheckedChange,
                theme = theme,
                enabled = !disabled,
            )
        }
    }
}

/**
 * Visual-only switch pill shared by [ToggleRow] and theme wrappers. Geometry,
 * surfaces, knob colors and animation specs can be overridden so ceramic
 * themes keep their spring, groove and shadow recipes.
 */
@Composable
fun ToggleSwitch(
    checked: Boolean,
    onCheckedChange: (Boolean) -> Unit,
    theme: ThemeStyle,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    width: Dp = 46.dp,
    height: Dp = 26.dp,
    knobSize: Dp = 20.dp,
    knobPadding: Dp = 3.dp,
    onSurface: SurfaceStyle? = null,
    offSurface: SurfaceStyle? = null,
    knobOnColor: Color? = null,
    knobOffColor: Color? = null,
    knobBorderOnColor: Color? = null,
    knobBorderOffColor: Color? = null,
    knobShadow: ShadowStyle? = null,
    trackAnimationSpec: FiniteAnimationSpec<Dp>? = null,
    colorAnimationSpec: FiniteAnimationSpec<Color>? = null,
    disabledAlpha: Float = DISABLED_ALPHA,
    focusRing: Boolean = true,
) {
    val interaction = remember { MutableInteractionSource() }
    val state = rememberInteractionUiState(interaction)
    val knobX by animateDpAsState(
        targetValue = if (checked) width - knobSize - knobPadding * 2 else 0.dp,
        animationSpec = trackAnimationSpec ?: tween(durationMillis = 140),
        label = "toggle_knob",
    )
    val on = onSurface ?: theme.surface(SurfaceRole.Primary).copy(shadows = emptyList())
    val off = offSurface ?: theme.surface(SurfaceRole.Groove).copy(shadows = emptyList())
    val track = if (checked) on else off
    val knobTarget = if (checked) {
        knobOnColor ?: theme.colors.textOnPrimary
    } else {
        knobOffColor ?: theme.colors.switchKnob
    }
    val knobColor by animateColorAsState(
        targetValue = knobTarget,
        animationSpec = colorAnimationSpec ?: tween(durationMillis = 120),
        label = "toggle_knob_color",
    )
    val borderTarget = if (checked) {
        knobBorderOnColor ?: Color.Transparent
    } else {
        knobBorderOffColor ?: theme.colors.divider
    }
    val knobBorder by animateColorAsState(
        targetValue = borderTarget,
        animationSpec = colorAnimationSpec ?: tween(durationMillis = 120),
        label = "toggle_knob_border",
    )
    Box(
        modifier = modifier
            .width(width)
            .height(height)
            .alpha(if (enabled) 1f else disabledAlpha)
            .themeSurface(
                style = track,
                theme = theme,
                hovered = state.hovered && enabled,
                pressed = state.pressed && enabled,
                focused = state.focused && enabled && focusRing,
                cornerRadius = theme.radii.pill,
            )
            .clickable(
                interactionSource = interaction,
                indication = null,
                enabled = enabled,
                role = Role.Switch,
                onClick = { onCheckedChange(!checked) },
            )
            .padding(knobPadding),
        contentAlignment = Alignment.CenterStart,
    ) {
        var knob = Modifier
            .offset(x = knobX)
            .size(knobSize)
            .clip(CircleShape)
        if (knobShadow != null) {
            knob = knob.themeShadow(knobShadow, knobSize / 2)
        }
        Box(
            modifier = knob
                .background(knobColor, CircleShape)
                .border(1.dp, knobBorder, CircleShape),
        )
    }
}
