package top.syngnat.deskpeer.core.session

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class WebRtcStatsParserTest {
    @Test fun extractsP2pVideoStats() {
        val stats = mapOf(
            "pair" to mapOf(
                "type" to "candidate-pair",
                "state" to "succeeded",
                "nominated" to true,
                "localCandidateId" to "local",
                "remoteCandidateId" to "remote",
                "currentRoundTripTime" to 0.042,
            ),
            "local" to mapOf("type" to "local-candidate", "candidateType" to "host"),
            "remote" to mapOf("type" to "remote-candidate", "candidateType" to "srflx"),
            "video" to mapOf(
                "type" to "inbound-rtp",
                "kind" to "video",
                "framesPerSecond" to 59.8,
                "frameWidth" to 1920,
                "frameHeight" to 1080,
                "packetsReceived" to 1200,
                "framesReceived" to 120,
                "framesDecoded" to 118,
                "keyFramesDecoded" to 2,
                "framesDropped" to 1,
            ),
        )
        val parsed = WebRtcStatsParser.parse(stats)
        assertEquals(60, parsed.fps)
        assertEquals("pair", parsed.selectedCandidatePair)
        assertEquals(1920, parsed.width)
        assertEquals(1080, parsed.height)
        assertEquals(1200L, parsed.packetsReceived)
        assertEquals(120L, parsed.framesReceived)
        assertEquals(118L, parsed.framesDecoded)
        assertEquals(1L, parsed.framesDropped)
        assertEquals(42, parsed.rttMs)
        assertFalse(parsed.relay)
        assertEquals("P2P", parsed.pathLabel)
    }

    @Test fun detectsTurnRelay() {
        val stats = mapOf(
            "pair" to mapOf(
                "type" to "candidate-pair",
                "state" to "succeeded",
                "nominated" to true,
                "localCandidateId" to "local",
                "remoteCandidateId" to "remote",
            ),
            "local" to mapOf("candidateType" to "relay"),
            "remote" to mapOf("candidateType" to "host"),
        )
        assertTrue(WebRtcStatsParser.parse(stats).relay)
    }

    @Test fun prefersActiveVideoInboundReport() {
        val stats = linkedMapOf(
            "inactive_vp9" to mapOf(
                "type" to "inbound-rtp",
                "kind" to "video",
                "framesPerSecond" to 0.0,
                "packetsReceived" to 0,
                "framesDecoded" to 0,
            ),
            "active_vp8" to mapOf(
                "type" to "inbound-rtp",
                "kind" to "video",
                "framesPerSecond" to 59.5,
                "frameWidth" to 1920,
                "frameHeight" to 1080,
                "packetsReceived" to 800,
                "framesDecoded" to 90,
            ),
        )
        val parsed = WebRtcStatsParser.parse(stats)
        assertEquals(60, parsed.fps)
        assertEquals(1920, parsed.width)
        assertEquals(1080, parsed.height)
        assertEquals(800L, parsed.packetsReceived)
        assertEquals(90L, parsed.framesDecoded)
    }

    @Test fun prefersRequestedActiveTrackAfterCodecSwitch() {
        val stats = linkedMapOf(
            "previous_vp8" to mapOf(
                "type" to "inbound-rtp",
                "kind" to "video",
                "trackIdentifier" to "screen-vp8",
                "framesPerSecond" to 5.0,
                "frameWidth" to 1920,
                "frameHeight" to 1080,
                "packetsReceived" to 4000,
                "framesDecoded" to 300,
                "decoderImplementation" to "libvpx",
            ),
            "active_av1" to mapOf(
                "type" to "inbound-rtp",
                "kind" to "video",
                "trackIdentifier" to "screen-av1",
                "framesPerSecond" to 58.0,
                "frameWidth" to 2048,
                "frameHeight" to 1152,
                "packetsReceived" to 500,
                "framesDecoded" to 40,
                "decoderImplementation" to "libdav1d",
            ),
        )
        val parsed = WebRtcStatsParser.parse(stats, preferredTrackId = "screen-av1")
        assertEquals(58, parsed.fps)
        assertEquals(2048, parsed.width)
        assertEquals(1152, parsed.height)
        assertEquals(40L, parsed.framesDecoded)
        assertEquals("libdav1d", parsed.decoderImplementation)
    }

    @Test fun doesNotFallBackToPreviousTrackWhileNewTrackWarmsUp() {
        val stats = linkedMapOf(
            "previous_vp8" to mapOf(
                "type" to "inbound-rtp",
                "kind" to "video",
                "trackIdentifier" to "screen-vp8",
                "framesPerSecond" to 30.0,
                "frameWidth" to 1920,
                "frameHeight" to 1080,
                "packetsReceived" to 4000,
                "framesDecoded" to 300,
                "decoderImplementation" to "libvpx",
            ),
            "warming_av1" to mapOf(
                "type" to "inbound-rtp",
                "kind" to "video",
                "trackIdentifier" to "screen-av1",
                "framesPerSecond" to 0.0,
                "packetsReceived" to 0,
                "framesReceived" to 0,
                "framesDecoded" to 0,
                "decoderImplementation" to "libdav1d",
            ),
        )
        val parsed = WebRtcStatsParser.parse(stats, preferredTrackId = "screen-av1")
        assertEquals(0, parsed.fps)
        assertEquals(0L, parsed.packetsReceived)
        assertEquals(0L, parsed.framesDecoded)
        assertEquals("libdav1d", parsed.decoderImplementation)
    }

    @Test fun handlesNonFiniteNumbersSafely() {
        val stats = mapOf(
            "pair" to mapOf(
                "type" to "candidate-pair",
                "state" to "succeeded",
                "nominated" to true,
                "currentRoundTripTime" to Double.NaN,
            ),
            "video" to mapOf(
                "type" to "inbound-rtp",
                "kind" to "video",
                "framesPerSecond" to Double.NaN,
                "jitter" to Double.POSITIVE_INFINITY,
            ),
        )
        val parsed = WebRtcStatsParser.parse(stats)
        assertEquals(null, parsed.fps)
        assertEquals(null, parsed.rttMs)
        assertEquals(null, parsed.jitterMs)
    }
}
