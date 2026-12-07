package top.syngnat.deskpeer.host.privileged.client

import android.content.Context
import org.webrtc.CapturerObserver
import org.webrtc.EncodedImage
import org.webrtc.JavaI420Buffer
import org.webrtc.SurfaceTextureHelper
import org.webrtc.VideoCapturer
import org.webrtc.VideoCodecInfo
import org.webrtc.VideoCodecStatus
import org.webrtc.VideoEncoder
import org.webrtc.VideoEncoderFactory
import org.webrtc.VideoFrame
import top.syngnat.deskpeer.host.core.EncodedVideoFrame
import java.nio.ByteBuffer
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.Executors
import java.util.concurrent.ScheduledExecutorService
import java.util.concurrent.ScheduledFuture
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean

/**
 * Custom WebRTC `VideoEncoderFactory` used when video is hardware-encoded
 * inside the privileged Root/ADB `app_process` daemon. Receives pre-encoded
 * VP9/VP8/AV1 `EncodedVideoFrame`s from `RootAdbDaemonBridge` and feeds them
 * directly into WebRTC's `VideoEncoder.Callback.onEncodedFrame`, while
 * forwarding BWE bitrate updates (`setRateAllocation`) and PLI keyframe
 * requests (`VideoFrameKey`) straight back to the daemon.
 */
class PassthroughVideoEncoderFactory(
    private val onBitrateChanged: (Int) -> Unit,
    private val onKeyFrameRequested: () -> Unit,
) : VideoEncoderFactory {
    private val encoders = ConcurrentHashMap<String, PassthroughVideoEncoder>()

    private val supported: Array<VideoCodecInfo> = arrayOf(
        VideoCodecInfo("VP9", emptyMap(), emptyList()),
        VideoCodecInfo("VP8", emptyMap(), emptyList()),
        VideoCodecInfo("AV1", emptyMap(), emptyList()),
    )

    override fun createEncoder(info: VideoCodecInfo): VideoEncoder? {
        val name = info.name.trim().uppercase()
        if (name != "VP9" && name != "VP8" && name != "AV1") {
            return null
        }
        val enc = PassthroughVideoEncoder(
            codecName = name,
            onBitrateChanged = onBitrateChanged,
            onKeyFrameRequested = onKeyFrameRequested,
            onReleased = { released -> encoders.remove(name, released) },
        )
        encoders[name] = enc
        return enc
    }

    override fun getSupportedCodecs(): Array<VideoCodecInfo> = supported

    fun pushEncodedFrame(frame: EncodedVideoFrame) {
        val key = frame.codec.trim().uppercase()
        if (key.isEmpty()) return
        encoders[key]?.pushEncodedFrame(frame)
    }

    fun forceKeyFrame() {
        onKeyFrameRequested()
    }
}

class PassthroughVideoEncoder(
    private val codecName: String,
    private val onBitrateChanged: (Int) -> Unit,
    private val onKeyFrameRequested: () -> Unit,
    private val onReleased: (PassthroughVideoEncoder) -> Unit = {},
) : VideoEncoder {
    private val callbackLock = Any()
    @Volatile private var callback: VideoEncoder.Callback? = null
    private val initialized = AtomicBoolean(false)

    override fun isHardwareEncoder(): Boolean = true

    override fun initEncode(settings: VideoEncoder.Settings, callback: VideoEncoder.Callback): VideoCodecStatus {
        synchronized(callbackLock) {
            this.callback = callback
            initialized.set(true)
        }
        if (settings.startBitrate > 0) {
            onBitrateChanged(settings.startBitrate * 1000)
        }
        return VideoCodecStatus.OK
    }

    override fun release(): VideoCodecStatus {
        synchronized(callbackLock) {
            initialized.set(false)
            callback = null
        }
        onReleased(this)
        return VideoCodecStatus.OK
    }

    override fun encode(frame: VideoFrame, encodeInfo: VideoEncoder.EncodeInfo): VideoCodecStatus {
        if (!initialized.get()) return VideoCodecStatus.UNINITIALIZED
        val wantsKey = encodeInfo.frameTypes?.any { it == EncodedImage.FrameType.VideoFrameKey } == true
        if (wantsKey) {
            onKeyFrameRequested()
        }
        return VideoCodecStatus.OK
    }

    override fun setRateAllocation(allocation: VideoEncoder.BitrateAllocation, framerate: Int): VideoCodecStatus {
        val sumBps = allocation.sum
        if (sumBps > 0) {
            onBitrateChanged(sumBps)
        }
        return VideoCodecStatus.OK
    }

    override fun getScalingSettings(): VideoEncoder.ScalingSettings = VideoEncoder.ScalingSettings.OFF

    override fun getImplementationName(): String = "DeskPeerPrivilegedPassthrough-$codecName"

    fun pushEncodedFrame(frame: EncodedVideoFrame) {
        if (frame.data.isEmpty() || !frame.codec.trim().equals(codecName, ignoreCase = true)) return
        if (!initialized.get()) return
        val direct = ByteBuffer.allocateDirect(frame.data.size)
        direct.put(frame.data)
        direct.flip()
        val frameType = if (frame.isKeyFrame) {
            EncodedImage.FrameType.VideoFrameKey
        } else {
            EncodedImage.FrameType.VideoFrameDelta
        }
        val image = EncodedImage.builder()
            .setBuffer(direct, null)
            .setEncodedWidth(frame.width)
            .setEncodedHeight(frame.height)
            .setCaptureTimeNs(frame.ptsUs * 1000L)
            .setFrameType(frameType)
            .setRotation(frame.rotation)
            .createEncodedImage()
        synchronized(callbackLock) {
            val cb = callback
            if (!initialized.get() || cb == null) {
                image.release()
                return
            }
            try {
                cb.onEncodedFrame(image, VideoEncoder.CodecSpecificInfo())
            } finally {
                image.release()
            }
        }
    }
}

/**
 * Lightweight 1 fps 16×16 heartbeat `VideoCapturer` that keeps libwebrtc's
 * `VideoStreamEncoder` initialized so `PassthroughVideoEncoder.initEncode`,
 * `setRateAllocation`, and PLI `VideoFrameKey` callbacks fire immediately
 * without duplicating actual frame encoding.
 */
class DaemonHeartbeatVideoCapturer : VideoCapturer {
    @Volatile private var observer: CapturerObserver? = null
    private var executor: ScheduledExecutorService? = null
    private var task: ScheduledFuture<*>? = null
    private val running = AtomicBoolean(false)

    override fun initialize(
        surfaceTextureHelper: SurfaceTextureHelper,
        applicationContext: Context,
        capturerObserver: CapturerObserver,
    ) {
        observer = capturerObserver
    }

    override fun startCapture(width: Int, height: Int, framerate: Int) {
        if (!running.compareAndSet(false, true)) return
        observer?.onCapturerStarted(true)
        val exec = Executors.newSingleThreadScheduledExecutor { r ->
            Thread(r, "deskpeer-priv-hb").apply { isDaemon = true }
        }
        executor = exec
        task = exec.scheduleAtFixedRate({
            if (!running.get()) return@scheduleAtFixedRate
            val obs = observer ?: return@scheduleAtFixedRate
            val buf = JavaI420Buffer.allocate(16, 16)
            val frame = VideoFrame(buf, 0, System.nanoTime())
            try {
                obs.onFrameCaptured(frame)
            } finally {
                frame.release()
            }
        }, 0L, 1_000L, TimeUnit.MILLISECONDS)
    }

    override fun changeCaptureFormat(width: Int, height: Int, framerate: Int) {
        // Actual resolution changes are handled inside DaemonVideoEncoder.
    }

    override fun stopCapture() {
        running.set(false)
        task?.cancel(true)
        task = null
        executor?.shutdownNow()
        executor = null
        observer?.onCapturerStopped()
    }

    override fun dispose() {
        stopCapture()
    }

    override fun isScreencast(): Boolean = true
}
