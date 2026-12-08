package top.syngnat.deskpeer.ui.n4.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.waitForUpOrCancellation
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawing
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.ui.n4.styles.LocalN4Palette
import top.syngnat.deskpeer.ui.n4.styles.N4TokensGen

/**
 * N4 landscape side-edge capsule (inside the left letterbox bar by default)
 * offering press-and-hold Left and Right mouse buttons for two-handed drag.
 */
@Composable
fun N4EdgeMouseHoldBar(
    onLeftEdge: Boolean,
    leftHeld: Boolean,
    rightHeld: Boolean,
    hapticEnabled: Boolean,
    onLeftPressChanged: (Boolean) -> Unit,
    onRightPressChanged: (Boolean) -> Unit,
    modifier: Modifier = Modifier,
) {
    val n4 = LocalN4Palette.current
    val haptic = LocalHapticFeedback.current
    val latestHaptic by rememberUpdatedState(hapticEnabled)
    val latestOnLeft by rememberUpdatedState(onLeftPressChanged)
    val latestOnRight by rememberUpdatedState(onRightPressChanged)
    val latestLeftHeld by rememberUpdatedState(leftHeld)
    val latestRightHeld by rememberUpdatedState(rightHeld)
    DisposableEffect(Unit) {
        onDispose {
            if (latestLeftHeld) latestOnLeft(false)
            if (latestRightHeld) latestOnRight(false)
        }
    }
    val leftDesc = stringResource(R.string.edge_mouse_hold_left_desc)
    val rightDesc = stringResource(R.string.edge_mouse_hold_right_desc)
    val pressedState = stringResource(R.string.edge_mouse_held_state)
    val idleState = stringResource(R.string.edge_mouse_idle_state)
    val shape = RoundedCornerShape(N4TokensGen.RadiusPill)
    val anyHeld = leftHeld || rightHeld
    val insetSides = if (onLeftEdge) WindowInsetsSides.Start else WindowInsetsSides.End

    Column(
        modifier = modifier
            .windowInsetsPadding(WindowInsets.safeDrawing.only(insetSides))
            .padding(horizontal = 10.dp)
            .clip(shape)
            .background(n4.stageSurface.copy(alpha = 0.94f), shape)
            .border(1.dp, if (anyHeld) n4.stageAccent else n4.stageBorder, shape)
            .padding(horizontal = 5.dp, vertical = 6.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(5.dp),
    ) {
        N4EdgeMouseHoldKey(
            shortLabel = stringResource(R.string.edge_mouse_hold_left_short),
            subLabel = stringResource(R.string.edge_mouse_hold_tag),
            held = leftHeld,
            description = leftDesc,
            stateDesc = if (leftHeld) pressedState else idleState,
            onPressChanged = { pressed ->
                if (pressed && latestHaptic) {
                    haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                }
                latestOnLeft(pressed)
            },
        )
        HorizontalDivider(
            modifier = Modifier.width(24.dp),
            thickness = 1.dp,
            color = n4.stageBorder,
        )
        N4EdgeMouseHoldKey(
            shortLabel = stringResource(R.string.edge_mouse_hold_right_short),
            subLabel = stringResource(R.string.edge_mouse_hold_tag),
            held = rightHeld,
            description = rightDesc,
            stateDesc = if (rightHeld) pressedState else idleState,
            onPressChanged = { pressed ->
                if (pressed && latestHaptic) {
                    haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                }
                latestOnRight(pressed)
            },
        )
    }
}

@Composable
private fun N4EdgeMouseHoldKey(
    shortLabel: String,
    subLabel: String,
    held: Boolean,
    description: String,
    stateDesc: String,
    onPressChanged: (Boolean) -> Unit,
) {
    val n4 = LocalN4Palette.current
    val latestCallback by rememberUpdatedState(onPressChanged)
    val keyShape = RoundedCornerShape(N4TokensGen.RadiusLg)
    val fg = if (held) n4.stageAccentText else n4.stageText
    val subFg = if (held) n4.stageAccentText.copy(alpha = 0.88f) else n4.stageMuted

    Box(
        modifier = Modifier
            .size(width = 40.dp, height = 52.dp)
            .clip(keyShape)
            .background(if (held) n4.stageAccent else n4.stageRaised, keyShape)
            .border(1.dp, if (held) n4.stageAccent else n4.stageBorder, keyShape)
            .pointerInput(Unit) {
                awaitEachGesture {
                    val down = awaitFirstDown(requireUnconsumed = false)
                    down.consume()
                    latestCallback(true)
                    try {
                        waitForUpOrCancellation()
                    } finally {
                        latestCallback(false)
                    }
                }
            }
            .semantics {
                contentDescription = description
                stateDescription = stateDesc
            },
        contentAlignment = Alignment.Center,
    ) {
        Column(
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.spacedBy(1.dp),
        ) {
            Box(
                modifier = Modifier
                    .size(5.dp)
                    .clip(CircleShape)
                    .background(if (held) n4.stageAccentText else n4.stageAccent.copy(alpha = 0.72f)),
            )
            Text(
                text = subLabel,
                color = subFg,
                fontSize = N4TokensGen.TextXs,
                textAlign = TextAlign.Center,
                maxLines = 1,
            )
            Text(
                text = shortLabel,
                color = fg,
                fontSize = N4TokensGen.TextXs,
                fontWeight = FontWeight.SemiBold,
                textAlign = TextAlign.Center,
                maxLines = 1,
            )
        }
    }
}
