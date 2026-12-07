package top.syngnat.deskpeer.host.core

import org.webrtc.VideoCodecInfo
import org.webrtc.VideoEncoder
import org.webrtc.VideoEncoderFactory
import top.syngnat.deskpeer.core.model.InputEvent
import top.syngnat.deskpeer.core.model.Wire
import top.syngnat.deskpeer.core.session.roundEvenVideoDim
import java.nio.ByteBuffer
import java.nio.ByteOrder
import kotlin.math.max
import kotlin.math.min

/**
 * Wraps a WebRTC [VideoEncoderFactory] and restricts offered video codecs strictly to
 * DeskPeer's supported set (`AV1`, `VP9`, `VP8` — excluding H.264).
 */
class HostVideoEncoderFilter(
    private val delegate: VideoEncoderFactory,
) : VideoEncoderFactory {
    override fun createEncoder(info: VideoCodecInfo): VideoEncoder? {
        if (!isAllowedHostVideoCodec(info.name)) return null
        return delegate.createEncoder(info)
    }

    override fun getSupportedCodecs(): Array<VideoCodecInfo> {
        return delegate.supportedCodecs
            .filter { isAllowedHostVideoCodec(it.name) }
            .toTypedArray()
    }

    companion object {
        private val ALLOWED = setOf("av1", "vp9", "vp8")
        private val PREFERRED_ORDER = listOf("vp9", "vp8", "av1")

        fun isAllowedHostVideoCodec(name: String?): Boolean {
            val normalized = name?.trim()?.lowercase().orEmpty()
            return normalized in ALLOWED
        }

        fun probeSupportedCodecs(factory: VideoEncoderFactory): List<String> {
            val available = factory.supportedCodecs
                .mapNotNull { it.name?.trim()?.lowercase()?.takeIf { n -> n in ALLOWED } }
                .toSet()
            return PREFERRED_ORDER.filter { it in available }
                .ifEmpty { listOf("vp9", "vp8") }
        }

        fun selectDefaultCodec(codecs: List<String>, requested: String? = null): String {
            val clean = codecs.map { it.trim().lowercase() }.filter { it in ALLOWED }.distinct()
            val req = requested?.trim()?.lowercase().orEmpty()
            if (req.isNotEmpty() && req != "auto" && req in clean) return req
            for (pref in PREFERRED_ORDER) {
                if (pref in clean) return pref
            }
            return clean.firstOrNull() ?: "vp9"
        }

        fun intersectOfferedCodec(offered: String?, factorySupported: List<String>): String? {
            val norm = offered?.trim()?.lowercase().orEmpty()
            if (norm.isEmpty() || norm !in ALLOWED) return null
            val supportedSet = factorySupported.map { it.trim().lowercase() }.toSet()
            return norm.takeIf { it in supportedSet }
        }

        /**
         * Parses active (non-inactive, non-zero-port) `m=video` sections in the local Answer SDP
         * and intersects them with [expectedCodecs] so `video.status` always reflects actual
         * negotiated codecs.
         */
        fun resolveAnsweredCodecs(answerSdp: String, expectedCodecs: List<String>): List<String> {
            val expectedSet = expectedCodecs.map { it.trim().lowercase() }.toSet()
            val out = mutableListOf<String>()
            var inVideo = false
            var portZero = false
            var inactive = false
            var sectionCodec: String? = null

            fun flushSection() {
                if (inVideo && !portZero && !inactive) {
                    val c = sectionCodec
                    if (c != null && (expectedSet.isEmpty() || c in expectedSet)) {
                        out.add(c)
                    }
                }
            }

            for (rawLine in answerSdp.lineSequence()) {
                val line = rawLine.trim()
                if (line.startsWith("m=")) {
                    flushSection()
                    inVideo = line.startsWith("m=video ")
                    portZero = inVideo && line.split(' ').getOrNull(1) == "0"
                    inactive = false
                    sectionCodec = null
                    continue
                }
                if (!inVideo) continue
                if (line == "a=inactive") {
                    inactive = true
                    continue
                }
                if (sectionCodec == null && line.startsWith("a=rtpmap:")) {
                    val name = line.substringAfter(' ', "").substringBefore('/').trim().lowercase()
                    if (name in ALLOWED) sectionCodec = name
                }
            }
            flushSection()
            return out.distinct()
        }

        /**
         * Extracts the primary DeskPeer video codec (`av1` / `vp9` / `vp8`) for each `m=video`
         * section in an SDP offer, in exact m-line order.
         */
        fun parseOfferVideoCodecs(sdp: String): List<String> {
            val out = mutableListOf<String>()
            var inVideo = false
            var currentCodec: String? = null
            for (rawLine in sdp.lineSequence()) {
                val line = rawLine.trim()
                if (line.startsWith("m=")) {
                    if (inVideo) {
                        out.add(currentCodec ?: "vp9")
                    }
                    inVideo = line.startsWith("m=video ")
                    currentCodec = null
                    continue
                }
                if (!inVideo || currentCodec != null) continue
                if (line.startsWith("a=rtpmap:")) {
                    val codecSpec = line.substringAfter(' ', "")
                    val codecName = codecSpec.substringBefore('/').trim().lowercase()
                    if (codecName in ALLOWED) {
                        currentCodec = codecName
                    }
                }
            }
            if (inVideo) {
                out.add(currentCodec ?: "vp9")
            }
            return out
        }

        /**
         * Computes an aspect-preserving, even-dimension capture size for [display] given a
         * controller's requested [reqWidth] × [reqHeight] and [reqFps]. Handles portrait↔landscape
         * orientation mismatches by scaling against the short side `min(width, height)`.
         */
        fun normalizeVideoTarget(
            display: HostDisplayInfo,
            reqWidth: Int,
            reqHeight: Int,
            reqFps: Int,
            codec: String,
            maxBitrateKbps: Int,
        ): HostVideoConfig {
            val nativeW = display.width.takeIf { it > 0 } ?: 1080
            val nativeH = display.height.takeIf { it > 0 } ?: 2400
            val shortNative = min(nativeW, nativeH)
            val requestedShort = if (reqWidth > 0 && reqHeight > 0) {
                min(reqWidth, reqHeight)
            } else {
                shortNative
            }
            val targetShort = requestedShort.coerceIn(360, shortNative)
            val (outW, outH) = if (targetShort >= shortNative) {
                roundEvenVideoDim(nativeW.toDouble()) to roundEvenVideoDim(nativeH.toDouble())
            } else if (nativeH > nativeW) {
                val w = roundEvenVideoDim(targetShort.toDouble())
                val h = min(roundEvenVideoDim(nativeH.toDouble() * w / nativeW), nativeH)
                w to h
            } else {
                val h = roundEvenVideoDim(targetShort.toDouble())
                val w = min(roundEvenVideoDim(nativeW.toDouble() * h / nativeH), nativeW)
                w to h
            }
            val maxHz = display.refreshHz.takeIf { it in 24..120 } ?: 60
            val clampedFps = (if (reqFps > 0) reqFps else 30).coerceIn(10, maxHz)
            return HostVideoConfig(
                width = max(2, outW),
                height = max(2, outH),
                fps = clampedFps,
                maxBitrateKbps = maxBitrateKbps.coerceAtLeast(0),
                codec = codec,
                rotation = display.rotation,
            )
        }
    }
}

/**
 * Binary frame helper matching Go `internal/session/frame.go` (`[kind:1][length:4 BE][payload]`).
 */
internal object HostDataChannelFrames {
    const val CLIPBOARD_KIND_TEXT: Byte = 1
    const val INPUT_FRAME_KIND: Byte = 2
    const val MAX_CLIPBOARD_BYTES: Int = 1 shl 20

    fun encodeFrame(kind: Byte, payload: ByteArray): ByteArray {
        val out = ByteArray(5 + payload.size)
        out[0] = kind
        ByteBuffer.wrap(out, 1, 4).order(ByteOrder.BIG_ENDIAN).putInt(payload.size)
        System.arraycopy(payload, 0, out, 5, payload.size)
        return out
    }

    fun decodeFrame(raw: ByteArray): Pair<Byte, ByteArray>? {
        if (raw.size < 5) return null
        val size = ByteBuffer.wrap(raw, 1, 4).order(ByteOrder.BIG_ENDIAN).int
        if (size < 0 || size != raw.size - 5) return null
        return raw[0] to raw.copyOfRange(5, raw.size)
    }

    /**
     * Decodes an incoming `input`/`pointer` DataChannel payload, accepting both raw UTF-8 JSON
     * (Android/iOS controllers) and 5-byte framed (`kind=2`) JSON (Go desktop controller).
     */
    fun decodeInputEvent(raw: ByteArray): InputEvent? {
        if (raw.isEmpty() || raw.size > 64 * 1024) return null
        val jsonBytes = if (raw[0] == '{'.code.toByte()) {
            raw
        } else {
            val decoded = decodeFrame(raw) ?: return null
            if (decoded.first != INPUT_FRAME_KIND) return null
            decoded.second
        }
        return runCatching {
            Wire.json.decodeFromString(InputEvent.serializer(), String(jsonBytes, Charsets.UTF_8))
        }.getOrNull()
    }
}
