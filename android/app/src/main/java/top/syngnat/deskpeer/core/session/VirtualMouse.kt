package top.syngnat.deskpeer.core.session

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
}
