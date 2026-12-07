package top.syngnat.deskpeer.host.core

import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.nio.ByteBuffer
import java.nio.ByteOrder

class DpaAudioFramerTest {
    @Test fun encodesExact24ByteBigEndianDpa1HeaderAndIncrementsSequence() {
        val pcm = ByteArray(16) { idx -> (idx + 1).toByte() }
        val framer = DpaAudioFramer(sampleRate = 48_000, channels = 2)

        val pkt1 = framer.nextPacket(pcm, capturedAtMs = 1_733_500_000_123L)
        assertEquals(DpaAudioFramer.HEADER_SIZE + pcm.size, pkt1.size)
        assertEquals('D'.code.toByte(), pkt1[0])
        assertEquals('P'.code.toByte(), pkt1[1])
        assertEquals('A'.code.toByte(), pkt1[2])
        assertEquals('1'.code.toByte(), pkt1[3])
        assertEquals(DpaAudioFramer.VERSION, pkt1[4])
        assertEquals(DpaAudioFramer.FORMAT_PCM16, pkt1[5])
        assertEquals(2.toByte(), pkt1[6])
        assertEquals(0.toByte(), pkt1[7])

        val bb = ByteBuffer.wrap(pkt1).order(ByteOrder.BIG_ENDIAN)
        assertEquals(48_000, bb.getInt(8))
        assertEquals(0, bb.getInt(12))
        assertEquals(1_733_500_000_123L, bb.getLong(16))
        assertArrayEquals(pcm, pkt1.copyOfRange(24, pkt1.size))

        val decoded = DpaAudioFramer.decode(pkt1)
        assertEquals(2, decoded.channels)
        assertEquals(48_000, decoded.sampleRate)
        assertEquals(0L, decoded.sequence)
        assertEquals(1_733_500_000_123L, decoded.capturedAtMs)
        assertArrayEquals(pcm, decoded.pcmData)

        val pkt2 = framer.nextPacket(pcm, capturedAtMs = 1_733_500_000_143L)
        val decoded2 = DpaAudioFramer.decode(pkt2)
        assertEquals(1L, decoded2.sequence)
    }

    @Test fun rejectsInvalidHeadersAndUnalignedPayloads() {
        val valid = DpaAudioFramer.encode(
            pcmData = byteArrayOf(1, 2, 3, 4),
            sampleRate = 48_000,
            channels = 1,
            sequence = 7L,
            capturedAtMs = 100L,
        )
        assertEquals(7L, DpaAudioFramer.decode(valid).sequence)

        val badMagic = valid.copyOf().apply { this[0] = 'X'.code.toByte() }
        assertTrue(runCatching { DpaAudioFramer.decode(badMagic) }.isFailure)

        val unaligned = valid.copyOf(valid.size - 1)
        assertTrue(runCatching { DpaAudioFramer.decode(unaligned) }.isFailure)

        val emptyPayload = valid.copyOf(DpaAudioFramer.HEADER_SIZE)
        assertTrue(runCatching { DpaAudioFramer.decode(emptyPayload) }.isFailure)

        assertTrue(
            runCatching {
                DpaAudioFramer.encode(
                    pcmData = byteArrayOf(1, 2, 3),
                    sampleRate = 48_000,
                    channels = 2,
                    sequence = 1L,
                    capturedAtMs = 0L,
                )
            }.isFailure,
        )
    }
}
