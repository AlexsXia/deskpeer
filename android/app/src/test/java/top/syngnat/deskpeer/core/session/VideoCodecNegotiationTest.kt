package top.syngnat.deskpeer.core.session

import org.webrtc.RtpCapabilities
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class VideoCodecNegotiationTest {
    private val local = listOf(VideoCodec.VP9, VideoCodec.VP8, VideoCodec.AV1)
    private val agent = listOf(VideoCodec.VP9, VideoCodec.VP8, VideoCodec.AV1)

    @Test fun negotiationAdvertisesAllCommonCodecsInVp9Vp8Av1Order() {
        assertEquals(
            listOf(VideoCodec.VP9, VideoCodec.VP8, VideoCodec.AV1),
            videoCodecNegotiationOrder(local, agent),
        )
    }

    @Test fun negotiationFiltersCodecsMissingFromEitherSide() {
        assertEquals(
            listOf(VideoCodec.VP9, VideoCodec.VP8),
            videoCodecNegotiationOrder(local, listOf(VideoCodec.VP9, VideoCodec.VP8)),
        )
        assertEquals(
            listOf(VideoCodec.VP8),
            videoCodecNegotiationOrder(listOf(VideoCodec.VP8), listOf(VideoCodec.VP8, VideoCodec.AV1)),
        )
    }

    @Test fun negotiationDoesNotOfferAv1AsTheOnlyCodec() {
        assertEquals(
            emptyList<VideoCodec>(),
            videoCodecNegotiationOrder(listOf(VideoCodec.AV1), listOf(VideoCodec.AV1)),
        )
    }

    @Test fun automaticCodecNeverSelectsAv1() {
        assertEquals(VideoCodec.VP8, automaticVideoCodec(listOf(VideoCodec.VP9, VideoCodec.VP8, VideoCodec.AV1)))
        assertEquals(VideoCodec.VP9, automaticVideoCodec(listOf(VideoCodec.VP9)))
        assertEquals(VideoCodec.VP8, automaticVideoCodec(listOf(VideoCodec.VP8, VideoCodec.AV1)))
        assertNull(automaticVideoCodec(listOf(VideoCodec.AV1)))
        assertNull(automaticVideoCodec(emptyList()))
    }

    @Test fun fallbackMovesVp9OrAv1ToVp8ThenStops() {
        val negotiated = listOf(VideoCodec.VP9, VideoCodec.VP8)
        assertEquals(VideoCodec.VP8, nextVideoCodecFallback(VideoCodec.VP9, negotiated))
        assertEquals(VideoCodec.VP8, nextVideoCodecFallback(VideoCodec.AV1, negotiated))
        assertNull(nextVideoCodecFallback(VideoCodec.AV1, listOf(VideoCodec.VP9, VideoCodec.AV1)))
        assertNull(nextVideoCodecFallback(VideoCodec.VP8, negotiated))
    }

    @Test fun av1IsNeverAnAutomaticFallbackTarget() {
        val all = listOf(VideoCodec.VP9, VideoCodec.VP8, VideoCodec.AV1)
        assertEquals(VideoCodec.VP8, nextVideoCodecFallback(VideoCodec.VP9, all))
        assertNull(nextVideoCodecFallback(VideoCodec.VP8, all))
    }

    @Test fun legacyJpegWireValuesAreNotVideoCodecs() {
        assertNull(VideoCodec.fromWire("jpeg"))
        assertNull(VideoCodec.fromTransport("jpeg-datachannel"))
    }

    @Test fun rtpCapabilityNamesAreFilteredStrictly() {
        assertEquals(VideoCodec.VP9, VideoCodec.fromRtpName("VP9"))
        assertEquals(VideoCodec.VP8, VideoCodec.fromRtpName("vp8"))
        assertEquals(VideoCodec.AV1, VideoCodec.fromRtpName("AV1"))
        assertNull(VideoCodec.fromRtpName("RTX"))
        assertNull(VideoCodec.fromRtpName("H264"))
    }

    @Test fun eachMlineKeepsOnlyItsPrimaryCodecAndMatchingRtx() {
        val codec = { payloadType: Int, name: String, apt: Int? ->
            RtpCapabilities.CodecCapability().apply {
                preferredPayloadType = payloadType
                this.name = name
                parameters = if (apt == null) emptyMap() else mapOf("apt" to apt.toString())
            }
        }
        val vp9 = codec(98, "VP9", null)
        val vp9Rtx = codec(99, "RTX", 98)
        val vp8 = codec(96, "VP8", null)
        val vp8Rtx = codec(97, "RTX", 96)
        val all = listOf(vp9, vp9Rtx, vp8, vp8Rtx)

        assertEquals(
            listOf(98, 99),
            videoCodecPreferences(listOf(vp9), all).map { it.preferredPayloadType },
        )
        assertEquals(
            listOf(96, 97),
            videoCodecPreferences(listOf(vp8), all).map { it.preferredPayloadType },
        )
    }

    @Test fun selectIceUrlsPrefersStunOrDerivesFromTurnForP2P() {
        val turnOnly = listOf(
            "turn:turn.syngnat.top:3478?transport=udp",
            "turns:turn.syngnat.top:5349?transport=tcp",
        )
        assertEquals(listOf("stun:stun.syngnat.top:3478"), selectIceUrls(turnOnly, forceTurn = false))
        assertEquals(turnOnly, selectIceUrls(turnOnly, forceTurn = true))

        val mixed = listOf("stun:stun.example.com:3478") + turnOnly
        assertEquals(listOf("stun:stun.example.com:3478"), selectIceUrls(mixed, forceTurn = false))

        val ipTurnOnly = listOf(
            "turn:23.132.252.108:3478?transport=udp",
            "turns:turn.syngnat.top:5349?transport=tcp",
        )
        assertEquals(listOf("stun:23.132.252.108:3478"), selectIceUrls(ipTurnOnly, forceTurn = false))

        val ipv6TurnOnly = listOf("turn:[2001:db8::1]:3478?transport=udp")
        assertEquals(listOf("stun:[2001:db8::1]:3478"), selectIceUrls(ipv6TurnOnly, forceTurn = false))
    }
}
