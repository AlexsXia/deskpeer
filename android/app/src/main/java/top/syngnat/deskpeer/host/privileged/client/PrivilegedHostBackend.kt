package top.syngnat.deskpeer.host.privileged.client

import android.content.Context
import android.os.SystemClock
import android.view.KeyEvent
import android.view.MotionEvent
import org.webrtc.EglBase
import org.webrtc.VideoCapturer
import org.webrtc.VideoEncoderFactory
import top.syngnat.deskpeer.core.model.InputEvent
import top.syngnat.deskpeer.host.core.AndroidHostBackend
import top.syngnat.deskpeer.host.core.HostDisplayInfo
import top.syngnat.deskpeer.host.core.HostMode
import top.syngnat.deskpeer.host.core.HostShellSession
import top.syngnat.deskpeer.host.core.HostVideoConfig
import top.syngnat.deskpeer.host.core.HostVideoSink
import top.syngnat.deskpeer.host.core.PrivilegedTransport
import top.syngnat.deskpeer.host.privileged.server.PrivilegedInputMapping
import kotlin.math.roundToInt

/**
 * Unified privileged `AndroidHostBackend` implementation orchestrating:
 *   `ShizukuBridge` > `RootAdbDaemonBridge(ROOT_SU)` > `RootAdbDaemonBridge(ADB_DAEMON)`.
 *
 * Advertises the full privileged capability set (`mobile_nav`,
 * `privileged_input`, `screen_off`, `multi_touch`, `audio`, `clipboard`,
 * `files`, `shell`) and handles mouse-to-touch, multi-touch, full keycode +
 * modifier tracking, scrcpy-style CJK text, physical screen-off, and shell.
 */
class PrivilegedHostBackend(
    private val context: Context,
    private val rightClickBackProvider: () -> Boolean = { true },
) : AndroidHostBackend {
    val shizukuBridge = ShizukuBridge(context)
    val daemonBridge = RootAdbDaemonBridge(context)

    private val pointerState = PrivilegedInputMapping.PointerStateMachine()
    private val modifierState = PrivilegedInputMapping.ModifierTracker()
    private var leftMouseDown: Boolean = false
    @Volatile private var activeSink: HostVideoSink? = null
    @Volatile private var passthroughFactory: PassthroughVideoEncoderFactory? = null
    @Volatile private var activeDaemonVideo: DaemonVideoState? = null

    override val mode: HostMode = HostMode.PRIVILEGED

    override val transport: PrivilegedTransport
        get() = when {
            shizukuBridge.isReady() -> PrivilegedTransport.SHIZUKU
            daemonBridge.isConnected() -> daemonBridge.transport
            daemonBridge.isSuAvailable() -> PrivilegedTransport.ROOT_SU
            else -> PrivilegedTransport.NONE
        }

    override val capabilities: Set<String> = PRIVILEGED_CAPABILITIES

    fun adbActivationCommand(): String = daemonBridge.currentAdbActivationCommand()

    fun connectAdbDaemon(tokenHex: String? = null): Boolean = daemonBridge.connectToAdbDaemon(tokenHex)

    override fun isReady(): Boolean =
        shizukuBridge.isReady() || daemonBridge.isConnected() || daemonBridge.isSuAvailable()

    override fun currentDisplayInfo(): HostDisplayInfo {
        if (shizukuBridge.isReady()) shizukuBridge.queryDisplayInfo()?.let { return it }
        if (daemonBridge.isConnected()) daemonBridge.queryDisplayInfo()?.let { return it }
        val dm = context.resources.displayMetrics
        return HostDisplayInfo(
            width = dm.widthPixels.takeIf { it > 0 } ?: 1080,
            height = dm.heightPixels.takeIf { it > 0 } ?: 2400,
            dpi = dm.densityDpi.takeIf { it > 0 } ?: 420,
            rotation = 0,
            refreshHz = 60,
        )
    }

    override fun videoEncoderFactory(eglContext: EglBase.Context?): VideoEncoderFactory? {
        if (shizukuBridge.isReady()) return null
        return passthroughFactory ?: PassthroughVideoEncoderFactory(
            onBitrateChanged = { bps -> daemonBridge.sendControlCommand("set_bitrate", { it.put("bitrate_bps", bps) }) },
            onKeyFrameRequested = { daemonBridge.sendControlCommand("request_keyframe") },
        ).also { passthroughFactory = it }
    }

    override suspend fun startVideo(
        config: HostVideoConfig,
        sink: HostVideoSink,
        eglContext: EglBase.Context?,
    ): VideoCapturer? {
        activeSink = sink
        if (shizukuBridge.isReady()) {
            val info = currentDisplayInfo()
            val capturer = shizukuBridge.createSurfaceVideoCapturer(info.dpi)
            if (capturer != null) {
                if (info.width != config.width || info.height != config.height || info.rotation != config.rotation) {
                    sink.onDisplayChanged(info)
                }
                return capturer
            }
        }
        if (!daemonBridge.ensureConnected()) {
            sink.onFatalError("privileged_daemon_unavailable")
            return null
        }
        val info = daemonBridge.queryDisplayInfo() ?: currentDisplayInfo()
        val codec = config.codec.ifBlank { "vp9" }
        val bitrateBps = (config.maxBitrateKbps.takeIf { it > 0 } ?: 4_000) * 1000
        daemonBridge.onVideoFallback = { reason -> sink.onFatalError(reason) }
        daemonBridge.onEncodedVideoFrame = { frame ->
            passthroughFactory?.pushEncodedFrame(frame)
            sink.onEncodedFrame(frame)
        }
        val reply = daemonBridge.sendControlCommand("start_video", { j ->
            j.put("codec", codec).put("width", config.width).put("height", config.height)
                .put("fps", config.fps).put("bitrate_bps", bitrateBps)
        }, awaitReply = true)
        if (reply == null || !reply.optBoolean("ok", false)) {
            sink.onFatalError("privileged_video_start_failed")
            return null
        }
        activeDaemonVideo = DaemonVideoState(codec, config.width, config.height, config.fps, bitrateBps, info.rotation)
        daemonBridge.onDisplayChanged = { updated, reconfigured ->
            if (reconfigured) {
                activeDaemonVideo = activeDaemonVideo?.copy(width = updated.width, height = updated.height, rotation = updated.rotation)
            }
            sink.onDisplayChanged(updated)
        }
        if (info.width != config.width || info.height != config.height || info.rotation != config.rotation) {
            sink.onDisplayChanged(info)
        }
        return DaemonHeartbeatVideoCapturer()
    }

    override suspend fun reconfigureVideo(config: HostVideoConfig) {
        if (shizukuBridge.isReady()) {
            val info = currentDisplayInfo()
            shizukuBridge.ensureBound()?.resizeDisplay(config.width, config.height, info.dpi)
            return
        }
        if (daemonBridge.isConnected()) {
            val codec = config.codec.ifBlank { "vp9" }
            val bitrateBps = (config.maxBitrateKbps.takeIf { it > 0 } ?: 4_000) * 1000
            if (shouldSkipDaemonReconfigure(activeDaemonVideo, codec, config.width, config.height, config.fps, bitrateBps, config.rotation)) {
                return
            }
            activeDaemonVideo = DaemonVideoState(codec, config.width, config.height, config.fps, bitrateBps, config.rotation)
            daemonBridge.sendControlCommand("reconfigure_video", { j ->
                j.put("codec", codec).put("width", config.width).put("height", config.height)
                    .put("fps", config.fps).put("bitrate_bps", bitrateBps)
            })
        }
    }

    override suspend fun stopVideo() {
        activeDaemonVideo = null
        if (shizukuBridge.isBound()) {
            runCatching { shizukuBridge.ensureBound()?.stopDisplay() }
        }
        if (daemonBridge.isConnected()) {
            daemonBridge.sendControlCommand("stop_video")
            daemonBridge.onEncodedVideoFrame = null
            daemonBridge.onDisplayChanged = null
        }
        activeSink = null
    }

    override fun requestKeyFrame() {
        if (daemonBridge.isConnected()) {
            daemonBridge.sendControlCommand("request_keyframe")
        }
    }

    override fun injectMouse(event: InputEvent, screenW: Int, screenH: Int): Result<Unit> {
        val action = event.action?.trim()?.lowercase() ?: return Result.success(Unit)
        val w = screenW.coerceAtLeast(1)
        val h = screenH.coerceAtLeast(1)
        val px = ((event.x ?: 0.5).coerceIn(0.0, 1.0) * (w - 1)).toFloat()
        val py = ((event.y ?: 0.5).coerceIn(0.0, 1.0) * (h - 1)).toFloat()

        if (action == "wheel") {
            return injectWheelSwipe(px, py, event.delta ?: 0, event.deltaX ?: 0, w, h)
        }
        val button = event.button?.trim()?.lowercase().orEmpty()
        if (button == "right" && rightClickBackProvider()) {
            return if (action == "down") performSystemAction("nav_back") else Result.success(Unit)
        }
        val now = SystemClock.uptimeMillis()
        val sample = PrivilegedInputMapping.TouchSample(id = 0, x = px, y = py, pressure = 1f)
        val motions = when (action) {
            "down" -> {
                leftMouseDown = true
                pointerState.applyTouch("down", listOf(sample), now)
            }
            "move" -> {
                if (!leftMouseDown) return Result.success(Unit)
                pointerState.applyTouch("move", listOf(sample), now)
            }
            "up" -> {
                leftMouseDown = false
                pointerState.applyTouch("up", listOf(sample), now)
            }
            else -> emptyList()
        }
        return dispatchMotions(motions)
    }

    override fun injectTouch(event: InputEvent, screenW: Int, screenH: Int): Result<Unit> {
        val w = screenW.coerceAtLeast(1)
        val h = screenH.coerceAtLeast(1)
        val samples = event.pointers.orEmpty().map { pt ->
            PrivilegedInputMapping.TouchSample(
                id = pt.id,
                x = (pt.x.coerceIn(0.0, 1.0) * (w - 1)).toFloat(),
                y = (pt.y.coerceIn(0.0, 1.0) * (h - 1)).toFloat(),
                pressure = pt.pressure?.toFloat()?.takeIf { it > 0f } ?: 1f,
            )
        }
        val motions = pointerState.applyTouch(event.action ?: "move", samples, SystemClock.uptimeMillis())
        return dispatchMotions(motions)
    }

    override fun injectKey(event: InputEvent): Result<Unit> {
        val mapping = PrivilegedInputMapping.mapKeyName(event.key) ?: return Result.success(Unit)
        val isDown = !event.action.equals("up", ignoreCase = true)
        val meta = modifierState.update(mapping.keyCode, isDown) or mapping.impliedMeta
        val androidAction = if (isDown) KeyEvent.ACTION_DOWN else KeyEvent.ACTION_UP
        val ok = when {
            shizukuBridge.isReady() -> shizukuBridge.injectKey(androidAction, mapping.keyCode, meta)
            daemonBridge.ensureConnected() -> daemonBridge.sendControlCommand("key", { j ->
                j.put("action", androidAction).put("key_code", mapping.keyCode).put("meta_state", meta)
            }) != null
            else -> false
        }
        return if (ok) Result.success(Unit) else Result.failure(IllegalStateException("privileged_key_failed"))
    }

    override fun injectText(text: String): Result<Unit> {
        if (text.isEmpty()) return Result.success(Unit)
        val ok = when {
            shizukuBridge.isReady() -> shizukuBridge.injectText(text)
            daemonBridge.ensureConnected() -> daemonBridge.sendControlCommand("text", { it.put("text", text) }) != null
            else -> false
        }
        return if (ok) Result.success(Unit) else Result.failure(IllegalStateException("privileged_text_failed"))
    }

    override fun performSystemAction(action: String): Result<Unit> {
        val ok = when {
            shizukuBridge.isReady() -> shizukuBridge.performSystemAction(action)
            daemonBridge.ensureConnected() -> daemonBridge.sendControlCommand("system_action", { it.put("action", action) }) != null
            else -> false
        }
        return if (ok) Result.success(Unit) else Result.failure(IllegalStateException("privileged_action_failed:$action"))
    }

    override fun setScreenOff(enabled: Boolean): Result<Boolean> {
        val ok = when {
            shizukuBridge.isReady() -> shizukuBridge.setScreenOff(enabled)
            daemonBridge.ensureConnected() -> daemonBridge.setScreenOff(enabled)
            else -> false
        }
        return if (ok) Result.success(isScreenOff()) else Result.failure(IllegalStateException("screen_off_unsupported"))
    }

    override fun isScreenOff(): Boolean = when {
        shizukuBridge.isBound() -> shizukuBridge.isScreenOff()
        daemonBridge.isConnected() -> daemonBridge.isScreenOff()
        else -> false
    }

    override fun startAudio(onPacket: (ByteArray) -> Unit): Boolean = when {
        shizukuBridge.isReady() -> shizukuBridge.startAudio(onPacket)
        daemonBridge.ensureConnected() -> {
            daemonBridge.onAudioPacket = onPacket
            val reply = daemonBridge.sendControlCommand("audio_start", awaitReply = true)
            reply?.optBoolean("ok", false) == true
        }
        else -> false
    }

    override fun stopAudio() {
        shizukuBridge.stopAudio()
        if (daemonBridge.isConnected()) {
            daemonBridge.sendControlCommand("audio_stop")
            daemonBridge.onAudioPacket = null
        }
    }

    override fun readClipboard(): String? = when {
        shizukuBridge.isReady() -> shizukuBridge.readClipboard()
        daemonBridge.ensureConnected() -> {
            val reply = daemonBridge.sendControlCommand("clipboard_get", awaitReply = true)
            reply?.takeIf { !it.isNull("text") }?.optString("text")
        }
        else -> null
    }

    override fun writeClipboard(text: String): Boolean = when {
        shizukuBridge.isReady() -> shizukuBridge.writeClipboard(text)
        daemonBridge.ensureConnected() -> {
            val reply = daemonBridge.sendControlCommand("clipboard_set", { it.put("text", text) }, awaitReply = true)
            reply?.optBoolean("ok", false) == true
        }
        else -> false
    }

    override fun openShell(
        cols: Int,
        rows: Int,
        onOutput: (ByteArray) -> Unit,
        onExit: (Int) -> Unit,
    ): HostShellSession? = when {
        shizukuBridge.isReady() -> shizukuBridge.openShell(cols, rows, onOutput, onExit)
        daemonBridge.ensureConnected() -> daemonBridge.openShell(cols, rows, onOutput, onExit)
        else -> null
    }

    override fun close() {
        activeDaemonVideo = null
        pointerState.reset()
        modifierState.reset()
        leftMouseDown = false
        if (isScreenOff()) {
            if (shizukuBridge.isBound()) runCatching { shizukuBridge.setScreenOff(false) }
            else if (daemonBridge.isConnected()) runCatching { daemonBridge.setScreenOff(false) }
        }
        stopAudio()
        shizukuBridge.close()
        daemonBridge.close()
        activeSink = null
    }

    private fun injectWheelSwipe(px: Float, py: Float, deltaY: Int, deltaX: Int, w: Int, h: Int): Result<Unit> {
        val dy = (deltaY.coerceIn(-480, 480) * 0.65f).roundToInt().toFloat()
        val dx = (deltaX.coerceIn(-480, 480) * 0.65f).roundToInt().toFloat()
        if (dy == 0f && dx == 0f) return Result.success(Unit)
        val endX = (px + dx).coerceIn(0f, (w - 1).toFloat())
        val endY = (py + dy).coerceIn(0f, (h - 1).toFloat())
        val midX = (px + endX) / 2f
        val midY = (py + endY) / 2f
        val okDown = dispatchRawTouch(MotionEvent.ACTION_DOWN, 1, intArrayOf(0), floatArrayOf(px), floatArrayOf(py), floatArrayOf(1f))
        val okMid = dispatchRawTouch(MotionEvent.ACTION_MOVE, 1, intArrayOf(0), floatArrayOf(midX), floatArrayOf(midY), floatArrayOf(1f))
        val okEnd = dispatchRawTouch(MotionEvent.ACTION_MOVE, 1, intArrayOf(0), floatArrayOf(endX), floatArrayOf(endY), floatArrayOf(1f))
        val okUp = dispatchRawTouch(MotionEvent.ACTION_UP, 1, intArrayOf(0), floatArrayOf(endX), floatArrayOf(endY), floatArrayOf(1f))
        return if (okDown && okMid && okEnd && okUp) Result.success(Unit)
        else Result.failure(IllegalStateException("privileged_wheel_failed"))
    }

    private fun dispatchMotions(motions: List<PrivilegedInputMapping.SynthesizedMotion>): Result<Unit> {
        var allOk = true
        for (m in motions) {
            if (!dispatchRawTouch(m.action, m.pointerCount, m.ids, m.xs, m.ys, m.pressures)) allOk = false
        }
        return if (allOk) Result.success(Unit) else Result.failure(IllegalStateException("privileged_touch_failed"))
    }

    private fun dispatchRawTouch(action: Int, count: Int, ids: IntArray, xs: FloatArray, ys: FloatArray, pressures: FloatArray): Boolean = when {
        shizukuBridge.isReady() -> shizukuBridge.injectTouch(action, count, ids, xs, ys, pressures)
        daemonBridge.ensureConnected() -> daemonBridge.injectTouch(action, count, ids, xs, ys, pressures)
        else -> false
    }

    internal data class DaemonVideoState(
        val codec: String,
        val width: Int,
        val height: Int,
        val fps: Int,
        val bitrateBps: Int,
        val rotation: Int,
    )

    companion object {
        internal fun shouldSkipDaemonReconfigure(
            current: DaemonVideoState?,
            codec: String,
            width: Int,
            height: Int,
            fps: Int,
            bitrateBps: Int,
            rotation: Int,
        ): Boolean = current != null &&
            current.codec.equals(codec, ignoreCase = true) &&
            current.width == width &&
            current.height == height &&
            current.fps == fps &&
            current.bitrateBps == bitrateBps &&
            current.rotation == rotation

        val PRIVILEGED_CAPABILITIES: Set<String> = linkedSetOf(
            "mobile_nav", "privileged_input", "screen_off", "multi_touch",
            "audio", "clipboard", "files", "shell",
        )
    }
}
