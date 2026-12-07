package top.syngnat.deskpeer.ui.n4.kit

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Devices
import androidx.compose.material.icons.outlined.Person
import androidx.compose.material.icons.outlined.QrCodeScanner
import androidx.compose.material.icons.outlined.ScreenShare
import androidx.compose.material.icons.outlined.Settings
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.ui.MobileTab
import top.syngnat.deskpeer.ui.n4.motion.N4Motion
import top.syngnat.deskpeer.ui.n4.motion.rememberN4ReducedMotion
import top.syngnat.deskpeer.ui.n4.styles.LocalN4Palette
import top.syngnat.deskpeer.ui.n4.styles.N4TokensGen
import top.syngnat.deskpeer.ui.n4.styles.n4DropShadow
import top.syngnat.deskpeer.ui.n4.styles.n4GrooveInset
import top.syngnat.deskpeer.ui.n4.styles.n4TopSpecular

/**
 * Signature Desktop-grade N4 SegmentedGroove with carved inner shadow and a physically spring-gliding
 * porcelain thumb (matches Desktop SegmentedGroove + ApplyMatchedThumb).
 */
@Composable
fun N4SegmentedRow(
    items: List<String>,
    selectedIndex: Int,
    onSelect: (Int) -> Unit,
    modifier: Modifier = Modifier,
) {
    if (items.isEmpty()) return
    val n4 = LocalN4Palette.current
    val reduced = rememberN4ReducedMotion()
    val haptic = LocalHapticFeedback.current
    val safeIndex = selectedIndex.coerceIn(0, items.lastIndex)
    val grooveRadius = N4TokensGen.RadiusMd
    val thumbRadius = N4TokensGen.RadiusSm
    val grooveShape = RoundedCornerShape(grooveRadius)
    val thumbShape = RoundedCornerShape(thumbRadius)
    val pad = 4.dp

    BoxWithConstraints(
        modifier = modifier
            .fillMaxWidth()
            .height(44.dp)
            .clip(grooveShape)
            .background(n4.grooveBrush(), grooveShape)
            .n4GrooveInset(grooveRadius, n4.grooveInsetShadow)
            .border(BorderStroke(n4.rimWidth, n4.chamferBrush(n4.chamferGroove)), grooveShape)
            .padding(pad),
    ) {
        val slotWidth = maxWidth / items.size
        val thumbOffsetX by animateDpAsState(
            targetValue = slotWidth * safeIndex,
            animationSpec = N4Motion.snappySpring(reduced),
            label = "n4_seg_thumb_x",
        )

        // Gliding porcelain thumb layer
        Box(
            modifier = Modifier
                .offset(x = thumbOffsetX)
                .width(slotWidth)
                .fillMaxHeight()
                .n4DropShadow(thumbRadius, n4.thumbDrop, N4TokensGen.ShadowThumbElevation2Y, N4TokensGen.ShadowThumbElevation2Blur)
                .clip(thumbShape)
                .background(n4.thumbBrush(), thumbShape)
                .n4TopSpecular(thumbRadius, n4.thumbSpecular)
                .border(BorderStroke(n4.rimWidth, n4.chamferBrush(n4.chamferThumb)), thumbShape),
        )

        // Foreground labels (fixed FontWeight.SemiBold per L-020/L-022 to avoid horizontal jitter)
        Row(modifier = Modifier.fillMaxWidth().fillMaxHeight()) {
            items.forEachIndexed { idx, label ->
                val selected = idx == safeIndex
                val fg by animateColorAsState(
                    targetValue = if (selected) n4.textPrimary else n4.textMuted,
                    animationSpec = N4Motion.feedbackTween(reduced),
                    label = "n4_seg_fg_$idx",
                )
                Box(
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxHeight()
                        .clip(thumbShape)
                        .clickable(
                            interactionSource = remember { MutableInteractionSource() },
                            indication = null,
                            role = Role.Tab,
                        ) {
                            if (idx != safeIndex) {
                                haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                                onSelect(idx)
                            }
                        }
                        .padding(horizontal = 6.dp),
                    contentAlignment = Alignment.Center,
                ) {
                    Text(
                        text = label,
                        color = fg,
                        fontSize = N4TokensGen.TextSm,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        textAlign = TextAlign.Center,
                    )
                }
            }
        }
    }
}

/**
 * Floating N4 ceramic 3-Tab bottom dock with multi-layer drop shadow and a physically spring-gliding active porcelain pill.
 */
@Composable
fun N4BottomBar(
    selected: MobileTab,
    loggedIn: Boolean,
    onSelect: (MobileTab) -> Unit,
    modifier: Modifier = Modifier,
    hostOnline: Boolean = false,
) {
    val n4 = LocalN4Palette.current
    val reduced = rememberN4ReducedMotion()
    val haptic = LocalHapticFeedback.current
    val dockRadius = N4TokensGen.RadiusXl
    val thumbRadius = N4TokensGen.RadiusLg
    val dockShape = RoundedCornerShape(dockRadius)
    val thumbShape = RoundedCornerShape(thumbRadius)
    val tabs = listOf(
        Triple(MobileTab.PRIMARY, stringResource(if (loggedIn) R.string.bottom_devices else R.string.bottom_sign_in), if (loggedIn) Icons.Outlined.Devices else Icons.Outlined.Person),
        Triple(MobileTab.GUEST, stringResource(R.string.bottom_code), Icons.Outlined.QrCodeScanner),
        Triple(MobileTab.HOST, stringResource(R.string.bottom_host), Icons.Outlined.ScreenShare),
        Triple(MobileTab.SETTINGS, stringResource(R.string.bottom_settings), Icons.Outlined.Settings),
    )
    val activeIdx = tabs.indexOfFirst { it.first == selected }.coerceAtLeast(0)

    Box(
        modifier = modifier
            .fillMaxWidth()
            .background(n4.canvasBg)
            .windowInsetsPadding(WindowInsets.navigationBars.only(WindowInsetsSides.Bottom))
            .padding(horizontal = N4TokensGen.SpaceS4, vertical = N4TokensGen.SpaceS2),
    ) {
        BoxWithConstraints(
            modifier = Modifier
                .fillMaxWidth()
                .height(60.dp)
                .n4DropShadow(dockRadius, n4.heroDropNear, 4.dp, 14.dp)
                .clip(dockShape)
                .background(n4.heroBrush(), dockShape)
                .n4TopSpecular(dockRadius, n4.heroSpecular)
                .border(BorderStroke(n4.rimWidth, n4.chamferBrush(n4.chamferHero)), dockShape)
                .padding(5.dp),
        ) {
            val slotW = maxWidth / tabs.size
            val thumbX by animateDpAsState(
                targetValue = slotW * activeIdx,
                animationSpec = N4Motion.snappySpring(reduced),
                label = "n4_nav_thumb_x",
            )

            // Gliding raised ceramic pill
            Box(
                modifier = Modifier
                    .offset(x = thumbX)
                    .width(slotW)
                    .fillMaxHeight()
                    .n4DropShadow(thumbRadius, n4.thumbDrop, N4TokensGen.ShadowThumbElevation2Y, N4TokensGen.ShadowThumbElevation2Blur)
                    .clip(thumbShape)
                    .background(n4.thumbBrush(), thumbShape)
                    .n4TopSpecular(thumbRadius, n4.thumbSpecular)
                    .border(BorderStroke(n4.rimWidth, n4.chamferBrush(n4.chamferThumb)), thumbShape),
            )

            Row(modifier = Modifier.fillMaxWidth().fillMaxHeight()) {
                tabs.forEachIndexed { idx, (tab, label, icon) ->
                    N4BottomTabCell(
                        label = label,
                        icon = icon,
                        selected = idx == activeIdx,
                        showActiveDot = tab == MobileTab.HOST && hostOnline,
                        reduced = reduced,
                        modifier = Modifier.weight(1f).fillMaxHeight(),
                        onClick = {
                            if (tab != selected) {
                                haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                                onSelect(tab)
                            }
                        },
                    )
                }
            }
        }
    }
}

@Composable
private fun N4BottomTabCell(
    label: String,
    icon: ImageVector,
    selected: Boolean,
    showActiveDot: Boolean = false,
    reduced: Boolean,
    modifier: Modifier = Modifier,
    onClick: () -> Unit,
) {
    val n4 = LocalN4Palette.current
    val fg by animateColorAsState(
        targetValue = if (selected) n4.textPrimary else n4.textMuted,
        animationSpec = N4Motion.feedbackTween(reduced),
        label = "n4_tab_fg",
    )
    Column(
        modifier = modifier
            .selectable(
                selected = selected,
                interactionSource = remember { MutableInteractionSource() },
                indication = null,
                role = Role.Tab,
                onClick = onClick,
            ),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
    ) {
        Box {
            Icon(icon, contentDescription = null, tint = fg, modifier = Modifier.size(19.dp))
            if (showActiveDot) {
                Box(
                    modifier = Modifier
                        .align(Alignment.TopEnd)
                        .offset(x = 3.dp, y = (-2).dp)
                        .size(7.dp)
                        .clip(CircleShape)
                        .background(n4.successIndicator),
                )
            }
        }
        Text(
            text = label,
            color = fg,
            fontSize = N4TokensGen.TextXs,
            fontWeight = FontWeight.SemiBold,
            maxLines = 1,
            softWrap = false,
        )
    }
}
