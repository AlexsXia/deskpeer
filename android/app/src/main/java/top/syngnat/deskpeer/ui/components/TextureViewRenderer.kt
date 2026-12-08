package top.syngnat.deskpeer.ui.components

import android.content.Context
import android.graphics.Matrix
import android.graphics.PixelFormat
import android.opengl.GLES20
import android.os.Build
import android.os.Looper
import android.os.SystemClock
import android.util.AttributeSet
import android.util.Log
import android.view.Choreographer
import android.view.Surface
import android.view.SurfaceHolder
import android.view.SurfaceView
import org.webrtc.EglBase
import org.webrtc.EglRenderer
import org.webrtc.GlRectDrawer
import org.webrtc.GlTextureFrameBuffer
import org.webrtc.RendererCommon
import org.webrtc.ThreadUtils
import org.webrtc.VideoFrame
import org.webrtc.VideoSink
import top.syngnat.deskpeer.core.session.RemoteViewport
import java.util.concurrent.CountDownLatch
import java.util.concurrent.atomic.AtomicBoolean
import kotlin.math.roundToInt

internal data class TransformState(
    val zoom: Float = 1f,
    val panX: Float = 0f,
    val panY: Float = 0f,
)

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

internal interface FrameCacheBackend {
    val hasCachedFrame: Boolean
    val cachedWidth: Int
    val cachedHeight: Int
    val cachedTextureId: Int

    fun captureIntoCache(
        frameWidth: Int,
        frameHeight: Int,
        drawFullFrame: () -> Unit,
    ): Boolean

    fun release()
}

/**
 * Offscreen RGBA FBO cache owned exclusively by the EGL render thread so static-desktop
 * pinch-zoom/pan redraws sample a full-resolution cached texture without ever retaining
 * MediaCodec OES `VideoFrame.TextureBuffer`s.
 */
internal class GlFrameCacheBackend : FrameCacheBackend {
    private var fbo: GlTextureFrameBuffer? = null
    private val prevFbo = IntArray(1)

    @Volatile
    private var _hasCachedFrame = false

    @Volatile
    private var _cachedWidth = 0

    @Volatile
    private var _cachedHeight = 0

    @Volatile
    private var _cachedTextureId = 0

    override val hasCachedFrame: Boolean
        get() = _hasCachedFrame

    override val cachedWidth: Int
        get() = _cachedWidth

    override val cachedHeight: Int
        get() = _cachedHeight

    override val cachedTextureId: Int
        get() = _cachedTextureId

    override fun captureIntoCache(
        frameWidth: Int,
        frameHeight: Int,
        drawFullFrame: () -> Unit,
    ): Boolean {
        if (frameWidth <= 0 || frameHeight <= 0) return false
        GLES20.glGetIntegerv(GLES20.GL_FRAMEBUFFER_BINDING, prevFbo, 0)
        return try {
            val targetFbo = fbo ?: GlTextureFrameBuffer(GLES20.GL_RGBA).also { fbo = it }
            if (targetFbo.width != frameWidth || targetFbo.height != frameHeight) {
                targetFbo.setSize(frameWidth, frameHeight)
            }
            GLES20.glBindFramebuffer(GLES20.GL_FRAMEBUFFER, targetFbo.frameBufferId)
            drawFullFrame()
            _cachedWidth = frameWidth
            _cachedHeight = frameHeight
            _cachedTextureId = targetFbo.textureId
            _hasCachedFrame = targetFbo.textureId != 0
            _hasCachedFrame
        } catch (err: Throwable) {
            Log.w("DeskPeerVideo", "offscreen FBO frame cache capture failed; falling back to direct draw", err)
            _hasCachedFrame = false
            false
        } finally {
            GLES20.glBindFramebuffer(GLES20.GL_FRAMEBUFFER, prevFbo[0])
        }
    }

    override fun release() {
        runCatching { fbo?.release() }
        fbo = null
        _hasCachedFrame = false
        _cachedWidth = 0
        _cachedHeight = 0
        _cachedTextureId = 0
    }
}

/**
 * [RendererCommon.GlDrawer] wrapper that applies aspect-fit viewport placement and GPU UV-crop
 * zoom/pan directly against the full native decoded OES/YUV/RGB texture so 2x-4x zoom renders
 * sharp native pixels, while caching the last upright frame in an offscreen FBO so 0fps static
 * desktops still pinch-zoom and pan smoothly at 120Hz.
 */
internal class ZoomPanGlDrawer(
    private val delegate: RendererCommon.GlDrawer = GlRectDrawer(),
    private val useAspectFitViewport: Boolean = true,
    private val frameCache: FrameCacheBackend? = null,
    private val onLiveFrameDrawn: (() -> Unit)? = null,
) : RendererCommon.GlDrawer {
    @Volatile
    private var transform: TransformState = TransformState()

    private val cropMatrix = FloatArray(16)
    private val combinedMatrix = FloatArray(16)

    val currentTransform: TransformState
        get() = transform

    val hasCachedFrame: Boolean
        get() = frameCache?.hasCachedFrame == true

    val cachedFrameWidth: Int
        get() = frameCache?.cachedWidth ?: 0

    val cachedFrameHeight: Int
        get() = frameCache?.cachedHeight ?: 0

    fun setViewportTransform(zoom: Float, panX: Float, panY: Float) {
        transform = TransformState(zoom = zoom, panX = panX, panY = panY)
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
        val snapshot = transform
        val crop = NativeZoomGlMath.computeViewportCrop(
            surfaceWidth = viewportWidth,
            surfaceHeight = viewportHeight,
            frameWidth = frameWidth,
            frameHeight = frameHeight,
            zoomScale = snapshot.zoom,
            panXPx = snapshot.panX,
            panYPx = snapshot.panY,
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

    private fun drawCachedFrameToSurface(
        viewportX: Int,
        viewportY: Int,
        viewportWidth: Int,
        viewportHeight: Int,
    ) {
        val cache = frameCache ?: return
        if (!cache.hasCachedFrame || cache.cachedTextureId == 0) return
        val cw = cache.cachedWidth
        val ch = cache.cachedHeight
        if (cw <= 0 || ch <= 0) return
        withCroppedDraw(IDENTITY_MATRIX, cw, ch, viewportX, viewportY, viewportWidth, viewportHeight) { m, x, y, w, h ->
            delegate.drawRgb(cache.cachedTextureId, m, cw, ch, x, y, w, h)
        }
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
        onLiveFrameDrawn?.invoke()
        val cache = frameCache
        if (cache != null && cache.captureIntoCache(frameWidth, frameHeight) {
                delegate.drawOes(oesTextureId, texMatrix, frameWidth, frameHeight, 0, 0, frameWidth, frameHeight)
            }
        ) {
            drawCachedFrameToSurface(viewportX, viewportY, viewportWidth, viewportHeight)
            return
        }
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
        if (textureId == CACHED_FRAME_REDRAW_TEXTURE_ID) {
            drawCachedFrameToSurface(viewportX, viewportY, viewportWidth, viewportHeight)
            return
        }
        onLiveFrameDrawn?.invoke()
        val cache = frameCache
        if (cache != null && cache.captureIntoCache(frameWidth, frameHeight) {
                delegate.drawRgb(textureId, texMatrix, frameWidth, frameHeight, 0, 0, frameWidth, frameHeight)
            }
        ) {
            drawCachedFrameToSurface(viewportX, viewportY, viewportWidth, viewportHeight)
            return
        }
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
        onLiveFrameDrawn?.invoke()
        val cache = frameCache
        if (cache != null && cache.captureIntoCache(frameWidth, frameHeight) {
                delegate.drawYuv(yuvTextures, texMatrix, frameWidth, frameHeight, 0, 0, frameWidth, frameHeight)
            }
        ) {
            drawCachedFrameToSurface(viewportX, viewportY, viewportWidth, viewportHeight)
            return
        }
        withCroppedDraw(texMatrix, frameWidth, frameHeight, viewportX, viewportY, viewportWidth, viewportHeight) { m, x, y, w, h ->
            delegate.drawYuv(yuvTextures, m, frameWidth, frameHeight, x, y, w, h)
        }
    }

    override fun release() {
        frameCache?.release()
        delegate.release()
    }

    companion object {
        internal const val CACHED_FRAME_REDRAW_TEXTURE_ID = -0x44504642

        private val IDENTITY_MATRIX = floatArrayOf(
            1f, 0f, 0f, 0f,
            0f, 1f, 0f, 0f,
            0f, 0f, 1f, 0f,
            0f, 0f, 0f, 1f,
        )
    }
}

private class CachedRedrawTextureBuffer(
    private val width: Int,
    private val height: Int,
) : VideoFrame.TextureBuffer {
    private val identityMatrix = Matrix()

    override fun getType(): VideoFrame.TextureBuffer.Type = VideoFrame.TextureBuffer.Type.RGB
    override fun getTextureId(): Int = ZoomPanGlDrawer.CACHED_FRAME_REDRAW_TEXTURE_ID
    override fun getTransformMatrix(): Matrix = identityMatrix
    override fun getWidth(): Int = width
    override fun getHeight(): Int = height
    override fun toI420(): VideoFrame.I420Buffer? = null
    override fun retain() = Unit
    override fun release() = Unit

    override fun cropAndScale(
        cropX: Int,
        cropY: Int,
        cropWidth: Int,
        cropHeight: Int,
        scaleWidth: Int,
        scaleHeight: Int,
    ): VideoFrame.Buffer = this
}

/**
 * [SurfaceView]-backed WebRTC video renderer that routes decoded frames directly to a
 * SurfaceFlinger HWC overlay plane (avoiding TextureView's extra GPU copy), applies API 30+
 * `Surface.setFrameRate()` hints, and supports 120Hz GPU UV-crop pinch-zoom/pan redraws even
 * on 0fps static desktops via an EGL-thread offscreen FBO cache.
 */
class RemoteVideoSurfaceView @JvmOverloads constructor(
    context: Context,
    attrs: AttributeSet? = null,
    private val useNativeZoomViewport: Boolean = true,
) : SurfaceView(context, attrs), SurfaceHolder.Callback, VideoSink {

    private val eglRenderer = EglRenderer("DeskPeerVideo")
    private val liveFrameInFlight = AtomicBoolean(false)
    private val redrawPending = AtomicBoolean(false)

    @Volatile
    private var lastLiveFrameUptimeMs = 0L

    private val zoomDrawer = ZoomPanGlDrawer(
        useAspectFitViewport = useNativeZoomViewport,
        frameCache = GlFrameCacheBackend(),
        onLiveFrameDrawn = { liveFrameInFlight.set(false) },
    )
    private val layoutLock = Any()
    private val firstFrameNotified = AtomicBoolean(false)

    @Volatile
    private var rendererEvents: RendererCommon.RendererEvents? = null

    @Volatile
    private var initialized = false

    @Volatile
    private var released = false

    @Volatile
    private var surfaceReady = false

    val isAvailable: Boolean
        get() = surfaceReady && (holder.surface?.isValid == true)

    @Volatile
    private var targetFrameRate = 60f

    private var rotatedFrameWidth = 0
    private var rotatedFrameHeight = 0
    private var frameRotation = 0

    private val redrawFrameCallback = Choreographer.FrameCallback {
        redrawPending.set(false)
        dispatchCachedRedrawOnMain()
    }

    init {
        setZOrderOnTop(false)
        setZOrderMediaOverlay(false)
        holder.setFormat(PixelFormat.OPAQUE)
    }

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
        holder.addCallback(this)
        val existingSurface = holder.surface
        if (existingSurface != null && existingSurface.isValid && width > 0 && height > 0) {
            surfaceReady = true
            applyFrameRateHint(existingSurface)
            if (!useNativeZoomViewport) {
                eglRenderer.setLayoutAspectRatio(width.toFloat() / height.toFloat())
            }
            eglRenderer.createEglSurface(existingSurface)
        }
    }

    fun setTargetFrameRate(fps: Int) {
        val next = fps.coerceAtLeast(30).toFloat()
        targetFrameRate = next
        if (initialized && !released && surfaceReady) {
            val surface = holder.surface
            if (surface != null && surface.isValid) {
                applyFrameRateHint(surface)
            }
        }
    }

    fun setViewportTransform(zoomScale: Float, panXPx: Float, panYPx: Float) {
        zoomDrawer.setViewportTransform(zoomScale, panXPx, panYPx)
        requestRedraw()
    }

    fun requestRedraw() {
        if (!initialized || released || !surfaceReady || !zoomDrawer.hasCachedFrame) return
        if (!redrawPending.compareAndSet(false, true)) return
        if (Looper.myLooper() == Looper.getMainLooper()) {
            Choreographer.getInstance().postFrameCallback(redrawFrameCallback)
        } else {
            post {
                if (released || !initialized || !surfaceReady) {
                    redrawPending.set(false)
                } else {
                    Choreographer.getInstance().postFrameCallback(redrawFrameCallback)
                }
            }
        }
    }

    private fun dispatchCachedRedrawOnMain() {
        if (!initialized || released || !surfaceReady) return
        val cachedW = zoomDrawer.cachedFrameWidth
        val cachedH = zoomDrawer.cachedFrameHeight
        if (cachedW <= 0 || cachedH <= 0) return
        // Avoid evicting a fresh live decoded VideoFrame that is already queued in EglRenderer.
        if (liveFrameInFlight.get() && (SystemClock.uptimeMillis() - lastLiveFrameUptimeMs) < 50L) {
            return
        }
        val redrawFrame = VideoFrame(CachedRedrawTextureBuffer(cachedW, cachedH), 0, System.nanoTime())
        try {
            eglRenderer.onFrame(redrawFrame)
        } finally {
            redrawFrame.release()
        }
    }

    private fun applyFrameRateHint(surface: Surface) {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.R || !surface.isValid) return
        runCatching {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                surface.setFrameRate(
                    targetFrameRate,
                    Surface.FRAME_RATE_COMPATIBILITY_DEFAULT,
                    Surface.CHANGE_FRAME_RATE_ONLY_IF_SEAMLESS,
                )
            } else {
                surface.setFrameRate(
                    targetFrameRate,
                    Surface.FRAME_RATE_COMPATIBILITY_DEFAULT,
                )
            }
        }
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
        lastLiveFrameUptimeMs = SystemClock.uptimeMillis()
        liveFrameInFlight.set(true)
        eglRenderer.onFrame(frame)
    }

    override fun surfaceCreated(holder: SurfaceHolder) {
        ThreadUtils.checkIsOnMainThread()
        if (!initialized || released) return
        val surface = holder.surface ?: return
        surfaceReady = true
        applyFrameRateHint(surface)
        if (!useNativeZoomViewport && height > 0) {
            eglRenderer.setLayoutAspectRatio(width.toFloat() / height.toFloat())
        }
        eglRenderer.createEglSurface(surface)
        requestRedraw()
    }

    override fun surfaceChanged(holder: SurfaceHolder, format: Int, width: Int, height: Int) {
        if (!initialized || released || height <= 0) return
        if (!useNativeZoomViewport) {
            eglRenderer.setLayoutAspectRatio(width.toFloat() / height.toFloat())
        }
        requestRedraw()
    }

    override fun surfaceDestroyed(holder: SurfaceHolder) {
        ThreadUtils.checkIsOnMainThread()
        surfaceReady = false
        if (redrawPending.compareAndSet(true, false)) {
            Choreographer.getInstance().removeFrameCallback(redrawFrameCallback)
        }
        if (initialized && !released) {
            val completionLatch = CountDownLatch(1)
            eglRenderer.releaseEglSurface { completionLatch.countDown() }
            ThreadUtils.awaitUninterruptibly(completionLatch)
        }
    }

    fun release() {
        ThreadUtils.checkIsOnMainThread()
        holder.removeCallback(this)
        surfaceReady = false
        if (redrawPending.compareAndSet(true, false)) {
            Choreographer.getInstance().removeFrameCallback(redrawFrameCallback)
        }
        if (released) return
        released = true
        if (initialized) {
            eglRenderer.release()
        }
        rendererEvents = null
    }
}

typealias TextureViewRenderer = RemoteVideoSurfaceView
