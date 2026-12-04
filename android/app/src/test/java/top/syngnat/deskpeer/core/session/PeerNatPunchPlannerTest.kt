package top.syngnat.deskpeer.core.session

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import top.syngnat.deskpeer.core.net.NatProbeResult

class PeerNatPunchPlannerTest {
    @Test fun planSequentialSrflxCandidatesGeneratesTwoDeduplicatedWaves() {
        val cand = "candidate:2 1 udp 1686052607 203.0.113.10 40000 typ srflx raddr 192.168.1.5 rport 51000"
        val waves = PeerNatPunchPlanner.planSequentialSrflxCandidates(
            peerNatType = NatProbeResult.TYPE_SYMMETRIC_SEQUENTIAL,
            peerNatPortStep = 2,
            candidateSdp = cand,
            sdpMid = "0",
            sdpMLineIndex = 0,
        )
        assertEquals(2, waves.size)
        val w1Ports = waves[0].map { it.candidateSdp.split(' ')[5].toInt() }
        val w2Ports = waves[1].map { it.candidateSdp.split(' ')[5].toInt() }
        assertEquals(listOf(40002, 40004, 40006, 40008, 40010, 40012, 40014, 40016, 40018, 40020, 39999, 40001), w1Ports)
        assertEquals(listOf(40022, 40024, 40026, 40028, 40030, 40032, 40034, 40036, 39998, 39997, 40003), w2Ports)
        val combined = w1Ports + w2Ports
        assertFalse(combined.contains(40000))
        assertEquals(combined.size, combined.distinct().size)
    }

    @Test fun planSequentialSrflxCandidatesRejectsNonSequentialAndPrivateIps() {
        val cand = "candidate:2 1 udp 1686052607 203.0.113.10 40000 typ srflx"
        assertTrue(PeerNatPunchPlanner.planSequentialSrflxCandidates("cone", 2, cand).isEmpty())
        assertTrue(PeerNatPunchPlanner.planSequentialSrflxCandidates(NatProbeResult.TYPE_SYMMETRIC_RANDOM, 2, cand).isEmpty())
        assertTrue(PeerNatPunchPlanner.planSequentialSrflxCandidates(NatProbeResult.TYPE_SYMMETRIC_SEQUENTIAL, 0, cand).isEmpty())

        val privateCand = "candidate:2 1 udp 1686052607 192.168.1.10 40000 typ srflx"
        assertTrue(PeerNatPunchPlanner.planSequentialSrflxCandidates(NatProbeResult.TYPE_SYMMETRIC_SEQUENTIAL, 2, privateCand).isEmpty())

        val hostCand = "candidate:1 1 udp 2122260223 203.0.113.10 40000 typ host"
        assertTrue(PeerNatPunchPlanner.planSequentialSrflxCandidates(NatProbeResult.TYPE_SYMMETRIC_SEQUENTIAL, 2, hostCand).isEmpty())
    }

    @Test fun formatP2PDiagnosticSuffixFormatsExpectedFields() {
        assertEquals(
            " [NAT: local=symmetric-random, remote=cone; srflx: local=1, remote=1]",
            PeerNatPunchPlanner.formatP2PDiagnosticSuffix("symmetric-random", "cone", 1, 1, multiIp = false),
        )
        assertEquals(
            " [NAT: local=unknown, remote=unknown; srflx: local=0, remote=1, multi-ip]",
            PeerNatPunchPlanner.formatP2PDiagnosticSuffix(null, "", 0, 1, multiIp = true),
        )
    }

    @Test fun planPeerPunchWavesGeneratesRandomBirthdaySprayForSymmetricRandomAndMultiIp() {
        val wan1Cand = "candidate:2 1 udp 1686052607 203.0.113.10 40000 typ srflx raddr 192.168.1.5 rport 51000"
        val wan2Cand = "candidate:3 1 udp 1686052607 198.51.100.20 50000 typ srflx raddr 192.168.1.5 rport 51001"

        assertEquals("203.0.113.10", PeerNatPunchPlanner.extractPublicIpv4FromSrflx(wan1Cand))
        assertEquals("198.51.100.20", PeerNatPunchPlanner.extractPublicIpv4FromSrflx(wan2Cand))

        val wan1Waves = PeerNatPunchPlanner.planPeerPunchWaves(
            localNatType = NatProbeResult.TYPE_CONE,
            peerNatType = NatProbeResult.TYPE_SYMMETRIC_RANDOM,
            peerNatPortStep = 0,
            candidateSdp = wan1Cand,
            targetIpIndex = 0,
            random = kotlin.random.Random(42),
        )
        assertEquals(5, wan1Waves.size)
        val wan1Ports = wan1Waves.flatMap { w -> w.candidates.map { it.candidateSdp.split(' ')[5].toInt() } }
        assertEquals(320, wan1Ports.size)
        assertEquals(320, wan1Ports.distinct().size)
        assertFalse(wan1Ports.contains(40000))
        assertTrue(wan1Ports.all { it in 1024..65535 })

        val wan2Waves = PeerNatPunchPlanner.planPeerPunchWaves(
            localNatType = NatProbeResult.TYPE_CONE,
            peerNatType = NatProbeResult.TYPE_SYMMETRIC_RANDOM,
            peerNatPortStep = 0,
            candidateSdp = wan2Cand,
            targetIpIndex = 1,
            random = kotlin.random.Random(99),
        )
        assertEquals(5, wan2Waves.size)
        val wan2Ports = wan2Waves.flatMap { w -> w.candidates.map { it.candidateSdp.split(' ')[5].toInt() } }
        assertEquals(160, wan2Ports.size)
        assertEquals(160, wan2Ports.distinct().size)
        assertFalse(wan2Ports.contains(50000))

        // Symmetric local must not spray random ports at symmetric-random remote.
        assertTrue(
            PeerNatPunchPlanner.planPeerPunchWaves(
                localNatType = NatProbeResult.TYPE_SYMMETRIC_RANDOM,
                peerNatType = NatProbeResult.TYPE_SYMMETRIC_RANDOM,
                peerNatPortStep = 0,
                candidateSdp = wan1Cand,
                random = kotlin.random.Random(7),
            ).isEmpty(),
        )

        // Cone peer requires no port spray.
        assertTrue(
            PeerNatPunchPlanner.planPeerPunchWaves(
                localNatType = NatProbeResult.TYPE_CONE,
                peerNatType = NatProbeResult.TYPE_CONE,
                peerNatPortStep = 0,
                candidateSdp = wan1Cand,
                random = kotlin.random.Random(7),
            ).isEmpty(),
        )

        // Unknown remote defers speculative punch by >=1500ms so Cone<->Cone connects cleanly first.
        val unknownWaves = PeerNatPunchPlanner.planPeerPunchWaves(
            localNatType = NatProbeResult.TYPE_CONE,
            peerNatType = NatProbeResult.TYPE_UNKNOWN,
            peerNatPortStep = 0,
            candidateSdp = wan1Cand,
            random = kotlin.random.Random(13),
        )
        assertEquals(3, unknownWaves.size)
        assertTrue(unknownWaves.first().delayMs >= 1500L)
        val unknownPorts = unknownWaves.flatMap { w -> w.candidates.map { it.candidateSdp.split(' ')[5].toInt() } }
        assertEquals(unknownPorts.size, unknownPorts.distinct().size)
    }
}
