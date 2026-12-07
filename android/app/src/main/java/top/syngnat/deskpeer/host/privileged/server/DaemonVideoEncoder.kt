package top.syngnat.deskpeer.host.privileged.server

import android.media.MediaCodec
import android.media.MediaCodecInfo
import android.media.MediaCodecList
import android.media.MediaFormat
import android.os.Build
import android.os.Bundle
import android.view.Surface
import top.syngnat.deskpeer.host.privileged.client.PrivilegedFrameProtocol
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicInteger

/**
 * Hardware `MediaCodec` video encoder for the standalone `app_process`
 * privileged daemon (Root `su` / ADB). Mirrors the screen through
 * `DisplayCompat` directly onto the codec's input `Surface` and streams
 * VP9/VP8/AV1 encoded access units via `PrivilegedFrameProtocol`.
 */
class DaemonVideoEncoder(
    private val displayCompat: DisplayCompat,
    private val onEncodedFrame: (PrivilegedFrameProtocol.Frame) -> Unit,
    private val onFallbackNotice: (String) -> Unit,
) {
    private val running = AtomicBoolean(false)
    private val frameSeq = AtomicInteger(0)
    private val lock = Any()

    @Volatile private var codec: MediaCodec? = null
    @Volatile private var inputSurface: Surface? = null
    @Volatile private var workerThread: Thread? = null

    @Volatile private var activeCodecName: String = "vp9"
    @Volatile private var activeWidth: Int = 1080
    @Volatile private var activeHeight: Int = 1920
    @Volatile private var activeFps: Int = 60
    @Volatile private var activeBitrateBps: Int = 4_000_000
    @Volatile private var activeRotation: Int = 0
    @Volatile private var activeDpi: Int = 420

    fun start(
        requestedCodec: String,
        width: Int,
        height: Int,
        fps: Int,
        bitrateBps: Int,
        dpi: Int,
        rotation: Int,
    ): Boolean = synchronized(lock) {
        stopLocked()
        val safeW = evenDim(width.coerceAtLeast(320))
        val safeH = evenDim(height.coerceAtLeast(320))
        val safeFps = fps.coerceIn(10, 120)
        val safeBps = bitrateBps.coerceIn(500_000, 40_000_000)
        val safeDpi = dpi.coerceIn(120, 640)

        val candidates = codecPreferenceOrder(requestedCodec)
        var created: Pair<String, MediaCodec>? = null
        for (cand in candidates) {
            val mc = createAndConfigureCodec(cand, safeW, safeH, safeFps, safeBps)
            if (mc != null) {
                created = cand to mc
                break
            }
        }
        if (created == null) {
            onFallbackNotice("hardware_codec_unavailable_image_reader_fallback")
            return false
        }

        val (selectedName, mc) = created
        val surface = runCatching { mc.createInputSurface() }.getOrNull()
        if (surface == null) {
            runCatching { mc.release() }
            onFallbackNotice("codec_input_surface_failed")
            return false
        }
        if (!displayCompat.start(surface, safeW, safeH, safeDpi)) {
            runCatching { surface.release() }
            runCatching { mc.release() }
            onFallbackNotice("virtual_display_start_failed")
            return false
        }
        runCatching { mc.start() }.onFailure {
            displayCompat.stop()
            runCatching { surface.release() }
            runCatching { mc.release() }
            onFallbackNotice("codec_start_failed:${it.message}")
            return false
        }

        activeCodecName = selectedName
        activeWidth = safeW
        activeHeight = safeH
        activeFps = safeFps
        activeBitrateBps = safeBps
        activeDpi = safeDpi
        activeRotation = rotation
        codec = mc
        inputSurface = surface
        running.set(true)

        val thread = Thread({ drainLoop(mc, selectedName) }, "deskpeer-priv-venc").apply { isDaemon = true }
        workerThread = thread
        thread.start()
        return true
    }

    fun updateBitrate(bitrateBps: Int) {
        val safe = bitrateBps.coerceIn(500_000, 40_000_000)
        activeBitrateBps = safe
        val mc = codec ?: return
        runCatching {
            val params = Bundle().apply { putInt(MediaCodec.PARAMETER_KEY_VIDEO_BITRATE, safe) }
            mc.setParameters(params)
        }
    }

    fun requestKeyFrame() {
        val mc = codec ?: return
        runCatching {
            val params = Bundle().apply { putInt(MediaCodec.PARAMETER_KEY_REQUEST_SYNC_FRAME, 0) }
            mc.setParameters(params)
        }
    }

    fun reconfigureForRotation(newWidth: Int, newHeight: Int, newDpi: Int, newRotation: Int): Boolean {
        if (!running.get()) return false
        return start(activeCodecName, newWidth, newHeight, activeFps, activeBitrateBps, newDpi, newRotation)
    }

    fun stop() = synchronized(lock) {
        stopLocked()
    }

    private fun stopLocked() {
        running.set(false)
        displayCompat.stop()
        val mc = codec
        codec = null
        val surface = inputSurface
        inputSurface = null
        runCatching { mc?.signalEndOfInputStream() }
        workerThread?.interrupt()
        workerThread = null
        runCatching { mc?.stop() }
        runCatching { mc?.release() }
        runCatching { surface?.release() }
    }

    private fun drainLoop(mc: MediaCodec, codecName: String) {
        val info = MediaCodec.BufferInfo()
        var codecConfig: ByteArray? = null
        while (running.get()) {
            val outIndex = try {
                mc.dequeueOutputBuffer(info, 25_000L)
            } catch (_: Throwable) {
                break
            }
            if (outIndex < 0) continue
            try {
                val buf = mc.getOutputBuffer(outIndex)
                if (buf != null && info.size > 0) {
                    buf.position(info.offset)
                    buf.limit(info.offset + info.size)
                    val bytes = ByteArray(info.size)
                    buf.get(bytes)
                    val isConfig = (info.flags and MediaCodec.BUFFER_FLAG_CODEC_CONFIG) != 0
                    val isKey = (info.flags and MediaCodec.BUFFER_FLAG_KEY_FRAME) != 0
                    if (isConfig) {
                        codecConfig = bytes
                    } else {
                        val payload = if (isKey && codecConfig != null) {
                            ByteArray(codecConfig!!.size + bytes.size).also { merged ->
                                System.arraycopy(codecConfig!!, 0, merged, 0, codecConfig!!.size)
                                System.arraycopy(bytes, 0, merged, codecConfig!!.size, bytes.size)
                            }
                        } else {
                            bytes
                        }
                        val flags = PrivilegedFrameProtocol.videoFlags(codecName, isKey, activeRotation)
                        onEncodedFrame(
                            PrivilegedFrameProtocol.Frame(
                                type = PrivilegedFrameProtocol.TYPE_VIDEO,
                                flags = flags,
                                ptsUs = info.presentationTimeUs,
                                width = activeWidth,
                                height = activeHeight,
                                seq = frameSeq.getAndIncrement(),
                                payload = payload,
                            ),
                        )
                    }
                }
            } finally {
                runCatching { mc.releaseOutputBuffer(outIndex, false) }
            }
        }
    }

    private fun createAndConfigureCodec(
        codecName: String,
        width: Int,
        height: Int,
        fps: Int,
        bitrateBps: Int,
    ): MediaCodec? {
        val mime = mimeForCodec(codecName)
        val selectedHwName = findHardwareEncoderName(mime)
        val mc = runCatching {
            if (selectedHwName != null) MediaCodec.createByCodecName(selectedHwName)
            else MediaCodec.createEncoderByType(mime)
        }.getOrNull() ?: return null

        val format = MediaFormat.createVideoFormat(mime, width, height).apply {
            setInteger(MediaFormat.KEY_COLOR_FORMAT, MediaCodecInfo.CodecCapabilities.COLOR_FormatSurface)
            setInteger(MediaFormat.KEY_BIT_RATE, bitrateBps)
            setInteger(MediaFormat.KEY_FRAME_RATE, fps)
            setInteger(MediaFormat.KEY_I_FRAME_INTERVAL, 5)
            setInteger(MediaFormat.KEY_BITRATE_MODE, MediaCodecInfo.EncoderCapabilities.BITRATE_MODE_CBR)
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                setInteger(MediaFormat.KEY_LOW_LATENCY, 1)
            }
        }
        val configured = runCatching {
            mc.configure(format, null, null, MediaCodec.CONFIGURE_FLAG_ENCODE)
            true
        }.getOrDefault(false)
        if (!configured) {
            runCatching { mc.release() }
            return null
        }
        return mc
    }

    private fun findHardwareEncoderName(mime: String): String? {
        val list = runCatching { MediaCodecList(MediaCodecList.REGULAR_CODECS).codecInfos }.getOrNull() ?: return null
        return list.firstOrNull { info ->
            if (!info.isEncoder) return@firstOrNull false
            if (!info.supportedTypes.any { it.equals(mime, ignoreCase = true) }) return@firstOrNull false
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                info.isHardwareAccelerated
            } else {
                !info.name.startsWith("OMX.google.", ignoreCase = true) &&
                    !info.name.startsWith("c2.android.", ignoreCase = true)
            }
        }?.name
    }

    companion object {
        private fun mimeForCodec(name: String): String = when (name.trim().lowercase()) {
            "vp8" -> MediaFormat.MIMETYPE_VIDEO_VP8
            "av1" -> "video/av01"
            else -> MediaFormat.MIMETYPE_VIDEO_VP9
        }

        private fun codecPreferenceOrder(requested: String): List<String> = when (requested.trim().lowercase()) {
            "av1" -> listOf("av1", "vp9", "vp8")
            "vp8" -> listOf("vp8", "vp9")
            else -> listOf("vp9", "vp8", "av1")
        }

        private fun evenDim(v: Int): Int = (v.coerceAtLeast(2)) and 1.inv()
    }
}
