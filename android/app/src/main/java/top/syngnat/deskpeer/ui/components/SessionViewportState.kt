package top.syngnat.deskpeer.ui.components

import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.geometry.Offset
import top.syngnat.deskpeer.core.session.TouchGestureMath
import kotlin.math.roundToInt

/**
 * Stable state holder for high-frequency (60-120Hz) remote stage viewport transform
 * and virtual cursor position.
 *
 * Root session composables hold this object without reading its mutable properties,
 * deferring reads to layout/draw lambdas (`Modifier.offset`, `derivedStateOf` leaves)
 * and pushing zoom/pan directly into [TextureViewRenderer] so touch gestures never
 * trigger full-screen Compose recomposition.
 */
@Stable
class SessionViewportState(
    initialCursor: Offset = Offset(0.5f, 0.5f),
) {
    var zoomScale by mutableFloatStateOf(TouchGestureMath.MIN_ZOOM)
        private set

    var panOffset by mutableStateOf(Offset.Zero)
        private set

    var virtualCursor by mutableStateOf(initialCursor)
        private set

    val isZoomed: Boolean
        get() = zoomScale > TouchGestureMath.ZOOM_SNAP_THRESHOLD

    val zoomTenths: Int
        get() = (zoomScale * 10f).roundToInt()

    private var rendererTarget: TextureViewRenderer? = null

    fun attachRenderer(renderer: TextureViewRenderer?) {
        rendererTarget = renderer
        renderer?.setViewportTransform(zoomScale, panOffset.x, panOffset.y)
    }

    fun updateTransform(scale: Float, pan: Offset) {
        if (zoomScale == scale && panOffset == pan) return
        zoomScale = scale
        panOffset = pan
        rendererTarget?.setViewportTransform(scale, pan.x, pan.y)
    }

    fun updateCursor(nx: Float, ny: Float) {
        val next = Offset(nx.coerceIn(0f, 1f), ny.coerceIn(0f, 1f))
        if (virtualCursor == next) return
        virtualCursor = next
    }

    fun resetZoom() {
        updateTransform(TouchGestureMath.MIN_ZOOM, Offset.Zero)
    }

    fun clampPanForStage(stageWidth: Float, stageHeight: Float) {
        if (stageWidth <= 0f || stageHeight <= 0f) return
        if (zoomScale <= TouchGestureMath.ZOOM_SNAP_THRESHOLD) {
            if (zoomScale != TouchGestureMath.MIN_ZOOM || panOffset != Offset.Zero) {
                resetZoom()
            }
            return
        }
        val (cx, cy) = TouchGestureMath.clampViewportPan(
            zoom = zoomScale,
            panX = panOffset.x,
            panY = panOffset.y,
            viewWidth = stageWidth,
            viewHeight = stageHeight,
        )
        updateTransform(zoomScale, Offset(cx, cy))
    }

    fun stepZoom(targetZoom: Float, stageWidth: Float, stageHeight: Float) {
        val clampedZoom = targetZoom.coerceIn(TouchGestureMath.MIN_ZOOM, TouchGestureMath.MAX_ZOOM)
        if (clampedZoom <= TouchGestureMath.ZOOM_SNAP_THRESHOLD) {
            resetZoom()
        } else {
            val ratio = clampedZoom / zoomScale.coerceAtLeast(1f)
            val (cx, cy) = TouchGestureMath.clampViewportPan(
                zoom = clampedZoom,
                panX = panOffset.x * ratio,
                panY = panOffset.y * ratio,
                viewWidth = stageWidth,
                viewHeight = stageHeight,
            )
            updateTransform(clampedZoom, Offset(cx, cy))
        }
    }
}
