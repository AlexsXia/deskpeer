package top.syngnat.deskpeer.ui.n4.kit

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.drawscope.scale
import androidx.compose.ui.graphics.vector.PathParser
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import top.syngnat.deskpeer.ui.n4.styles.LocalN4Palette
import top.syngnat.deskpeer.ui.n4.styles.N4TokensGen
import top.syngnat.deskpeer.ui.n4.styles.n4DropShadow
import top.syngnat.deskpeer.ui.n4.styles.n4TopSpecular

/**
 * Signature N4 monochrome obsidian-keycap Ginkgo brand badge matching Desktop N4 TopBar & deskpeer.pen M01/M02/M07.
 */
@Composable
fun N4BrandMark(
    size: Dp = 36.dp,
    modifier: Modifier = Modifier,
) {
    val n4 = LocalN4Palette.current
    val radius = (size * 0.28f).coerceAtLeast(N4TokensGen.RadiusSm)
    val shape = RoundedCornerShape(radius)
    val rightPath = remember { PathParser().parsePathString(N4TokensGen.BrandGinkgoRightPath).toPath() }
    val leftPath = remember { PathParser().parsePathString(N4TokensGen.BrandGinkgoLeftPath).toPath() }

    Box(
        modifier = modifier
            .size(size)
            .n4DropShadow(radius, n4.cardDrop, N4TokensGen.ShadowCardElevation2Y, N4TokensGen.ShadowCardElevation2Blur)
            .clip(shape)
            .background(n4.primaryBrush(), shape)
            .n4TopSpecular(radius, n4.cardSpecular)
            .border(BorderStroke(n4.rimWidth, n4.chamferBrush(n4.chamferPrimary)), shape),
        contentAlignment = Alignment.Center,
    ) {
        Canvas(modifier = Modifier.fillMaxSize(0.76f)) {
            val s = this.size.minDimension / 100f
            scale(scaleX = s, scaleY = s, pivot = Offset.Zero) {
                drawRoundRect(
                    color = n4.ginkgoStem,
                    topLeft = Offset(47f, 62f),
                    size = Size(6f, 18f),
                    cornerRadius = CornerRadius(3f, 3f),
                )
                drawPath(path = rightPath, color = n4.ginkgoRight)
                drawPath(path = leftPath, color = n4.ginkgoLeft)
            }
        }
    }
}
