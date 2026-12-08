package org.webrtc

import android.media.MediaCodec
import android.media.MediaCodecInfo
import android.media.MediaCrypto
import android.media.MediaFormat
import android.os.Bundle
import android.view.Surface
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.nio.ByteBuffer

class LowLatencyMediaCodecWrapperTest {
    private class FakeMediaCodecWrapper(
        private val failConfigure: Boolean = false,
        private val failStart: Boolean = false,
    ) : MediaCodecWrapper {
        var configured = false
        var started = false
        var released = false
        var configureAttempts = 0

        override fun configure(format: MediaFormat, surface: Surface?, crypto: MediaCrypto?, flags: Int) {
            configureAttempts++
            if (failConfigure && !released) {
                throw IllegalStateException("rejected format")
            }
            configured = true
        }

        override fun start() {
            if (failStart) {
                throw IllegalStateException("rejected on start")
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
    fun `configure rejection steps down to low-latency without operating rate before stock fallback`() {
        val stage0 = FakeMediaCodecWrapper(failConfigure = true)
        val stage1 = FakeMediaCodecWrapper(failConfigure = false)
        val stage2 = FakeMediaCodecWrapper(failConfigure = false)
        val created = ArrayDeque(listOf(stage1, stage2))
        var createCalls = 0
        val factory = MediaCodecWrapperFactory {
            createCalls++
            created.removeFirst()
        }
        val wrapper = LowLatencyMediaCodecWrapper(factory, stage0, "c2.qti.vp9.decoder", sdkInt = 34)
        wrapper.configure(MediaFormat(), null, null, 0)
        wrapper.start()

        assertTrue("stage 0 codec must be released before recreating", stage0.released)
        assertEquals(1, createCalls)
        assertTrue(stage1.configured)
        assertTrue(stage1.started)
        assertFalse("stock stage should not be touched when stage 1 succeeds", stage2.configured)
        assertEquals("low-latency+priority", wrapper.activeStage?.name)
        assertTrue(wrapper.activeStage?.includeLowLatencyAndPriority == true)
        assertFalse(wrapper.activeStage?.includeOperatingRate == true)
    }

    @Test
    fun `configure rejection across both tuned stages falls back cleanly to stock format`() {
        val stage0 = FakeMediaCodecWrapper(failConfigure = true)
        val stage1 = FakeMediaCodecWrapper(failConfigure = true)
        val stage2 = FakeMediaCodecWrapper(failConfigure = false)
        val created = ArrayDeque(listOf(stage1, stage2))
        var createCalls = 0
        val factory = MediaCodecWrapperFactory {
            createCalls++
            created.removeFirst()
        }
        val wrapper = LowLatencyMediaCodecWrapper(factory, stage0, "c2.test.vp9.decoder", sdkInt = 34)
        wrapper.configure(MediaFormat(), null, null, 0)
        wrapper.start()

        assertTrue(stage0.released)
        assertTrue(stage1.released)
        assertEquals(2, createCalls)
        assertTrue(stage2.configured)
        assertTrue(stage2.started)
        assertEquals("stock", wrapper.activeStage?.name)
    }

    @Test
    fun `start rejection steps down from stage 0 to stage 1 preserving low latency`() {
        val stage0 = FakeMediaCodecWrapper(failStart = true)
        val stage1 = FakeMediaCodecWrapper(failStart = false)
        var createCalls = 0
        val factory = MediaCodecWrapperFactory {
            createCalls++
            stage1
        }
        val wrapper = LowLatencyMediaCodecWrapper(factory, stage0, "c2.test.av1.decoder", sdkInt = 34)
        wrapper.configure(MediaFormat(), null, null, 0)
        wrapper.start()

        assertTrue("stage 0 codec must be released when start() rejects", stage0.released)
        assertEquals(1, createCalls)
        assertEquals(1, stage1.configureAttempts)
        assertTrue(stage1.configured)
        assertTrue(stage1.started)
        assertEquals("low-latency+priority", wrapper.activeStage?.name)
    }

    @Test
    fun `resolution-safe operating rate clamps to resolution ceiling and maps vendor low-latency keys`() {
        // 4K@30fps decoder must NOT be forced to 60/120 operating rate.
        assertEquals(30, LowLatencyFormatPolicy.chooseResolutionSafeOperatingRate(resolutionMaxFps = 30, globalMaxFps = 240))
        // 1440p@60fps decoder clamps to 60.
        assertEquals(60, LowLatencyFormatPolicy.chooseResolutionSafeOperatingRate(resolutionMaxFps = 60, globalMaxFps = 240))
        // 1080p@240fps decoder caps at 120.
        assertEquals(120, LowLatencyFormatPolicy.chooseResolutionSafeOperatingRate(resolutionMaxFps = 240, globalMaxFps = 240))
        // Missing resolution ceiling falls back to global ceiling, then 120.
        assertEquals(90, LowLatencyFormatPolicy.chooseResolutionSafeOperatingRate(resolutionMaxFps = null, globalMaxFps = 90))
        assertEquals(120, LowLatencyFormatPolicy.chooseResolutionSafeOperatingRate(resolutionMaxFps = null, globalMaxFps = null))

        assertEquals("vendor.qti-ext-dec-low-latency.enable", LowLatencyFormatPolicy.vendorLowLatencyKey("c2.qti.av1.decoder"))
        assertEquals("vendor.low-latency.enable", LowLatencyFormatPolicy.vendorLowLatencyKey("c2.mtk.vp9.decoder"))
        assertEquals("vendor.rtc-ext-dec-low-latency.enable", LowLatencyFormatPolicy.vendorLowLatencyKey("c2.exynos.vp9.decoder"))
        assertNull(LowLatencyFormatPolicy.vendorLowLatencyKey("c2.google.vp9.decoder"))
    }
}
