package top.syngnat.deskpeer.ui.n4.kit

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutHorizontally
import androidx.compose.animation.slideOutVertically
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.calculateCentroid
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawing
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.Lock
import androidx.compose.material.icons.outlined.LockOpen
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.input.pointer.positionChange
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.core.session.TouchGestureMath
import top.syngnat.deskpeer.ui.n4.motion.N4Motion
import top.syngnat.deskpeer.ui.n4.motion.rememberN4ReducedMotion
import top.syngnat.deskpeer.ui.n4.styles.LocalN4Palette
import top.syngnat.deskpeer.ui.n4.styles.N4TokensGen
import kotlin.math.abs

/**
 * Obsidian adaptive overlay drawer for remote sessions:
 * - Landscape: slides in from the right edge (M04/M05) without blocking the center remote stage.
 * - Portrait: slides up as a bottom sheet.
 */
@Composable
fun N4StageAdaptiveDrawer(
    visible: Boolean,
    landscape: Boolean,
    title: String,
    onDismiss: () -> Unit,
    modifier: Modifier = Modifier,
    content: @Composable ColumnScope.() -> Unit,
) {
    val n4 = LocalN4Palette.current
    val reduced = rememberN4ReducedMotion()

    AnimatedVisibility(
        visible = visible,
        enter = fadeIn(N4Motion.feedbackTween(reduced)),
        exit = fadeOut(N4Motion.feedbackTween(reduced)),
        modifier = modifier.fillMaxSize(),
    ) {
        Box(
            Modifier
                .fillMaxSize()
                .background(n4.videoCanvasBg.copy(alpha = 0.56f))
                .clickable(onClick = onDismiss),
        )
    }

    if (landscape) {
        Box(Modifier.fillMaxSize(), contentAlignment = Alignment.CenterEnd) {
            AnimatedVisibility(
                visible = visible,
                enter = slideInHorizontally(N4Motion.sideSheetSpring(reduced)) { it },
                exit = slideOutHorizontally(N4Motion.feedbackTween(reduced)) { it },
            ) {
                val shape = RoundedCornerShape(topStart = N4TokensGen.RadiusXl, bottomStart = N4TokensGen.RadiusXl)
                Column(
                    modifier = Modifier
                        .fillMaxHeight()
                        .widthIn(min = 320.dp, max = 420.dp)
                        .clip(shape)
                        .background(n4.stageSurface, shape)
                        .border(BorderStroke(n4.rimWidth, n4.chamferBrush(n4.chamferStage)), shape)
                        .windowInsetsPadding(WindowInsets.safeDrawing.only(WindowInsetsSides.Top + WindowInsetsSides.Bottom + WindowInsetsSides.End))
                        .clickable(enabled = false) {}
                        .padding(N4TokensGen.SpaceS4),
                ) {
                    N4StageDrawerHeader(title = title, onDismiss = onDismiss)
                    Spacer(Modifier.height(N4TokensGen.SpaceS3))
                    content()
                }
            }
        }
    } else {
        Box(Modifier.fillMaxSize(), contentAlignment = Alignment.BottomCenter) {
            AnimatedVisibility(
                visible = visible,
                enter = slideInVertically(N4Motion.sideSheetSpring(reduced)) { it },
                exit = slideOutVertically(N4Motion.feedbackTween(reduced)) { it },
            ) {
                val shape = RoundedCornerShape(topStart = N4TokensGen.RadiusXl, topEnd = N4TokensGen.RadiusXl)
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(shape)
                        .background(n4.stageSurface, shape)
                        .border(BorderStroke(n4.rimWidth, n4.chamferBrush(n4.chamferStage)), shape)
                        .windowInsetsPadding(WindowInsets.safeDrawing.only(WindowInsetsSides.Bottom + WindowInsetsSides.Horizontal))
                        .clickable(enabled = false) {}
                        .padding(N4TokensGen.SpaceS4),
                ) {
                    N4StageDrawerHeader(title = title, onDismiss = onDismiss)
                    Spacer(Modifier.height(N4TokensGen.SpaceS3))
                    content()
                }
            }
        }
    }
}

@Composable
private fun N4StageDrawerHeader(title: String, onDismiss: () -> Unit) {
    val n4 = LocalN4Palette.current
    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            text = title,
            color = n4.stageText,
            fontSize = N4TokensGen.TextMd,
            fontWeight = FontWeight.SemiBold,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.weight(1f),
        )
        IconButton(onClick = onDismiss) {
            Icon(Icons.Outlined.Close, contentDescription = stringResource(R.string.action_cancel), tint = n4.stageMuted)
        }
    }
    HorizontalDivider(color = n4.stageBorder, thickness = 1.dp)
}

@Composable
fun N4StageChip(
    label: String,
    selected: Boolean,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
) {
    val n4 = LocalN4Palette.current
    val shape = RoundedCornerShape(N4TokensGen.RadiusSm)
    val activeSelected = selected && enabled
    Box(
        modifier = modifier
            .defaultMinSize(minHeight = 38.dp)
            .alpha(if (enabled) 1f else 0.45f)
            .clip(shape)
            .background(if (activeSelected) n4.stageAccent.copy(alpha = 0.18f) else n4.stageRaised, shape)
            .border(1.dp, if (activeSelected) n4.stageAccent else n4.stageBorder, shape)
            .clickable(enabled = enabled, role = Role.Button, onClick = onClick)
            .padding(horizontal = N4TokensGen.SpaceS3, vertical = N4TokensGen.SpaceS2),
        contentAlignment = Alignment.Center,
    ) {
        Text(
            text = label,
            color = if (activeSelected) n4.stageAccent else if (enabled) n4.stageText else n4.stageMuted,
            fontSize = N4TokensGen.TextSm,
            fontWeight = FontWeight.SemiBold,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

/**
 * M06-3 Portrait One-Handed Split Thumb Trackpad Deck.
 * Placed below the remote video surface in portrait mode so the user can move the cursor,
 * tap to left-click, scroll with 2 fingers, and tap Left / Drag-Lock / Right buttons with one thumb.
 */
@Composable
fun N4PortraitSplitDeck(
    sensitivity: Float,
    hapticEnabled: Boolean,
    dragLocked: Boolean,
    canControlMouse: Boolean,
    onMoveDelta: (dxPx: Float, dyPx: Float) -> Unit,
    onScrollDelta: (dx: Int, dy: Int) -> Unit,
    onLeftClick: () -> Unit,
    onRightClick: () -> Unit,
    onToggleDragLock: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val n4 = LocalN4Palette.current
    val haptic = LocalHapticFeedback.current
    val cardShape = RoundedCornerShape(N4TokensGen.RadiusLg)
    val btnShape = RoundedCornerShape(N4TokensGen.RadiusMd)

    Column(
        modifier = modifier
            .fillMaxWidth()
            .background(n4.stageSurface)
            .border(1.dp, n4.stageBorder)
            .windowInsetsPadding(WindowInsets.safeDrawing.only(WindowInsetsSides.Bottom + WindowInsetsSides.Horizontal))
            .padding(horizontal = N4TokensGen.SpaceS3, vertical = N4TokensGen.SpaceS2),
        verticalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2),
    ) {
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .height(148.dp)
                .clip(cardShape)
                .background(n4.stageRaised, cardShape)
                .border(1.dp, n4.stageBorder, cardShape)
                .pointerInput(canControlMouse, sensitivity) {
                    if (!canControlMouse) return@pointerInput
                    awaitEachGesture {
                        val firstDown = awaitFirstDown(requireUnconsumed = false)
                        val wheelStepPx = 8.dp.toPx()
                        var totalMoved = 0f
                        var sawMulti = false
                        var prevTwoCentroid = firstDown.position
                        var wheelAccumX = 0f
                        var wheelAccumY = 0f
                        while (true) {
                            val ev = awaitPointerEvent()
                            val pressed = ev.changes.filter { it.pressed }
                            if (pressed.isEmpty()) break
                            if (pressed.size >= 2) {
                                val centroid = ev.calculateCentroid(useCurrent = true)
                                if (sawMulti) {
                                    wheelAccumX += centroid.x - prevTwoCentroid.x
                                    wheelAccumY += centroid.y - prevTwoCentroid.y
                                    val step = TouchGestureMath.naturalWheelSteps(
                                        accumX = wheelAccumX,
                                        accumY = wheelAccumY,
                                        stepPx = wheelStepPx,
                                        deltaPerStep = 60,
                                    )
                                    wheelAccumX = step.remainderX
                                    wheelAccumY = step.remainderY
                                    if (step.deltaY != 0 || step.deltaX != 0) {
                                        onScrollDelta(step.deltaX, step.deltaY)
                                    }
                                }
                                sawMulti = true
                                prevTwoCentroid = centroid
                                pressed.forEach { it.consume() }
                            } else if (!sawMulti) {
                                val change = pressed.first()
                                val delta = change.positionChange()
                                totalMoved += abs(delta.x) + abs(delta.y)
                                if (delta.x != 0f || delta.y != 0f) {
                                    onMoveDelta(delta.x * sensitivity * 1.45f, delta.y * sensitivity * 1.45f)
                                    change.consume()
                                }
                            }
                        }
                        if (!sawMulti && totalMoved < 14f) {
                            if (hapticEnabled) haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                            onLeftClick()
                        }
                    }
                },
            contentAlignment = Alignment.Center,
        ) {
            Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(4.dp)) {
                Text(
                    text = stringResource(R.string.portrait_deck_title),
                    color = n4.stageText,
                    fontSize = N4TokensGen.TextSm,
                    fontWeight = FontWeight.SemiBold,
                )
                Text(
                    text = stringResource(R.string.portrait_deck_hint),
                    color = n4.stageMuted,
                    fontSize = N4TokensGen.TextXs,
                )
            }
        }

        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(N4TokensGen.SpaceS2),
        ) {
            N4DeckButton(
                label = stringResource(R.string.session_tool_left_click),
                active = false,
                enabled = canControlMouse,
                shape = btnShape,
                modifier = Modifier.weight(1.3f),
                onClick = {
                    if (hapticEnabled) haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                    onLeftClick()
                },
            )
            N4DeckButton(
                label = stringResource(R.string.virtual_mouse_drag_lock_short),
                active = dragLocked,
                enabled = canControlMouse,
                shape = btnShape,
                icon = if (dragLocked) Icons.Outlined.Lock else Icons.Outlined.LockOpen,
                modifier = Modifier.weight(1f),
                onClick = {
                    if (hapticEnabled) haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                    onToggleDragLock()
                },
            )
            N4DeckButton(
                label = stringResource(R.string.session_tool_right_click),
                active = false,
                enabled = canControlMouse,
                shape = btnShape,
                modifier = Modifier.weight(1.3f),
                onClick = {
                    if (hapticEnabled) haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                    onRightClick()
                },
            )
        }
    }
}

@Composable
private fun N4DeckButton(
    label: String,
    active: Boolean,
    enabled: Boolean,
    shape: RoundedCornerShape,
    modifier: Modifier = Modifier,
    icon: androidx.compose.ui.graphics.vector.ImageVector? = null,
    onClick: () -> Unit,
) {
    val n4 = LocalN4Palette.current
    val fg: Color = if (active) n4.stageAccent else n4.stageText
    Row(
        modifier = modifier
            .defaultMinSize(minHeight = 44.dp)
            .clip(shape)
            .background(if (active) n4.stageAccent.copy(alpha = 0.18f) else n4.stageRaised, shape)
            .border(1.dp, if (active) n4.stageAccent else n4.stageBorder, shape)
            .clickable(enabled = enabled, role = Role.Button, onClick = onClick)
            .padding(horizontal = N4TokensGen.SpaceS3, vertical = N4TokensGen.SpaceS2),
        horizontalArrangement = Arrangement.Center,
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (icon != null) {
            Icon(icon, contentDescription = null, tint = fg, modifier = Modifier.size(16.dp))
            Spacer(Modifier.width(5.dp))
        }
        Text(
            text = label,
            color = fg,
            fontSize = N4TokensGen.TextSm,
            fontWeight = FontWeight.SemiBold,
            maxLines = 1,
        )
    }
}
