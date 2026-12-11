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
import top.syngnat.deskpeer.ui.design.LocalThemeStyle
import top.syngnat.deskpeer.ui.design.SurfaceRole
import top.syngnat.deskpeer.ui.design.SurfaceStyle
import top.syngnat.deskpeer.ui.design.TextStyleRole as DesignTextStyle
import top.syngnat.deskpeer.ui.design.ThemeStyle

@Composable
fun Field(
    value: String,
    onChange: (String) -> Unit,
    theme: ThemeStyle = LocalThemeStyle.current,
    modifier: Modifier = Modifier,
    label: String? = null,
    placeholder: String? = null,
    icon: ImageVector? = null,
    password: Boolean = false,
    error: String? = null,
    hasError: Boolean = false,
    disabled: Boolean = false,
    onSubmit: (() -> Unit)? = null,
    minHeight: Dp? = null,
    singleLine: Boolean = true,
    minLines: Int = 1,
    maxLines: Int = if (singleLine) 1 else Int.MAX_VALUE,
    visualTransformation: VisualTransformation = VisualTransformation.None,
    keyboardOptions: KeyboardOptions? = null,
    keyboardActions: KeyboardActions? = null,
    trailingIcon: (@Composable () -> Unit)? = null,
    textStyle: DesignTextStyle? = null,
    placeholderStyle: DesignTextStyle? = null,
    labelStyle: DesignTextStyle? = null,
    labelGap: Dp? = null,
    labelPaddingStart: Dp? = null,
    contentPaddingHorizontal: Dp? = null,
    contentPaddingVertical: Dp? = null,
    errorBorderWidth: Dp? = null,
    disabledTextColor: androidx.compose.ui.graphics.Color? = null,
    focusedSurface: SurfaceStyle? = null,
) {
    val recipe = theme.components.field
    val surface = theme.surface(SurfaceRole.Groove)
    val body = theme.text.body
    val caption = theme.text.caption
    val isError = hasError || error != null
    val shape = RoundedCornerShape(surface.radius)
    val interaction = remember { MutableInteractionSource() }
    val state = rememberInteractionUiState(interaction)
    var secretVisible by remember { mutableStateOf(false) }
    val resolvedTransformation = when {
        password && !secretVisible -> PasswordVisualTransformation()
        else -> visualTransformation
    }
    val resolvedLabel = if (recipe.blankLabelAsNull) label?.takeIf { it.isNotBlank() } else label
    val resolvedPlaceholder = placeholder ?: resolvedLabel.takeIf { recipe.placeholderFromLabel }
    val resolvedFocusedSurface = focusedSurface ?: recipe.focusedSurface
    val resolvedErrorBorderWidth = errorBorderWidth ?: recipe.errorBorderWidth ?: 1.dp
    val resolvedDisabledTextColor = disabledTextColor ?: recipe.disabledTextColor
    val resolvedTextStyle = textStyle ?: recipe.textStyle
    val resolvedPlaceholderStyle = placeholderStyle ?: recipe.placeholderStyle
    val useFocusedSurface = state.focused && !isError && resolvedFocusedSurface != null
    var container = modifier
        .fillMaxWidth()
        .themeSurface(
            style = if (useFocusedSurface) resolvedFocusedSurface!! else surface,
            theme = theme,
            hovered = state.hovered && !disabled,
            pressed = state.pressed && !disabled,
            focused = state.focused && !disabled && resolvedFocusedSurface == null,
        )
    if (isError) {
        container = container.border(resolvedErrorBorderWidth, theme.colors.danger, shape)
    }
    Column(
        modifier = Modifier.fillMaxWidth(),
        verticalArrangement = Arrangement.spacedBy(labelGap ?: recipe.labelGap ?: theme.spacing.xs),
    ) {
        if (resolvedLabel != null) {
            val labelText = labelStyle ?: caption
            Text(
                text = resolvedLabel,
                color = when {
                    isError -> theme.colors.danger
                    state.focused -> theme.colors.focusRing
                    else -> theme.colors.textMuted
                },
                fontSize = labelText.size,
                fontWeight = FontWeight.SemiBold,
                modifier = Modifier.padding(
                    start = labelPaddingStart ?: recipe.labelPaddingStart ?: theme.spacing.xs,
                ),
            )
        }
        BasicTextField(
            value = value,
            onValueChange = onChange,
            modifier = container,
            enabled = !disabled,
            interactionSource = interaction,
            singleLine = singleLine,
            minLines = minLines,
            maxLines = maxLines,
            textStyle = TextStyle(
                color = if (disabled && resolvedDisabledTextColor != null) resolvedDisabledTextColor else theme.colors.textPrimary,
                fontSize = (resolvedTextStyle ?: body).size,
                fontWeight = (resolvedTextStyle ?: body).weight,
            ),
            cursorBrush = SolidColor(if (isError) theme.colors.danger else theme.colors.focusRing),
            visualTransformation = resolvedTransformation,
            keyboardOptions = keyboardOptions ?: KeyboardOptions(
                keyboardType = if (password) KeyboardType.Password else KeyboardType.Text,
                imeAction = if (onSubmit != null) ImeAction.Done else ImeAction.Default,
            ),
            keyboardActions = keyboardActions ?: KeyboardActions(onDone = { onSubmit?.invoke() }),
            decorationBox = { innerTextField ->
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .defaultMinSize(minHeight = minHeight ?: recipe.minHeight ?: 48.dp)
                        .padding(
                            horizontal = contentPaddingHorizontal ?: recipe.contentPaddingHorizontal ?: theme.spacing.md,
                            vertical = contentPaddingVertical ?: recipe.contentPaddingVertical ?: theme.spacing.sm,
                        ),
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
                        if (value.isEmpty() && resolvedPlaceholder != null) {
                            val placeholderText = resolvedPlaceholderStyle ?: resolvedTextStyle ?: body
                            Text(
                                text = resolvedPlaceholder,
                                color = theme.colors.textMuted,
                                fontSize = placeholderText.size,
                                fontWeight = placeholderText.weight,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                        innerTextField()
                    }
                    if (trailingIcon != null) {
                        Spacer(Modifier.size(theme.spacing.sm))
                        trailingIcon()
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
