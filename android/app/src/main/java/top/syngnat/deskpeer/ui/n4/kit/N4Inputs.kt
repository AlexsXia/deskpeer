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
    val interaction = remember { MutableInteractionSource() }
    val focused by interaction.collectIsFocusedAsState()
    val radius = N4TokensGen.RadiusMd
    val shape = RoundedCornerShape(radius)
    val borderMod = when {
        isError -> Modifier.border(n4.focusWidth, n4.danger, shape)
        focused -> Modifier.border(BorderStroke(n4.focusWidth, n4.chamferBrush(n4.chamferFocus)), shape)
        else -> Modifier.border(BorderStroke(n4.rimWidth, n4.chamferBrush(n4.chamferGroove)), shape)
    }

    Column(modifier = modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(5.dp)) {
        if (label.isNotBlank()) {
            Text(
                text = label,
                color = when {
                    isError -> n4.danger
                    focused -> n4.focusRing
                    else -> n4.textMuted
                },
                fontSize = N4TokensGen.TextXs,
                fontWeight = FontWeight.SemiBold,
                modifier = Modifier.padding(start = 2.dp),
            )
        }
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .clip(shape)
                .background(n4.grooveBrush(), shape)
                .n4GrooveInset(radius, n4.grooveInsetShadow)
                .then(borderMod),
        ) {
            TextField(
                value = value,
                onValueChange = onValueChange,
                enabled = enabled,
                singleLine = singleLine,
                isError = isError,
                interactionSource = interaction,
                visualTransformation = visualTransformation,
                keyboardOptions = keyboardOptions,
                keyboardActions = keyboardActions,
                trailingIcon = trailingIcon,
                placeholder = (placeholder ?: label.takeIf { it.isNotBlank() })?.let {
                    { Text(it, color = n4.textMuted, fontSize = N4TokensGen.TextBase, maxLines = 1, overflow = TextOverflow.Ellipsis) }
                },
                textStyle = LocalTextStyle.current.copy(color = n4.textPrimary, fontSize = N4TokensGen.TextBase),
                colors = TextFieldDefaults.colors(
                    focusedContainerColor = Color.Transparent,
                    unfocusedContainerColor = Color.Transparent,
                    disabledContainerColor = Color.Transparent,
                    errorContainerColor = Color.Transparent,
                    focusedIndicatorColor = Color.Transparent,
                    unfocusedIndicatorColor = Color.Transparent,
                    disabledIndicatorColor = Color.Transparent,
                    errorIndicatorColor = Color.Transparent,
                    cursorColor = n4.focusRing,
                ),
                modifier = Modifier.fillMaxWidth(),
            )
        }
    }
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
    val trackW = 46.dp
    val trackH = 26.dp
    val knobSize = 20.dp
    val pad = 3.dp
    val knobX by animateDpAsState(
        targetValue = if (checked) trackW - knobSize - pad * 2 else 0.dp,
        animationSpec = N4Motion.snappySpring(reduced),
        label = "n4_sw_x",
    )
    val onFill = if (onStage) n4.stageAccent else n4.primaryStart
    val offFill = if (onStage) n4.stageRaised else n4.grooveStart
    val trackColor by animateColorAsState(
        targetValue = if (checked) onFill else offFill,
        animationSpec = N4Motion.feedbackTween(reduced),
        label = "n4_sw_bg",
    )
    val knobTarget = when {
        onStage && checked -> n4.stageAccentText
        onStage -> if (n4.dark) n4.stageText else n4.thumbStart
        checked -> n4.textOnPrimary
        else -> n4.thumbStart
    }
    val knobColor by animateColorAsState(
        targetValue = knobTarget,
        animationSpec = N4Motion.feedbackTween(reduced),
        label = "n4_sw_knob",
    )
    val borderColor = when {
        checked && onStage -> n4.stageAccent
        checked -> n4.chamferPrimary.first()
        onStage -> n4.stageBorder
        else -> n4.divider
    }
    val pill = RoundedCornerShape(N4TokensGen.RadiusPill)

    Box(
        modifier = modifier
            .width(trackW)
            .height(trackH)
            .alpha(if (enabled) 1f else N4MotionTokensGen.DISABLED_OPACITY)
            .clip(pill)
            .background(trackColor, pill)
            .then(if (!checked && !onStage) Modifier.n4GrooveInset(13.dp, n4.grooveInsetShadow) else Modifier)
            .border(1.dp, borderColor, pill)
            .clickable(
                enabled = enabled,
                interactionSource = remember { MutableInteractionSource() },
                indication = null,
                role = Role.Switch,
            ) {
                haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                onCheckedChange(!checked)
            }
            .padding(pad),
        contentAlignment = Alignment.CenterStart,
    ) {
        Box(
            modifier = Modifier
                .offset(x = knobX)
                .size(knobSize)
                .n4DropShadow(10.dp, n4.thumbDrop, 1.dp, 3.dp)
                .clip(CircleShape)
                .background(knobColor, CircleShape)
                .border(1.dp, if (checked || (onStage && n4.dark)) Color.Transparent else n4.divider, CircleShape),
        )
    }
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
    Row(
        modifier = modifier
            .fillMaxWidth()
            .clickable(
                interactionSource = remember { MutableInteractionSource() },
                indication = null,
            ) { onCheckedChange(!checked) }
            .padding(vertical = N4TokensGen.SpaceS2),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        Column(modifier = Modifier.weight(1f).padding(end = N4TokensGen.SpaceS3), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Text(title, color = n4.textPrimary, fontSize = N4TokensGen.TextBase, fontWeight = FontWeight.Medium)
            if (subtitle.isNotBlank()) {
                Text(subtitle, color = n4.textMuted, fontSize = N4TokensGen.TextXs)
            }
        }
        N4ToggleSwitch(checked = checked, onCheckedChange = onCheckedChange)
    }
}
