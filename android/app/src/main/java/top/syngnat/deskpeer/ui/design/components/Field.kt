package top.syngnat.deskpeer.ui.design.components

import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Visibility
import androidx.compose.material.icons.outlined.VisibilityOff
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import top.syngnat.deskpeer.ui.design.SurfaceRole
import top.syngnat.deskpeer.ui.design.ThemeStyle

@Composable
fun Field(
    value: String,
    onChange: (String) -> Unit,
    theme: ThemeStyle,
    modifier: Modifier = Modifier,
    label: String? = null,
    placeholder: String? = null,
    icon: ImageVector? = null,
    password: Boolean = false,
    error: String? = null,
    disabled: Boolean = false,
    onSubmit: (() -> Unit)? = null,
    minHeight: Dp = 48.dp,
) {
    val surface = theme.surface(SurfaceRole.Groove)
    val body = theme.text.body
    val caption = theme.text.caption
    val shape = RoundedCornerShape(surface.radius)
    val interaction = remember { MutableInteractionSource() }
    val state = rememberInteractionUiState(interaction)
    var secretVisible by remember { mutableStateOf(false) }
    val visualTransformation = if (password && !secretVisible) {
        PasswordVisualTransformation()
    } else {
        VisualTransformation.None
    }
    var container = modifier
        .fillMaxWidth()
        .themeSurface(
            style = surface,
            theme = theme,
            hovered = state.hovered && !disabled,
            pressed = state.pressed && !disabled,
            focused = state.focused && !disabled,
        )
    if (error != null) {
        container = container.border(1.dp, theme.colors.danger, shape)
    }
    Column(modifier = Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(theme.spacing.xs)) {
        if (label != null) {
            Text(
                text = label,
                color = if (error != null) theme.colors.danger else theme.colors.textMuted,
                fontSize = caption.size,
                fontWeight = FontWeight.SemiBold,
                modifier = Modifier.padding(start = theme.spacing.xs),
            )
        }
        BasicTextField(
            value = value,
            onValueChange = onChange,
            modifier = container,
            enabled = !disabled,
            interactionSource = interaction,
            singleLine = true,
            textStyle = TextStyle(
                color = theme.colors.textPrimary,
                fontSize = body.size,
                fontWeight = body.weight,
            ),
            cursorBrush = SolidColor(if (error != null) theme.colors.danger else theme.colors.focusRing),
            visualTransformation = visualTransformation,
            keyboardOptions = KeyboardOptions(
                keyboardType = if (password) KeyboardType.Password else KeyboardType.Text,
                imeAction = if (onSubmit != null) ImeAction.Done else ImeAction.Default,
            ),
            keyboardActions = KeyboardActions(onDone = { onSubmit?.invoke() }),
            decorationBox = { innerTextField ->
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .defaultMinSize(minHeight = minHeight)
                        .padding(horizontal = theme.spacing.md, vertical = theme.spacing.sm),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    if (icon != null) {
                        Icon(
                            icon,
                            contentDescription = null,
                            tint = if (state.focused) theme.colors.focusRing else theme.colors.textMuted,
                            modifier = Modifier.size(18.dp),
                        )
                        Spacer(Modifier.size(theme.spacing.sm))
                    }
                    Box(modifier = Modifier.weight(1f)) {
                        if (value.isEmpty() && placeholder != null) {
                            Text(
                                text = placeholder,
                                color = theme.colors.textMuted,
                                fontSize = body.size,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                        innerTextField()
                    }
                    if (password) {
                        Spacer(Modifier.size(theme.spacing.sm))
                        Icon(
                            imageVector = if (secretVisible) Icons.Outlined.VisibilityOff else Icons.Outlined.Visibility,
                            contentDescription = null,
                            tint = theme.colors.textMuted,
                            modifier = Modifier
                                .size(30.dp)
                                .clickable(role = Role.Button) { secretVisible = !secretVisible },
                        )
                    }
                }
            },
        )
        if (error != null) {
            Text(
                text = error,
                color = theme.colors.danger,
                fontSize = caption.size,
                modifier = Modifier.padding(start = theme.spacing.xs),
            )
        }
    }
}
