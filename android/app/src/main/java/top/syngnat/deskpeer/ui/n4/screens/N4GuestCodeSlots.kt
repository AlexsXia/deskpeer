package top.syngnat.deskpeer.ui.n4.screens

import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import top.syngnat.deskpeer.ui.n4.motion.N4Motion
import top.syngnat.deskpeer.ui.n4.motion.rememberN4ReducedMotion
import top.syngnat.deskpeer.ui.n4.styles.LocalN4Palette
import top.syngnat.deskpeer.ui.n4.styles.N4TokensGen
import top.syngnat.deskpeer.ui.n4.styles.n4DropShadow
import top.syngnat.deskpeer.ui.n4.styles.n4GrooveInset
import top.syngnat.deskpeer.ui.n4.styles.n4TopSpecular

@Composable
internal fun N4CodeSlotRow(digits: String) {
    val n4 = LocalN4Palette.current
    val reduced = rememberN4ReducedMotion()
    val radius = N4TokensGen.RadiusMd
    val shape = RoundedCornerShape(radius)
    val activeGroup = (digits.length / 3).coerceIn(0, 2)
    Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2),
    ) {
        listOf(0..2, 3..5, 6..8).forEachIndexed { idx, range ->
            val chunk = buildString {
                for (i in range) {
                    append(digits.getOrNull(i) ?: '·')
                }
            }
            val filled = digits.length > range.first
            val isActive = idx == activeGroup && digits.length < 9
            val scale by animateFloatAsState(
                targetValue = if (filled) 1f else 0.985f,
                animationSpec = N4Motion.snappySpring(reduced),
                label = "n4_slot_$idx",
            )
            Box(
                modifier = Modifier
                    .weight(1f)
                    .height(54.dp)
                    .graphicsLayer { scaleX = scale; scaleY = scale }
                    .then(
                        if (filled) {
                            Modifier
                                .n4DropShadow(radius, n4.thumbDrop, N4TokensGen.ShadowThumbElevation2Y, N4TokensGen.ShadowThumbElevation2Blur)
                                .clip(shape)
                                .background(n4.thumbBrush(), shape)
                                .n4TopSpecular(radius, n4.thumbSpecular)
                        } else {
                            Modifier
                                .clip(shape)
                                .background(n4.grooveBrush(), shape)
                                .n4GrooveInset(radius, n4.grooveInsetShadow)
                        },
                    )
                    .border(
                        BorderStroke(
                            if (isActive) n4.focusWidth else n4.rimWidth,
                            n4.chamferBrush(
                                when {
                                    isActive -> n4.chamferFocus
                                    filled -> n4.chamferThumb
                                    else -> n4.chamferGroove
                                },
                            ),
                        ),
                        shape,
                    ),
                contentAlignment = Alignment.Center,
            ) {
                Text(
                    text = chunk,
                    color = if (filled) n4.textPrimary else n4.textMuted,
                    fontSize = N4TokensGen.TextLg,
                    fontFamily = FontFamily.Monospace,
                    fontWeight = FontWeight.Bold,
                )
            }
        }
    }
}
