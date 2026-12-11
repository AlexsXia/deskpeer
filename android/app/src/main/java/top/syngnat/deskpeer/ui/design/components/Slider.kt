package top.syngnat.deskpeer.ui.design.components

import android.graphics.BlurMaskFilter
import androidx.compose.animation.core.FiniteAnimationSpec
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.core.spring
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Paint
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.drawIntoCanvas
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.semantics.ProgressBarRangeInfo
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.progressBarRangeInfo
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.setProgress
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import top.syngnat.deskpeer.ui.design.ShadowStyle
import top.syngnat.deskpeer.ui.design.SurfaceRole
import top.syngnat.deskpeer.ui.design.ThemeStyle
import kotlin.math.roundToInt

/**
 * Geometry and paint recipe for [Slider]. Themes supply the defaults; wrappers
 * may override every color so a preset keeps its pre-migration palette.
 */
@Immutable
data class SliderStyle(
    val height: Dp = 36.dp,
    val trackHeight: Dp = 6.dp,
    val horizontalPadding: Dp = 12.dp,
    val trackFill: Color,
    val trackGradient: List<Color> = emptyList(),
    val trackBorder: Color = Color.Transparent,
    val trackBorderWidth: Dp = 1.dp,
    val activeFill: Color,
    val activeGradient: List<Color> = emptyList(),
    val notchColor: Color,
    val notchWidth: Dp = 2.dp,
    val notchHeight: Dp = 12.dp,
    val thumbFill: Color,
    val thumbGradient: List<Color> = emptyList(),
    val thumbBorder: Color = Color.Transparent,
    val thumbBorderWidth: Dp = 2.dp,
    val thumbShadow: ShadowStyle? = null,
    val thumbRestRadius: Dp = 9.dp,
    val thumbActiveRadius: Dp = 11.dp,
    val thumbRadiusAnimationSpec: FiniteAnimationSpec<Dp>? = null,
)

/** Default slider recipe derived from semantic theme roles. */
fun sliderStyle(theme: ThemeStyle): SliderStyle {
    val groove = theme.surface(SurfaceRole.Groove)
    val primary = theme.surface(SurfaceRole.Primary)
    val thumb = theme.surface(SurfaceRole.Thumb)
    return SliderStyle(
        trackFill = groove.fill,
        trackGradient = if (groove.fill == groove.fillEnd) emptyList() else listOf(groove.fill, groove.fillEnd),
        trackBorder = theme.colors.divider,
        activeFill = primary.fill,
        activeGradient = if (primary.fill == primary.fillEnd) emptyList() else listOf(primary.fill, primary.fillEnd),
        notchColor = theme.colors.textMuted,
        thumbFill = thumb.fill,
        thumbGradient = if (thumb.fill == thumb.fillEnd) emptyList() else listOf(thumb.fill, thumb.fillEnd),
        thumbBorder = theme.colors.focusRing,
        thumbShadow = thumb.shadows.firstOrNull(),
    )
}

/**
 * Themed slider with a carved track, optional midpoint notch and a porcelain
 * thumb. Pointer handling and semantics live here; presets only pass a
 * [SliderStyle].
 */
@Composable
fun Slider(
    value: Float,
    onValueChange: (Float) -> Unit,
    onValueChangeFinished: () -> Unit,
    theme: ThemeStyle,
    modifier: Modifier = Modifier,
    valueRange: ClosedFloatingPointRange<Float> = 0f..1f,
    midValue: Float? = null,
    step: Float = 0f,
    style: SliderStyle = sliderStyle(theme),
    contentDescription: String? = null,
) {
    val span = (valueRange.endInclusive - valueRange.start).coerceAtLeast(0.001f)
    val ratio = ((value - valueRange.start) / span).coerceIn(0f, 1f)
    val midRatio = midValue?.let { ((it - valueRange.start) / span).coerceIn(0f, 1f) }
    val safeStep = step.coerceAtLeast(0.01f)
    val currentOnValueChange by rememberUpdatedState(onValueChange)
    val currentOnValueChangeFinished by rememberUpdatedState(onValueChangeFinished)
    var dragging by remember { mutableStateOf(false) }
    val thumbRadius by animateDpAsState(
        targetValue = if (dragging) style.thumbActiveRadius else style.thumbRestRadius,
        animationSpec = style.thumbRadiusAnimationSpec ?: spring(stiffness = Spring.StiffnessMedium),
        label = "slider_thumb_radius",
    )

    fun updateAt(x: Float, width: Float, padPx: Float) {
        val usable = (width - padPx * 2f).coerceAtLeast(1f)
        val frac = ((x - padPx) / usable).coerceIn(0f, 1f)
        val raw = valueRange.start + frac * span
        val snapped = (raw / safeStep).roundToInt() * safeStep
        currentOnValueChange(snapped.coerceIn(valueRange.start, valueRange.endInclusive))
    }

    val desc = contentDescription
    val semanticsModifier = Modifier.semantics {
        if (desc != null) this.contentDescription = desc
        progressBarRangeInfo = ProgressBarRangeInfo(value, valueRange, 0)
        setProgress { target ->
            currentOnValueChange(target.coerceIn(valueRange.start, valueRange.endInclusive))
            true
        }
    }
    Box(
        modifier = modifier
            .fillMaxWidth()
            .height(style.height)
            .then(semanticsModifier)
            .pointerInput(valueRange, safeStep, style.horizontalPadding) {
                val padPx = style.horizontalPadding.toPx()
                detectTapGestures { offset ->
                    updateAt(offset.x, size.width.toFloat(), padPx)
                    currentOnValueChangeFinished()
                }
            }
            .pointerInput(valueRange, safeStep, style.horizontalPadding) {
                val padPx = style.horizontalPadding.toPx()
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
        val currentRatio = ratio
        val currentMidRatio = midRatio
        androidx.compose.foundation.Canvas(Modifier.fillMaxWidth().height(style.height)) {
            val padX = style.horizontalPadding.toPx()
            val trackW = (size.width - padX * 2f).coerceAtLeast(1f)
            val trackH = style.trackHeight.toPx()
            val cy = size.height * 0.5f
            val trackTop = cy - trackH * 0.5f
            val cr = CornerRadius(trackH * 0.5f, trackH * 0.5f)
            val thumbX = padX + trackW * currentRatio

            drawRoundRect(
                brush = style.trackGradient.takeIf { it.size >= 2 }?.let { Brush.linearGradient(it) }
                    ?: Brush.linearGradient(listOf(style.trackFill, style.trackFill)),
                topLeft = Offset(padX, trackTop),
                size = Size(trackW, trackH),
                cornerRadius = cr,
            )
            if (style.trackBorderWidth > 0.dp && style.trackBorder.alpha > 0f) {
                drawRoundRect(
                    color = style.trackBorder,
                    topLeft = Offset(padX, trackTop),
                    size = Size(trackW, trackH),
                    cornerRadius = cr,
                    style = Stroke(style.trackBorderWidth.toPx()),
                )
            }

            val fillW = (thumbX - padX).coerceAtLeast(0f)
            if (fillW > 0f) {
                drawRoundRect(
                    brush = style.activeGradient.takeIf { it.size >= 2 }?.let { Brush.linearGradient(it) }
                        ?: Brush.linearGradient(listOf(style.activeFill, style.activeFill)),
                    topLeft = Offset(padX, trackTop),
                    size = Size(fillW, trackH),
                    cornerRadius = cr,
                )
            }

            if (currentMidRatio != null) {
                val midX = padX + trackW * currentMidRatio
                drawRoundRect(
                    color = style.notchColor,
                    topLeft = Offset(midX - style.notchWidth.toPx() / 2f, cy - style.notchHeight.toPx() / 2f),
                    size = Size(style.notchWidth.toPx(), style.notchHeight.toPx()),
                    cornerRadius = CornerRadius(style.notchWidth.toPx() / 2f),
                )
            }

            val rPx = thumbRadius.toPx()
            style.thumbShadow?.let { shadow ->
                drawThumbShadow(shadow, radius = rPx, center = Offset(thumbX, cy))
            }
            drawCircle(
                brush = style.thumbGradient.takeIf { it.size >= 2 }?.let { Brush.linearGradient(it) }
                    ?: Brush.linearGradient(listOf(style.thumbFill, style.thumbFill)),
                radius = rPx,
                center = Offset(thumbX, cy),
            )
            if (style.thumbBorderWidth > 0.dp && style.thumbBorder.alpha > 0f) {
                drawCircle(
                    color = style.thumbBorder,
                    radius = rPx,
                    center = Offset(thumbX, cy),
                    style = Stroke(style.thumbBorderWidth.toPx()),
                )
            }
        }
    }
}

private fun DrawScope.drawThumbShadow(shadow: ShadowStyle, radius: Float, center: Offset) {
    if (shadow.color.alpha <= 0f) return
    val spread = shadow.spread.toPx()
    val shadowRadius = radius + spread
    val shadowCenter = Offset(center.x, center.y + shadow.offsetY.toPx())
    if (shadow.blur <= 0.dp) {
        drawCircle(color = shadow.color, radius = shadowRadius, center = shadowCenter)
        return
    }
    val paint = Paint()
    val framework = paint.asFrameworkPaint()
    framework.isAntiAlias = true
    framework.color = shadow.color.toArgb()
    framework.maskFilter = BlurMaskFilter(shadow.blur.toPx().coerceAtLeast(1f), BlurMaskFilter.Blur.NORMAL)
    drawIntoCanvas { canvas ->
        canvas.drawCircle(shadowCenter, shadowRadius, paint)
    }
}
