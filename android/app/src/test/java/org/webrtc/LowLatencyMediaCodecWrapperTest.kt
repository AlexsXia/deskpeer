package org.webrtc

import android.media.MediaCodec
import android.media.MediaCodecInfo
import android.media.MediaCrypto
import android.media.MediaFormat
import android.os.Bundle
import android.view.Surface
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.nio.ByteBuffer

class LowLatencyMediaCodecWrapperTest {
    private class FakeMediaCodecWrapper(
        private val failConfigureWithPriority: Boolean = false,
        private val failFirstStart: Boolean = false,
    ) : MediaCodecWrapper {
        var configured = false
        var started = false
        var released = false
        var configureAttempts = 0

        override fun configure(format: MediaFormat, surface: Surface?, crypto: MediaCrypto?, flags: Int) {
            configureAttempts++
            if (failConfigureWithPriority && !released) {
                throw IllegalStateException("rejected low latency format")
            }
            configured = true
        }

        override fun start() {
            if (failFirstStart) {
                throw IllegalStateException("rejected on start after low latency configure")
            }
            started = true
        }

        override fun flush() {}
        override fun stop() {}
        override fun release() { released = true }
        override fun dequeueInputBuffer(timeoutUs: Long): Int = -1
        override fun queueInputBuffer(index: Int, offset: Int, size: Int, presentationTimeUs: Long, flags: Int) {}
        override fun dequeueOutputBuffer(info: MediaCodec.BufferInfo, timeoutUs: Long): Int = -1
        override fun releaseOutputBuffer(index: Int, render: Boolean) {}
        override fun getInputFormat(): MediaFormat = MediaFormat()
        override fun getOutputFormat(): MediaFormat = MediaFormat()
        override fun getOutputFormat(index: Int): MediaFormat = MediaFormat()
        override fun getInputBuffer(index: Int): ByteBuffer = ByteBuffer.allocate(0)
        override fun getOutputBuffer(index: Int): ByteBuffer = ByteBuffer.allocate(0)
        override fun createInputSurface(): Surface = throw UnsupportedOperationException()
        override fun setParameters(params: Bundle) {}
        override fun getCodecInfo(): MediaCodecInfo = throw UnsupportedOperationException()
    }

    @Test
    fun `configure rejection releases failed codec and recreates fresh delegate for backup configure`() {
        val first = FakeMediaCodecWrapper(failConfigureWithPriority = true)
        val second = FakeMediaCodecWrapper(failConfigureWithPriority = false)
        var createCalls = 0
        val factory = MediaCodecWrapperFactory {
            createCalls++
            second
        }
        val wrapper = LowLatencyMediaCodecWrapper(factory, first, "c2.test.vp9.decoder")
        wrapper.configure(MediaFormat(), null, null, 0)
        wrapper.start()

        assertTrue("first codec must be released before recreating", first.released)
        assertEquals(1, createCalls)
        assertEquals(1, second.configureAttempts)
        assertTrue(second.configured)
        assertTrue(second.started)
    }

    @Test
    fun `start rejection releases failed codec, recreates, configures backup, and starts`() {
        val first = FakeMediaCodecWrapper(failFirstStart = true)
        val second = FakeMediaCodecWrapper(failFirstStart = false)
        var createCalls = 0
        val factory = MediaCodecWrapperFactory {
            createCalls++
            second
        }
        val wrapper = LowLatencyMediaCodecWrapper(factory, first, "c2.test.av1.decoder")
        wrapper.configure(MediaFormat(), null, null, 0)
        wrapper.start()

        assertTrue("first codec must be released when start() rejects low latency", first.released)
        assertEquals(1, createCalls)
        assertEquals(1, second.configureAttempts)
        assertTrue(second.configured)
        assertTrue(second.started)
    }
}
