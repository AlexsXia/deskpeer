package top.syngnat.deskpeer.host.rootless

import top.syngnat.deskpeer.core.model.InputEvent
import top.syngnat.deskpeer.core.model.Wire
import kotlin.math.abs
import kotlin.math.hypot

/**
 * Pure-Kotlin gesture command produced from remote desktop mouse events so
 * [DeskPeerAccessibilityService] can execute taps, long-presses, continuous drags,
 * scroll swipes, and right-click-back actions without requiring privileged injection.
 */
sealed interface TranslatedGesture {
    data class Tap(val x: Float, val y: Float, val durationMs: Long = DEFAULT_TAP_MS) : TranslatedGesture
    data class LongPress(val x: Float, val y: Float, val durationMs: Long = DEFAULT_LONG_PRESS_DURATION_MS) : TranslatedGesture
    data class Swipe(
        val startX: Float,
        val startY: Float,
        val endX: Float,
        val endY: Float,
        val durationMs: Long = DEFAULT_SWIPE_MS,
    ) : TranslatedGesture

    data class DragStart(val x: Float, val y: Float, val durationMs: Long = DEFAULT_DRAG_SEGMENT_MS) : TranslatedGesture
    data class DragMove(
        val fromX: Float,
        val fromY: Float,
        val toX: Float,
        val toY: Float,
        val durationMs: Long = DEFAULT_DRAG_SEGMENT_MS,
    ) : TranslatedGesture

    data class DragEnd(
        val fromX: Float,
        val fromY: Float,
        val toX: Float,
        val toY: Float,
        val durationMs: Long = DEFAULT_DRAG_SEGMENT_MS,
    ) : TranslatedGesture

    data class SystemAction(val action: String) : TranslatedGesture

    companion object {
        const val DEFAULT_TAP_MS = 50L
        const val DEFAULT_LONG_PRESS_DURATION_MS = 550L
        const val DEFAULT_SWIPE_MS = 160L
        const val DEFAULT_DRAG_SEGMENT_MS = 45L
    }
}

/**
 * Stateful translator converting normalized DeskPeer `mouse` [InputEvent]s (`down`/`move`/`up`/`wheel`)
 * into Accessibility gesture commands. Pure Kotlin for deterministic JVM unit tests.
 */
class MouseGestureTranslator(
    private val rightClickBackProvider: () -> Boolean = { true },
    private val nowMsProvider: () -> Long = { System.currentTimeMillis() },
) {
    private var leftPressed = false
    private var dragging = false
    private var downX = 0f
    private var downY = 0f
    private var lastX = 0f
    private var lastY = 0f
    private var downAtMs = 0L

    fun onMouseEvent(event: InputEvent, screenW: Int, screenH: Int): List<TranslatedGesture> {
        if (!event.type.equals("mouse", ignoreCase = true)) return emptyList()
        val width = screenW.coerceAtLeast(2)
        val height = screenH.coerceAtLeast(2)
        val px = toScreenCoord(event.x, width)
        val py = toScreenCoord(event.y, height)
        val action = event.action?.trim()?.lowercase().orEmpty()
        val button = event.button?.trim()?.lowercase().orEmpty()

        return when (action) {
            "down" -> handleDown(button, px, py)
            "move" -> handleMove(px, py)
            "up" -> handleUp(button, px, py)
            "wheel" -> handleWheel(event, width, height)
            else -> emptyList()
        }
    }

    fun reset() {
        leftPressed = false
        dragging = false
        downX = 0f
        downY = 0f
        lastX = 0f
        lastY = 0f
        downAtMs = 0L
    }

    private fun handleDown(button: String, x: Float, y: Float): List<TranslatedGesture> {
        return when (button) {
            "right" -> if (rightClickBackProvider()) {
                listOf(TranslatedGesture.SystemAction(Wire.SYSTEM_ACTION_NAV_BACK))
            } else {
                emptyList()
            }
            "middle" -> listOf(TranslatedGesture.SystemAction(Wire.SYSTEM_ACTION_NAV_HOME))
            "", "left" -> {
                leftPressed = true
                dragging = false
                downX = x
                downY = y
                lastX = x
                lastY = y
                downAtMs = nowMsProvider()
                emptyList()
            }
            else -> emptyList()
        }
    }

    private fun handleMove(x: Float, y: Float): List<TranslatedGesture> {
        if (!leftPressed) return emptyList()
        if (!dragging) {
            val dist = hypot((x - downX).toDouble(), (y - downY).toDouble())
            if (dist < DRAG_SLOP_PX) return emptyList()
            dragging = true
            lastX = x
            lastY = y
            return listOf(
                TranslatedGesture.DragStart(downX, downY),
                TranslatedGesture.DragMove(downX, downY, x, y),
            )
        }
        val step = hypot((x - lastX).toDouble(), (y - lastY).toDouble())
        if (step < MIN_DRAG_STEP_PX) return emptyList()
        val prevX = lastX
        val prevY = lastY
        lastX = x
        lastY = y
        return listOf(TranslatedGesture.DragMove(prevX, prevY, x, y))
    }

    private fun handleUp(button: String, x: Float, y: Float): List<TranslatedGesture> {
        if (button.isNotEmpty() && button != "left") return emptyList()
        if (!leftPressed) return emptyList()
        val wasDragging = dragging
        val prevX = lastX
        val prevY = lastY
        val heldMs = (nowMsProvider() - downAtMs).coerceAtLeast(0L)
        reset()
        if (wasDragging) {
            return listOf(TranslatedGesture.DragEnd(prevX, prevY, x, y))
        }
        return if (heldMs >= LONG_PRESS_THRESHOLD_MS) {
            listOf(TranslatedGesture.LongPress(x, y))
        } else {
            listOf(TranslatedGesture.Tap(x, y))
        }
    }

    private fun handleWheel(event: InputEvent, screenW: Int, screenH: Int): List<TranslatedGesture> {
        val dyRaw = event.delta ?: 0
        val dxRaw = event.deltaX ?: 0
        if (dyRaw == 0 && dxRaw == 0) return emptyList()

        val marginX = minOf(EDGE_MARGIN_PX, screenW / 6f)
        val marginY = minOf(EDGE_MARGIN_PX, screenH / 6f)
        val cx = (if (event.x != null) toScreenCoord(event.x, screenW) else screenW * 0.5f)
            .coerceIn(marginX, (screenW - marginX).coerceAtLeast(marginX))
        val cy = (if (event.y != null) toScreenCoord(event.y, screenH) else screenH * 0.5f)
            .coerceIn(marginY, (screenH - marginY).coerceAtLeast(marginY))

        val stepY = (screenH * WHEEL_SWIPE_FRACTION).coerceIn(48f, 360f)
        val stepX = (screenW * WHEEL_SWIPE_FRACTION).coerceIn(48f, 320f)
        val vertMag = (abs(dyRaw).coerceAtMost(3) / 1f).coerceIn(1f, 2f)
        val horizMag = (abs(dxRaw).coerceAtMost(3) / 1f).coerceIn(1f, 2f)

        val deltaY = when {
            dyRaw > 0 -> stepY * vertMag
            dyRaw < 0 -> -stepY * vertMag
            else -> 0f
        }
        val deltaX = when {
            dxRaw > 0 -> -stepX * horizMag
            dxRaw < 0 -> stepX * horizMag
            else -> 0f
        }
        val halfDx = deltaX * 0.5f
        val halfDy = deltaY * 0.5f
        val startX = (cx - halfDx).coerceIn(marginX, (screenW - marginX).coerceAtLeast(marginX))
        val startY = (cy - halfDy).coerceIn(marginY, (screenH - marginY).coerceAtLeast(marginY))
        val endX = (cx + halfDx).coerceIn(marginX, (screenW - marginX).coerceAtLeast(marginX))
        val endY = (cy + halfDy).coerceIn(marginY, (screenH - marginY).coerceAtLeast(marginY))
        if (hypot((endX - startX).toDouble(), (endY - startY).toDouble()) < 4.0) return emptyList()
        return listOf(TranslatedGesture.Swipe(startX, startY, endX, endY))
    }

    private fun toScreenCoord(normalized: Double?, dim: Int): Float {
        val raw = normalized?.takeIf { it.isFinite() } ?: 0.5
        val clamped = raw.coerceIn(0.0, 1.0)
        return (clamped * (dim - 1).coerceAtLeast(1)).toFloat()
    }

    companion object {
        const val DRAG_SLOP_PX = 14.0
        const val MIN_DRAG_STEP_PX = 6.0
        const val LONG_PRESS_THRESHOLD_MS = 450L
        const val WHEEL_SWIPE_FRACTION = 0.22f
        const val EDGE_MARGIN_PX = 16f
    }
}
