package top.syngnat.deskpeer.core.session

import top.syngnat.deskpeer.core.net.NatProbeResult
import kotlin.random.Random

data class SyntheticIceCandidate(
    val sdpMid: String,
    val sdpMLineIndex: Int,
    val candidateSdp: String,
)

data class PeerPunchWave(
    val delayMs: Long,
    val candidates: List<SyntheticIceCandidate>,
)

object PeerNatPunchPlanner {
    const val MAX_PUNCH_PEER_IPS = 2

    fun isSrflxCandidate(candidateSdp: String): Boolean {
        val fields = candidateSdp.trim().removePrefix("a=").split(WhitespaceRegex)
        return fields.size >= 8 &&
            fields[6].equals("typ", ignoreCase = true) &&
            fields[7].equals("srflx", ignoreCase = true)
    }

    fun extractPublicIpv4FromSrflx(candidateSdp: String): String? {
        return parsePublicUdpSrflx(candidateSdp)?.first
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
        val (ip, basePort) = parsePublicUdpSrflx(candidateSdp) ?: return emptyList()
        val mid = sdpMid?.takeIf { it.isNotBlank() } ?: "0"
        val seen = HashSet<Int>().apply { add(basePort) }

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
        val w1 = buildCandidateWave(ip, mid, sdpMLineIndex, wave1Ports, 12, seen)
        if (w1.isNotEmpty()) waves += w1
        val w2 = buildCandidateWave(ip, mid, sdpMLineIndex, wave2Ports, 12, seen)
        if (w2.isNotEmpty()) waves += w2
        return waves
    }

    fun planPeerPunchWaves(
        localNatType: String?,
        peerNatType: String?,
        peerNatPortStep: Int,
        candidateSdp: String,
        sdpMid: String? = null,
        sdpMLineIndex: Int = 0,
        targetIpIndex: Int = 0,
        random: Random = Random.Default,
    ): List<PeerPunchWave> {
        val (ip, basePort) = parsePublicUdpSrflx(candidateSdp) ?: return emptyList()
        val localType = localNatType?.trim()?.lowercase().orEmpty()
        val remoteType = peerNatType?.trim()?.lowercase().orEmpty()
        val mid = sdpMid?.takeIf { it.isNotBlank() } ?: "0"
        val localIsSymmetric = localType == NatProbeResult.TYPE_SYMMETRIC_RANDOM ||
            localType == NatProbeResult.TYPE_SYMMETRIC_SEQUENTIAL
        val secondaryTarget = targetIpIndex >= 1

        if (remoteType == NatProbeResult.TYPE_CONE) {
            return emptyList()
        }

        if (remoteType == NatProbeResult.TYPE_SYMMETRIC_SEQUENTIAL && peerNatPortStep != 0) {
            val seen = HashSet<Int>().apply { add(basePort) }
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
            val waves = mutableListOf<PeerPunchWave>()
            val w1 = buildCandidateWave(ip, mid, sdpMLineIndex, wave1Ports, 12, seen)
            if (w1.isNotEmpty()) waves += PeerPunchWave(delayMs = if (secondaryTarget) 400L else 250L, candidates = w1)
            val w2 = buildCandidateWave(ip, mid, sdpMLineIndex, wave2Ports, 12, seen)
            if (w2.isNotEmpty()) waves += PeerPunchWave(delayMs = if (secondaryTarget) 1500L else 1200L, candidates = w2)
            if (!localIsSymmetric) {
                val wave3Ports = buildList {
                    for (k in 19..34) add(basePort + k * peerNatPortStep)
                    for (d in 4..7) {
                        add(basePort + d)
                        add(basePort - d)
                    }
                }
                val w3 = buildCandidateWave(ip, mid, sdpMLineIndex, wave3Ports, if (secondaryTarget) 16 else 24, seen)
                if (w3.isNotEmpty()) waves += PeerPunchWave(delayMs = if (secondaryTarget) 3200L else 2800L, candidates = w3)
            }
            return waves
        }

        // Birthday random-port spray only works when local NAT preserves its mapped
        // port (Cone) or NAT type is unknown. Skip spraying if local is confirmed symmetric.
        if (localIsSymmetric) {
            return emptyList()
        }

        val seen = HashSet<Int>().apply { add(basePort) }
        if (remoteType == NatProbeResult.TYPE_SYMMETRIC_RANDOM) {
            val waveSize = if (secondaryTarget) 32 else 64
            val neighborSpan = if (secondaryTarget) 4 else 8
            val delays = if (secondaryTarget) {
                longArrayOf(400L, 2200L, 4200L, 6600L, 9400L)
            } else {
                longArrayOf(200L, 1800L, 3800L, 6200L, 9000L)
            }
            val waves = mutableListOf<PeerPunchWave>()
            for (idx in delays.indices) {
                val ports = ArrayList<Int>(waveSize)
                if (idx == 0) {
                    for (d in 1..neighborSpan) {
                        ports += basePort + d
                        ports += basePort - d
                    }
                }
                val cands = buildRandomAugmentedWave(ip, mid, sdpMLineIndex, ports, waveSize, seen, random)
                if (cands.isNotEmpty()) {
                    waves += PeerPunchWave(delayMs = delays[idx], candidates = cands)
                }
            }
            return waves
        }

        // Remote NAT type is unknown/empty (e.g., older agent or blocked NAT probe):
        // defer speculative punching by 1.5s so standard Cone<->Cone settles first.
        val specRandomSize = if (secondaryTarget) 32 else 64
        val w1Ports = buildList {
            for (d in 1..16) add(basePort + d)
            for (d in 1..8) add(basePort - d)
        }
        val waves = mutableListOf<PeerPunchWave>()
        val w1 = buildCandidateWave(ip, mid, sdpMLineIndex, w1Ports, if (secondaryTarget) 16 else 24, seen)
        if (w1.isNotEmpty()) waves += PeerPunchWave(delayMs = if (secondaryTarget) 1800L else 1500L, candidates = w1)
        val w2 = buildRandomAugmentedWave(ip, mid, sdpMLineIndex, emptyList(), specRandomSize, seen, random)
        if (w2.isNotEmpty()) waves += PeerPunchWave(delayMs = if (secondaryTarget) 4200L else 3800L, candidates = w2)
        val w3 = buildRandomAugmentedWave(ip, mid, sdpMLineIndex, emptyList(), specRandomSize, seen, random)
        if (w3.isNotEmpty()) waves += PeerPunchWave(delayMs = if (secondaryTarget) 7400L else 7000L, candidates = w3)
        return waves
    }

    private fun parsePublicUdpSrflx(candidateSdp: String): Pair<String, Int>? {
        val fields = candidateSdp.trim().removePrefix("a=").split(WhitespaceRegex)
        if (fields.size < 8) return null
        if (!fields[2].equals("udp", ignoreCase = true)) return null
        if (!fields[6].equals("typ", ignoreCase = true) || !fields[7].equals("srflx", ignoreCase = true)) {
            return null
        }
        val ip = fields[4].trim()
        if (!isPublicUnicastIpv4(ip)) return null
        val basePort = fields[5].toIntOrNull() ?: return null
        if (basePort !in 1024..65535) return null
        return ip to basePort
    }

    private fun buildCandidateWave(
        ip: String,
        mid: String,
        sdpMLineIndex: Int,
        targets: List<Int>,
        limit: Int,
        seen: MutableSet<Int>,
    ): List<SyntheticIceCandidate> {
        val out = ArrayList<SyntheticIceCandidate>(limit)
        for (port in targets) {
            if (out.size >= limit) break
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

    private fun buildRandomAugmentedWave(
        ip: String,
        mid: String,
        sdpMLineIndex: Int,
        seedPorts: List<Int>,
        limit: Int,
        seen: MutableSet<Int>,
        random: Random,
    ): List<SyntheticIceCandidate> {
        val out = ArrayList<SyntheticIceCandidate>(limit)
        for (port in seedPorts) {
            if (out.size >= limit) break
            if (port in 1024..65535 && seen.add(port)) {
                out += SyntheticIceCandidate(
                    sdpMid = mid,
                    sdpMLineIndex = sdpMLineIndex,
                    candidateSdp = "candidate:punch$port 1 udp 1686052608 $ip $port typ srflx raddr 0.0.0.0 rport 0",
                )
            }
        }
        var attempts = (limit - out.size) * 4
        while (out.size < limit && attempts > 0) {
            attempts--
            val port = 1024 + random.nextInt(65535 - 1024 + 1)
            if (seen.add(port)) {
                out += SyntheticIceCandidate(
                    sdpMid = mid,
                    sdpMLineIndex = sdpMLineIndex,
                    candidateSdp = "candidate:punch$port 1 udp 1686052608 $ip $port typ srflx raddr 0.0.0.0 rport 0",
                )
            }
        }
        return out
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
