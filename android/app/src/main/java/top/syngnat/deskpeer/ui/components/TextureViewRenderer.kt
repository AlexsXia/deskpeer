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
import java.util.concurrent.CountDownLatch
import java.util.concurrent.atomic.AtomicBoolean

class TextureViewRenderer @JvmOverloads constructor(
    context: Context,
    attrs: AttributeSet? = null,
) : TextureView(context, attrs), TextureView.SurfaceTextureListener, VideoSink {

    private val eglRenderer = EglRenderer("DeskPeerVideo")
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
        eglRenderer.init(sharedContext, EglBase.CONFIG_PLAIN, GlRectDrawer())
        eglRenderer.setMirror(false)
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
            eglRenderer.createEglSurface(existingSurface)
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
        eglRenderer.onFrame(frame)
    }

    override fun onSurfaceTextureAvailable(surface: SurfaceTexture, width: Int, height: Int) {
        ThreadUtils.checkIsOnMainThread()
        if (!initialized || released) return
        if (height > 0) eglRenderer.setLayoutAspectRatio(width.toFloat() / height.toFloat())
        eglRenderer.createEglSurface(surface)
    }

    override fun onSurfaceTextureSizeChanged(surface: SurfaceTexture, width: Int, height: Int) {
        if (!initialized || released || height <= 0) return
        eglRenderer.setLayoutAspectRatio(width.toFloat() / height.toFloat())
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
