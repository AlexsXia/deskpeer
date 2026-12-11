package top.syngnat.deskpeer.ui.design.components

import androidx.compose.animation.core.FiniteAnimationSpec
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import top.syngnat.deskpeer.ui.design.ShadowStyle
import top.syngnat.deskpeer.ui.design.SurfaceRole
import top.syngnat.deskpeer.ui.design.SurfaceStyle
import top.syngnat.deskpeer.ui.design.TextStyleRole
import top.syngnat.deskpeer.ui.design.ThemeStyle

enum class ButtonVariant { Primary, Secondary, Danger, DangerSolid }

private data class ButtonLook(
    val surface: SurfaceStyle,
    val foreground: Color,
    val labelWeight: FontWeight,
)

private fun buttonLook(theme: ThemeStyle, variant: ButtonVariant): ButtonLook = when (variant) {
    ButtonVariant.Primary -> ButtonLook(
        surface = theme.surface(SurfaceRole.Primary),
        foreground = theme.surface(SurfaceRole.Primary).content,
        labelWeight = FontWeight.SemiBold,
    )
    ButtonVariant.Secondary -> ButtonLook(
        surface = theme.surface(SurfaceRole.Keycap),
        foreground = theme.colors.textPrimary,
        labelWeight = FontWeight.Medium,
    )
    ButtonVariant.Danger -> ButtonLook(
        surface = theme.surface(SurfaceRole.Danger),
        foreground = theme.colors.danger,
        labelWeight = FontWeight.SemiBold,
    )
    ButtonVariant.DangerSolid -> ButtonLook(
        surface = theme.surface(SurfaceRole.DangerSolid),
        foreground = theme.surface(SurfaceRole.DangerSolid).content,
        labelWeight = FontWeight.SemiBold,
    )
}

@Composable
fun Button(
    label: String,
    theme: ThemeStyle,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    variant: ButtonVariant = ButtonVariant.Primary,
    icon: ImageVector? = null,
    trailingIcon: ImageVector? = null,
    height: Dp = 48.dp,
    /** When set, the button grows past this minimum instead of fixing [height]. */
    minHeight: Dp? = null,
    paddingHorizontal: Dp? = null,
    paddingVertical: Dp? = null,
    radius: Dp? = null,
    textStyle: TextStyleRole? = null,
    iconSize: Dp = 18.dp,
    gap: Dp? = null,
    disabled: Boolean = false,
    loading: Boolean = false,
    loadingSize: Dp = 20.dp,
    fullWidth: Boolean = false,
    disabledAlpha: Float = DISABLED_ALPHA,
    interactionSource: MutableInteractionSource? = null,
    pressedShadows: List<ShadowStyle>? = null,
    pressedShadowSpec: FiniteAnimationSpec<Float>? = null,
    shadowsEnabled: Boolean = true,
    focusRing: Boolean = true,
) {
    val look = buttonLook(theme, variant)
    val resolvedInteraction = interactionSource ?: remember { MutableInteractionSource() }
    val state = rememberInteractionUiState(resolvedInteraction)
    val labelRole = textStyle ?: if (variant == ButtonVariant.Primary || variant == ButtonVariant.Secondary) {
        theme.text.body
    } else {
        theme.text.label
    }
    val labelWeight = if (textStyle != null) textStyle.weight else look.labelWeight
    val padH = paddingHorizontal ?: theme.spacing.lg
    val padV = paddingVertical ?: theme.spacing.sm
    val iconGap = gap ?: theme.spacing.sm
    val enabled = !disabled && !loading
    val widthModifier = if (fullWidth) Modifier.fillMaxWidth() else Modifier
    var container = modifier.then(widthModifier)
    container = if (minHeight != null) {
        container.defaultMinSize(minHeight = minHeight)
    } else {
        container.height(height)
    }
    container = container
        .alpha(if (disabled) disabledAlpha else 1f)
        .themeSurface(
            style = look.surface,
            theme = theme,
            hovered = state.hovered,
            pressed = state.pressed,
            focused = state.focused && focusRing,
            cornerRadius = radius ?: look.surface.radius,
            pressedShadows = pressedShadows,
            pressedShadowSpec = pressedShadowSpec,
            shadowsEnabled = shadowsEnabled,
        )
        .clickable(
            interactionSource = resolvedInteraction,
            indication = null,
            enabled = enabled,
            role = Role.Button,
            onClick = onClick,
        )
        .padding(horizontal = padH, vertical = padV)
    Box(
        modifier = container,
        contentAlignment = Alignment.Center,
    ) {
        Row(
            modifier = Modifier.alpha(if (loading) 0f else 1f),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.Center,
        ) {
            if (icon != null) {
                Icon(icon, contentDescription = null, tint = look.foreground, modifier = Modifier.size(iconSize))
                Spacer(Modifier.size(iconGap))
            }
            Text(
                text = label,
                color = look.foreground,
                fontSize = labelRole.size,
                fontWeight = labelWeight,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            if (trailingIcon != null) {
                Spacer(Modifier.size(iconGap))
                Icon(
                    trailingIcon,
                    contentDescription = null,
                    tint = theme.colors.textMuted,
                    modifier = Modifier.size(iconSize - 2.dp),
                )
            }
        }
        if (loading) {
            CircularProgressIndicator(
                modifier = Modifier.size(loadingSize),
                color = look.foreground,
                strokeWidth = 2.dp,
            )
        }
    }
}
