package top.syngnat.deskpeer.ui.n4.styles

import android.graphics.BlurMaskFilter
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Paint
import androidx.compose.ui.graphics.drawscope.drawIntoCanvas
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp

@Immutable
data class N4Palette(
    val dark: Boolean,
    val canvasBg: Color,
    val textPrimary: Color,
    val textSecondary: Color,
    val textMuted: Color,
    val textOnPrimary: Color,
    val divider: Color,
    val focusRing: Color,
    val success: Color,
    val successIndicator: Color,
    val successSoft: Color,
    val warning: Color,
    val warningSoft: Color,
    val danger: Color,
    val dangerSoft: Color,
    val videoCanvasBg: Color,
    val stageBg: Color,
    val stageSurface: Color,
    val stageRaised: Color,
    val stageBorder: Color,
    val stageText: Color,
    val stageMuted: Color,
    val stageAccent: Color,
    val stageAccentText: Color,
    val stageDanger: Color,
    val heroStart: Color,
    val heroEnd: Color,
    val raisedStart: Color,
    val raisedEnd: Color,
    val rowIdleStart: Color,
    val rowIdleEnd: Color,
    val grooveStart: Color,
    val grooveEnd: Color,
    val keycapStart: Color,
    val keycapEnd: Color,
    val thumbStart: Color,
    val thumbEnd: Color,
    val primaryStart: Color,
    val primaryEnd: Color,
    val chamferHero: List<Color>,
    val chamferRaised: List<Color>,
    val chamferGroove: List<Color>,
    val chamferKeycap: List<Color>,
    val chamferThumb: List<Color>,
    val chamferPrimary: List<Color>,
    val chamferStage: List<Color>,
    val chamferFocus: List<Color>,
    val focusWidth: Dp,
    val rimWidth: Dp,
    // Tactile depth & specular shadow tokens from n4-tokens.json
    val heroSpecular: Color,
    val heroDropFar: Color,
    val heroDropNear: Color,
    val cardSpecular: Color,
    val cardDrop: Color,
    val grooveInsetShadow: Color,
    val thumbSpecular: Color,
    val thumbDrop: Color,
    // Monochrome Ginkgo keycap fills
    val ginkgoRight: Color,
    val ginkgoLeft: Color,
    val ginkgoStem: Color,
) {
    fun heroBrush(): Brush = Brush.linearGradient(listOf(heroStart, heroEnd), Offset.Zero, Offset(Float.POSITIVE_INFINITY, Float.POSITIVE_INFINITY))
    fun raisedBrush(): Brush = Brush.linearGradient(listOf(raisedStart, raisedEnd), Offset.Zero, Offset(Float.POSITIVE_INFINITY, Float.POSITIVE_INFINITY))
    fun rowIdleBrush(): Brush = Brush.linearGradient(listOf(rowIdleStart, rowIdleEnd), Offset.Zero, Offset(Float.POSITIVE_INFINITY, Float.POSITIVE_INFINITY))
    fun grooveBrush(): Brush = Brush.linearGradient(listOf(grooveStart, grooveEnd), Offset.Zero, Offset(Float.POSITIVE_INFINITY, Float.POSITIVE_INFINITY))
    fun keycapBrush(): Brush = Brush.linearGradient(listOf(keycapStart, keycapEnd), Offset.Zero, Offset(Float.POSITIVE_INFINITY, Float.POSITIVE_INFINITY))
    fun thumbBrush(): Brush = Brush.linearGradient(listOf(thumbStart, thumbEnd), Offset.Zero, Offset(Float.POSITIVE_INFINITY, Float.POSITIVE_INFINITY))
    fun primaryBrush(): Brush = Brush.linearGradient(listOf(primaryStart, primaryEnd), Offset.Zero, Offset(Float.POSITIVE_INFINITY, Float.POSITIVE_INFINITY))
    fun chamferBrush(colors: List<Color>): Brush =
        Brush.linearGradient(colors, Offset.Zero, Offset(Float.POSITIVE_INFINITY, Float.POSITIVE_INFINITY))
}

/**
 * Draws a true soft multi-layer ceramic drop shadow (matches Desktop N4 ShadowHeroElevation / ShadowCardElevation).
 */
fun Modifier.n4DropShadow(
    cornerRadius: Dp,
    color: Color,
    offsetY: Dp,
    blurRadius: Dp,
    spread: Dp = 0.dp,
): Modifier = this.drawBehind {
    if (blurRadius <= 0.dp && offsetY == 0.dp) return@drawBehind
    val paint = Paint()
    val fw = paint.asFrameworkPaint()
    fw.isAntiAlias = true
    fw.color = color.toArgb()
    if (blurRadius > 0.dp) {
        fw.maskFilter = BlurMaskFilter(blurRadius.toPx().coerceAtLeast(1f), BlurMaskFilter.Blur.NORMAL)
    }
    val sp = spread.toPx()
    val r = cornerRadius.toPx()
    val dy = offsetY.toPx()
    drawIntoCanvas { canvas ->
        canvas.drawRoundRect(
            left = -sp,
            top = dy - sp,
            right = size.width + sp,
            bottom = size.height + dy + sp,
            radiusX = r,
            radiusY = r,
            paint = paint,
        )
    }
}

/**
 * Draws the signature N4 1dp top inner specular highlight (inset y=1) that gives ceramic surfaces physical bevel.
 */
fun Modifier.n4TopSpecular(cornerRadius: Dp, highlightColor: Color): Modifier = this.drawWithContent {
    drawContent()
    val insetX = (cornerRadius.toPx() * 0.45f).coerceAtMost(size.width * 0.25f)
    drawLine(
        brush = Brush.horizontalGradient(
            listOf(Color.Transparent, highlightColor, highlightColor, Color.Transparent),
            startX = insetX,
            endX = (size.width - insetX).coerceAtLeast(insetX + 1f),
        ),
        start = Offset(insetX, 1.dp.toPx()),
        end = Offset((size.width - insetX).coerceAtLeast(insetX + 1f), 1.dp.toPx()),
        strokeWidth = 1.dp.toPx(),
    )
}

/**
 * Draws a soft carved inner top-shadow inside recessed grooves (matches Desktop ShadowGrooveInset).
 */
fun Modifier.n4GrooveInset(cornerRadius: Dp, shadowColor: Color): Modifier = this.drawWithContent {
    drawContent()
    val h = 6.dp.toPx().coerceAtMost(size.height * 0.35f)
    drawRoundRect(
        brush = Brush.verticalGradient(
            colors = listOf(shadowColor, Color.Transparent),
            startY = 0f,
            endY = h,
        ),
        topLeft = Offset.Zero,
        size = Size(size.width, h),
        cornerRadius = CornerRadius(cornerRadius.toPx(), cornerRadius.toPx()),
    )
}

val N4LightPalette = N4Palette(
    dark = false,
    canvasBg = N4TokensGen.LightCanvasBg,
    textPrimary = N4TokensGen.LightTextPrimary,
    textSecondary = N4TokensGen.LightTextSecondary,
    textMuted = N4TokensGen.LightTextMuted,
    textOnPrimary = N4TokensGen.LightTextOnPrimary,
    divider = N4TokensGen.LightDivider,
    focusRing = N4TokensGen.LightFocusRingSolid,
    success = N4TokensGen.LightSuccess,
    successIndicator = N4TokensGen.LightSuccessIndicator,
    successSoft = N4TokensGen.LightSuccessSoft,
    warning = N4TokensGen.LightWarning,
    warningSoft = N4TokensGen.LightWarningSoft,
    danger = N4TokensGen.LightDanger,
    dangerSoft = N4TokensGen.LightDangerSoft,
    videoCanvasBg = N4TokensGen.DarkStageBg,
    stageBg = N4TokensGen.LightCanvasBg,
    stageSurface = N4TokensGen.SurfaceHeroCardLightStart,
    stageRaised = N4TokensGen.SurfaceGrooveRecessedLightStart,
    stageBorder = N4TokensGen.LightDivider,
    stageText = N4TokensGen.LightTextPrimary,
    stageMuted = N4TokensGen.LightTextSecondary,
    stageAccent = N4TokensGen.LightFocusRingSolid,
    stageAccentText = N4TokensGen.LightTextOnPrimary,
    stageDanger = N4TokensGen.LightDanger,
    heroStart = N4TokensGen.SurfaceHeroCardLightStart,
    heroEnd = N4TokensGen.SurfaceHeroCardLightEnd,
    raisedStart = N4TokensGen.SurfaceRaisedCardLightStart,
    raisedEnd = N4TokensGen.SurfaceRaisedCardLightEnd,
    rowIdleStart = N4TokensGen.SurfaceListRowIdleLightStart,
    rowIdleEnd = N4TokensGen.SurfaceListRowIdleLightEnd,
    grooveStart = N4TokensGen.SurfaceGrooveRecessedLightStart,
    grooveEnd = N4TokensGen.SurfaceGrooveRecessedLightEnd,
    keycapStart = N4TokensGen.SurfaceKeycapLightLightStart,
    keycapEnd = N4TokensGen.SurfaceKeycapLightLightEnd,
    thumbStart = N4TokensGen.SurfaceActiveThumbLightStart,
    thumbEnd = N4TokensGen.SurfaceActiveThumbLightEnd,
    primaryStart = N4TokensGen.SurfacePrimaryObsidianLightStart,
    primaryEnd = N4TokensGen.SurfacePrimaryObsidianLightEnd,
    chamferHero = listOf(N4TokensGen.ChamferHeroCardLightStart, N4TokensGen.ChamferHeroCardLightMid, N4TokensGen.ChamferHeroCardLightEnd),
    chamferRaised = listOf(N4TokensGen.ChamferRaisedCardLightStart, N4TokensGen.ChamferRaisedCardLightMid, N4TokensGen.ChamferRaisedCardLightEnd),
    chamferGroove = listOf(N4TokensGen.ChamferGrooveCutLightStart, N4TokensGen.ChamferGrooveCutLightMid, N4TokensGen.ChamferGrooveCutLightEnd),
    chamferKeycap = listOf(N4TokensGen.ChamferKeycapLightStart, N4TokensGen.ChamferKeycapLightMid, N4TokensGen.ChamferKeycapLightEnd),
    chamferThumb = listOf(N4TokensGen.ChamferActiveThumbLightStart, N4TokensGen.ChamferActiveThumbLightMid, N4TokensGen.ChamferActiveThumbLightEnd),
    chamferPrimary = listOf(N4TokensGen.ChamferDarkMetallicLightStart, N4TokensGen.ChamferDarkMetallicLightMid, N4TokensGen.ChamferDarkMetallicLightEnd),
    chamferStage = listOf(N4TokensGen.ChamferRaisedCardLightStart, N4TokensGen.ChamferRaisedCardLightMid, N4TokensGen.ChamferRaisedCardLightEnd),
    chamferFocus = listOf(N4TokensGen.ChamferFocusRingLightStart, N4TokensGen.ChamferFocusRingLightMid, N4TokensGen.ChamferFocusRingLightEnd),
    focusWidth = N4TokensGen.ChamferFocusRingWidth,
    rimWidth = N4TokensGen.ChamferRaisedCardWidth,
    heroSpecular = N4TokensGen.ShadowHeroElevation1Light,
    heroDropFar = N4TokensGen.ShadowHeroElevation2Light,
    heroDropNear = N4TokensGen.ShadowHeroElevation3Light,
    cardSpecular = N4TokensGen.ShadowCardElevation1Light,
    cardDrop = N4TokensGen.ShadowCardElevation2Light,
    grooveInsetShadow = N4TokensGen.ShadowGrooveInset1Light,
    thumbSpecular = N4TokensGen.ShadowThumbElevation1Light,
    thumbDrop = N4TokensGen.ShadowThumbElevation2Light,
    ginkgoRight = N4TokensGen.BrandGinkgoLightRight,
    ginkgoLeft = N4TokensGen.BrandGinkgoLightLeft,
    ginkgoStem = N4TokensGen.BrandGinkgoLightStem,
)

val N4DarkPalette = N4Palette(
    dark = true,
    canvasBg = N4TokensGen.DarkCanvasBg,
    textPrimary = N4TokensGen.DarkTextPrimary,
    textSecondary = N4TokensGen.DarkTextSecondary,
    textMuted = N4TokensGen.DarkTextMuted,
    textOnPrimary = N4TokensGen.DarkTextOnPrimary,
    divider = N4TokensGen.DarkDivider,
    focusRing = N4TokensGen.DarkFocusRingSolid,
    success = N4TokensGen.DarkSuccess,
    successIndicator = N4TokensGen.DarkSuccessIndicator,
    successSoft = N4TokensGen.DarkSuccessSoft,
    warning = N4TokensGen.DarkWarning,
    warningSoft = N4TokensGen.DarkWarningSoft,
    danger = N4TokensGen.DarkDanger,
    dangerSoft = N4TokensGen.DarkDangerSoft,
    videoCanvasBg = N4TokensGen.DarkStageBg,
    stageBg = N4TokensGen.DarkStageBg,
    stageSurface = N4TokensGen.DarkStageSurface,
    stageRaised = N4TokensGen.DarkStageRaised,
    stageBorder = N4TokensGen.DarkStageBorder,
    stageText = N4TokensGen.DarkStageText,
    stageMuted = N4TokensGen.DarkStageMuted,
    stageAccent = N4TokensGen.DarkStageAccent,
    stageAccentText = N4TokensGen.DarkStageBg,
    stageDanger = N4TokensGen.DarkDanger,
    heroStart = N4TokensGen.SurfaceHeroCardDarkStart,
    heroEnd = N4TokensGen.SurfaceHeroCardDarkEnd,
    raisedStart = N4TokensGen.SurfaceRaisedCardDarkStart,
    raisedEnd = N4TokensGen.SurfaceRaisedCardDarkEnd,
    rowIdleStart = N4TokensGen.SurfaceListRowIdleDarkStart,
    rowIdleEnd = N4TokensGen.SurfaceListRowIdleDarkEnd,
    grooveStart = N4TokensGen.SurfaceGrooveRecessedDarkStart,
    grooveEnd = N4TokensGen.SurfaceGrooveRecessedDarkEnd,
    keycapStart = N4TokensGen.SurfaceKeycapLightDarkStart,
    keycapEnd = N4TokensGen.SurfaceKeycapLightDarkEnd,
    thumbStart = N4TokensGen.SurfaceActiveThumbDarkStart,
    thumbEnd = N4TokensGen.SurfaceActiveThumbDarkEnd,
    primaryStart = N4TokensGen.SurfacePrimaryObsidianDarkStart,
    primaryEnd = N4TokensGen.SurfacePrimaryObsidianDarkEnd,
    chamferHero = listOf(N4TokensGen.ChamferHeroCardDarkStart, N4TokensGen.ChamferHeroCardDarkMid, N4TokensGen.ChamferHeroCardDarkEnd),
    chamferRaised = listOf(N4TokensGen.ChamferRaisedCardDarkStart, N4TokensGen.ChamferRaisedCardDarkMid, N4TokensGen.ChamferRaisedCardDarkEnd),
    chamferGroove = listOf(N4TokensGen.ChamferGrooveCutDarkStart, N4TokensGen.ChamferGrooveCutDarkMid, N4TokensGen.ChamferGrooveCutDarkEnd),
    chamferKeycap = listOf(N4TokensGen.ChamferKeycapDarkStart, N4TokensGen.ChamferKeycapDarkMid, N4TokensGen.ChamferKeycapDarkEnd),
    chamferThumb = listOf(N4TokensGen.ChamferActiveThumbDarkStart, N4TokensGen.ChamferActiveThumbDarkMid, N4TokensGen.ChamferActiveThumbDarkEnd),
    chamferPrimary = listOf(N4TokensGen.ChamferDarkMetallicDarkStart, N4TokensGen.ChamferDarkMetallicDarkMid, N4TokensGen.ChamferDarkMetallicDarkEnd),
    chamferStage = listOf(N4TokensGen.ChamferStageRimDarkStart, N4TokensGen.ChamferStageRimDarkMid, N4TokensGen.ChamferStageRimDarkEnd),
    chamferFocus = listOf(N4TokensGen.ChamferFocusRingDarkStart, N4TokensGen.ChamferFocusRingDarkMid, N4TokensGen.ChamferFocusRingDarkEnd),
    focusWidth = N4TokensGen.ChamferFocusRingWidth,
    rimWidth = N4TokensGen.ChamferRaisedCardWidth,
    heroSpecular = N4TokensGen.ShadowHeroElevation1Dark,
    heroDropFar = N4TokensGen.ShadowHeroElevation2Dark,
    heroDropNear = N4TokensGen.ShadowHeroElevation3Dark,
    cardSpecular = N4TokensGen.ShadowCardElevation1Dark,
    cardDrop = N4TokensGen.ShadowCardElevation2Dark,
    grooveInsetShadow = N4TokensGen.ShadowGrooveInset1Dark,
    thumbSpecular = N4TokensGen.ShadowThumbElevation1Dark,
    thumbDrop = N4TokensGen.ShadowThumbElevation2Dark,
    ginkgoRight = N4TokensGen.BrandGinkgoDarkRight,
    ginkgoLeft = N4TokensGen.BrandGinkgoDarkLeft,
    ginkgoStem = N4TokensGen.BrandGinkgoDarkStem,
)

val LocalN4Palette = staticCompositionLocalOf { N4LightPalette }

@Composable
fun ProvideN4Theme(
    colorMode: String,
    content: @Composable () -> Unit,
) {
    val systemDark = isSystemInDarkTheme()
    val useDark = when (colorMode.trim().lowercase()) {
        "light" -> false
        "dark" -> true
        else -> systemDark
    }
    CompositionLocalProvider(LocalN4Palette provides if (useDark) N4DarkPalette else N4LightPalette, content = content)
}
