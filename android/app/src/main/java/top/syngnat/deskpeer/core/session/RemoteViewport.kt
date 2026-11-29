package top.syngnat.deskpeer.core.session

import kotlin.math.max
import kotlin.math.min

data class NormalizedPoint(val x: Double, val y: Double)

data class ViewportRect(
    val left: Float,
    val top: Float,
    val width: Float,
    val height: Float,
)

object RemoteViewport {
    fun fitRect(
        viewWidth: Float,
        viewHeight: Float,
        remoteWidth: Int,
        remoteHeight: Int,
    ): ViewportRect {
        if (viewWidth <= 0f || viewHeight <= 0f) return ViewportRect(0f, 0f, 0f, 0f)
        val remoteW = max(1, remoteWidth).toFloat()
        val remoteH = max(1, remoteHeight).toFloat()
        val scale = min(viewWidth / remoteW, viewHeight / remoteH)
        val width = remoteW * scale
        val height = remoteH * scale
        return ViewportRect(
            left = (viewWidth - width) / 2f,
            top = (viewHeight - height) / 2f,
            width = width,
            height = height,
        )
    }

    fun mapLocalToRemote(
        localX: Float,
        localY: Float,
        viewWidth: Float,
        viewHeight: Float,
        remoteWidth: Int,
        remoteHeight: Int,
        edgeTolerance: Float = 4f,
    ): NormalizedPoint? {
        val rect = fitRect(viewWidth, viewHeight, remoteWidth, remoteHeight)
        if (rect.width <= 0f || rect.height <= 0f) return null
        if (localX < rect.left - edgeTolerance || localY < rect.top - edgeTolerance) return null
        if (localX > rect.left + rect.width + edgeTolerance || localY > rect.top + rect.height + edgeTolerance) return null
        val nx = ((localX - rect.left) / rect.width).coerceIn(0f, 1f)
        val ny = ((localY - rect.top) / rect.height).coerceIn(0f, 1f)
        return NormalizedPoint(nx.toDouble(), ny.toDouble())
    }
}
