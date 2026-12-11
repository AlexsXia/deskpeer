package top.syngnat.deskpeer.ui.n4.kit

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsFocusedAsState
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
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.LocalTextStyle
import androidx.compose.material3.Text
import androidx.compose.material3.TextField
import androidx.compose.material3.TextFieldDefaults
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import top.syngnat.deskpeer.ui.design.DeskPeerThemeStyle
import top.syngnat.deskpeer.ui.design.ShadowStyle
import top.syngnat.deskpeer.ui.design.SurfaceRole
import top.syngnat.deskpeer.ui.design.SurfaceStyle
import top.syngnat.deskpeer.ui.design.TextStyleRole
import top.syngnat.deskpeer.ui.design.components.Field as DesignField
import top.syngnat.deskpeer.ui.design.components.ToggleRow as DesignToggleRow
import top.syngnat.deskpeer.ui.design.components.ToggleSwitch as DesignToggleSwitch
import top.syngnat.deskpeer.ui.n4.motion.N4Motion
import top.syngnat.deskpeer.ui.n4.motion.N4MotionTokensGen
import top.syngnat.deskpeer.ui.n4.motion.rememberN4ReducedMotion
import top.syngnat.deskpeer.ui.n4.styles.LocalN4Palette
import top.syngnat.deskpeer.ui.n4.styles.N4TokensGen
import top.syngnat.deskpeer.ui.n4.styles.n4DropShadow
import top.syngnat.deskpeer.ui.n4.styles.n4GrooveInset
import kotlin.math.roundToInt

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
    var dragging by remember { mutableStateOf(false) }
    val thumbR by animateDpAsState(if (dragging) 11.dp else 9.dp, N4Motion.snappySpring(reduced), label = "n4_sl_r")
    val span = (valueRange.endInclusive - valueRange.start).coerceAtLeast(0.001f)
    val ratio = ((value - valueRange.start) / span).coerceIn(0f, 1f)
    val midRatio = ((midValue - valueRange.start) / span).coerceIn(0f, 1f)
    val safeStep = step.coerceAtLeast(0.01f)
    val currentOnValueChange by rememberUpdatedState(onValueChange)
    val currentOnValueChangeFinished by rememberUpdatedState(onValueChangeFinished)

    fun updateAt(x: Float, width: Float, padPx: Float) {
        val usable = (width - padPx * 2f).coerceAtLeast(1f)
        val frac = ((x - padPx) / usable).coerceIn(0f, 1f)
        val raw = valueRange.start + frac * span
        val snapped = (raw / safeStep).roundToInt() * safeStep
        currentOnValueChange(snapped.coerceIn(valueRange.start, valueRange.endInclusive))
    }

    Box(
        modifier = modifier
            .fillMaxWidth()
            .height(36.dp)
            .pointerInput(valueRange, safeStep) {
                val padPx = 12.dp.toPx()
                detectTapGestures { offset ->
                    updateAt(offset.x, size.width.toFloat(), padPx)
                    currentOnValueChangeFinished()
                }
            }
            .pointerInput(valueRange, safeStep) {
                val padPx = 12.dp.toPx()
                detectHorizontalDragGestures(
                    onDragStart = { dragging = true },
                    onDragEnd = { dragging = false; currentOnValueChangeFinished() },
                    onDragCancel = { dragging = false; currentOnValueChangeFinished() },
                    onHorizontalDrag = { change, _ ->
                        change.consume()
                        updateAt(change.position.x, size.width.toFloat(), padPx)
                    },
                )
            },
        contentAlignment = Alignment.Center,
    ) {
        val trackBg = if (onStage) n4.stageRaised else n4.grooveStart
        val trackBorder = if (onStage) n4.stageBorder else n4.divider
        val activeFill = if (onStage) n4.stageAccent else n4.primaryStart
        val notchColor = if (onStage) n4.stageMuted else n4.textMuted
        val thumbFill = if (onStage && n4.dark) n4.stageText else n4.thumbStart
        val haloColor = if (onStage) n4.stageAccent else n4.focusRing
        Canvas(modifier = Modifier.fillMaxWidth().height(32.dp)) {
            val padX = 12.dp.toPx()
            val trackW = (size.width - padX * 2f).coerceAtLeast(1f)
            val trackH = 6.dp.toPx()
            val cy = size.height * 0.5f
            val trackTop = cy - trackH * 0.5f
            val cr = CornerRadius(trackH * 0.5f, trackH * 0.5f)
            val thumbX = padX + trackW * ratio
            val midX = padX + trackW * midRatio

            // Carved groove track
            drawRoundRect(trackBg, Offset(padX, trackTop), Size(trackW, trackH), cr)
            drawRoundRect(trackBorder, Offset(padX, trackTop), Size(trackW, trackH), cr, style = Stroke(1.dp.toPx()))

            // Active fill
            val fillW = (thumbX - padX).coerceAtLeast(0f)
            if (fillW > 0f) {
                drawRoundRect(activeFill, Offset(padX, trackTop), Size(fillW, trackH), cr)
            }

            // Midpoint ceramic notch
            drawRoundRect(notchColor, Offset(midX - 1.dp.toPx(), cy - 6.dp.toPx()), Size(2.dp.toPx(), 12.dp.toPx()), CornerRadius(1.dp.toPx()))

            // Porcelain thumb with subtle shadow + focus halo
            val rPx = thumbR.toPx()
            drawCircle(n4.cardDrop, radius = rPx + 1.5.dp.toPx(), center = Offset(thumbX, cy + 1.5.dp.toPx()))
            drawCircle(thumbFill, radius = rPx, center = Offset(thumbX, cy))
            drawCircle(haloColor, radius = rPx, center = Offset(thumbX, cy), style = Stroke(2.dp.toPx()))
        }
    }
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
