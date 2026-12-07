package top.syngnat.deskpeer.host.privileged.client

import java.io.DataInputStream
import java.io.DataOutputStream
import java.io.EOFException
import java.io.IOException
import java.io.InputStream
import java.io.OutputStream
import java.nio.ByteBuffer
import java.nio.ByteOrder
import java.security.MessageDigest
import java.security.SecureRandom

/**
 * Compact 32-byte big-endian binary framing shared between the privileged
 * `app_process` server (UID 0 / 2000) and the DeskPeer Android app client over
 * an abstract Unix `LocalSocket`.
 */
object PrivilegedFrameProtocol {
    val MAGIC: ByteArray = byteArrayOf('D'.code.toByte(), 'P'.code.toByte(), 'P'.code.toByte(), '1'.code.toByte())
    const val VERSION: Byte = 1
    const val HEADER_SIZE: Int = 32
    const val MAX_PAYLOAD_BYTES: Int = 8 * 1024 * 1024
    const val MAX_AUTH_PAYLOAD_BYTES: Int = 256

    const val TYPE_AUTH: Byte = 1
    const val TYPE_VIDEO: Byte = 2
    const val TYPE_AUDIO: Byte = 3
    const val TYPE_CONTROL: Byte = 4
    const val TYPE_SHELL_DATA: Byte = 5
    const val TYPE_ACK: Byte = 6

    const val FLAG_KEYFRAME: Int = 0x0001
    const val FLAG_CODEC_VP9: Int = 0x0010
    const val FLAG_CODEC_VP8: Int = 0x0020
    const val FLAG_CODEC_AV1: Int = 0x0030
    const val FLAG_CODEC_MASK: Int = 0x00F0
    const val FLAG_ROTATION_SHIFT: Int = 8
    const val FLAG_ROTATION_MASK: Int = 0x0300

    data class Frame(
        val type: Byte,
        val flags: Int = 0,
        val ptsUs: Long = 0L,
        val width: Int = 0,
        val height: Int = 0,
        val seq: Int = 0,
        val payload: ByteArray = ByteArray(0),
    ) {
        val isKeyFrame: Boolean
            get() = (flags and FLAG_KEYFRAME) != 0

        val codecName: String
            get() = when (flags and FLAG_CODEC_MASK) {
                FLAG_CODEC_VP8 -> "vp8"
                FLAG_CODEC_AV1 -> "av1"
                else -> "vp9"
            }

        val rotationDegrees: Int
            get() = when ((flags and FLAG_ROTATION_MASK) ushr FLAG_ROTATION_SHIFT) {
                1 -> 90
                2 -> 180
                3 -> 270
                else -> 0
            }

        override fun equals(other: Any?): Boolean {
            if (this === other) return true
            if (other !is Frame) return false
            return type == other.type &&
                flags == other.flags &&
                ptsUs == other.ptsUs &&
                width == other.width &&
                height == other.height &&
                seq == other.seq &&
                payload.contentEquals(other.payload)
        }

        override fun hashCode(): Int {
            var result = type.toInt()
            result = 31 * result + flags
            result = 31 * result + ptsUs.hashCode()
            result = 31 * result + width
            result = 31 * result + height
            result = 31 * result + seq
            result = 31 * result + payload.contentHashCode()
            return result
        }
    }

    fun abstractSocketName(applicationId: String): String {
        val clean = applicationId.trim().ifEmpty { "top.syngnat.deskpeer" }
        return "deskpeer_priv_$clean"
    }

    fun videoFlags(codec: String, isKeyFrame: Boolean, rotationDegrees: Int): Int {
        var flags = when (codec.trim().lowercase()) {
            "vp8" -> FLAG_CODEC_VP8
            "av1" -> FLAG_CODEC_AV1
            else -> FLAG_CODEC_VP9
        }
        if (isKeyFrame) {
            flags = flags or FLAG_KEYFRAME
        }
        val rotCode = when (((rotationDegrees % 360) + 360) % 360) {
            90 -> 1
            180 -> 2
            270 -> 3
            else -> 0
        }
        return flags or (rotCode shl FLAG_ROTATION_SHIFT)
    }

    fun encode(frame: Frame): ByteArray {
        require(frame.payload.size <= MAX_PAYLOAD_BYTES) {
            "payload size ${frame.payload.size} exceeds $MAX_PAYLOAD_BYTES"
        }
        val buf = ByteBuffer.allocate(HEADER_SIZE + frame.payload.size).order(ByteOrder.BIG_ENDIAN)
        buf.put(MAGIC)
        buf.put(VERSION)
        buf.put(frame.type)
        buf.putShort((frame.flags and 0xFFFF).toShort())
        buf.putLong(frame.ptsUs)
        buf.putInt(frame.width)
        buf.putInt(frame.height)
        buf.putInt(frame.seq)
        buf.putInt(frame.payload.size)
        buf.put(frame.payload)
        return buf.array()
    }

    @Throws(IOException::class)
    fun writeFrame(out: OutputStream, frame: Frame) {
        val encoded = encode(frame)
        val dos = out as? DataOutputStream ?: DataOutputStream(out)
        dos.write(encoded)
        dos.flush()
    }

    @Throws(IOException::class)
    fun readAuthFrame(input: InputStream): Frame? = readFrame(input, MAX_AUTH_PAYLOAD_BYTES)

    @Throws(IOException::class)
    fun readFrame(input: InputStream, maxPayloadBytes: Int = MAX_PAYLOAD_BYTES): Frame? {
        val dis = input as? DataInputStream ?: DataInputStream(input)
        val header = ByteArray(HEADER_SIZE)
        var read = 0
        while (read < HEADER_SIZE) {
            val n = dis.read(header, read, HEADER_SIZE - read)
            if (n < 0) {
                if (read == 0) return null
                throw EOFException("truncated privileged frame header ($read/$HEADER_SIZE bytes)")
            }
            read += n
        }
        if (header[0] != MAGIC[0] || header[1] != MAGIC[1] || header[2] != MAGIC[2] || header[3] != MAGIC[3]) {
            throw IOException("corrupt privileged frame magic")
        }
        val version = header[4]
        if (version != VERSION) {
            throw IOException("unsupported privileged frame version: $version")
        }
        val buf = ByteBuffer.wrap(header).order(ByteOrder.BIG_ENDIAN)
        buf.position(5)
        val type = buf.get()
        if (type !in TYPE_AUTH..TYPE_ACK) {
            throw IOException("unknown privileged frame type: $type")
        }
        val flags = buf.short.toInt() and 0xFFFF
        val ptsUs = buf.long
        val width = buf.int
        val height = buf.int
        val seq = buf.int
        val len = buf.int
        val effectiveMax = maxPayloadBytes.coerceIn(0, MAX_PAYLOAD_BYTES)
        if (len < 0 || len > effectiveMax) {
            throw IOException("invalid privileged frame payload length: $len (max $effectiveMax)")
        }
        val payload = ByteArray(len)
        if (len > 0) {
            dis.readFully(payload)
        }
        return Frame(
            type = type,
            flags = flags,
            ptsUs = ptsUs,
            width = width,
            height = height,
            seq = seq,
            payload = payload,
        )
    }
}

/**
 * Dual-factor peer authenticator for privileged daemon Unix sockets:
 * 1) Kernel `SO_PEERCRED` UID must equal the DeskPeer app's UID;
 * 2) 32-byte shared secret must match in constant time (`MessageDigest.isEqual`).
 */
object PrivilegedAuthHandshake {
    const val SECRET_BYTES: Int = 32
    private val secureRandom = SecureRandom()

    enum class Result {
        ACCEPTED,
        INVALID_EXPECTED_UID,
        WRONG_UID,
        INVALID_SECRET_LENGTH,
        WRONG_SECRET,
    }

    fun generateSecret(): ByteArray = ByteArray(SECRET_BYTES).also { secureRandom.nextBytes(it) }

    fun encodeSecretHex(secret: ByteArray): String =
        secret.joinToString("") { "%02x".format(it.toInt() and 0xFF) }

    fun decodeSecretHex(hex: String): ByteArray? {
        val clean = hex.trim()
        if (clean.length != SECRET_BYTES * 2) return null
        val out = ByteArray(SECRET_BYTES)
        for (i in 0 until SECRET_BYTES) {
            val hi = Character.digit(clean[i * 2], 16)
            val lo = Character.digit(clean[i * 2 + 1], 16)
            if (hi < 0 || lo < 0) return null
            out[i] = ((hi shl 4) or lo).toByte()
        }
        return out
    }

    fun verifyPeerUid(peerUid: Int, expectedAppUid: Int): Result {
        if (expectedAppUid <= 0) return Result.INVALID_EXPECTED_UID
        if (peerUid <= 0 || peerUid != expectedAppUid) return Result.WRONG_UID
        return Result.ACCEPTED
    }

    fun verifyPeer(
        peerUid: Int,
        expectedAppUid: Int,
        receivedSecret: ByteArray,
        expectedSecret: ByteArray,
    ): Result {
        val uidResult = verifyPeerUid(peerUid, expectedAppUid)
        if (uidResult != Result.ACCEPTED) return uidResult
        if (receivedSecret.size != SECRET_BYTES || expectedSecret.size != SECRET_BYTES) {
            return Result.INVALID_SECRET_LENGTH
        }
        return if (MessageDigest.isEqual(receivedSecret, expectedSecret)) {
            Result.ACCEPTED
        } else {
            Result.WRONG_SECRET
        }
    }
}
