package top.syngnat.deskpeer.core.session

import top.syngnat.deskpeer.core.net.NatProbeResult

data class SyntheticIceCandidate(
    val sdpMid: String,
    val sdpMLineIndex: Int,
    val candidateSdp: String,
)

object PeerNatPunchPlanner {
    fun isSrflxCandidate(candidateSdp: String): Boolean {
        val fields = candidateSdp.trim().split(WhitespaceRegex)
        return fields.size >= 8 &&
            fields[6].equals("typ", ignoreCase = true) &&
            fields[7].equals("srflx", ignoreCase = true)
    }

    fun planSequentialSrflxCandidates(
        peerNatType: String?,
        peerNatPortStep: Int,
        candidateSdp: String,
        sdpMid: String? = null,
        sdpMLineIndex: Int = 0,
    ): List<List<SyntheticIceCandidate>> {
        val normalizedType = peerNatType?.trim()?.lowercase().orEmpty()
        if (normalizedType != NatProbeResult.TYPE_SYMMETRIC_SEQUENTIAL || peerNatPortStep == 0) {
            return emptyList()
        }
        val fields = candidateSdp.trim().split(WhitespaceRegex)
        if (fields.size < 8) return emptyList()
        if (!fields[2].equals("udp", ignoreCase = true)) return emptyList()
        if (!fields[6].equals("typ", ignoreCase = true) || !fields[7].equals("srflx", ignoreCase = true)) {
            return emptyList()
        }
        val ip = fields[4].trim()
        if (!isPublicUnicastIpv4(ip)) return emptyList()
        val basePort = fields[5].toIntOrNull() ?: return emptyList()
        if (basePort !in 1024..65535) return emptyList()

        val mid = sdpMid?.takeIf { it.isNotBlank() } ?: "0"
        val seen = HashSet<Int>().apply { add(basePort) }

        fun buildWave(targets: List<Int>): List<SyntheticIceCandidate> {
            val out = ArrayList<SyntheticIceCandidate>(12)
            for (port in targets) {
                if (out.size >= 12) break
                if (port in 1024..65535 && seen.add(port)) {
                    out += SyntheticIceCandidate(
                        sdpMid = mid,
                        sdpMLineIndex = sdpMLineIndex,
                        candidateSdp = "candidate:punch$port 1 udp 1686052608 $ip $port typ srflx raddr 0.0.0.0 rport 0",
                    )
                }
            }
            return out
        }

        val wave1Ports = buildList {
            for (k in 1..10) add(basePort + k * peerNatPortStep)
            add(basePort - 1)
            add(basePort + 1)
        }
        val wave2Ports = buildList {
            for (k in 11..18) add(basePort + k * peerNatPortStep)
            add(basePort - 2)
            add(basePort - 3)
            add(basePort + 2)
            add(basePort + 3)
        }

        val waves = mutableListOf<List<SyntheticIceCandidate>>()
        val w1 = buildWave(wave1Ports)
        if (w1.isNotEmpty()) waves += w1
        val w2 = buildWave(wave2Ports)
        if (w2.isNotEmpty()) waves += w2
        return waves
    }

    fun formatP2PDiagnosticSuffix(
        localNat: String?,
        peerNat: String?,
        localSrflx: Int,
        remoteSrflx: Int,
        multiIp: Boolean = false,
    ): String {
        val local = localNat?.trim()?.takeIf { it.isNotEmpty() } ?: NatProbeResult.TYPE_UNKNOWN
        val remote = peerNat?.trim()?.takeIf { it.isNotEmpty() } ?: NatProbeResult.TYPE_UNKNOWN
        val multi = if (multiIp) ", multi-ip" else ""
        return " [NAT: local=$local, remote=$remote; srflx: local=$localSrflx, remote=$remoteSrflx$multi]"
    }

    internal fun isPublicUnicastIpv4(host: String): Boolean {
        val parts = host.trim().split('.')
        if (parts.size != 4) return false
        val octets = IntArray(4)
        for (i in 0..3) {
            val part = parts[i]
            if (part.isEmpty() || part.any { !it.isDigit() }) return false
            val v = part.toIntOrNull() ?: return false
            if (v !in 0..255) return false
            octets[i] = v
        }
        val b0 = octets[0]
        val b1 = octets[1]
        if (b0 == 0 || b0 == 10 || b0 == 127 || b0 >= 224) return false
        if (b0 == 100 && b1 in 64..127) return false
        if (b0 == 169 && b1 == 254) return false
        if (b0 == 172 && b1 in 16..31) return false
        if (b0 == 192 && b1 == 168) return false
        if (b0 == 198 && (b1 == 18 || b1 == 19)) return false
        return true
    }

    private val WhitespaceRegex = Regex("\\s+")
}
