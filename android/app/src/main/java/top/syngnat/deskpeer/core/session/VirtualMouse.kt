package top.syngnat.deskpeer.core.session

import kotlin.math.roundToInt

enum class PointerControlMode {
    DIRECT_TOUCH,
    VIRTUAL_MOUSE,
    ;

    val isVirtualMouse: Boolean
        get() = this == VIRTUAL_MOUSE

    fun toggled(): PointerControlMode = when (this) {
        DIRECT_TOUCH -> VIRTUAL_MOUSE
        VIRTUAL_MOUSE -> DIRECT_TOUCH
    }

    companion object {
        val DEFAULT: PointerControlMode = DIRECT_TOUCH
    }
}

data class VirtualMousePadOffset(
    val xPx: Float,
    val yPx: Float,
)

data class CursorScreenPoint(
    val xPx: Float,
    val yPx: Float,
)

data class NormalizedPointerDelta(
    val dx: Double,
    val dy: Double,
)

/**
 * Pure geometry helpers for the virtual mouse cursor projection and draggable
 * virtual mouse button pad clamping across portrait and landscape viewports.
 */
object VirtualMouseMath {
    fun clampPadOffset(
        xPx: Float,
        yPx: Float,
        containerWidthPx: Float,
        containerHeightPx: Float,
        padWidthPx: Float,
        padHeightPx: Float,
        insetLeftPx: Float,
        insetTopPx: Float,
        insetRightPx: Float,
        insetBottomPx: Float,
        marginPx: Float,
    ): VirtualMousePadOffset {
        val minX = insetLeftPx + marginPx
        val maxX = maxOf(minX, containerWidthPx - insetRightPx - marginPx - padWidthPx)
        val minY = insetTopPx + marginPx
        val maxY = maxOf(minY, containerHeightPx - insetBottomPx - marginPx - padHeightPx)
        return VirtualMousePadOffset(
            xPx = xPx.coerceIn(minX, maxX),
            yPx = yPx.coerceIn(minY, maxY),
        )
    }

    fun defaultPadOffset(
        containerWidthPx: Float,
        containerHeightPx: Float,
        padWidthPx: Float,
        padHeightPx: Float,
        insetLeftPx: Float,
        insetTopPx: Float,
        insetRightPx: Float,
        insetBottomPx: Float,
        marginPx: Float,
        bottomClearancePx: Float = 0f,
    ): VirtualMousePadOffset {
        val desiredX = insetLeftPx + marginPx
        val desiredY = containerHeightPx - insetBottomPx - marginPx - bottomClearancePx - padHeightPx
        return clampPadOffset(
            xPx = desiredX,
            yPx = desiredY,
            containerWidthPx = containerWidthPx,
            containerHeightPx = containerHeightPx,
            padWidthPx = padWidthPx,
            padHeightPx = padHeightPx,
            insetLeftPx = insetLeftPx,
            insetTopPx = insetTopPx,
            insetRightPx = insetRightPx,
            insetBottomPx = insetBottomPx,
            marginPx = marginPx,
        )
    }

    fun cursorScreenPosition(
        normalizedX: Float,
        normalizedY: Float,
        viewWidthPx: Float,
        viewHeightPx: Float,
        remoteWidth: Int,
        remoteHeight: Int,
        zoomScale: Float,
        panXPx: Float,
        panYPx: Float,
    ): CursorScreenPoint? {
        if (viewWidthPx <= 0f || viewHeightPx <= 0f) return null
        val rect = RemoteViewport.fitRect(viewWidthPx, viewHeightPx, remoteWidth, remoteHeight)
        if (rect.width <= 0f || rect.height <= 0f) return null
        val nx = normalizedX.coerceIn(0f, 1f)
        val ny = normalizedY.coerceIn(0f, 1f)
        val scale = zoomScale.coerceAtLeast(1f)
        val unzoomedX = rect.left + nx * rect.width
        val unzoomedY = rect.top + ny * rect.height
        val cx = viewWidthPx / 2f
        val cy = viewHeightPx / 2f
        return CursorScreenPoint(
            xPx = cx + panXPx + (unzoomedX - cx) * scale,
            yPx = cy + panYPx + (unzoomedY - cy) * scale,
        )
    }

    /**
     * Converts a finger drag delta inside the integrated Virtual Mouse bottom
     * touchpad into normalized remote desktop coordinates (`0..1` per axis),
     * balanced so a thumb sweep covers ~85% width and ~75% height while keeping
     * diagonal motion close to isotropic on 16:9 desktops.
     */
    fun padTrackpadNormalizedDelta(
        dxPx: Float,
        dyPx: Float,
        padWidthPx: Float,
        padHeightPx: Float,
        sensitivity: Float = 1f,
    ): NormalizedPointerDelta {
        if (padWidthPx <= 0f || padHeightPx <= 0f) return NormalizedPointerDelta(0.0, 0.0)
        val sens = sensitivity.coerceIn(0.4f, 3.0f).toDouble()
        val dxNorm = (dxPx.toDouble() / (padWidthPx.toDouble() * 1.15)) * sens
        val dyNorm = (dyPx.toDouble() / (padHeightPx.toDouble() * 1.35)) * sens
        return NormalizedPointerDelta(dx = dxNorm, dy = dyNorm)
    }
}

/**
 * Deduplicates pointer move events that quantize to the same remote desktop pixel
 * (`round(x * remoteW)`, `round(y * remoteH)`) so stationary touch jitter does not
 * flood the pointer DataChannel at 125Hz.
 */
class PointerMoveDeduplicator {
    private var hasLast = false
    private var lastPx = 0
    private var lastPy = 0
    private var lastRemoteW = 0
    private var lastRemoteH = 0

    fun shouldSend(x: Double, y: Double, remoteWidth: Int, remoteHeight: Int): Boolean {
        val w = remoteWidth.coerceAtLeast(1)
        val h = remoteHeight.coerceAtLeast(1)
        val px = (x.coerceIn(0.0, 1.0) * w).roundToInt()
        val py = (y.coerceIn(0.0, 1.0) * h).roundToInt()
        if (hasLast && px == lastPx && py == lastPy && w == lastRemoteW && h == lastRemoteH) {
            return false
        }
        hasLast = true
        lastPx = px
        lastPy = py
        lastRemoteW = w
        lastRemoteH = h
        return true
    }

    fun recordSent(x: Double, y: Double, remoteWidth: Int, remoteHeight: Int) {
        val w = remoteWidth.coerceAtLeast(1)
        val h = remoteHeight.coerceAtLeast(1)
        hasLast = true
        lastPx = (x.coerceIn(0.0, 1.0) * w).roundToInt()
        lastPy = (y.coerceIn(0.0, 1.0) * h).roundToInt()
        lastRemoteW = w
        lastRemoteH = h
    }

    fun reset() {
        hasLast = false
    }
}
