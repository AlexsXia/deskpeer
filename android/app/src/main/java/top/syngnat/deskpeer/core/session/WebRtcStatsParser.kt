package top.syngnat.deskpeer.core.session

data class ConnectionStats(
    val fps: Int? = null,
    val width: Int? = null,
    val height: Int? = null,
    val packetsReceived: Long? = null,
    val framesReceived: Long? = null,
    val framesDecoded: Long? = null,
    val keyFramesDecoded: Long? = null,
    val framesDropped: Long? = null,
    val rttMs: Int? = null,
    val jitterMs: Double? = null,
    val relay: Boolean = false,
    val selectedCandidatePair: String? = null,
    val decoderImplementation: String? = null,
) {
    val pathLabel: String get() = if (relay) "TURN" else "P2P"
}

object WebRtcStatsParser {
    fun parse(
        stats: Map<String, Map<String, Any?>>,
        preferredTrackId: String? = null,
    ): ConnectionStats {
        val candidateTypes = stats.mapValues { (_, members) ->
            (members["candidateType"] ?: members["candidate_type"])?.toString()
        }

        val transport = stats.values.firstOrNull { it["type"]?.toString() == "transport" }
        val selectedId = (transport?.get("selectedCandidatePairId")
            ?: transport?.get("selected_candidate_pair_id"))?.toString()
        val selectedPair = selectedId?.let(stats::get)
            ?: stats.values.firstOrNull { it["state"]?.toString() == "succeeded" && it["nominated"] == true }
            ?: stats.values.firstOrNull { it["state"]?.toString() == "succeeded" }

        val localId = (selectedPair?.get("localCandidateId")
            ?: selectedPair?.get("local_candidate_id"))?.toString()
        val remoteId = (selectedPair?.get("remoteCandidateId")
            ?: selectedPair?.get("remote_candidate_id"))?.toString()
        val localType = localId?.let(candidateTypes::get)
        val remoteType = remoteId?.let(candidateTypes::get)
        val relay = localType == "relay" || remoteType == "relay"
        val rttSeconds = (selectedPair?.get("currentRoundTripTime")
            ?: selectedPair?.get("current_round_trip_time")) as? Number

        val videoInboundReports = stats.values
            .asSequence()
            .filter { it["type"]?.toString() == "inbound-rtp" }
            .filter { it["kind"]?.toString() == "video" || it["mediaType"]?.toString() == "video" }
            .toList()

        val normalizedPreferredTrackId = preferredTrackId?.trim()?.takeIf { it.isNotEmpty() }
        val preferredInbound = normalizedPreferredTrackId?.let { targetTrackId ->
            videoInboundReports.firstOrNull { report ->
                val trackId = (report["trackIdentifier"]
                    ?: report["track_identifier"]
                    ?: report["trackId"]
                    ?: report["track_id"])?.toString()?.trim()
                val packets = (report["packetsReceived"] ?: report["packets_received"])?.asNumber()?.toLong() ?: 0L
                val framesRx = (report["framesReceived"] ?: report["frames_received"])?.asNumber()?.toLong() ?: 0L
                val framesDec = (report["framesDecoded"] ?: report["frames_decoded"])?.asNumber()?.toLong() ?: 0L
                val fps = (report["framesPerSecond"] ?: report["frames_per_second"])?.asNumber()?.toDouble() ?: 0.0
                trackId == targetTrackId && (packets > 0L || framesRx > 0L || framesDec > 0L || fps > 0.0)
            }
        }

        val inbound = preferredInbound
            ?: videoInboundReports.maxWithOrNull(
                compareBy<Map<String, Any?>>(
                    { ((it["framesPerSecond"] ?: it["frames_per_second"])?.asNumber()?.toDouble() ?: 0.0) > 0.0 },
                    { (it["framesDecoded"] ?: it["frames_decoded"])?.asNumber()?.toLong() ?: -1L },
                    { (it["framesReceived"] ?: it["frames_received"])?.asNumber()?.toLong() ?: -1L },
                    { (it["packetsReceived"] ?: it["packets_received"])?.asNumber()?.toLong() ?: -1L },
                ),
            )
            ?: stats.values.firstOrNull { it["type"]?.toString() == "inbound-rtp" }

        val decoderImpl = (inbound?.get("decoderImplementation") ?: inbound?.get("decoder_implementation"))
            ?.toString()
            ?.trim()
            ?.takeIf { it.isNotEmpty() }

        return ConnectionStats(
            fps = (inbound?.get("framesPerSecond") ?: inbound?.get("frames_per_second"))?.asNumber()?.toInt(),
            width = (inbound?.get("frameWidth") ?: inbound?.get("frame_width"))?.asNumber()?.toInt(),
            height = (inbound?.get("frameHeight") ?: inbound?.get("frame_height"))?.asNumber()?.toInt(),
            packetsReceived = (inbound?.get("packetsReceived") ?: inbound?.get("packets_received"))?.asNumber()?.toLong(),
            framesReceived = (inbound?.get("framesReceived") ?: inbound?.get("frames_received"))?.asNumber()?.toLong(),
            framesDecoded = (inbound?.get("framesDecoded") ?: inbound?.get("frames_decoded"))?.asNumber()?.toLong(),
            keyFramesDecoded = (inbound?.get("keyFramesDecoded") ?: inbound?.get("key_frames_decoded"))?.asNumber()?.toLong(),
            framesDropped = (inbound?.get("framesDropped") ?: inbound?.get("frames_dropped"))?.asNumber()?.toLong(),
            rttMs = rttSeconds?.let { (it.toDouble() * 1000.0).toInt() },
            jitterMs = ((inbound?.get("jitter"))?.asNumber()?.toDouble())?.let { it * 1000.0 },
            relay = relay,
            selectedCandidatePair = selectedId,
            decoderImplementation = decoderImpl,
        )
    }

    private fun Any.asNumber(): Number? = this as? Number
}
