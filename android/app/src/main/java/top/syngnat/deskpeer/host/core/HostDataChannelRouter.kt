package top.syngnat.deskpeer.host.core

import android.content.Context
import android.os.Build
import java.io.File
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import org.webrtc.DataChannel
import top.syngnat.deskpeer.core.model.ControlMessage
import top.syngnat.deskpeer.core.model.MonitorInfo
import top.syngnat.deskpeer.core.model.Permissions
import top.syngnat.deskpeer.core.model.SessionKind
import top.syngnat.deskpeer.core.model.VideoSettings
import top.syngnat.deskpeer.core.model.Wire
import top.syngnat.deskpeer.core.session.AndroidLocalFsProvider
import top.syngnat.deskpeer.host.rootless.DeskPeerAccessibilityService
import java.nio.ByteBuffer
import java.security.MessageDigest
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.atomic.AtomicBoolean

internal object HostControlPermissions {
    fun canPerformSystemAction(isDesktopSession: Boolean, permissions: Permissions): Boolean =
        isDesktopSession && (permissions.mouse || permissions.keyboard)

    fun canToggleScreenOff(isDesktopSession: Boolean, permissions: Permissions): Boolean =
        isDesktopSession && permissions.screen && (permissions.mouse || permissions.keyboard)
}

/**
 * Manages all incoming DataChannels (`control`, `input`, `pointer`, `clipboard`, `fs`,
 * `files`, `audio-system`, `terminal`) for a live [HostSessionEngine].
 */
internal class HostDataChannelRouter(
    private val appContext: Context,
    private val scope: CoroutineScope,
    private val backend: AndroidHostBackend,
    private val deviceName: String,
    private val normalizedKind: String,
    private val isDesktopSession: Boolean,
    private val permissions: Permissions,
    private val defaultScreenOff: Boolean,
    private val allowRootSystemFs: () -> Boolean = { false },
    private val currentDisplayProvider: () -> HostDisplayInfo,
    private val onVideoSettings: (VideoSettings) -> Unit,
    private val onRequestMonitorsAndVideoStatus: () -> Unit,
    private val onScreenOffChanged: (Boolean) -> Unit,
) {
    private val channels = ConcurrentHashMap<String, DataChannel>()
    private val closed = AtomicBoolean(false)

    @Volatile private var clipboardEnabled: Boolean = permissions.clipboard
    @Volatile private var lastClipboardHash: ByteArray? = null
    private var clipboardJob: Job? = null
    @Volatile private var fsResponder: HostFsResponder? = null
    @Volatile private var terminalBridge: HostTerminalBridge? = null

    fun attach(channel: DataChannel) {
        if (closed.get()) {
            runCatching { channel.close() }
            return
        }
        val label = channel.label()
        channels[label] = channel
        channel.registerObserver(object : DataChannel.Observer {
            override fun onBufferedAmountChange(previousAmount: Long) = Unit
            override fun onStateChange() {
                if (channel.state() == DataChannel.State.OPEN) onChannelOpen(label)
            }

            override fun onMessage(buffer: DataChannel.Buffer) {
                val bytes = ByteArray(buffer.data.remaining()).also { buffer.data.duplicate().get(it) }
                onChannelMessage(label, bytes)
            }
        })
        if (channel.state() == DataChannel.State.OPEN) onChannelOpen(label)
    }

    fun setScreenOff(enabled: Boolean): Boolean {
        val result = backend.setScreenOff(enabled)
        return result.fold(
            onSuccess = { active ->
                onScreenOffChanged(active)
                sendControl(
                    ControlMessage(
                        type = Wire.CONTROL_SCREEN_OFF,
                        enabled = active,
                        screenOffSupported = Wire.CAPABILITY_SCREEN_OFF in backend.capabilities,
                        screenOffActive = active,
                    ),
                )
                true
            },
            onFailure = { err ->
                sendControl(
                    ControlMessage(
                        type = "error",
                        code = Wire.ERROR_CODE_SCREEN_OFF_UNSUPPORTED,
                        message = err.message ?: Wire.ERROR_CODE_SCREEN_OFF_UNSUPPORTED,
                    ),
                )
                false
            },
        )
    }

    fun sendMonitorsAndVideoStatus(
        display: HostDisplayInfo,
        config: HostVideoConfig,
        activeCodec: String,
        activeCodecs: List<String>,
        forceTurn: Boolean,
        maxBitrateKbps: Int,
    ) {
        sendControl(
            ControlMessage(
                type = "monitors",
                monitorId = 0,
                monitors = listOf(
                    MonitorInfo(
                        id = 0,
                        name = deviceName.ifBlank { "Android" },
                        width = display.width,
                        height = display.height,
                        refreshRate = display.refreshHz,
                        primary = true,
                        rotation = display.rotation,
                    ),
                ),
            ),
        )
        sendControl(
            ControlMessage(
                type = "video.status",
                transport = "webrtc-$activeCodec",
                relay = forceTurn,
                codec = activeCodec,
                codecs = activeCodecs,
                video = VideoSettings(
                    fps = config.fps,
                    width = config.width,
                    height = config.height,
                    codec = activeCodec,
                    maxBitrateKbps = maxBitrateKbps,
                ),
            ),
        )
    }

    fun sendControl(msg: ControlMessage): Boolean {
        val raw = Wire.json.encodeToString(ControlMessage.serializer(), msg).toByteArray(Charsets.UTF_8)
        return sendTextBytes(Wire.CHANNEL_CONTROL, raw)
    }

    fun closeChannelsOnRtcThread() {
        channels.values.forEach { ch ->
            runCatching { ch.unregisterObserver() }
            runCatching { ch.close() }
            runCatching { ch.dispose() }
        }
        channels.clear()
    }

    fun stopSubsystems() {
        if (!closed.compareAndSet(false, true)) return
        clipboardJob?.cancel()
        clipboardJob = null
        runCatching { backend.stopAudio() }
        runCatching { terminalBridge?.close() }
        terminalBridge = null
        runCatching { fsResponder?.close() }
        fsResponder = null
    }

    private fun onChannelOpen(label: String) {
        when (label) {
            Wire.CHANNEL_CONTROL -> {
                val privileged = backend.mode == HostMode.PRIVILEGED
                val screenOffSupported = Wire.CAPABILITY_SCREEN_OFF in backend.capabilities
                if (isDesktopSession && defaultScreenOff && screenOffSupported) {
                    backend.setScreenOff(true).onSuccess { onScreenOffChanged(it) }
                }
                sendControl(
                    ControlMessage(
                        type = "permissions",
                        permissions = permissions,
                        systemActions = if (isDesktopSession) Wire.supportedMobileSystemActions(privileged) else null,
                        screenOffSupported = screenOffSupported,
                        screenOffActive = backend.isScreenOff(),
                    ),
                )
                when {
                    normalizedKind == SessionKind.FILES ->
                        sendControl(ControlMessage(type = Wire.CONTROL_FILES_MODE, enabled = true))
                    normalizedKind == SessionKind.SHELL ->
                        sendControl(ControlMessage(type = Wire.CONTROL_TERMINAL_MODE, enabled = true, message = "/system/bin/sh"))
                    isDesktopSession -> onRequestMonitorsAndVideoStatus()
                }
            }
            Wire.CHANNEL_FS -> ensureFsResponder().onFsChannelOpen()
            Wire.CHANNEL_TERMINAL -> ensureTerminalBridge().onChannelOpen()
            Wire.CHANNEL_CLIPBOARD -> startClipboardLoop()
            Wire.CHANNEL_AUDIO_SYSTEM -> {
                if (permissions.audioSystem && Wire.CAPABILITY_AUDIO in backend.capabilities) {
                    backend.startAudio { pkt -> sendBinary(Wire.CHANNEL_AUDIO_SYSTEM, pkt, maxBuffered = 128 * 1024L) }
                }
            }
        }
    }

    private fun onChannelMessage(label: String, bytes: ByteArray) {
        when (label) {
            Wire.CHANNEL_CONTROL -> handleControlMessage(bytes)
            Wire.CHANNEL_INPUT, Wire.CHANNEL_POINTER -> handleInputMessage(bytes)
            Wire.CHANNEL_CLIPBOARD -> handleClipboardMessage(bytes)
            Wire.CHANNEL_FS -> ensureFsResponder().onFsMessage(bytes)
            Wire.CHANNEL_FILES -> ensureFsResponder().onFilesFrame(bytes)
            Wire.CHANNEL_TERMINAL -> ensureTerminalBridge().onMessage(bytes)
        }
    }

    private fun handleControlMessage(raw: ByteArray) {
        val msg = runCatching {
            Wire.json.decodeFromString(ControlMessage.serializer(), String(raw, Charsets.UTF_8))
        }.getOrNull() ?: return
        when (msg.type) {
            "video.settings" -> msg.video?.let(onVideoSettings)
            "system.action" -> {
                if (HostControlPermissions.canPerformSystemAction(isDesktopSession, permissions)) {
                    msg.action?.takeIf { it.isNotBlank() }?.let { act ->
                        scope.launch { backend.performSystemAction(act) }
                    }
                }
            }
            Wire.CONTROL_SCREEN_OFF -> {
                if (HostControlPermissions.canToggleScreenOff(isDesktopSession, permissions)) {
                    msg.enabled?.let { setScreenOff(it) }
                }
            }
            "keyframe.request" -> backend.requestKeyFrame()
            "clipboard.state" -> msg.enabled?.let { clipboardEnabled = it && permissions.clipboard }
            "audio.system" -> {
                if (msg.enabled == true && permissions.audioSystem) {
                    backend.startAudio { pkt -> sendBinary(Wire.CHANNEL_AUDIO_SYSTEM, pkt, maxBuffered = 128 * 1024L) }
                } else {
                    backend.stopAudio()
                }
            }
        }
    }

    private fun handleInputMessage(raw: ByteArray) {
        if (!isDesktopSession) return
        val ev = HostDataChannelFrames.decodeInputEvent(raw) ?: return
        val d = currentDisplayProvider()
        when (ev.type) {
            "mouse" -> if (permissions.mouse) backend.injectMouse(ev, d.width, d.height)
            "touch" -> if (permissions.mouse && Wire.CAPABILITY_MULTI_TOUCH in backend.capabilities) {
                backend.injectTouch(ev, d.width, d.height)
            }
            "key" -> if (permissions.keyboard) backend.injectKey(ev)
            "text" -> if (permissions.keyboard) ev.text?.takeIf { it.isNotEmpty() }?.let { txt ->
                lastClipboardHash = sha256(txt.toByteArray(Charsets.UTF_8))
                backend.injectText(txt)
            }
        }
    }

    private fun handleClipboardMessage(raw: ByteArray) {
        if (!permissions.clipboard || !clipboardEnabled) return
        val (kind, payload) = HostDataChannelFrames.decodeFrame(raw) ?: return
        if (kind != HostDataChannelFrames.CLIPBOARD_KIND_TEXT || payload.isEmpty() || payload.size > HostDataChannelFrames.MAX_CLIPBOARD_BYTES) {
            return
        }
        lastClipboardHash = sha256(payload)
        backend.writeClipboard(String(payload, Charsets.UTF_8))
    }

    private fun startClipboardLoop() {
        if (clipboardJob != null || !permissions.clipboard) return
        clipboardJob = scope.launch {
            while (isActive && !closed.get()) {
                delay(750L)
                if (!clipboardEnabled || DeskPeerAccessibilityService.isClipboardPasteSuppressed()) continue
                val text = runCatching { backend.readClipboard() }.getOrNull()?.takeIf { it.isNotEmpty() } ?: continue
                val payload = text.toByteArray(Charsets.UTF_8)
                if (payload.size > HostDataChannelFrames.MAX_CLIPBOARD_BYTES) continue
                val digest = sha256(payload)
                if (lastClipboardHash?.contentEquals(digest) == true) continue
                lastClipboardHash = digest
                sendBinary(
                    Wire.CHANNEL_CLIPBOARD,
                    HostDataChannelFrames.encodeFrame(HostDataChannelFrames.CLIPBOARD_KIND_TEXT, payload),
                    maxBuffered = 2L * 1024L * 1024L,
                )
            }
        }
    }

    private fun ensureFsResponder(): HostFsResponder = fsResponder ?: synchronized(this) {
        fsResponder ?: HostFsResponder(
            deviceName = deviceName,
            localFs = AndroidLocalFsProvider(appContext),
            isFilesAllowed = { permissions.files },
            sendFsRaw = { sendTextBytes(Wire.CHANNEL_FS, it) },
            sendFilesBinary = { sendBinary(Wire.CHANNEL_FILES, it, maxBuffered = Long.MAX_VALUE) },
            filesBufferedAmount = { channels[Wire.CHANNEL_FILES]?.bufferedAmount() ?: 0L },
            sendControl = ::sendControl,
            allowRootSystemFs = allowRootSystemFs,
            blockedDirs = { buildAppPrivateBlockedDirs(appContext) },
        ).also { fsResponder = it }
    }

    private fun buildAppPrivateBlockedDirs(context: Context): List<File> = buildList {
        context.applicationInfo?.dataDir?.takeIf { it.isNotBlank() }?.let { add(File(it)) }
        context.filesDir?.parentFile?.let { add(it) }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.N) {
            runCatching { context.dataDir }.getOrNull()?.let { add(it) }
        }
        val pkg = context.packageName
        if (pkg.isNotBlank()) {
            add(File("/data/data/$pkg"))
            add(File("/data/user/0/$pkg"))
            add(File("/data/user_de/0/$pkg"))
        }
    }

    private fun ensureTerminalBridge(): HostTerminalBridge = terminalBridge ?: synchronized(this) {
        terminalBridge ?: HostTerminalBridge(
            backend = backend,
            isTerminalAllowed = { permissions.terminal && Wire.CAPABILITY_SHELL in backend.capabilities },
            sendRaw = { sendTextBytes(Wire.CHANNEL_TERMINAL, it) },
        ).also { terminalBridge = it }
    }

    private fun sendTextBytes(label: String, raw: ByteArray): Boolean {
        val ch = channels[label] ?: return false
        if (ch.state() != DataChannel.State.OPEN) return false
        return runCatching { ch.send(DataChannel.Buffer(ByteBuffer.wrap(raw), false)) }.getOrDefault(false)
    }

    private fun sendBinary(label: String, raw: ByteArray, maxBuffered: Long): Boolean {
        val ch = channels[label] ?: return false
        if (ch.state() != DataChannel.State.OPEN || ch.bufferedAmount() > maxBuffered) return false
        return runCatching { ch.send(DataChannel.Buffer(ByteBuffer.wrap(raw), true)) }.getOrDefault(false)
    }

    private fun sha256(bytes: ByteArray): ByteArray = MessageDigest.getInstance("SHA-256").digest(bytes)
}
