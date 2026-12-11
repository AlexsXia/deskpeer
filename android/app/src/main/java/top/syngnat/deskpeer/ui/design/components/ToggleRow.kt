package top.syngnat.deskpeer.ui.design.components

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
import androidx.compose.ui.unit.dp
import top.syngnat.deskpeer.ui.design.SurfaceRole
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
) {
    val interaction = remember { MutableInteractionSource() }
    val state = rememberInteractionUiState(interaction)
    val surface = theme.surface(SurfaceRole.ListRow)
    Row(
        modifier = modifier
            .fillMaxWidth()
            .alpha(if (disabled) DISABLED_ALPHA else 1f)
            .themeSurface(
                style = surface,
                theme = theme,
                hovered = state.hovered && !disabled,
                pressed = state.pressed && !disabled,
                focused = state.focused && !disabled,
                cornerRadius = theme.radii.sm,
            )
            .clickable(
                interactionSource = interaction,
                indication = null,
                enabled = !disabled,
                role = Role.Switch,
                onClick = { onCheckedChange(!checked) },
            )
            .padding(horizontal = theme.spacing.md, vertical = theme.spacing.sm),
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
                fontSize = theme.text.label.size,
                fontWeight = FontWeight.Medium,
                maxLines = 1,
            )
            if (subtitle != null) {
                Text(
                    text = subtitle,
                    color = theme.colors.textMuted,
                    fontSize = theme.text.caption.size,
                )
            }
        }
        ToggleSwitch(
            checked = checked,
            onCheckedChange = onCheckedChange,
            theme = theme,
            enabled = !disabled,
        )
    }
}

@Composable
private fun ToggleSwitch(
    checked: Boolean,
    onCheckedChange: (Boolean) -> Unit,
    theme: ThemeStyle,
    enabled: Boolean,
) {
    val interaction = remember { MutableInteractionSource() }
    val state = rememberInteractionUiState(interaction)
    val knobX by animateDpAsState(
        targetValue = if (checked) 23.dp else 3.dp,
        animationSpec = tween(durationMillis = 140),
        label = "toggle_knob",
    )
    val track = (if (checked) theme.surface(SurfaceRole.Primary) else theme.surface(SurfaceRole.Groove))
        .copy(shadows = emptyList())
    val knob: Color = if (checked) theme.colors.textOnPrimary else theme.colors.switchKnob
    Box(
        modifier = Modifier
            .width(46.dp)
            .height(26.dp)
            .themeSurface(
                style = track,
                theme = theme,
                hovered = state.hovered && enabled,
                pressed = state.pressed && enabled,
                focused = state.focused && enabled,
                cornerRadius = theme.radii.pill,
            )
            .clickable(
                interactionSource = interaction,
                indication = null,
                enabled = enabled,
                role = Role.Switch,
                onClick = { onCheckedChange(!checked) },
            ),
        contentAlignment = Alignment.CenterStart,
    ) {
        Box(
            modifier = Modifier
                .offset(x = knobX)
                .size(20.dp)
                .clip(CircleShape)
                .then(
                    if (checked) {
                        Modifier
                    } else {
                        Modifier.border(1.dp, theme.colors.divider, CircleShape)
                    },
                )
                .background(knob, CircleShape),
        )
    }
}
