package top.syngnat.deskpeer.ui.n4.kit

import androidx.compose.animation.animateContentSize
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import top.syngnat.deskpeer.ui.design.DeskPeerThemeStyle
import top.syngnat.deskpeer.ui.design.ShadowStyle
import top.syngnat.deskpeer.ui.design.TextStyleRole
import top.syngnat.deskpeer.ui.design.components.Button as DesignButton
import top.syngnat.deskpeer.ui.design.components.ButtonVariant
import top.syngnat.deskpeer.ui.design.components.Card as DesignCard
import top.syngnat.deskpeer.ui.design.components.CardVariant as DesignCardVariant
import top.syngnat.deskpeer.ui.design.components.StatusPill as DesignStatusPill
import top.syngnat.deskpeer.ui.n4.motion.N4Motion
import top.syngnat.deskpeer.ui.n4.motion.N4MotionTokensGen
import top.syngnat.deskpeer.ui.n4.motion.rememberN4ReducedMotion
import top.syngnat.deskpeer.ui.n4.styles.LocalN4Palette
import top.syngnat.deskpeer.ui.n4.styles.N4TokensGen
import top.syngnat.deskpeer.ui.n4.styles.n4DropShadow
import top.syngnat.deskpeer.ui.n4.styles.n4TopSpecular

@Composable
fun N4Background(
    modifier: Modifier = Modifier,
    applyBottomInsets: Boolean = false,
    content: @Composable ColumnScope.() -> Unit,
) {
    val n4 = LocalN4Palette.current
    val base = Modifier
        .fillMaxSize()
        .windowInsetsPadding(WindowInsets.statusBars.only(WindowInsetsSides.Top))
    val colMod = if (applyBottomInsets) {
        base.windowInsetsPadding(WindowInsets.navigationBars.only(WindowInsetsSides.Bottom))
    } else {
        base
    }
    Box(modifier.fillMaxSize().background(n4.canvasBg)) {
        Column(modifier = colMod, content = content)
    }
}

/**
 * Elevated focal ceramic card with Desktop-grade 3-layer shadows (ambient drop + contact drop + top specular bevel).
 */
@Composable
fun N4HeroCard(
    modifier: Modifier = Modifier,
    padding: Dp = N4TokensGen.SpaceS5,
    animateSize: Boolean = false,
    content: @Composable ColumnScope.() -> Unit,
) {
    val n4 = LocalN4Palette.current
    val reduced = rememberN4ReducedMotion()
    val theme = remember(n4.dark) { DeskPeerThemeStyle.resolve(N4TokensGen.PRESET_ID, n4.dark) }
    DesignCard(
        theme = theme,
        modifier = modifier,
        variant = DesignCardVariant.Hero,
        padding = padding,
        gap = 0.dp,
        radius = N4TokensGen.RadiusXl,
        contentModifier = if (animateSize) {
            Modifier.animateContentSize(N4Motion.softSpring(reduced))
        } else {
            Modifier
        },
        content = content,
    )
}

/**
 * Raised ceramic card with soft elevation drop shadow, top inner specular highlight, and 145° chamfer border.
 */
@Composable
fun N4RaisedCard(
    modifier: Modifier = Modifier,
    padding: Dp = N4TokensGen.SpaceS4,
    content: @Composable ColumnScope.() -> Unit,
) {
    val n4 = LocalN4Palette.current
    val theme = remember(n4.dark) { DeskPeerThemeStyle.resolve(N4TokensGen.PRESET_ID, n4.dark) }
    DesignCard(
        theme = theme,
        modifier = modifier,
        variant = DesignCardVariant.Base,
        padding = padding,
        gap = 0.dp,
        radius = N4TokensGen.RadiusLg,
        content = content,
    )
}

/**
 * Signature N4 obsidian-metallic primary CTA with tactile spring press dip (translationY + scale + tightening shadow).
 */
@Composable
fun N4PrimaryButton(
    text: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    loading: Boolean = false,
    icon: ImageVector? = null,
) {
    val n4 = LocalN4Palette.current
    val reduced = rememberN4ReducedMotion()
    val haptic = LocalHapticFeedback.current
    val interaction = remember { MutableInteractionSource() }
    val pressed by interaction.collectIsPressedAsState()
    val activePress = pressed && enabled && !loading
    val scale by animateFloatAsState(if (activePress) N4MotionTokensGen.PRESS_SCALE else 1f, N4Motion.snappySpring(reduced), label = "n4_p_scale")
    val dipY by animateDpAsState(if (activePress) 1.5.dp else 0.dp, N4Motion.snappySpring(reduced), label = "n4_p_dip")
    val theme = remember(n4.dark) { DeskPeerThemeStyle.resolve(N4TokensGen.PRESET_ID, n4.dark) }

    DesignButton(
        label = text,
        theme = theme,
        onClick = {
            haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
            onClick()
        },
        modifier = modifier.graphicsLayer {
            scaleX = scale
            scaleY = scale
            translationY = dipY.toPx()
        },
        variant = ButtonVariant.Primary,
        icon = icon,
        minHeight = 48.dp,
        paddingHorizontal = N4TokensGen.SpaceS4,
        paddingVertical = N4TokensGen.SpaceS3,
        textStyle = TextStyleRole(N4TokensGen.TextBase, FontWeight.SemiBold),
        iconSize = 18.dp,
        gap = N4TokensGen.SpaceS2,
        disabled = !enabled,
        loading = loading,
        loadingSize = 18.dp,
        fullWidth = true,
        disabledAlpha = if (loading) 1f else N4MotionTokensGen.DISABLED_OPACITY,
        interactionSource = interaction,
        pressedShadows = listOf(
            ShadowStyle(
                color = n4.cardDrop,
                offsetY = 1.dp,
                blur = 4.dp,
            ),
        ),
        pressedShadowSpec = N4Motion.snappySpring(reduced),
        shadowsEnabled = enabled,
        focusRing = false,
    )
}

/**
 * Sculpted ceramic keycap secondary button with tactile spring press dip & bevel highlight.
 */
@Composable
fun N4SecondaryButton(
    text: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    icon: ImageVector? = null,
    danger: Boolean = false,
) {
    val n4 = LocalN4Palette.current
    val reduced = rememberN4ReducedMotion()
    val interaction = remember { MutableInteractionSource() }
    val pressed by interaction.collectIsPressedAsState()
    val activePress = pressed && enabled
    val scale by animateFloatAsState(if (activePress) N4MotionTokensGen.PRESS_SCALE else 1f, N4Motion.snappySpring(reduced), label = "n4_s_scale")
    val dipY by animateDpAsState(if (activePress) 1.5.dp else 0.dp, N4Motion.snappySpring(reduced), label = "n4_s_dip")
    val theme = remember(n4.dark) { DeskPeerThemeStyle.resolve(N4TokensGen.PRESET_ID, n4.dark) }

    DesignButton(
        label = text,
        theme = theme,
        onClick = onClick,
        modifier = modifier.graphicsLayer {
            scaleX = scale
            scaleY = scale
            translationY = dipY.toPx()
        },
        variant = if (danger) ButtonVariant.Danger else ButtonVariant.Secondary,
        icon = icon,
        minHeight = 46.dp,
        paddingHorizontal = N4TokensGen.SpaceS4,
        paddingVertical = N4TokensGen.SpaceS3,
        textStyle = TextStyleRole(N4TokensGen.TextBase, FontWeight.SemiBold),
        iconSize = 17.dp,
        gap = N4TokensGen.SpaceS2,
        disabled = !enabled,
        fullWidth = true,
        disabledAlpha = N4MotionTokensGen.DISABLED_OPACITY,
        interactionSource = interaction,
        focusRing = false,
    )
}

@Composable
fun N4StatusPill(
    text: String,
    fg: Color,
    bg: Color,
    modifier: Modifier = Modifier,
    dotColor: Color? = null,
) {
    val n4 = LocalN4Palette.current
    val theme = remember(n4.dark) { DeskPeerThemeStyle.resolve(N4TokensGen.PRESET_ID, n4.dark) }
    DesignStatusPill(
        text = text,
        theme = theme,
        modifier = modifier,
        dot = dotColor != null,
        backgroundColor = bg,
        borderColor = fg.copy(alpha = 0.22f),
        foregroundColor = fg,
        dotColor = dotColor,
        horizontalPadding = N4TokensGen.SpaceS3,
        dotSpacing = 6.dp,
        dotSize = 7.dp,
        labelWeight = FontWeight.SemiBold,
    )
}

@Composable
fun N4SectionLabel(text: String, modifier: Modifier = Modifier) {
    val n4 = LocalN4Palette.current
    Text(
        text = text,
        color = n4.textMuted,
        fontSize = N4TokensGen.TextXs,
        fontWeight = FontWeight.SemiBold,
        modifier = modifier.padding(start = 4.dp, bottom = N4TokensGen.SpaceS2),
    )
}
