package top.syngnat.deskpeer.ui.n4.kit

import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import top.syngnat.deskpeer.ui.design.DeskPeerThemeStyle
import top.syngnat.deskpeer.ui.design.ShadowStyle
import top.syngnat.deskpeer.ui.design.components.Slider as DesignSlider
import top.syngnat.deskpeer.ui.design.components.SliderStyle
import top.syngnat.deskpeer.ui.n4.motion.N4Motion
import top.syngnat.deskpeer.ui.n4.motion.rememberN4ReducedMotion
import top.syngnat.deskpeer.ui.n4.styles.LocalN4Palette
import top.syngnat.deskpeer.ui.n4.styles.N4TokensGen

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
