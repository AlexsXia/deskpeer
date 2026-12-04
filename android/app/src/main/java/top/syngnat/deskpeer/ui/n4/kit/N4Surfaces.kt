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
import androidx.compose.foundation.shape.CircleShape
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
    val radius = N4TokensGen.RadiusXl
    val shape = RoundedCornerShape(radius)
    Box(
        modifier = modifier
            .fillMaxWidth()
            .n4DropShadow(radius, n4.heroDropFar, N4TokensGen.ShadowHeroElevation2Y, N4TokensGen.ShadowHeroElevation2Blur)
            .n4DropShadow(radius, n4.heroDropNear, N4TokensGen.ShadowHeroElevation3Y, N4TokensGen.ShadowHeroElevation3Blur)
            .clip(shape)
            .background(n4.heroBrush(), shape)
            .n4TopSpecular(radius, n4.heroSpecular)
            .border(BorderStroke(n4.rimWidth, n4.chamferBrush(n4.chamferHero)), shape),
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .then(if (animateSize) Modifier.animateContentSize(N4Motion.softSpring(reduced)) else Modifier)
                .padding(padding),
            content = content,
        )
    }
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
    val radius = N4TokensGen.RadiusLg
    val shape = RoundedCornerShape(radius)
    Column(
        modifier = modifier
            .fillMaxWidth()
            .n4DropShadow(radius, n4.cardDrop, N4TokensGen.ShadowCardElevation2Y, N4TokensGen.ShadowCardElevation2Blur)
            .clip(shape)
            .background(n4.raisedBrush(), shape)
            .n4TopSpecular(radius, n4.cardSpecular)
            .border(BorderStroke(n4.rimWidth, n4.chamferBrush(n4.chamferRaised)), shape)
            .padding(padding),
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
    val shadowY by animateDpAsState(if (activePress) 1.dp else N4TokensGen.ShadowCardElevation2Y, N4Motion.snappySpring(reduced), label = "n4_p_sy")
    val shadowBlur by animateDpAsState(if (activePress) 4.dp else N4TokensGen.ShadowCardElevation2Blur, N4Motion.snappySpring(reduced), label = "n4_p_sb")
    val radius = N4TokensGen.RadiusMd
    val shape = RoundedCornerShape(radius)

    Row(
        modifier = modifier
            .fillMaxWidth()
            .defaultMinSize(minHeight = 48.dp)
            .graphicsLayer {
                scaleX = scale
                scaleY = scale
                translationY = dipY.toPx()
            }
            .alpha(if (enabled || loading) 1f else N4MotionTokensGen.DISABLED_OPACITY)
            .then(if (enabled) Modifier.n4DropShadow(radius, n4.cardDrop, shadowY, shadowBlur) else Modifier)
            .clip(shape)
            .background(n4.primaryBrush(), shape)
            .n4TopSpecular(radius, n4.cardSpecular)
            .border(BorderStroke(n4.rimWidth, n4.chamferBrush(n4.chamferPrimary)), shape)
            .clickable(
                enabled = enabled && !loading,
                interactionSource = interaction,
                indication = null,
                role = Role.Button,
                onClick = {
                    haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                    onClick()
                },
            )
            .padding(horizontal = N4TokensGen.SpaceS4, vertical = N4TokensGen.SpaceS3),
        horizontalArrangement = Arrangement.Center,
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (loading) {
            CircularProgressIndicator(modifier = Modifier.size(18.dp), strokeWidth = 2.dp, color = n4.textOnPrimary)
        } else {
            if (icon != null) {
                Icon(icon, contentDescription = null, tint = n4.textOnPrimary, modifier = Modifier.size(18.dp))
                Spacer(Modifier.size(N4TokensGen.SpaceS2))
            }
            Text(
                text = text,
                color = n4.textOnPrimary,
                fontSize = N4TokensGen.TextBase,
                fontWeight = FontWeight.SemiBold,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
    }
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
    val radius = N4TokensGen.RadiusMd
    val shape = RoundedCornerShape(radius)
    val fg = if (danger) n4.danger else n4.textPrimary
    val bgModifier = if (danger) {
        Modifier.background(n4.dangerSoft, shape).border(n4.rimWidth, n4.danger.copy(alpha = 0.42f), shape)
    } else {
        Modifier
            .n4DropShadow(radius, n4.thumbDrop, N4TokensGen.ShadowThumbElevation2Y, N4TokensGen.ShadowThumbElevation2Blur)
            .background(n4.keycapBrush(), shape)
            .n4TopSpecular(radius, n4.thumbSpecular)
            .border(BorderStroke(n4.rimWidth, n4.chamferBrush(n4.chamferKeycap)), shape)
    }

    Row(
        modifier = modifier
            .fillMaxWidth()
            .defaultMinSize(minHeight = 46.dp)
            .graphicsLayer {
                scaleX = scale
                scaleY = scale
                translationY = dipY.toPx()
            }
            .alpha(if (enabled) 1f else N4MotionTokensGen.DISABLED_OPACITY)
            .clip(shape)
            .then(bgModifier)
            .clickable(enabled = enabled, interactionSource = interaction, indication = null, role = Role.Button, onClick = onClick)
            .padding(horizontal = N4TokensGen.SpaceS4, vertical = N4TokensGen.SpaceS3),
        horizontalArrangement = Arrangement.Center,
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (icon != null) {
            Icon(icon, contentDescription = null, tint = fg, modifier = Modifier.size(17.dp))
            Spacer(Modifier.size(N4TokensGen.SpaceS2))
        }
        Text(
            text = text,
            color = fg,
            fontSize = N4TokensGen.TextBase,
            fontWeight = FontWeight.SemiBold,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

@Composable
fun N4StatusPill(
    text: String,
    fg: Color,
    bg: Color,
    modifier: Modifier = Modifier,
    dotColor: Color? = null,
) {
    val shape = RoundedCornerShape(N4TokensGen.RadiusPill)
    Row(
        modifier = modifier
            .clip(shape)
            .background(bg, shape)
            .border(1.dp, fg.copy(alpha = 0.22f), shape)
            .padding(horizontal = N4TokensGen.SpaceS3, vertical = 5.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        if (dotColor != null) {
            Box(Modifier.size(7.dp).clip(CircleShape).background(dotColor))
        }
        Text(text = text, color = fg, fontSize = N4TokensGen.TextXs, fontWeight = FontWeight.SemiBold, maxLines = 1, overflow = TextOverflow.Ellipsis)
    }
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
