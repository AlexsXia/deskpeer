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
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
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

/** How a loading indicator relates to the label. */
enum class ButtonLoadingMode {
    /** Spinner centered over a width-preserving, hidden label. */
    Overlay,

    /** Spinner replaces the leading icon while the label stays visible. */
    Inline,
}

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
    loadingMode: ButtonLoadingMode = ButtonLoadingMode.Overlay,
    fullWidth: Boolean = false,
    disabledAlpha: Float = DISABLED_ALPHA,
    interactionSource: MutableInteractionSource? = null,
    pressedShadows: List<ShadowStyle>? = null,
    pressedShadowSpec: FiniteAnimationSpec<Float>? = null,
    shadowsEnabled: Boolean = true,
    focusRing: Boolean = true,
    surfaceOverride: SurfaceStyle? = null,
    foregroundColor: Color? = null,
    contentDescription: String? = null,
    iconOnly: Boolean = false,
    role: Role = Role.Button,
    isSelected: Boolean? = null,
) {
    val look = buttonLook(theme, variant)
    val surface = surfaceOverride ?: look.surface
    val foreground = foregroundColor ?: look.foreground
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
            style = surface,
            theme = theme,
            hovered = state.hovered,
            pressed = state.pressed,
            focused = state.focused && focusRing,
            cornerRadius = radius ?: surface.radius,
            pressedShadows = pressedShadows,
            pressedShadowSpec = pressedShadowSpec,
            shadowsEnabled = shadowsEnabled,
        )
        .clickable(
            interactionSource = resolvedInteraction,
            indication = null,
            enabled = enabled,
            role = role,
            onClick = onClick,
        )
        .padding(horizontal = padH, vertical = padV)
    val desc = contentDescription
    if (desc != null || isSelected != null) {
        container = container.semantics {
            if (desc != null) this.contentDescription = desc
            if (isSelected != null) this.selected = isSelected == true
        }
    }
    Box(
        modifier = container,
        contentAlignment = Alignment.Center,
    ) {
        Row(
            modifier = Modifier.alpha(if (loading && loadingMode == ButtonLoadingMode.Overlay) 0f else 1f),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.Center,
        ) {
            if (loading && loadingMode == ButtonLoadingMode.Inline) {
                CircularProgressIndicator(
                    modifier = Modifier.size(loadingSize),
                    color = foreground,
                    strokeWidth = 2.dp,
                )
                Spacer(Modifier.size(iconGap))
            } else if (icon != null) {
                Icon(icon, contentDescription = null, tint = foreground, modifier = Modifier.size(iconSize))
                Spacer(Modifier.size(iconGap))
            }
            if (!iconOnly) {
                Text(
                    text = label,
                    color = foreground,
                    fontSize = labelRole.size,
                    fontWeight = labelWeight,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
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
        if (loading && loadingMode == ButtonLoadingMode.Overlay) {
            CircularProgressIndicator(
                modifier = Modifier.size(loadingSize),
                color = foreground,
                strokeWidth = 2.dp,
            )
        }
    }
}
