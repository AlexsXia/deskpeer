package top.syngnat.deskpeer.ui.n4.kit

import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.unit.dp
import top.syngnat.deskpeer.ui.design.DeskPeerThemeStyle
import top.syngnat.deskpeer.ui.design.ShadowStyle
import top.syngnat.deskpeer.ui.design.SurfaceRole
import top.syngnat.deskpeer.ui.design.SurfaceStyle
import top.syngnat.deskpeer.ui.design.TextStyleRole
import top.syngnat.deskpeer.ui.design.components.Field as DesignField
import top.syngnat.deskpeer.ui.design.components.Slider as DesignSlider
import top.syngnat.deskpeer.ui.design.components.SliderStyle
import top.syngnat.deskpeer.ui.design.components.ToggleRow as DesignToggleRow
import top.syngnat.deskpeer.ui.design.components.ToggleSwitch as DesignToggleSwitch
import top.syngnat.deskpeer.ui.n4.motion.N4Motion
import top.syngnat.deskpeer.ui.n4.motion.N4MotionTokensGen
import top.syngnat.deskpeer.ui.n4.motion.rememberN4ReducedMotion
import top.syngnat.deskpeer.ui.n4.styles.LocalN4Palette
import top.syngnat.deskpeer.ui.n4.styles.N4TokensGen

/**
 * Tactile N4 recessed ceramic text input with carved inner shadow and smooth 2dp focus ring.
 */
@Composable
fun N4TextField(
    value: String,
    onValueChange: (String) -> Unit,
    label: String,
    modifier: Modifier = Modifier,
    placeholder: String? = null,
    enabled: Boolean = true,
    singleLine: Boolean = true,
    isError: Boolean = false,
    visualTransformation: VisualTransformation = VisualTransformation.None,
    keyboardOptions: KeyboardOptions = KeyboardOptions.Default,
    keyboardActions: KeyboardActions = KeyboardActions.Default,
    trailingIcon: (@Composable () -> Unit)? = null,
) {
    val n4 = LocalN4Palette.current
    val theme = remember(n4.dark) { DeskPeerThemeStyle.resolve(N4TokensGen.PRESET_ID, n4.dark) }
    DesignField(
        value = value,
        onChange = onValueChange,
        theme = theme,
        modifier = modifier,
        label = label.takeIf { it.isNotBlank() },
        placeholder = placeholder ?: label.takeIf { it.isNotBlank() },
        hasError = isError,
        disabled = !enabled,
        minHeight = 0.dp,
        singleLine = singleLine,
        visualTransformation = visualTransformation,
        keyboardOptions = keyboardOptions,
        keyboardActions = keyboardActions,
        trailingIcon = trailingIcon,
        labelGap = 5.dp,
        labelPaddingStart = 2.dp,
        contentPaddingVertical = 11.dp,
        errorBorderWidth = n4.focusWidth,
        disabledTextColor = n4.textMuted,
        focusedSurface = theme.surface(SurfaceRole.Groove).copy(
            borderStops = n4.chamferFocus,
            borderWidth = n4.focusWidth,
        ),
    )
}

/**
 * Custom Desktop-grade N4 spring-animated obsidian/ceramic capsule toggle switch (replaces stock Material3 Switch).
 */
@Composable
fun N4ToggleSwitch(
    checked: Boolean,
    onCheckedChange: (Boolean) -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    onStage: Boolean = false,
) {
    val n4 = LocalN4Palette.current
    val reduced = rememberN4ReducedMotion()
    val haptic = LocalHapticFeedback.current
    val theme = remember(n4.dark) { DeskPeerThemeStyle.resolve(N4TokensGen.PRESET_ID, n4.dark) }
    val onFill = if (onStage) n4.stageAccent else n4.primaryStart
    val offFill = if (onStage) n4.stageRaised else n4.grooveStart
    val onBorder = if (onStage) n4.stageAccent else n4.chamferPrimary.first()
    val offBorder = if (onStage) n4.stageBorder else n4.divider
    val knobOn = when {
        onStage -> n4.stageAccentText
        else -> n4.textOnPrimary
    }
    val knobOff = when {
        onStage -> if (n4.dark) n4.stageText else n4.thumbStart
        else -> n4.thumbStart
    }
    val knobBorderOff = if (onStage && n4.dark) Color.Transparent else n4.divider
    val pillRadius = N4TokensGen.RadiusPill

    DesignToggleSwitch(
        checked = checked,
        onCheckedChange = { next ->
            haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
            onCheckedChange(next)
        },
        theme = theme,
        modifier = modifier,
        enabled = enabled,
        onSurface = SurfaceStyle(
            fill = onFill,
            border = onBorder,
            borderWidth = 1.dp,
            content = n4.textOnPrimary,
            radius = pillRadius,
        ),
        offSurface = SurfaceStyle(
            fill = offFill,
            border = offBorder,
            borderWidth = 1.dp,
            content = n4.textPrimary,
            radius = pillRadius,
            insetShadow = if (onStage) null else n4.grooveInsetShadow,
        ),
        knobOnColor = knobOn,
        knobOffColor = knobOff,
        knobBorderOnColor = Color.Transparent,
        knobBorderOffColor = knobBorderOff,
        knobShadow = ShadowStyle(color = n4.thumbDrop, offsetY = 1.dp, blur = 3.dp),
        trackAnimationSpec = N4Motion.snappySpring(reduced),
        colorAnimationSpec = N4Motion.feedbackTween(reduced),
        disabledAlpha = N4MotionTokensGen.DISABLED_OPACITY,
        focusRing = false,
    )
}

/**
 * Custom Desktop-grade N4 ceramic slider with carved groove track, midpoint notch, and porcelain thumb with blue focus ring.
 */
@Composable
fun N4Slider(
    value: Float,
    onValueChange: (Float) -> Unit,
    onValueChangeFinished: () -> Unit,
    valueRange: ClosedFloatingPointRange<Float> = 0.5f..2.5f,
    midValue: Float = 1.0f,
    step: Float = 0.1f,
    onStage: Boolean = false,
    modifier: Modifier = Modifier,
) {
    val n4 = LocalN4Palette.current
    val reduced = rememberN4ReducedMotion()
    val theme = remember(n4.dark) { DeskPeerThemeStyle.resolve(N4TokensGen.PRESET_ID, n4.dark) }
    DesignSlider(
        value = value,
        onValueChange = onValueChange,
        onValueChangeFinished = onValueChangeFinished,
        theme = theme,
        modifier = modifier,
        valueRange = valueRange,
        midValue = midValue,
        step = step,
        style = SliderStyle(
            height = 36.dp,
            trackHeight = 6.dp,
            horizontalPadding = 12.dp,
            trackFill = if (onStage) n4.stageRaised else n4.grooveStart,
            trackBorder = if (onStage) n4.stageBorder else n4.divider,
            trackBorderWidth = 1.dp,
            activeFill = if (onStage) n4.stageAccent else n4.primaryStart,
            notchColor = if (onStage) n4.stageMuted else n4.textMuted,
            thumbFill = if (onStage && n4.dark) n4.stageText else n4.thumbStart,
            thumbBorder = if (onStage) n4.stageAccent else n4.focusRing,
            thumbBorderWidth = 2.dp,
            thumbShadow = ShadowStyle(color = n4.cardDrop, offsetY = 1.5.dp, spread = 1.5.dp, blur = 0.dp),
            thumbRestRadius = 9.dp,
            thumbActiveRadius = 11.dp,
            thumbRadiusAnimationSpec = N4Motion.snappySpring(reduced),
        ),
    )
}

@Composable
fun N4ToggleRow(
    title: String,
    subtitle: String,
    checked: Boolean,
    onCheckedChange: (Boolean) -> Unit,
    modifier: Modifier = Modifier,
) {
    val n4 = LocalN4Palette.current
    val theme = remember(n4.dark) { DeskPeerThemeStyle.resolve(N4TokensGen.PRESET_ID, n4.dark) }
    DesignToggleRow(
        title = title,
        checked = checked,
        onCheckedChange = onCheckedChange,
        theme = theme,
        modifier = modifier,
        subtitle = subtitle.takeIf { it.isNotBlank() },
        showSurface = false,
        paddingHorizontal = 0.dp,
        titleStyle = TextStyleRole(N4TokensGen.TextBase, FontWeight.Medium),
        subtitleStyle = TextStyleRole(N4TokensGen.TextXs, FontWeight.Normal),
        switchContent = {
            N4ToggleSwitch(checked = checked, onCheckedChange = onCheckedChange)
        },
    )
}
