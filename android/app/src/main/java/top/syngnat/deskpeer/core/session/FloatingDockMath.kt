package top.syngnat.deskpeer.core.session

data class DockAnchor(
    val onRightEdge: Boolean,
    val yFraction: Float,
)

data class DockOffset(
    val xPx: Float,
    val yPx: Float,
)

/**
 * Pure viewport clamping and left/right edge-snapping math for the draggable
 * floating session dock, keeping all coordinates clear of safe system insets.
 */
object FloatingDockMath {
    private data class Bounds(
        val minX: Float,
        val maxX: Float,
        val minY: Float,
        val maxY: Float,
    )

    private fun bounds(
        containerWidthPx: Float,
        containerHeightPx: Float,
        dockWidthPx: Float,
        dockHeightPx: Float,
        insetLeftPx: Float,
        insetTopPx: Float,
        insetRightPx: Float,
        insetBottomPx: Float,
        marginPx: Float,
    ): Bounds {
        val minX = insetLeftPx + marginPx
        val maxX = maxOf(minX, containerWidthPx - insetRightPx - marginPx - dockWidthPx)
        val minY = insetTopPx + marginPx
        val maxY = maxOf(minY, containerHeightPx - insetBottomPx - marginPx - dockHeightPx)
        return Bounds(minX = minX, maxX = maxX, minY = minY, maxY = maxY)
    }

    fun clampOffset(
        xPx: Float,
        yPx: Float,
        containerWidthPx: Float,
        containerHeightPx: Float,
        dockWidthPx: Float,
        dockHeightPx: Float,
        insetLeftPx: Float,
        insetTopPx: Float,
        insetRightPx: Float,
        insetBottomPx: Float,
        marginPx: Float,
    ): DockOffset {
        val b = bounds(
            containerWidthPx = containerWidthPx,
            containerHeightPx = containerHeightPx,
            dockWidthPx = dockWidthPx,
            dockHeightPx = dockHeightPx,
            insetLeftPx = insetLeftPx,
            insetTopPx = insetTopPx,
            insetRightPx = insetRightPx,
            insetBottomPx = insetBottomPx,
            marginPx = marginPx,
        )
        return DockOffset(
            xPx = xPx.coerceIn(b.minX, b.maxX),
            yPx = yPx.coerceIn(b.minY, b.maxY),
        )
    }

    fun snapToEdge(
        xPx: Float,
        yPx: Float,
        containerWidthPx: Float,
        containerHeightPx: Float,
        dockWidthPx: Float,
        dockHeightPx: Float,
        insetLeftPx: Float,
        insetTopPx: Float,
        insetRightPx: Float,
        insetBottomPx: Float,
        marginPx: Float,
    ): DockAnchor {
        val b = bounds(
            containerWidthPx = containerWidthPx,
            containerHeightPx = containerHeightPx,
            dockWidthPx = dockWidthPx,
            dockHeightPx = dockHeightPx,
            insetLeftPx = insetLeftPx,
            insetTopPx = insetTopPx,
            insetRightPx = insetRightPx,
            insetBottomPx = insetBottomPx,
            marginPx = marginPx,
        )
        val clampedY = yPx.coerceIn(b.minY, b.maxY)
        val spanY = (b.maxY - b.minY).coerceAtLeast(1f)
        val yFraction = if (b.maxY <= b.minY) 0.5f else ((clampedY - b.minY) / spanY).coerceIn(0f, 1f)
        val centerDockX = xPx + dockWidthPx / 2f
        val midAvailableX = (b.minX + b.maxX + dockWidthPx) / 2f
        return DockAnchor(
            onRightEdge = centerDockX >= midAvailableX,
            yFraction = yFraction,
        )
    }

    fun anchorToOffset(
        anchor: DockAnchor,
        containerWidthPx: Float,
        containerHeightPx: Float,
        dockWidthPx: Float,
        dockHeightPx: Float,
        insetLeftPx: Float,
        insetTopPx: Float,
        insetRightPx: Float,
        insetBottomPx: Float,
        marginPx: Float,
    ): DockOffset {
        val b = bounds(
            containerWidthPx = containerWidthPx,
            containerHeightPx = containerHeightPx,
            dockWidthPx = dockWidthPx,
            dockHeightPx = dockHeightPx,
            insetLeftPx = insetLeftPx,
            insetTopPx = insetTopPx,
            insetRightPx = insetRightPx,
            insetBottomPx = insetBottomPx,
            marginPx = marginPx,
        )
        val clampedFraction = anchor.yFraction.coerceIn(0f, 1f)
        return DockOffset(
            xPx = if (anchor.onRightEdge) b.maxX else b.minX,
            yPx = b.minY + clampedFraction * (b.maxY - b.minY),
        )
    }
}
