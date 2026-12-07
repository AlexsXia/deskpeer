package top.syngnat.deskpeer.host.rootless

import android.Manifest
import android.annotation.SuppressLint
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.hardware.display.DisplayManager
import android.media.AudioAttributes
import android.media.AudioFormat
import android.media.AudioPlaybackCaptureConfiguration
import android.media.AudioRecord
import android.media.projection.MediaProjection
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.util.DisplayMetrics
import android.view.Display
import android.view.Surface
import android.view.WindowManager
import androidx.core.content.ContextCompat
import org.webrtc.EglBase
import org.webrtc.ScreenCapturerAndroid
import org.webrtc.VideoCapturer
import org.webrtc.VideoEncoderFactory
import top.syngnat.deskpeer.core.model.InputEvent
import top.syngnat.deskpeer.core.model.Wire
import top.syngnat.deskpeer.host.core.AndroidHostBackend
import top.syngnat.deskpeer.host.core.DpaAudioFramer
import top.syngnat.deskpeer.host.core.HostDisplayInfo
import top.syngnat.deskpeer.host.core.HostMode
import top.syngnat.deskpeer.host.core.HostShellSession
import top.syngnat.deskpeer.host.core.HostVideoConfig
import top.syngnat.deskpeer.host.core.HostVideoSink
import top.syngnat.deskpeer.host.core.PrivilegedTransport
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicReference

/**
 * Rootless [AndroidHostBackend] built on standard Android APIs:
 * - Screen capture via `MediaProjection` + WebRTC [ScreenCapturerAndroid]
 * - Input & navigation via [DeskPeerAccessibilityService] + [MouseGestureTranslator]
 * - Internal playback audio via Android 10+ [AudioPlaybackCaptureConfiguration] framed with [DpaAudioFramer]
 * - Clipboard via [ClipboardManager]
 */
class RootlessHostBackend(
    context: Context,
    rightClickBackProvider: () -> Boolean = { true },
    private val onConsentChanged: () -> Unit = {},
) : AndroidHostBackend {
    private val appContext = context.applicationContext
    private val mainHandler = Handler(Looper.getMainLooper())
    private val translator = MouseGestureTranslator(rightClickBackProvider = rightClickBackProvider)
    private val audioRunning = AtomicBoolean(false)
    private val consentRef = AtomicReference<Intent?>(null)

    @Volatile private var activeCapturer: ScreenCapturerAndroid? = null
    @Volatile private var activeSink: HostVideoSink? = null
    @Volatile private var lastReportedDisplay: HostDisplayInfo? = null
    private var displayListener: DisplayManager.DisplayListener? = null
    private var audioThread: Thread? = null
    @Volatile private var audioRecord: AudioRecord? = null

    override val mode: HostMode = HostMode.ROOTLESS
    override val transport: PrivilegedTransport = PrivilegedTransport.NONE

    override val capabilities: Set<String>
        get() = buildSet {
            add(Wire.CAPABILITY_MOBILE_NAV)
            add(Wire.CAPABILITY_CLIPBOARD)
            add(Wire.CAPABILITY_FILES)
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q && hasRecordAudioPermission()) {
                add(Wire.CAPABILITY_AUDIO)
            }
        }

    fun setMediaProjectionConsent(data: Intent?) {
        consentRef.set(data?.let(::Intent))
        onConsentChanged()
    }

    fun hasMediaProjectionConsent(): Boolean = consentRef.get() != null

    fun isAccessibilityReady(): Boolean = DeskPeerAccessibilityService.isRunning()

    override fun isReady(): Boolean = consentRef.get() != null

    override fun currentDisplayInfo(): HostDisplayInfo {
        val dm = appContext.getSystemService(DisplayManager::class.java)
        val display = dm?.getDisplay(Display.DEFAULT_DISPLAY)
        val rotation = rotationToDegrees(display?.rotation ?: Surface.ROTATION_0)
        val refreshHz = display?.refreshRate?.toInt()?.coerceIn(24, 120) ?: 60
        val wm = appContext.getSystemService(WindowManager::class.java)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R && wm != null) {
            val bounds = wm.currentWindowMetrics.bounds
            val dpi = appContext.resources.displayMetrics.densityDpi.takeIf { it > 0 } ?: 420
            return HostDisplayInfo(
                width = bounds.width().takeIf { it > 0 } ?: 1080,
                height = bounds.height().takeIf { it > 0 } ?: 2400,
                dpi = dpi,
                rotation = rotation,
                refreshHz = refreshHz,
            )
        }
        val metrics = DisplayMetrics()
        @Suppress("DEPRECATION")
        display?.getRealMetrics(metrics)
        return HostDisplayInfo(
            width = metrics.widthPixels.takeIf { it > 0 } ?: 1080,
            height = metrics.heightPixels.takeIf { it > 0 } ?: 2400,
            dpi = metrics.densityDpi.takeIf { it > 0 } ?: 420,
            rotation = rotation,
            refreshHz = refreshHz,
        )
    }

    override fun videoEncoderFactory(eglContext: EglBase.Context?): VideoEncoderFactory? = null

    override suspend fun startVideo(
        config: HostVideoConfig,
        sink: HostVideoSink,
        eglContext: EglBase.Context?,
    ): VideoCapturer? {
        // Android 14+ MediaProjection consent tokens are strictly single-use: atomically consume.
        val consent = consentRef.getAndSet(null)
        onConsentChanged()
        if (consent == null) {
            sink.onFatalError("media_projection_consent_missing")
            return null
        }
        activeSink = sink
        val initialDisplay = currentDisplayInfo()
        lastReportedDisplay = initialDisplay
        sink.onDisplayChanged(initialDisplay)
        registerDisplayListener()

        val callback = object : MediaProjection.Callback() {
            override fun onStop() {
                consentRef.set(null)
                onConsentChanged()
                sink.onFatalError("media_projection_stopped")
            }
        }
        val capturer = ScreenCapturerAndroid(consent, callback)
        activeCapturer = capturer
        return capturer
    }

    override suspend fun reconfigureVideo(config: HostVideoConfig) = Unit

    override suspend fun stopVideo() {
        stopAudio()
        unregisterDisplayListener()
        consentRef.set(null)
        onConsentChanged()
        activeCapturer = null
        activeSink = null
        lastReportedDisplay = null
        translator.reset()
    }

    override fun requestKeyFrame() = Unit

    override fun injectMouse(event: InputEvent, screenW: Int, screenH: Int): Result<Unit> {
        val gestures = translator.onMouseEvent(event, screenW, screenH)
        if (gestures.isEmpty()) return Result.success(Unit)
        val service = DeskPeerAccessibilityService.current()
            ?: return Result.failure(IllegalStateException("accessibility_service_not_enabled"))
        for (gesture in gestures) {
            val res = service.executeGesture(gesture)
            if (res.isFailure) return res
        }
        return Result.success(Unit)
    }

    override fun injectTouch(event: InputEvent, screenW: Int, screenH: Int): Result<Unit> =
        Result.failure(UnsupportedOperationException("multi_touch_requires_privileged_mode"))

    override fun injectKey(event: InputEvent): Result<Unit> {
        val service = DeskPeerAccessibilityService.current()
            ?: return Result.failure(IllegalStateException("accessibility_service_not_enabled"))
        return service.injectKey(event)
    }

    override fun injectText(text: String): Result<Unit> {
        val service = DeskPeerAccessibilityService.current()
            ?: return Result.failure(IllegalStateException("accessibility_service_not_enabled"))
        return service.injectText(text)
    }

    override fun performSystemAction(action: String): Result<Unit> {
        val service = DeskPeerAccessibilityService.current()
            ?: return Result.failure(IllegalStateException("accessibility_service_not_enabled"))
        return service.performSystemAction(action)
    }

    override fun setScreenOff(enabled: Boolean): Result<Boolean> =
        Result.failure(UnsupportedOperationException(Wire.ERROR_CODE_SCREEN_OFF_UNSUPPORTED))

    override fun isScreenOff(): Boolean = false

    @SuppressLint("MissingPermission")
    override fun startAudio(onPacket: (ByteArray) -> Unit): Boolean {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.Q || !hasRecordAudioPermission()) return false
        val projection = activeCapturer?.mediaProjection ?: return false
        if (!audioRunning.compareAndSet(false, true)) return true
        return runCatching {
            val playbackConfig = AudioPlaybackCaptureConfiguration.Builder(projection)
                .addMatchingUsage(AudioAttributes.USAGE_MEDIA)
                .addMatchingUsage(AudioAttributes.USAGE_GAME)
                .addMatchingUsage(AudioAttributes.USAGE_UNKNOWN)
                .build()
            val format = AudioFormat.Builder()
                .setEncoding(AudioFormat.ENCODING_PCM_16BIT)
                .setSampleRate(AUDIO_SAMPLE_RATE)
                .setChannelMask(AudioFormat.CHANNEL_IN_STEREO)
                .build()
            val frameBytes = AUDIO_SAMPLE_RATE * AUDIO_CHANNELS * 2 / 50 // 20ms PCM16 stereo = 3840 bytes
            val minBuf = AudioRecord.getMinBufferSize(
                AUDIO_SAMPLE_RATE,
                AudioFormat.CHANNEL_IN_STEREO,
                AudioFormat.ENCODING_PCM_16BIT,
            ).coerceAtLeast(frameBytes * 2)
            val record = AudioRecord.Builder()
                .setAudioFormat(format)
                .setBufferSizeInBytes(minBuf)
                .setAudioPlaybackCaptureConfig(playbackConfig)
                .build()
            if (record.state != AudioRecord.STATE_INITIALIZED) {
                record.release()
                audioRunning.set(false)
                return false
            }
            audioRecord = record
            record.startRecording()
            val framer = DpaAudioFramer(channels = AUDIO_CHANNELS, sampleRate = AUDIO_SAMPLE_RATE)
            val thread = Thread({
                val buf = ByteArray(frameBytes)
                while (audioRunning.get()) {
                    val read = runCatching { record.read(buf, 0, buf.size) }.getOrDefault(-1)
                    if (read <= 0) break
                    val aligned = read - (read % (AUDIO_CHANNELS * 2))
                    if (aligned > 0) {
                        onPacket(framer.nextPacket(buf, length = aligned))
                    }
                }
            }, "deskpeer-rootless-audio").apply { isDaemon = true }
            audioThread = thread
            thread.start()
            true
        }.getOrElse {
            stopAudio()
            false
        }
    }

    override fun stopAudio() {
        audioRunning.set(false)
        val record = audioRecord
        audioRecord = null
        runCatching { record?.stop() }
        runCatching { record?.release() }
        audioThread?.interrupt()
        audioThread = null
    }

    override fun readClipboard(): String? {
        val cm = appContext.getSystemService(ClipboardManager::class.java) ?: return null
        val clip = runCatching { cm.primaryClip }.getOrNull() ?: return null
        if (clip.itemCount <= 0) return null
        return runCatching { clip.getItemAt(0).coerceToText(appContext)?.toString() }.getOrNull()
    }

    override fun writeClipboard(text: String): Boolean {
        val cm = appContext.getSystemService(ClipboardManager::class.java) ?: return false
        return runCatching {
            cm.setPrimaryClip(ClipData.newPlainText("DeskPeer", text))
            true
        }.getOrDefault(false)
    }

    override fun openShell(
        cols: Int,
        rows: Int,
        onOutput: (ByteArray) -> Unit,
        onExit: (Int) -> Unit,
    ): HostShellSession? = null

    override fun close() {
        stopAudio()
        unregisterDisplayListener()
        activeCapturer = null
        activeSink = null
        translator.reset()
    }

    private fun registerDisplayListener() {
        unregisterDisplayListener()
        val dm = appContext.getSystemService(DisplayManager::class.java) ?: return
        val listener = object : DisplayManager.DisplayListener {
            override fun onDisplayAdded(displayId: Int) = Unit
            override fun onDisplayRemoved(displayId: Int) = Unit
            override fun onDisplayChanged(displayId: Int) {
                if (displayId != Display.DEFAULT_DISPLAY) return
                val updated = currentDisplayInfo()
                if (updated != lastReportedDisplay) {
                    lastReportedDisplay = updated
                    activeSink?.onDisplayChanged(updated)
                }
            }
        }
        displayListener = listener
        dm.registerDisplayListener(listener, mainHandler)
    }

    private fun unregisterDisplayListener() {
        val listener = displayListener ?: return
        displayListener = null
        val dm = appContext.getSystemService(DisplayManager::class.java) ?: return
        runCatching { dm.unregisterDisplayListener(listener) }
    }

    private fun hasRecordAudioPermission(): Boolean =
        ContextCompat.checkSelfPermission(appContext, Manifest.permission.RECORD_AUDIO) == PackageManager.PERMISSION_GRANTED

    private fun rotationToDegrees(surfaceRotation: Int): Int = when (surfaceRotation) {
        Surface.ROTATION_90 -> 90
        Surface.ROTATION_180 -> 180
        Surface.ROTATION_270 -> 270
        else -> 0
    }

    private companion object {
        const val AUDIO_SAMPLE_RATE = 48_000
        const val AUDIO_CHANNELS = 2
    }
}
