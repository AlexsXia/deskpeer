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
import top.syngnat.deskpeer.core.session.MultiTouchTracker
import top.syngnat.deskpeer.core.session.NormalizedPoint
import top.syngnat.deskpeer.core.session.RawPointerSample
import top.syngnat.deskpeer.core.session.RemoteViewport
import top.syngnat.deskpeer.core.session.SessionEngine
import top.syngnat.deskpeer.core.session.ThreeFingerAction
import top.syngnat.deskpeer.core.session.TouchGestureMath
import top.syngnat.deskpeer.core.session.TwoFingerIntent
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
    leftDragLocked: Boolean = false,
    onReleaseDragLock: () -> Unit = {},
    onToggleControls: () -> Unit = {},
    onOpenKeyboard: () -> Unit = {},
    multiTouchEnabled: Boolean = false,
    modifier: Modifier = Modifier,
) {
    val haptic = LocalHapticFeedback.current
    val currentTrackpad by rememberUpdatedState(trackpad)
    val currentMultiTouch by rememberUpdatedState(multiTouchEnabled)
    val currentSensitivity by rememberUpdatedState(sensitivity.coerceIn(0.5f, 2.5f))
    val currentHaptic by rememberUpdatedState(hapticEnabled)
    val currentRemoteWidth by rememberUpdatedState(remoteWidth)
    val currentRemoteHeight by rememberUpdatedState(remoteHeight)
    val currentZoomScale by rememberUpdatedState(zoomScale)
    val currentPanOffset by rememberUpdatedState(panOffset)
    val currentOnTransformChange by rememberUpdatedState(onTransformChange)
    val currentOnCursorChange by rememberUpdatedState(onCursorChange)
    val currentLeftDragLocked by rememberUpdatedState(leftDragLocked)
    val currentOnReleaseDragLock by rememberUpdatedState(onReleaseDragLock)
    val currentOnToggleControls by rememberUpdatedState(onToggleControls)
    val currentOnOpenKeyboard by rememberUpdatedState(onOpenKeyboard)

    Box(
        modifier = modifier.pointerInput(engine) {
            var lastTapUptimeMs = 0L
            var lastTapPos = Offset.Zero
            awaitEachGesture {
                val down = awaitFirstDown(requireUnconsumed = false)
                val start = down.position
                val wheelStepPx = 8.dp.toPx()
                val scrollSlopPx = 12.dp.toPx()
                val pinchSlopPx = 18.dp.toPx()
                val threeFingerThresholdPx = 40.dp.toPx()
                val doubleTapRadiusPx = 48.dp.toPx()
                val edgeMarginPx = 36.dp.toPx()
                val doubleTapCandidate =
                    (down.uptimeMillis - lastTapUptimeMs) in 0L..320L &&
                        (start - lastTapPos).getDistance() <= doubleTapRadiusPx

                var last = start
                var total = Offset.Zero
                var maxPointers = 1
                var moved = false
                var longPressTriggered = false
                var directButtonDown = false
                var dragPending = doubleTapCandidate
                var trackpadDragging = false

                // Track live transform inside a gesture so rapid 120Hz events do not wait for recomposition.
                var liveZoom = currentZoomScale
                var livePan = currentPanOffset

                var twoFingerOriginCentroid: Offset? = null
                var twoFingerOriginSpan: Float? = null
                var previousCentroid: Offset? = null
                var previousSpan: Float? = null
                var twoFingerIntent = TwoFingerIntent.UNDECIDED
                var wheelAccumX = 0f
                var wheelAccumY = 0f

                var threeFingerOriginCentroid: Offset? = null
                var threeFingerActionFired = false

                var lastUptime = down.uptimeMillis

                fun normalize(position: Offset): NormalizedPoint? {
                    val scale = max(1f, liveZoom)
                    val center = Offset(size.width / 2f, size.height / 2f)
                    val unzoomed = (position - center - livePan) / scale + center
                    return RemoteViewport.mapLocalToRemote(
                        localX = unzoomed.x,
                        localY = unzoomed.y,
                        viewWidth = size.width.toFloat(),
                        viewHeight = size.height.toFloat(),
                        remoteWidth = currentRemoteWidth,
                        remoteHeight = currentRemoteHeight,
                    )
                }

                if (currentMultiTouch && !currentTrackpad && liveZoom <= TouchGestureMath.ZOOM_SNAP_THRESHOLD) {
                    val tracker = MultiTouchTracker()
                    fun toSample(ch: androidx.compose.ui.input.pointer.PointerInputChange): RawPointerSample? =
                        normalize(ch.position)?.let { pt ->
                            RawPointerSample(
                                pointerId = ch.id.value,
                                pressed = ch.pressed,
                                previousPressed = ch.previousPressed,
                                x = pt.x,
                                y = pt.y,
                                pressure = ch.pressure.toDouble().coerceIn(0.0, 1.0),
                            )
                        }
                    toSample(down)?.let { sample ->
                        tracker.onInitialDown(sample).forEach { frame ->
                            engine.sendTouch(frame.action, frame.pointers)
                            frame.pointers.firstOrNull()?.let { currentOnCursorChange(it.x.toFloat(), it.y.toFloat()) }
                        }
                    }
                    down.consume()
                    try {
                        while (true) {
                            val ev = awaitPointerEvent()
                            val samples = ev.changes.mapNotNull(::toSample)
                            val (frames, finished) = tracker.onEvent(samples)
                            frames.forEach { frame ->
                                engine.sendTouch(frame.action, frame.pointers)
                                if (frame.action == "down" || frame.action == "move") {
                                    frame.pointers.firstOrNull()?.let { currentOnCursorChange(it.x.toFloat(), it.y.toFloat()) }
                                }
                            }
                            ev.changes.forEach { it.consume() }
                            if (finished) break
                        }
                    } catch (cancel: kotlinx.coroutines.CancellationException) {
                        tracker.cancelAll()?.let { engine.sendTouch(it.action, it.pointers) }
                        throw cancel
                    }
                    return@awaitEachGesture
                }

                fun releaseHeldButtons() {
                    if (directButtonDown) {
                        engine.mouseUp()
                        directButtonDown = false
                    }
                    if (trackpadDragging) {
                        engine.mouseUp()
                        trackpadDragging = false
                    }
                }

                try {
                    while (true) {
                        val awaitLongPress = !currentTrackpad &&
                            !moved &&
                            maxPointers == 1 &&
                            !longPressTriggered &&
                            !doubleTapCandidate
                        val event = if (awaitLongPress) {
                            val remaining = 420L - (SystemClock.uptimeMillis() - down.uptimeMillis)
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

                        if (maxPointers >= 3) {
                            dragPending = false
                            releaseHeldButtons()
                            previousCentroid = null
                            previousSpan = null
                            twoFingerOriginCentroid = null
                            twoFingerOriginSpan = null
                            if (active.size >= 3) {
                                var sumX = 0f
                                var sumY = 0f
                                active.forEach {
                                    sumX += it.position.x
                                    sumY += it.position.y
                                }
                                val centroid = Offset(sumX / active.size, sumY / active.size)
                                val origin = threeFingerOriginCentroid
                                if (origin == null) {
                                    threeFingerOriginCentroid = centroid
                                } else if (!threeFingerActionFired) {
                                    val delta = centroid - origin
                                    if (delta.getDistance() > viewConfiguration.touchSlop) {
                                        moved = true
                                    }
                                    when (TouchGestureMath.classifyThreeFingerSwipe(delta.x, delta.y, threeFingerThresholdPx)) {
                                        ThreeFingerAction.SWIPE_DOWN_HUD -> {
                                            threeFingerActionFired = true
                                            moved = true
                                            if (currentHaptic) haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                                            currentOnToggleControls()
                                        }
                                        ThreeFingerAction.SWIPE_UP_KEYBOARD -> {
                                            threeFingerActionFired = true
                                            moved = true
                                            if (currentHaptic) haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                                            currentOnOpenKeyboard()
                                        }
                                        ThreeFingerAction.NONE -> Unit
                                    }
                                }
                            }
                            event.changes.forEach { it.consume() }
                            continue
                        }

                        if (maxPointers == 2) {
                            dragPending = false
                            releaseHeldButtons()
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
                                val originC = twoFingerOriginCentroid
                                val originS = twoFingerOriginSpan
                                val prevC = previousCentroid
                                val prevS = previousSpan
                                if (originC == null || originS == null || prevC == null || prevS == null) {
                                    twoFingerOriginCentroid = centroid
                                    twoFingerOriginSpan = span
                                    previousCentroid = centroid
                                    previousSpan = span
                                } else {
                                    val totalCentroidDist = (centroid - originC).getDistance()
                                    val totalSpanDelta = span - originS
                                    if (totalCentroidDist > viewConfiguration.touchSlop) {
                                        moved = true
                                    }
                                    if (twoFingerIntent == TwoFingerIntent.UNDECIDED) {
                                        twoFingerIntent = TouchGestureMath.classifyTwoFingerIntent(
                                            centroidDistPx = totalCentroidDist,
                                            spanDeltaPx = totalSpanDelta,
                                            scrollSlopPx = scrollSlopPx,
                                            pinchSlopPx = pinchSlopPx,
                                        )
                                    }
                                    val deltaPan = centroid - prevC
                                    when (twoFingerIntent) {
                                        TwoFingerIntent.ZOOM -> {
                                            val factor = if (prevS > 16f && span > 16f) span / prevS else 1f
                                            val next = TouchGestureMath.computeZoomPan(
                                                oldZoom = liveZoom,
                                                oldPanX = livePan.x,
                                                oldPanY = livePan.y,
                                                scaleFactor = factor,
                                                centroidDeltaX = deltaPan.x,
                                                centroidDeltaY = deltaPan.y,
                                                focalX = prevC.x,
                                                focalY = prevC.y,
                                                viewWidth = size.width.toFloat(),
                                                viewHeight = size.height.toFloat(),
                                            )
                                            liveZoom = next.zoomScale
                                            livePan = Offset(next.panX, next.panY)
                                            currentOnTransformChange(liveZoom, livePan)
                                            moved = true
                                        }
                                        TwoFingerIntent.SCROLL -> {
                                            wheelAccumX += deltaPan.x
                                            wheelAccumY += deltaPan.y
                                            val step = TouchGestureMath.naturalWheelSteps(
                                                accumX = wheelAccumX,
                                                accumY = wheelAccumY,
                                                stepPx = wheelStepPx,
                                                deltaPerStep = 60,
                                            )
                                            wheelAccumX = step.remainderX
                                            wheelAccumY = step.remainderY
                                            if (step.deltaY != 0 || step.deltaX != 0) {
                                                moved = true
                                                if (currentTrackpad) {
                                                    engine.wheel(step.deltaY, step.deltaX)
                                                } else {
                                                    normalize(centroid)?.let { pt ->
                                                        engine.wheelAt(pt.x, pt.y, step.deltaY, step.deltaX)
                                                        currentOnCursorChange(pt.x.toFloat(), pt.y.toFloat())
                                                    } ?: engine.wheel(step.deltaY, step.deltaX)
                                                }
                                            }
                                        }
                                        TwoFingerIntent.UNDECIDED -> Unit
                                    }
                                    previousCentroid = centroid
                                    previousSpan = span
                                }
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
                                if (dragPending && !trackpadDragging && !currentLeftDragLocked) {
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
                                if (liveZoom > TouchGestureMath.ZOOM_SNAP_THRESHOLD && size.width > 0 && size.height > 0) {
                                    val rect = RemoteViewport.fitRect(
                                        size.width.toFloat(),
                                        size.height.toFloat(),
                                        currentRemoteWidth,
                                        currentRemoteHeight,
                                    )
                                    if (rect.width > 0f && rect.height > 0f) {
                                        val cx = size.width / 2f
                                        val cy = size.height / 2f
                                        val unzoomedX = rect.left + nx.toFloat() * rect.width
                                        val unzoomedY = rect.top + ny.toFloat() * rect.height
                                        val screenX = cx + livePan.x + (unzoomedX - cx) * liveZoom
                                        val screenY = cy + livePan.y + (unzoomedY - cy) * liveZoom
                                        var adjustX = 0f
                                        var adjustY = 0f
                                        if (screenX < edgeMarginPx) adjustX = edgeMarginPx - screenX
                                        else if (screenX > size.width - edgeMarginPx) adjustX = (size.width - edgeMarginPx) - screenX
                                        if (screenY < edgeMarginPx) adjustY = edgeMarginPx - screenY
                                        else if (screenY > size.height - edgeMarginPx) adjustY = (size.height - edgeMarginPx) - screenY
                                        if (adjustX != 0f || adjustY != 0f) {
                                            val (clampedX, clampedY) = TouchGestureMath.clampViewportPan(
                                                zoom = liveZoom,
                                                panX = livePan.x + adjustX,
                                                panY = livePan.y + adjustY,
                                                viewWidth = size.width.toFloat(),
                                                viewHeight = size.height.toFloat(),
                                            )
                                            livePan = Offset(clampedX, clampedY)
                                            currentOnTransformChange(liveZoom, livePan)
                                        }
                                    }
                                }
                            }
                        } else if (moved) {
                            val zoomPanActive = liveZoom > TouchGestureMath.ZOOM_SNAP_THRESHOLD && !doubleTapCandidate
                            if (zoomPanActive) {
                                val (clampedX, clampedY) = TouchGestureMath.clampViewportPan(
                                    zoom = liveZoom,
                                    panX = livePan.x + delta.x,
                                    panY = livePan.y + delta.y,
                                    viewWidth = size.width.toFloat(),
                                    viewHeight = size.height.toFloat(),
                                )
                                livePan = Offset(clampedX, clampedY)
                                currentOnTransformChange(liveZoom, livePan)
                            } else {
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
                        }
                        change.consume()
                    }
                } finally {
                    releaseHeldButtons()
                }

                val duration = lastUptime - down.uptimeMillis
                if (!longPressTriggered && !threeFingerActionFired) {
                    if (maxPointers == 1 && !moved) {
                        if (currentTrackpad) {
                            if (currentLeftDragLocked) {
                                currentOnReleaseDragLock()
                            } else {
                                engine.clickLast()
                            }
                        } else {
                            normalize(start)?.let {
                                engine.clickAt(it.x, it.y)
                                currentOnCursorChange(it.x.toFloat(), it.y.toFloat())
                            }
                        }
                        lastTapUptimeMs = lastUptime
                        lastTapPos = start
                    } else if (maxPointers == 2 && twoFingerIntent == TwoFingerIntent.UNDECIDED && !moved && duration < 350) {
                        if (currentHaptic) haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                        if (currentTrackpad) {
                            engine.clickLast("right")
                        } else {
                            normalize(twoFingerOriginCentroid ?: start)?.let {
                                engine.clickAt(it.x, it.y, "right")
                                currentOnCursorChange(it.x.toFloat(), it.y.toFloat())
                            }
                        }
                    } else if (maxPointers >= 3 && !moved && duration < 350) {
                        if (currentHaptic) haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                        currentOnToggleControls()
                    }
                }
            }
        },
    )
}
