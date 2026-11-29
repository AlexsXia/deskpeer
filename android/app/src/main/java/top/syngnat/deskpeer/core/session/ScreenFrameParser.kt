package top.syngnat.deskpeer.core.session

import java.nio.ByteBuffer
import java.nio.ByteOrder

data class ScreenFrame(
    val sequence: Long,
    val capturedMs: Long,
    val width: Int,
    val height: Int,
    val monitorId: Int,
    val flags: Int,
    val version: Int,
    val jpeg: ByteArray,
)

object ScreenFrameParser {
    const val HEADER_SIZE = 24
    private val magic = byteArrayOf('D'.code.toByte(), 'P'.code.toByte(), 'S'.code.toByte(), '1'.code.toByte())

    fun parse(data: ByteArray): ScreenFrame {
        require(data.size > HEADER_SIZE) { "screen frame has no JPEG payload" }
        require(data[0] == magic[0] && data[1] == magic[1] && data[2] == magic[2] && data[3] == magic[3]) {
            "screen frame magic mismatch"
        }
        val buffer = ByteBuffer.wrap(data).order(ByteOrder.BIG_ENDIAN)
        val sequence = buffer.getInt(4).toLong() and 0xffffffffL
        val capturedMs = buffer.getLong(8)
        val width = buffer.getShort(16).toInt() and 0xffff
        val height = buffer.getShort(18).toInt() and 0xffff
        val monitorId = buffer.getShort(20).toInt() and 0xffff
        val flags = data[22].toInt() and 0xff
        val version = data[23].toInt() and 0xff
        require(version == 1) { "unsupported screen frame version $version" }
        require(width > 0 && height > 0) { "screen frame has invalid dimensions" }
        return ScreenFrame(
            sequence = sequence,
            capturedMs = capturedMs,
            width = width,
            height = height,
            monitorId = monitorId,
            flags = flags,
            version = version,
            jpeg = data.copyOfRange(HEADER_SIZE, data.size),
        )
    }
}
