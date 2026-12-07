package top.syngnat.deskpeer.host.core

import java.nio.ByteBuffer
import java.nio.ByteOrder
import java.util.concurrent.atomic.AtomicInteger

data class DpaAudioPacket(
    val sampleRate: Int,
    val channels: Int,
    val sequence: Long,
    val capturedAtMs: Long,
    val pcmData: ByteArray,
) {
    override fun equals(other: Any?): Boolean {
        if (this === other) return true
        if (other !is DpaAudioPacket) return false
        return sampleRate == other.sampleRate &&
            channels == other.channels &&
            sequence == other.sequence &&
            capturedAtMs == other.capturedAtMs &&
            pcmData.contentEquals(other.pcmData)
    }

    override fun hashCode(): Int {
        var result = sampleRate
        result = 31 * result + channels
        result = 31 * result + sequence.hashCode()
        result = 31 * result + capturedAtMs.hashCode()
        result = 31 * result + pcmData.contentHashCode()
        return result
    }
}

/**
 * Encodes and decodes DeskPeer's binary PCM16 audio DataChannel packets (`DPA1`, 24-byte
 * big-endian header) byte-for-byte compatible with Go `internal/audio/packet.go`.
 */
class DpaAudioFramer(
    val sampleRate: Int = DEFAULT_SAMPLE_RATE,
    val channels: Int = DEFAULT_CHANNELS,
) {
    private val seq = AtomicInteger(0)

    init {
        require(channels == 1 || channels == 2) { "audio must be mono or stereo" }
        require(sampleRate in MIN_SAMPLE_RATE..MAX_SAMPLE_RATE) { "audio sample rate outside 8kHz..192kHz" }
    }

    fun nextPacket(
        pcmData: ByteArray,
        length: Int = pcmData.size,
        capturedAtMs: Long = System.currentTimeMillis(),
    ): ByteArray {
        val nextSeq = seq.getAndIncrement().toLong() and 0xFFFF_FFFFL
        return encode(
            pcmData = pcmData,
            length = length,
            sampleRate = sampleRate,
            channels = channels,
            sequence = nextSeq,
            capturedAtMs = capturedAtMs,
        )
    }

    fun resetSequence() {
        seq.set(0)
    }

    companion object {
        val MAGIC = byteArrayOf('D'.code.toByte(), 'P'.code.toByte(), 'A'.code.toByte(), '1'.code.toByte())
        const val VERSION: Byte = 1
        const val FORMAT_PCM16: Byte = 1
        const val HEADER_SIZE = 24
        const val MAX_PCM_BYTES = 256 shl 10
        const val MIN_SAMPLE_RATE = 8_000
        const val MAX_SAMPLE_RATE = 192_000
        const val DEFAULT_SAMPLE_RATE = 48_000
        const val DEFAULT_CHANNELS = 2

        fun encode(
            pcmData: ByteArray,
            length: Int = pcmData.size,
            sampleRate: Int = DEFAULT_SAMPLE_RATE,
            channels: Int = DEFAULT_CHANNELS,
            sequence: Long = 0L,
            capturedAtMs: Long = System.currentTimeMillis(),
        ): ByteArray {
            validate(sampleRate = sampleRate, channels = channels, length = length, bufferSize = pcmData.size)
            val out = ByteArray(HEADER_SIZE + length)
            System.arraycopy(MAGIC, 0, out, 0, MAGIC.size)
            out[4] = VERSION
            out[5] = FORMAT_PCM16
            out[6] = channels.toByte()
            out[7] = 0
            val header = ByteBuffer.wrap(out, 8, 16).order(ByteOrder.BIG_ENDIAN)
            header.putInt(sampleRate)
            header.putInt((sequence and 0xFFFF_FFFFL).toInt())
            header.putLong(capturedAtMs)
            System.arraycopy(pcmData, 0, out, HEADER_SIZE, length)
            return out
        }

        fun decode(packet: ByteArray): DpaAudioPacket {
            require(packet.size >= HEADER_SIZE) { "audio packet is too short" }
            for (i in MAGIC.indices) {
                require(packet[i] == MAGIC[i]) { "audio packet magic mismatch" }
            }
            require(packet[4] == VERSION && packet[5] == FORMAT_PCM16) {
                "unsupported audio packet version or format"
            }
            val channels = packet[6].toInt() and 0xFF
            val header = ByteBuffer.wrap(packet, 8, 16).order(ByteOrder.BIG_ENDIAN)
            val sampleRate = header.int
            val sequence = header.int.toLong() and 0xFFFF_FFFFL
            val capturedAtMs = header.long
            val payloadLen = packet.size - HEADER_SIZE
            validate(sampleRate = sampleRate, channels = channels, length = payloadLen, bufferSize = payloadLen)
            val payload = packet.copyOfRange(HEADER_SIZE, packet.size)
            return DpaAudioPacket(
                sampleRate = sampleRate,
                channels = channels,
                sequence = sequence,
                capturedAtMs = capturedAtMs,
                pcmData = payload,
            )
        }

        private fun validate(sampleRate: Int, channels: Int, length: Int, bufferSize: Int) {
            require(channels == 1 || channels == 2) { "audio must be mono or stereo" }
            require(sampleRate in MIN_SAMPLE_RATE..MAX_SAMPLE_RATE) {
                "audio sample rate is outside 8 kHz to 192 kHz"
            }
            require(length in 1..MAX_PCM_BYTES && length <= bufferSize && length % (2 * channels) == 0) {
                "audio data is not aligned PCM16 frames"
            }
        }
    }
}
