package top.syngnat.deskpeer.ui.design.adapters

import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import top.syngnat.deskpeer.ui.design.ButtonRecipe
import top.syngnat.deskpeer.ui.design.FieldRecipe
import top.syngnat.deskpeer.ui.design.SectionLabelRecipe
import top.syngnat.deskpeer.ui.design.SegmentedRecipe
import top.syngnat.deskpeer.ui.design.ShadowStyle
import top.syngnat.deskpeer.ui.design.StatusPillRecipe
import top.syngnat.deskpeer.ui.design.TextStyleRole
import top.syngnat.deskpeer.ui.design.ThemeComponentRecipes
import top.syngnat.deskpeer.ui.n4.motion.N4MotionTokensGen
import top.syngnat.deskpeer.ui.n4.styles.N4TokensGen

/** N4 ceramic button and section-label recipes, mirroring the legacy kit. */
internal fun n4ComponentRecipes(dark: Boolean): ThemeComponentRecipes {
    val t = N4TokensGen
    val pressedShadow = listOf(
        ShadowStyle(
            color = pick(dark, t.ShadowCardElevation2Light, t.ShadowCardElevation2Dark),
            offsetY = 1.dp,
            blur = 4.dp,
        ),
    )
    val primary = ButtonRecipe(
        minHeight = 48.dp,
        paddingHorizontal = t.SpaceS4,
        paddingVertical = t.SpaceS3,
        textStyle = TextStyleRole(t.TextBase, FontWeight.SemiBold),
        iconSize = 18.dp,
        gap = t.SpaceS2,
        loadingSize = 18.dp,
        fullWidth = true,
        disabledAlpha = N4MotionTokensGen.DISABLED_OPACITY,
        focusRing = false,
        pressScale = N4MotionTokensGen.PRESS_SCALE,
        pressDip = 1.5.dp,
        pressStiffness = N4MotionTokensGen.SNAPPY_STIFFNESS,
        hapticOnClick = true,
        pressedShadows = pressedShadow,
        hideShadowsWhenDisabled = true,
    )
    val secondary = ButtonRecipe(
        minHeight = 46.dp,
        paddingHorizontal = t.SpaceS4,
        paddingVertical = t.SpaceS3,
        textStyle = TextStyleRole(t.TextBase, FontWeight.SemiBold),
        iconSize = 17.dp,
        gap = t.SpaceS2,
        fullWidth = true,
        disabledAlpha = N4MotionTokensGen.DISABLED_OPACITY,
        focusRing = false,
        pressScale = N4MotionTokensGen.PRESS_SCALE,
        pressDip = 1.5.dp,
        pressStiffness = N4MotionTokensGen.SNAPPY_STIFFNESS,
    )
    return ThemeComponentRecipes(
        buttonPrimary = primary,
        buttonSecondary = secondary,
        buttonDanger = secondary,
        sectionLabel = SectionLabelRecipe(
            textStyle = TextStyleRole(t.TextXs, FontWeight.SemiBold),
            paddingBottom = t.SpaceS2,
        ),
        statusPill = StatusPillRecipe(
            horizontalPadding = t.SpaceS3,
            dotSpacing = 6.dp,
            dotSize = 7.dp,
            labelWeight = FontWeight.SemiBold,
            borderForegroundAlpha = 0.22f,
        ),
        segmented = SegmentedRecipe(
            height = 44.dp,
            inactiveColor = pick(dark, t.LightTextMuted, t.DarkTextMuted),
            selectionStiffness = N4MotionTokensGen.SNAPPY_STIFFNESS,
            hapticOnSelect = true,
        ),
        field = FieldRecipe(
            minHeight = 0.dp,
            labelGap = 5.dp,
            labelPaddingStart = 2.dp,
            contentPaddingVertical = 11.dp,
            errorBorderWidth = t.ChamferFocusRingWidth,
            disabledTextColor = pick(dark, t.LightTextMuted, t.DarkTextMuted),
            focusedSurface = N4ThemeStyle.focusedGrooveSurface(dark),
            placeholderFromLabel = true,
            blankLabelAsNull = true,
        ),
    )
}

private fun pick(dark: Boolean, light: androidx.compose.ui.graphics.Color, darkValue: androidx.compose.ui.graphics.Color) =
    if (dark) darkValue else light
