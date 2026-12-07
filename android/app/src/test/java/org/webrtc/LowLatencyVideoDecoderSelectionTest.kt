package org.webrtc

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class LowLatencyVideoDecoderSelectionTest {
    @Test
    fun rejectsSecureDecodersByNameAndCapability() {
        assertTrue(isSecureDecoderName("c2.qti.vp9.decoder.secure"))
        assertTrue(isSecureDecoderName("OMX.qcom.video.decoder.vp9.secure"))
        assertTrue(isSecureDecoderName("c2.vendor.av1.secure.decoder"))
        assertFalse(isSecureDecoderName("c2.qti.vp9.decoder"))

        val onlySecure = listOf(
            HardwareDecoderCandidate("c2.qti.vp9.decoder.secure", requiresSecurePlayback = false, supportsLowLatency = true, payload = "s1"),
            HardwareDecoderCandidate("c2.qti.vp9.decoder.drm", requiresSecurePlayback = true, supportsLowLatency = true, payload = "s2"),
        )
        assertNull(selectPreferredHardwareDecoder(onlySecure))
    }

    @Test
    fun prefersLowLatencyHardwareDecoderOverGenericHardwareDecoder() {
        val candidates = listOf(
            HardwareDecoderCandidate("c2.qti.vp9.decoder.secure", requiresSecurePlayback = true, supportsLowLatency = true, payload = "secure"),
            HardwareDecoderCandidate("c2.qti.vp9.decoder", requiresSecurePlayback = false, supportsLowLatency = false, payload = "standard"),
            HardwareDecoderCandidate("c2.qti.vp9.decoder.low_latency", requiresSecurePlayback = false, supportsLowLatency = true, payload = "low_latency"),
        )
        assertEquals("low_latency", selectPreferredHardwareDecoder(candidates)?.payload)
    }

    @Test
    fun fallsBackToFirstNonSecureHardwareDecoderWhenLowLatencyUnavailable() {
        val candidates = listOf(
            HardwareDecoderCandidate("c2.qti.av1.decoder.secure", requiresSecurePlayback = false, supportsLowLatency = false, payload = "secure"),
            HardwareDecoderCandidate("c2.qti.av1.decoder", requiresSecurePlayback = false, supportsLowLatency = false, payload = "standard"),
        )
        assertEquals("standard", selectPreferredHardwareDecoder(candidates)?.payload)
    }
}
