package top.syngnat.deskpeer.ui.components

import android.os.SystemClock
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.layout.Box
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.unit.dp
import top.syngnat.deskpeer.core.session.NormalizedPoint
import top.syngnat.deskpeer.core.session.RemoteViewport
import top.syngnat.deskpeer.core.session.SessionEngine
import kotlin.math.abs
import kotlin.math.max

@Composable
fun RemoteGestureLayer(
    engine: SessionEngine,
    trackpad: Boolean,
    remoteWidth: Int,
    remoteHeight: Int,
    sensitivity: Float = 1.0f,
    hapticEnabled: Boolean = true,
    zoomScale: Float = 1f,
    panOffset: Offset = Offset.Zero,
    onTransformChange: (Float, Offset) -> Unit = { _, _ -> },
    onCursorChange: (Float, Float) -> Unit = { _, _ -> },
    modifier: Modifier = Modifier,
) {
    val haptic = LocalHapticFeedback.current
    val currentTrackpad by rememberUpdatedState(trackpad)
    val currentSensitivity by rememberUpdatedState(sensitivity.coerceIn(0.5f, 2.5f))
    val currentHaptic by rememberUpdatedState(hapticEnabled)
    val currentRemoteWidth by rememberUpdatedState(remoteWidth)
    val currentRemoteHeight by rememberUpdatedState(remoteHeight)
    val currentZoomScale by rememberUpdatedState(zoomScale)
    val currentPanOffset by rememberUpdatedState(panOffset)
    val currentOnTransformChange by rememberUpdatedState(onTransformChange)
    val currentOnCursorChange by rememberUpdatedState(onCursorChange)

    Box(
        modifier = modifier.pointerInput(engine) {
            var lastTapUptimeMs = 0L
            var lastTapPos = Offset.Zero
            awaitEachGesture {
                val down = awaitFirstDown(requireUnconsumed = false)
                val start = down.position
                val wheelStepPx = 12.dp.toPx()
                val doubleTapRadiusPx = 48.dp.toPx()
                val pinchSlopPx = 4.dp.toPx()
                val doubleTapCandidate = currentTrackpad &&
                    (down.uptimeMillis - lastTapUptimeMs) in 0L..300L &&
                    (start - lastTapPos).getDistance() <= doubleTapRadiusPx
                var last = start
                var total = Offset.Zero
                var maxPointers = 1
                var moved = false
                var longPressTriggered = false
                var directButtonDown = false
                var trackpadDragPending = doubleTapCandidate
                var trackpadDragging = false
                var previousCentroid: Offset? = null
                var previousSpan: Float? = null
                var pinching = false
                var wheelAccumX = 0f
                var wheelAccumY = 0f
                var multiTravel = 0f
                var lastUptime = down.uptimeMillis

                fun normalize(position: Offset): NormalizedPoint? {
                    val scale = max(1f, currentZoomScale)
                    val center = Offset(size.width / 2f, size.height / 2f)
                    val unzoomed = (position - center - currentPanOffset) / scale + center
                    return RemoteViewport.mapLocalToRemote(
                        localX = unzoomed.x,
                        localY = unzoomed.y,
                        viewWidth = size.width.toFloat(),
                        viewHeight = size.height.toFloat(),
                        remoteWidth = currentRemoteWidth,
                        remoteHeight = currentRemoteHeight,
                    )
                }

                try {
                    while (true) {
                        val event = if (!currentTrackpad && !moved && maxPointers == 1 && !longPressTriggered) {
                            val remaining = 450L - (SystemClock.uptimeMillis() - down.uptimeMillis)
                            if (remaining <= 0L) {
                                longPressTriggered = true
                                if (currentHaptic) haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                                normalize(start)?.let {
                                    engine.clickAt(it.x, it.y, "right")
                                    currentOnCursorChange(it.x.toFloat(), it.y.toFloat())
                                }
                                continue
                            }
                            withTimeoutOrNull(remaining) { awaitPointerEvent() }
                        } else {
                            awaitPointerEvent()
                        }
                        if (event == null) {
                            longPressTriggered = true
                            if (currentHaptic) haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                            normalize(start)?.let {
                                engine.clickAt(it.x, it.y, "right")
                                currentOnCursorChange(it.x.toFloat(), it.y.toFloat())
                            }
                            continue
                        }

                        val active = event.changes.filter { it.pressed }
                        if (active.isEmpty()) break
                        maxPointers = max(maxPointers, active.size)
                        lastUptime = event.changes.maxOfOrNull { it.uptimeMillis } ?: lastUptime

                        if (maxPointers >= 2) {
                            trackpadDragPending = false
                            if (directButtonDown) {
                                engine.mouseUp()
                                directButtonDown = false
                            }
                            if (trackpadDragging) {
                                engine.mouseUp()
                                trackpadDragging = false
                            }
                            if (active.size >= 2) {
                                var sumX = 0f
                                var sumY = 0f
                                active.forEach {
                                    sumX += it.position.x
                                    sumY += it.position.y
                                }
                                val centroid = Offset(sumX / active.size, sumY / active.size)
                                var spanSum = 0f
                                active.forEach {
                                    spanSum += (it.position - centroid).getDistance()
                                }
                                val span = spanSum / active.size
                                val prevC = previousCentroid
                                val prevS = previousSpan
                                if (prevC != null && prevS != null) {
                                    val deltaPan = centroid - prevC
                                    multiTravel += deltaPan.getDistance()
                                    if (multiTravel > viewConfiguration.touchSlop) {
                                        moved = true
                                    }
                                    val spanDelta = span - prevS
                                    if (!pinching && span > 20f && prevS > 20f && abs(spanDelta) > pinchSlopPx) {
                                        pinching = true
                                    }
                                    if (pinching || currentZoomScale > 1.05f) {
                                        val oldZoom = max(1f, currentZoomScale)
                                        val factor = if (pinching && prevS > 20f && span > 20f) span / prevS else 1f
                                        val nextZoom = (oldZoom * factor).coerceIn(1f, 4f)
                                        val center = Offset(size.width / 2f, size.height / 2f)
                                        val zoomRatio = nextZoom / oldZoom
                                        val rawPan = deltaPan + (prevC - center) * (1f - zoomRatio) + currentPanOffset * zoomRatio
                                        val maxPanX = ((nextZoom - 1f) * size.width) / 2f
                                        val maxPanY = ((nextZoom - 1f) * size.height) / 2f
                                        if (nextZoom <= 1.01f) {
                                            currentOnTransformChange(1f, Offset.Zero)
                                        } else {
                                            currentOnTransformChange(
                                                nextZoom,
                                                Offset(
                                                    rawPan.x.coerceIn(-maxPanX, maxPanX),
                                                    rawPan.y.coerceIn(-maxPanY, maxPanY),
                                                ),
                                            )
                                        }
                                        moved = true
                                    } else {
                                        wheelAccumX += deltaPan.x
                                        wheelAccumY += deltaPan.y
                                        var stepsY = 0
                                        var stepsX = 0
                                        while (abs(wheelAccumY) >= wheelStepPx) {
                                            val sign = if (wheelAccumY > 0f) -1 else 1
                                            stepsY += sign * 120
                                            wheelAccumY -= (if (wheelAccumY > 0f) wheelStepPx else -wheelStepPx)
                                        }
                                        while (abs(wheelAccumX) >= wheelStepPx) {
                                            val sign = if (wheelAccumX > 0f) 1 else -1
                                            stepsX += sign * 120
                                            wheelAccumX -= (if (wheelAccumX > 0f) wheelStepPx else -wheelStepPx)
                                        }
                                        if (stepsY != 0 || stepsX != 0) {
                                            moved = true
                                            engine.wheel(stepsY, stepsX)
                                        }
                                    }
                                }
                                previousCentroid = centroid
                                previousSpan = span
                            } else {
                                previousCentroid = null
                                previousSpan = null
                            }
                            event.changes.forEach { it.consume() }
                            continue
                        }

                        previousCentroid = null
                        previousSpan = null
                        if (longPressTriggered) {
                            event.changes.forEach { it.consume() }
                            continue
                        }
                        val change = event.changes.firstOrNull { it.id == down.id } ?: active.first()
                        val delta = change.position - last
                        last = change.position
                        total += delta
                        if (total.getDistance() > viewConfiguration.touchSlop) moved = true

                        if (currentTrackpad) {
                            if (moved) {
                                if (trackpadDragPending && !trackpadDragging) {
                                    engine.mouseDown("left")
                                    trackpadDragging = true
                                }
                                engine.movePointerRelative(
                                    dx = delta.x * currentSensitivity,
                                    dy = delta.y * currentSensitivity,
                                    viewWidth = size.width.toFloat(),
                                    viewHeight = size.height.toFloat(),
                                )
                                val (nx, ny) = engine.currentPointer()
                                currentOnCursorChange(nx.toFloat(), ny.toFloat())
                            }
                        } else if (moved) {
                            if (!directButtonDown) {
                                val mappedStart = normalize(start)
                                if (mappedStart != null) {
                                    engine.movePointerAbsolute(mappedStart.x, mappedStart.y)
                                    engine.mouseDown()
                                    directButtonDown = true
                                    currentOnCursorChange(mappedStart.x.toFloat(), mappedStart.y.toFloat())
                                }
                            }
                            if (directButtonDown) {
                                normalize(change.position)?.let {
                                    engine.movePointerAbsolute(it.x, it.y)
                                    currentOnCursorChange(it.x.toFloat(), it.y.toFloat())
                                }
                            }
                        }
                        change.consume()
                    }
                } finally {
                    if (directButtonDown || trackpadDragging) {
                        engine.mouseUp()
                        directButtonDown = false
                        trackpadDragging = false
                    }
                }

                val duration = lastUptime - down.uptimeMillis
                if (!longPressTriggered) {
                    if (maxPointers == 1 && !moved) {
                        if (currentTrackpad) {
                            engine.clickLast()
                            lastTapUptimeMs = lastUptime
                            lastTapPos = start
                        } else {
                            normalize(start)?.let {
                                engine.clickAt(it.x, it.y)
                                currentOnCursorChange(it.x.toFloat(), it.y.toFloat())
                            }
                        }
                    } else if (maxPointers >= 2 && !moved && duration < 450) {
                        if (currentTrackpad) {
                            engine.clickLast("right")
                        } else {
                            normalize(start)?.let {
                                engine.clickAt(it.x, it.y, "right")
                                currentOnCursorChange(it.x.toFloat(), it.y.toFloat())
                            }
                        }
                    }
                }
            }
        },
    )
}
