package top.syngnat.deskpeer.core.session

import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Test
import java.nio.ByteBuffer
import java.nio.ByteOrder

class ScreenFrameParserTest {
    @Test fun parsesDeskPeerJpegFrame() {
        val jpeg = byteArrayOf(0xff.toByte(), 0xd8.toByte(), 1, 2, 3)
        val buffer = ByteBuffer.allocate(ScreenFrameParser.HEADER_SIZE + jpeg.size).order(ByteOrder.BIG_ENDIAN)
        buffer.put(byteArrayOf('D'.code.toByte(), 'P'.code.toByte(), 'S'.code.toByte(), '1'.code.toByte()))
        buffer.putInt(42)
        buffer.putLong(123456789L)
        buffer.putShort(1920.toShort())
        buffer.putShort(1080.toShort())
        buffer.putShort(2.toShort())
        buffer.put(0)
        buffer.put(1)
        buffer.put(jpeg)
        val frame = ScreenFrameParser.parse(buffer.array())
        assertEquals(42L, frame.sequence)
        assertEquals(1920, frame.width)
        assertEquals(1080, frame.height)
        assertEquals(2, frame.monitorId)
        assertArrayEquals(jpeg, frame.jpeg)
    }

    @Test fun rejectsMissingMagic() {
        assertThrows(IllegalArgumentException::class.java) {
            ScreenFrameParser.parse(ByteArray(ScreenFrameParser.HEADER_SIZE + 1))
        }
    }
}
