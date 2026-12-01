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
        assertEquals(59, parsed.fps)
        assertEquals(1920, parsed.width)
        assertEquals(1080, parsed.height)
        assertEquals(1200L, parsed.packetsReceived)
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
        assertEquals(59, parsed.fps)
        assertEquals(1920, parsed.width)
        assertEquals(1080, parsed.height)
        assertEquals(800L, parsed.packetsReceived)
        assertEquals(90L, parsed.framesDecoded)
    }
}
