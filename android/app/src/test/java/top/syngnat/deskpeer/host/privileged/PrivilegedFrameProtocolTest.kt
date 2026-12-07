package top.syngnat.deskpeer.host.privileged

import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Test
import top.syngnat.deskpeer.host.privileged.client.PrivilegedFrameProtocol
import top.syngnat.deskpeer.host.privileged.server.Dpa1PacketEncoder
import java.io.ByteArrayInputStream
import java.io.ByteArrayOutputStream
import java.io.EOFException
import java.io.IOException
import java.nio.ByteBuffer
import java.nio.ByteOrder

class PrivilegedFrameProtocolTest {
    @Test
    fun roundTripsMultipleFramesWithVideoMetadata() {
        val videoPayload = byteArrayOf(0x01, 0x02, 0x03, 0x7F, -128)
        val controlPayload = """{"cmd":"ping"}""".toByteArray(Charsets.UTF_8)

        val videoFrame = PrivilegedFrameProtocol.Frame(
            type = PrivilegedFrameProtocol.TYPE_VIDEO,
            flags = PrivilegedFrameProtocol.videoFlags("av1", isKeyFrame = true, rotationDegrees = 90),
            ptsUs = 123_456_789L,
            width = 1080,
            height = 2400,
            seq = 42,
            payload = videoPayload,
        )
        val controlFrame = PrivilegedFrameProtocol.Frame(
            type = PrivilegedFrameProtocol.TYPE_CONTROL,
            flags = 0,
            ptsUs = 0L,
            width = 0,
            height = 0,
            seq = 7,
            payload = controlPayload,
        )

        val baos = ByteArrayOutputStream()
        PrivilegedFrameProtocol.writeFrame(baos, videoFrame)
        PrivilegedFrameProtocol.writeFrame(baos, controlFrame)

        val bais = ByteArrayInputStream(baos.toByteArray())
        val decodedVideo = PrivilegedFrameProtocol.readFrame(bais)
        assertNotNull(decodedVideo)
        assertEquals(videoFrame, decodedVideo)
        assertTrue(decodedVideo!!.isKeyFrame)
        assertEquals("av1", decodedVideo.codecName)
        assertEquals(90, decodedVideo.rotationDegrees)

        val decodedCtrl = PrivilegedFrameProtocol.readFrame(bais)
        assertNotNull(decodedCtrl)
        assertEquals(controlFrame, decodedCtrl)
        assertFalse(decodedCtrl!!.isKeyFrame)

        // Clean EOF returns null.
        assertNull(PrivilegedFrameProtocol.readFrame(bais))
    }

    @Test
    fun rejectsCorruptMagicVersionTypeAndOversizedLength() {
        val valid = PrivilegedFrameProtocol.encode(
            PrivilegedFrameProtocol.Frame(
                type = PrivilegedFrameProtocol.TYPE_ACK,
                payload = byteArrayOf(1, 2, 3),
            ),
        )

        // Corrupt magic
        val badMagic = valid.copyOf().apply { this[0] = 'X'.code.toByte() }
        assertThrowsIO { PrivilegedFrameProtocol.readFrame(ByteArrayInputStream(badMagic)) }

        // Unsupported version
        val badVersion = valid.copyOf().apply { this[4] = 99 }
        assertThrowsIO { PrivilegedFrameProtocol.readFrame(ByteArrayInputStream(badVersion)) }

        // Unknown frame type
        val badType = valid.copyOf().apply { this[5] = 77 }
        assertThrowsIO { PrivilegedFrameProtocol.readFrame(ByteArrayInputStream(badType)) }

        // Negative / oversized payload length
        val badLen = valid.copyOf()
        ByteBuffer.wrap(badLen, 28, 4).order(ByteOrder.BIG_ENDIAN).putInt(PrivilegedFrameProtocol.MAX_PAYLOAD_BYTES + 1)
        assertThrowsIO { PrivilegedFrameProtocol.readFrame(ByteArrayInputStream(badLen)) }

        // Truncated header
        assertThrowsIO(EOFException::class.java) {
            PrivilegedFrameProtocol.readFrame(ByteArrayInputStream(valid.copyOf(10)))
        }
    }

    @Test
    fun dpa1AudioHeaderMatchesGoWireFormat() {
        val pcm = ByteArray(Dpa1PacketEncoder.CHUNK_BYTES) { (it and 0xFF).toByte() }
        val pkt = Dpa1PacketEncoder.encode(pcm, sequence = 19, sampleRate = 48_000, channels = 2, capturedAtMs = 1_733_500_000_123L)
        assertEquals(Dpa1PacketEncoder.HEADER_SIZE + pcm.size, pkt.size)
        assertEquals("DPA1", String(pkt, 0, 4, Charsets.US_ASCII))
        assertEquals(1.toByte(), pkt[4])
        assertEquals(1.toByte(), pkt[5])
        assertEquals(2.toByte(), pkt[6])
        assertEquals(0.toByte(), pkt[7])
        val bb = ByteBuffer.wrap(pkt).order(ByteOrder.BIG_ENDIAN)
        assertEquals(48_000, bb.getInt(8))
        assertEquals(19, bb.getInt(12))
        assertEquals(1_733_500_000_123L, bb.getLong(16))
        assertArrayEquals(pcm, pkt.copyOfRange(24, pkt.size))
    }

    private fun assertThrowsIO(expected: Class<out IOException> = IOException::class.java, block: () -> Unit) {
        try {
            block()
            fail("expected ${expected.simpleName} to be thrown")
        } catch (ex: Throwable) {
            assertTrue("unexpected exception type ${ex.javaClass.name}", expected.isInstance(ex))
        }
    }
}
