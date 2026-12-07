package top.syngnat.deskpeer.ui.components

import android.content.Context
import android.graphics.SurfaceTexture
import android.util.AttributeSet
import android.view.TextureView
import org.webrtc.EglBase
import org.webrtc.EglRenderer
import org.webrtc.GlRectDrawer
import org.webrtc.RendererCommon
import org.webrtc.ThreadUtils
import org.webrtc.VideoFrame
import org.webrtc.VideoSink
import top.syngnat.deskpeer.core.session.RemoteViewport
import java.util.concurrent.CountDownLatch
import java.util.concurrent.atomic.AtomicBoolean
import kotlin.math.roundToInt

internal data class GlViewportCrop(
    val viewportX: Int,
    val viewportY: Int,
    val viewportWidth: Int,
    val viewportHeight: Int,
    val u0: Float,
    val u1: Float,
    val vBottom: Float,
    val vTop: Float,
    val isIdentityUv: Boolean,
) {
    fun buildUvCropMatrix(out: FloatArray) {
        out[0] = u1 - u0
        out[1] = 0f
        out[2] = 0f
        out[3] = 0f
        out[4] = 0f
        out[5] = vTop - vBottom
        out[6] = 0f
        out[7] = 0f
        out[8] = 0f
        out[9] = 0f
        out[10] = 1f
        out[11] = 0f
        out[12] = u0
        out[13] = vBottom
        out[14] = 0f
        out[15] = 1f
    }
}

internal object NativeZoomGlMath {
    const val IDENTITY_ZOOM_EPSILON = 1.01f

    /**
     * Computes the exact OpenGL viewport and UV sub-rectangle for an aspect-fitted video
     * scaled around the stage center by [zoomScale] and translated by ([panXPx], [panYPx]).
     * Matches [RemoteViewport.fitRect] and [top.syngnat.deskpeer.core.session.VirtualMouseMath.cursorScreenPosition].
     */
    fun computeViewportCrop(
        surfaceWidth: Int,
        surfaceHeight: Int,
        frameWidth: Int,
        frameHeight: Int,
        zoomScale: Float,
        panXPx: Float,
        panYPx: Float,
        baseViewportX: Int = 0,
        baseViewportY: Int = 0,
    ): GlViewportCrop? {
        if (surfaceWidth <= 0 || surfaceHeight <= 0 || frameWidth <= 0 || frameHeight <= 0) {
            return null
        }
        val fit = RemoteViewport.fitRect(
            viewWidth = surfaceWidth.toFloat(),
            viewHeight = surfaceHeight.toFloat(),
            remoteWidth = frameWidth,
            remoteHeight = frameHeight,
        )
        if (fit.width <= 0f || fit.height <= 0f) return null

        val zoomed = zoomScale.isFinite() && zoomScale > IDENTITY_ZOOM_EPSILON
        val scale = if (zoomed) zoomScale else 1f
        val px = if (zoomed && panXPx.isFinite()) panXPx else 0f
        val py = if (zoomed && panYPx.isFinite()) panYPx else 0f

        val cx = surfaceWidth / 2f
        val cy = surfaceHeight / 2f
        val vidLeft = cx + px + (fit.left - cx) * scale
        val vidTop = cy + py + (fit.top - cy) * scale
        val vidWidth = fit.width * scale
        val vidHeight = fit.height * scale
        val vidRight = vidLeft + vidWidth
        val vidBottom = vidTop + vidHeight

        val visLeft = vidLeft.coerceIn(0f, surfaceWidth.toFloat())
        val visRight = vidRight.coerceIn(0f, surfaceWidth.toFloat())
        val visTop = vidTop.coerceIn(0f, surfaceHeight.toFloat())
        val visBottom = vidBottom.coerceIn(0f, surfaceHeight.toFloat())
        if (visRight <= visLeft || visBottom <= visTop) return null

        val outVpX = baseViewportX + visLeft.roundToInt()
        val outVpY = baseViewportY + (surfaceHeight - visBottom).roundToInt()
        val outVpW = (visRight - visLeft).roundToInt().coerceAtLeast(1)
        val outVpH = (visBottom - visTop).roundToInt().coerceAtLeast(1)

        if (!zoomed) {
            return GlViewportCrop(
                viewportX = outVpX,
                viewportY = outVpY,
                viewportWidth = outVpW,
                viewportHeight = outVpH,
                u0 = 0f,
                u1 = 1f,
                vBottom = 0f,
                vTop = 1f,
                isIdentityUv = true,
            )
        }

        val u0 = ((visLeft - vidLeft) / vidWidth).coerceIn(0f, 1f)
        val u1 = ((visRight - vidLeft) / vidWidth).coerceIn(0f, 1f)
        val vBottom = (1f - (visBottom - vidTop) / vidHeight).coerceIn(0f, 1f)
        val vTop = (1f - (visTop - vidTop) / vidHeight).coerceIn(0f, 1f)
        val isIdentity = u0 <= 1e-4f && u1 >= 1f - 1e-4f && vBottom <= 1e-4f && vTop >= 1f - 1e-4f
        return GlViewportCrop(
            viewportX = outVpX,
            viewportY = outVpY,
            viewportWidth = outVpW,
            viewportHeight = outVpH,
            u0 = u0,
            u1 = u1,
            vBottom = vBottom,
            vTop = vTop,
            isIdentityUv = isIdentity,
        )
    }

    /**
     * Multiplies two column-major 4x4 OpenGL matrices: `out = lhs * rhs`.
     */
    fun multiplyMat4(lhs: FloatArray, rhs: FloatArray, out: FloatArray) {
        for (col in 0 until 4) {
            val colOffset = col * 4
            val r0 = rhs[colOffset]
            val r1 = rhs[colOffset + 1]
            val r2 = rhs[colOffset + 2]
            val r3 = rhs[colOffset + 3]
            for (row in 0 until 4) {
                out[colOffset + row] =
                    lhs[row] * r0 +
                    lhs[4 + row] * r1 +
                    lhs[8 + row] * r2 +
                    lhs[12 + row] * r3
            }
        }
    }
}

/**
 * [RendererCommon.GlDrawer] wrapper that applies aspect-fit viewport placement and GPU UV-crop
 * zoom/pan directly against the full native decoded OES/YUV/RGB texture so 2x-4x zoom renders
 * sharp native pixels rather than stretching a downscaled viewport buffer.
 */
internal class ZoomPanGlDrawer(
    private val delegate: RendererCommon.GlDrawer = GlRectDrawer(),
    private val useAspectFitViewport: Boolean = true,
) : RendererCommon.GlDrawer {
    @Volatile
    private var zoomScale: Float = 1f

    @Volatile
    private var panXPx: Float = 0f

    @Volatile
    private var panYPx: Float = 0f

    private val cropMatrix = FloatArray(16)
    private val combinedMatrix = FloatArray(16)

    fun setViewportTransform(zoom: Float, panX: Float, panY: Float) {
        zoomScale = zoom
        panXPx = panX
        panYPx = panY
    }

    private inline fun withCroppedDraw(
        texMatrix: FloatArray,
        frameWidth: Int,
        frameHeight: Int,
        viewportX: Int,
        viewportY: Int,
        viewportWidth: Int,
        viewportHeight: Int,
        draw: (FloatArray, Int, Int, Int, Int) -> Unit,
    ) {
        if (!useAspectFitViewport) {
            draw(texMatrix, viewportX, viewportY, viewportWidth, viewportHeight)
            return
        }
        val crop = NativeZoomGlMath.computeViewportCrop(
            surfaceWidth = viewportWidth,
            surfaceHeight = viewportHeight,
            frameWidth = frameWidth,
            frameHeight = frameHeight,
            zoomScale = zoomScale,
            panXPx = panXPx,
            panYPx = panYPx,
            baseViewportX = viewportX,
            baseViewportY = viewportY,
        ) ?: return
        val effectiveMatrix = if (crop.isIdentityUv) {
            texMatrix
        } else {
            crop.buildUvCropMatrix(cropMatrix)
            NativeZoomGlMath.multiplyMat4(texMatrix, cropMatrix, combinedMatrix)
            combinedMatrix
        }
        draw(effectiveMatrix, crop.viewportX, crop.viewportY, crop.viewportWidth, crop.viewportHeight)
    }

    override fun drawOes(
        oesTextureId: Int,
        texMatrix: FloatArray,
        frameWidth: Int,
        frameHeight: Int,
        viewportX: Int,
        viewportY: Int,
        viewportWidth: Int,
        viewportHeight: Int,
    ) {
        withCroppedDraw(texMatrix, frameWidth, frameHeight, viewportX, viewportY, viewportWidth, viewportHeight) { m, x, y, w, h ->
            delegate.drawOes(oesTextureId, m, frameWidth, frameHeight, x, y, w, h)
        }
    }

    override fun drawRgb(
        textureId: Int,
        texMatrix: FloatArray,
        frameWidth: Int,
        frameHeight: Int,
        viewportX: Int,
        viewportY: Int,
        viewportWidth: Int,
        viewportHeight: Int,
    ) {
        withCroppedDraw(texMatrix, frameWidth, frameHeight, viewportX, viewportY, viewportWidth, viewportHeight) { m, x, y, w, h ->
            delegate.drawRgb(textureId, m, frameWidth, frameHeight, x, y, w, h)
        }
    }

    override fun drawYuv(
        yuvTextures: IntArray,
        texMatrix: FloatArray,
        frameWidth: Int,
        frameHeight: Int,
        viewportX: Int,
        viewportY: Int,
        viewportWidth: Int,
        viewportHeight: Int,
    ) {
        withCroppedDraw(texMatrix, frameWidth, frameHeight, viewportX, viewportY, viewportWidth, viewportHeight) { m, x, y, w, h ->
            delegate.drawYuv(yuvTextures, m, frameWidth, frameHeight, x, y, w, h)
        }
    }

    override fun release() {
        delegate.release()
    }
}

class TextureViewRenderer @JvmOverloads constructor(
    context: Context,
    attrs: AttributeSet? = null,
    private val useNativeZoomViewport: Boolean = true,
) : TextureView(context, attrs), TextureView.SurfaceTextureListener, VideoSink {

    private val eglRenderer = EglRenderer("DeskPeerVideo")
    private val zoomDrawer = ZoomPanGlDrawer(useAspectFitViewport = useNativeZoomViewport)
    private val layoutLock = Any()
    private val firstFrameNotified = AtomicBoolean(false)

    @Volatile
    private var rendererEvents: RendererCommon.RendererEvents? = null
    @Volatile
    private var initialized = false
    @Volatile
    private var released = false
    private var rotatedFrameWidth = 0
    private var rotatedFrameHeight = 0
    private var frameRotation = 0

    fun init(sharedContext: EglBase.Context, events: RendererCommon.RendererEvents?) {
        ThreadUtils.checkIsOnMainThread()
        if (initialized || released) return
        rendererEvents = events
        synchronized(layoutLock) {
            rotatedFrameWidth = 0
            rotatedFrameHeight = 0
            frameRotation = 0
        }
        firstFrameNotified.set(false)
        eglRenderer.init(sharedContext, EglBase.CONFIG_PLAIN, zoomDrawer)
        eglRenderer.setMirror(false)
        if (useNativeZoomViewport) {
            eglRenderer.setLayoutAspectRatio(0f)
        }
        eglRenderer.addRenderListener(
            EglRenderer.RenderListener {
                if (firstFrameNotified.compareAndSet(false, true)) {
                    rendererEvents?.onFirstFrameRendered()
                }
            },
        )
        initialized = true
        surfaceTextureListener = this
        val existingSurface = surfaceTexture
        if (isAvailable && existingSurface != null) {
            if (!useNativeZoomViewport && height > 0) {
                eglRenderer.setLayoutAspectRatio(width.toFloat() / height.toFloat())
            }
            eglRenderer.createEglSurface(existingSurface)
        }
    }

    fun setViewportTransform(zoomScale: Float, panXPx: Float, panYPx: Float) {
        zoomDrawer.setViewportTransform(zoomScale, panXPx, panYPx)
    }

    fun resetFirstFrame() {
        firstFrameNotified.set(false)
    }

    override fun onFrame(frame: VideoFrame) {
        if (!initialized || released) return
        var notifyWidth = 0
        var notifyHeight = 0
        var notifyRotation = 0
        var dimensionsChanged = false
        synchronized(layoutLock) {
            if (rotatedFrameWidth != frame.rotatedWidth ||
                rotatedFrameHeight != frame.rotatedHeight ||
                frameRotation != frame.rotation
            ) {
                rotatedFrameWidth = frame.rotatedWidth
                rotatedFrameHeight = frame.rotatedHeight
                frameRotation = frame.rotation
                notifyWidth = frame.buffer.width
                notifyHeight = frame.buffer.height
                notifyRotation = frame.rotation
                dimensionsChanged = true
            }
        }
        if (dimensionsChanged) {
            rendererEvents?.onFrameResolutionChanged(notifyWidth, notifyHeight, notifyRotation)
        }
        eglRenderer.onFrame(frame)
    }

    override fun onSurfaceTextureAvailable(surface: SurfaceTexture, width: Int, height: Int) {
        ThreadUtils.checkIsOnMainThread()
        if (!initialized || released) return
        if (!useNativeZoomViewport && height > 0) {
            eglRenderer.setLayoutAspectRatio(width.toFloat() / height.toFloat())
        }
        eglRenderer.createEglSurface(surface)
    }

    override fun onSurfaceTextureSizeChanged(surface: SurfaceTexture, width: Int, height: Int) {
        if (!initialized || released || height <= 0) return
        if (!useNativeZoomViewport) {
            eglRenderer.setLayoutAspectRatio(width.toFloat() / height.toFloat())
        }
    }

    override fun onSurfaceTextureDestroyed(surface: SurfaceTexture): Boolean {
        ThreadUtils.checkIsOnMainThread()
        if (initialized && !released) {
            val completionLatch = CountDownLatch(1)
            eglRenderer.releaseEglSurface { completionLatch.countDown() }
            ThreadUtils.awaitUninterruptibly(completionLatch)
        }
        return true
    }

    override fun onSurfaceTextureUpdated(surface: SurfaceTexture) = Unit

    fun release() {
        ThreadUtils.checkIsOnMainThread()
        surfaceTextureListener = null
        if (released) return
        released = true
        if (initialized) {
            eglRenderer.release()
        }
        rendererEvents = null
    }
}
