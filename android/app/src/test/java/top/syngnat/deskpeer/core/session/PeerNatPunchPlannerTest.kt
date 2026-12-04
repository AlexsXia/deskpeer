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
}
