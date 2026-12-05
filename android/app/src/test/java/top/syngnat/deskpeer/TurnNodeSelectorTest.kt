package top.syngnat.deskpeer

import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import top.syngnat.deskpeer.core.model.IceCredentials
import top.syngnat.deskpeer.core.model.TurnNodeInfo
import top.syngnat.deskpeer.core.net.NatProbe
import top.syngnat.deskpeer.core.session.TurnNodeProbeResult
import top.syngnat.deskpeer.core.session.applySessionBitrateSelection
import top.syngnat.deskpeer.core.session.buildDisplayTurnNodes
import top.syngnat.deskpeer.core.session.extractTurnNodes
import top.syngnat.deskpeer.core.session.isSharpTextDisabledForRelay
import top.syngnat.deskpeer.core.session.normalizeTurnHost
import top.syngnat.deskpeer.core.session.probeTurnNodes
import top.syngnat.deskpeer.core.session.resolveActiveTurnMaxKbps
import top.syngnat.deskpeer.core.session.resolveEffectiveMaxBitrateKbps
import top.syngnat.deskpeer.core.session.resolveSessionBitrateDisplayState
import top.syngnat.deskpeer.core.session.resolveSessionBitrateRange
import top.syngnat.deskpeer.core.session.selectTurnCredentials
import top.syngnat.deskpeer.core.session.turnNodeMaxKbps
import java.net.DatagramPacket
import java.net.DatagramSocket
import java.net.InetAddress
import java.net.ServerSocket
import kotlin.concurrent.thread

class TurnNodeSelectorTest {
    @Test fun normalizeTurnHostStripsBracketsAndRejectsInvalidInputs() {
        assertEquals("", normalizeTurnHost(null))
        assertEquals("", normalizeTurnHost("   "))
        assertEquals("43.139.148.5", normalizeTurnHost(" 43.139.148.5 "))
        assertEquals("turn.example.com", normalizeTurnHost("TURN.Example.COM"))
        assertEquals("2001:db8::1", normalizeTurnHost(" [2001:DB8::1] "))
        assertEquals("", normalizeTurnHost("bad host"))
        assertEquals("", normalizeTurnHost("host/path"))
        assertEquals("", normalizeTurnHost("host?query=1"))
        assertEquals("", normalizeTurnHost("host#frag"))
        assertEquals("", normalizeTurnHost("user@host"))
        assertEquals("", normalizeTurnHost("a".repeat(254)))
        assertEquals("a".repeat(253), normalizeTurnHost("a".repeat(253)))
    }

    @Test fun extractTurnNodesHandlesLegacyUrlsAndStructuredTurnNodes() {
        val legacy = IceCredentials(
            urls = listOf(
                "stun:43.139.148.5:3478",
                "stuns:43.139.148.5:5349",
                "turn:43.139.148.5:3478?transport=udp",
                "turn:43.139.148.5:3478?transport=tcp",
                "turns:129.204.155.85:5349?transport=tcp",
                "turn:129.204.155.85:3478?transport=udp",
            ),
            username = "u",
            credential = "p",
            expiresAt = 12345L,
        )
        val legacyNodes = extractTurnNodes(legacy)
        assertEquals(2, legacyNodes.size)
        assertEquals("43.139.148.5", legacyNodes[0].host)
        assertEquals("43.139.148.5", legacyNodes[0].displayName())
        assertEquals(2, legacyNodes[0].urls.size)
        assertEquals("129.204.155.85", legacyNodes[1].host)
        assertEquals(2, legacyNodes[1].urls.size)

        val structured = legacy.copy(
            turnNodes = listOf(
                TurnNodeInfo(
                    host = "43.139.148.5",
                    label = "广州 1",
                    urls = listOf("turn:43.139.148.5:3478?transport=udp"),
                    maxKbps = 3200,
                ),
                TurnNodeInfo(
                    host = "129.204.155.85",
                    label = "广州 MH",
                    urls = listOf("turn:129.204.155.85:3478?transport=udp"),
                    maxKbps = 2400,
                ),
            ),
        )
        val structuredNodes = extractTurnNodes(structured)
        assertEquals(2, structuredNodes.size)
        assertEquals("广州 1", structuredNodes[0].displayName())
        assertEquals(3200, structuredNodes[0].maxKbps)
        assertEquals("广州 MH", structuredNodes[1].displayName())
        assertEquals(2400, structuredNodes[1].maxKbps)
    }

    @Test fun selectTurnCredentialsCoversAutoManualStaleAndUnreachableFallback() {
        val creds = IceCredentials(
            urls = listOf(
                "stun:43.139.148.5:3478",
                "stun:129.204.155.85:3478",
                "turn:43.139.148.5:3478?transport=udp",
                "turn:43.139.148.5:3478?transport=tcp",
                "turn:129.204.155.85:3478?transport=udp",
                "turn:129.204.155.85:3478?transport=tcp",
            ),
            username = "u",
            credential = "p",
            expiresAt = 12345L,
            turnNodes = listOf(
                TurnNodeInfo(
                    host = "43.139.148.5",
                    label = "广州 1",
                    urls = listOf(
                        "turn:43.139.148.5:3478?transport=udp",
                        "turn:43.139.148.5:3478?transport=tcp",
                    ),
                ),
                TurnNodeInfo(
                    host = "129.204.155.85",
                    label = "广州 MH",
                    urls = listOf(
                        "turn:129.204.155.85:3478?transport=udp",
                        "turn:129.204.155.85:3478?transport=tcp",
                    ),
                ),
            ),
        )
        val probes = listOf(
            TurnNodeProbeResult(host = "43.139.148.5", reachable = true, rttMs = 35, transport = "udp"),
            TurnNodeProbeResult(host = "129.204.155.85", reachable = true, rttMs = 9, transport = "udp"),
        )

        // Auto picks lowest-RTT reachable node and preserves all STUN URLs.
        val (autoCreds, autoHost) = selectTurnCredentials(creds, "", probes)
        assertEquals("129.204.155.85", autoHost)
        assertEquals(
            listOf(
                "stun:43.139.148.5:3478",
                "stun:129.204.155.85:3478",
                "turn:129.204.155.85:3478?transport=udp",
                "turn:129.204.155.85:3478?transport=tcp",
            ),
            autoCreds.urls,
        )
        assertEquals(1, autoCreds.turnNodes.size)
        assertEquals("129.204.155.85", autoCreds.turnNodes.first().host)

        // Tie-break prefers UDP over TCP at equal RTT.
        val tieProbes = listOf(
            TurnNodeProbeResult(host = "43.139.148.5", reachable = true, rttMs = 20, transport = "tcp"),
            TurnNodeProbeResult(host = "129.204.155.85", reachable = true, rttMs = 20, transport = "udp"),
        )
        val (_, tieHost) = selectTurnCredentials(creds, "", tieProbes)
        assertEquals("129.204.155.85", tieHost)

        // Manual pins requested node even if slower.
        val (manualCreds, manualHost) = selectTurnCredentials(creds, "43.139.148.5", probes)
        assertEquals("43.139.148.5", manualHost)
        assertEquals(
            listOf(
                "stun:43.139.148.5:3478",
                "stun:129.204.155.85:3478",
                "turn:43.139.148.5:3478?transport=udp",
                "turn:43.139.148.5:3478?transport=tcp",
            ),
            manualCreds.urls,
        )

        // Stale manual host falls back to Auto lowest-RTT node.
        val (staleCreds, staleHost) = selectTurnCredentials(creds, "9.9.9.9", probes)
        assertEquals("129.204.155.85", staleHost)
        assertEquals(autoCreds.urls, staleCreds.urls)

        // Unreachable probes preserve all configured URLs as fallback.
        val (fallbackCreds, fallbackHost) = selectTurnCredentials(
            creds,
            "",
            listOf(
                TurnNodeProbeResult(host = "43.139.148.5", reachable = false),
                TurnNodeProbeResult(host = "129.204.155.85", reachable = false),
            ),
        )
        assertEquals("", fallbackHost)
        assertEquals(creds.urls, fallbackCreds.urls)
    }

    @Test fun buildDisplayTurnNodesAppendsStalePreferredHost() {
        val nodes = listOf(TurnNodeInfo(host = "43.139.148.5", label = "广州 1"))
        val unchanged = buildDisplayTurnNodes(nodes, "43.139.148.5")
        assertEquals(1, unchanged.size)

        val withStale = buildDisplayTurnNodes(nodes, "9.9.9.9")
        assertEquals(2, withStale.size)
        assertEquals("9.9.9.9", withStale[1].host)
        assertEquals("9.9.9.9", withStale[1].displayName())
    }

    @Test fun repairFakeIceCredentialsRewritesTurnNodesConsistently() {
        val creds = IceCredentials(
            urls = listOf(
                "stun:stun.example.com:3478",
                "turn:turn.example.com:3478?transport=udp",
            ),
            username = "u",
            credential = "p",
            expiresAt = 12345L,
            turnNodes = listOf(
                TurnNodeInfo(
                    host = "turn.example.com",
                    label = "Edge",
                    urls = listOf("turn:turn.example.com:3478?transport=udp"),
                    maxKbps = 16000,
                ),
            ),
        )
        val repaired = NatProbe.repairFakeIceCredentials(creds) { host ->
            when (host) {
                "turn.example.com" -> listOf("198.18.0.10")
                "stun.example.com" -> listOf("203.0.113.5")
                else -> emptyList()
            }
        }
        assertEquals(
            listOf(
                "stun:stun.example.com:3478",
                "turn:203.0.113.5:3478?transport=udp",
            ),
            repaired.urls,
        )
        assertEquals("203.0.113.5", repaired.turnNodes.single().host)
        assertEquals(listOf("turn:203.0.113.5:3478?transport=udp"), repaired.turnNodes.single().urls)
        assertEquals(16000, repaired.turnNodes.single().maxKbps)
    }

    @Test fun turnNodeMaxKbpsResolvesPerNodeAndConservativeMinimum() {
        val emptyCreds = IceCredentials(urls = emptyList(), username = "", credential = "", expiresAt = 0L)
        assertEquals(0, turnNodeMaxKbps(emptyCreds, ""))
        assertEquals(0, turnNodeMaxKbps(emptyCreds, "43.139.148.5"))

        val creds = IceCredentials(
            urls = emptyList(),
            username = "u",
            credential = "p",
            expiresAt = 0L,
            turnNodes = listOf(
                TurnNodeInfo(host = "129.204.155.85", label = "3M", maxKbps = 2400),
                TurnNodeInfo(host = "43.139.148.5", label = "4M", maxKbps = 3200),
                TurnNodeInfo(host = "10.0.0.20", label = "20M", maxKbps = 16000),
                TurnNodeInfo(host = "10.0.0.200", label = "200M", maxKbps = 160000),
                TurnNodeInfo(host = "10.0.1.0", label = "1G", maxKbps = 800000),
            ),
        )
        assertEquals(2400, turnNodeMaxKbps(creds, "129.204.155.85"))
        assertEquals(3200, turnNodeMaxKbps(creds, "43.139.148.5"))
        assertEquals(16000, turnNodeMaxKbps(creds, "10.0.0.20"))
        assertEquals(160000, turnNodeMaxKbps(creds, "10.0.0.200"))
        assertEquals(800000, turnNodeMaxKbps(creds, "10.0.1.0"))
        // Empty host returns conservative minimum across all nodes when all have valid caps.
        assertEquals(2400, turnNodeMaxKbps(creds, ""))
        // Unknown host returns 0 directly; resolveActiveTurnMaxKbps falls back to preferred then min.
        assertEquals(0, turnNodeMaxKbps(creds, "9.9.9.9"))
        assertEquals(160000, resolveActiveTurnMaxKbps(creds, "9.9.9.9", "10.0.0.200"))
        assertEquals(2400, resolveActiveTurnMaxKbps(creds, "", ""))

        // If any node omits maxKbps or is out of bounds, empty host returns 0.
        val mixed = creds.copy(
            turnNodes = listOf(
                TurnNodeInfo(host = "129.204.155.85", maxKbps = 2400),
                TurnNodeInfo(host = "43.139.148.5", maxKbps = 0),
                TurnNodeInfo(host = "10.0.0.9", maxKbps = 500),
                TurnNodeInfo(host = "10.0.0.10", maxKbps = 2_000_000),
            ),
        )
        assertEquals(2400, turnNodeMaxKbps(mixed, "129.204.155.85"))
        assertEquals(0, turnNodeMaxKbps(mixed, "43.139.148.5"))
        assertEquals(0, turnNodeMaxKbps(mixed, "10.0.0.9"))
        assertEquals(0, turnNodeMaxKbps(mixed, "10.0.0.10"))
        assertEquals(0, turnNodeMaxKbps(mixed, ""))
        // Matched node with unset maxKbps stays 0 (does not borrow another node's cap).
        assertEquals(0, resolveActiveTurnMaxKbps(mixed, "43.139.148.5", "129.204.155.85"))

        // selectTurnCredentials preserves maxKbps on the filtered node.
        val withUrls = IceCredentials(
            urls = listOf(
                "stun:43.139.148.5:3478",
                "turn:129.204.155.85:3478?transport=udp",
                "turn:10.0.0.200:3478?transport=udp",
            ),
            username = "u",
            credential = "p",
            expiresAt = 0L,
            turnNodes = listOf(
                TurnNodeInfo(host = "129.204.155.85", label = "3M", urls = listOf("turn:129.204.155.85:3478?transport=udp"), maxKbps = 2400),
                TurnNodeInfo(host = "10.0.0.200", label = "200M", urls = listOf("turn:10.0.0.200:3478?transport=udp"), maxKbps = 160000),
            ),
        )
        val (selected200M, host200M) = selectTurnCredentials(withUrls, "10.0.0.200", emptyList())
        assertEquals("10.0.0.200", host200M)
        assertEquals(160000, selected200M.turnNodes.single().maxKbps)
    }

    @Test fun resolveSessionBitrateRangeCoversAllTurnBandwidthsAndP2P() {
        data class Case(
            val name: String,
            val isTurn: Boolean,
            val maxKbps: Int,
            val wantMin: Int,
            val wantMax: Int,
            val wantAuto: Int,
            val wantPresets: List<Int>,
            val wantLabel: String?,
            val wantSharpDisabled: Boolean,
        )

        val cases = listOf(
            Case("3M TURN", true, 2400, 1, 2, 2, listOf(1, 2), "TURN ≤ 2.4 Mbps", true),
            Case("4M TURN", true, 3200, 1, 3, 3, listOf(1, 2, 3), "TURN ≤ 3.2 Mbps", true),
            Case("4M legacy TURN default", true, 0, 1, 3, 3, listOf(1, 2, 3), "TURN ≤ 3.2 Mbps", true),
            Case("5M TURN", true, 4000, 1, 4, 4, listOf(1, 2, 3, 4), "TURN ≤ 4 Mbps", true),
            Case("7.5M TURN", true, 6000, 4, 6, 5, listOf(4, 6), "TURN ≤ 6 Mbps", true),
            Case("20M TURN", true, 16000, 4, 16, 14, listOf(4, 8, 16), "TURN ≤ 16 Mbps", false),
            Case("200M TURN", true, 160000, 4, 100, 16, listOf(8, 24, 50, 100), "TURN ≤ 100 Mbps", false),
            Case("1G TURN", true, 800000, 4, 100, 16, listOf(8, 24, 50, 100), "TURN ≤ 100 Mbps", false),
            Case("P2P", false, 0, 4, 100, 16, listOf(8, 24, 50, 100), null, false),
        )

        for (tc in cases) {
            val got = resolveSessionBitrateRange(isTurn = tc.isTurn, relayNodeMaxKbps = tc.maxKbps)
            assertEquals("${tc.name} minMbps", tc.wantMin, got.minMbps)
            assertEquals("${tc.name} maxMbps", tc.wantMax, got.maxMbps)
            assertEquals("${tc.name} autoMbps", tc.wantAuto, got.autoMbps)
            assertEquals("${tc.name} presets", tc.wantPresets, got.presets)
            assertEquals("${tc.name} capLabel", tc.wantLabel, got.capLabel)
            assertEquals(
                "${tc.name} sharpTextDisabled",
                tc.wantSharpDisabled,
                isSharpTextDisabledForRelay(tc.isTurn, tc.maxKbps),
            )
        }
    }

    @Test fun lowBandwidthTurnPreservesP2PPreferenceAndHighBandwidthUnlocks() {
        // 3M TURN node with saved P2P 50M preference:
        val initial3M = resolveSessionBitrateDisplayState(
            isTurn = true,
            relayNodeMaxKbps = 2400,
            p2pBitrateCapMbps = 50,
            relayBitrateCapMbps = 0,
        )
        assertTrue(initial3M.isAuto)
        assertEquals(2, initial3M.selectedMbps)
        assertEquals(0, resolveEffectiveMaxBitrateKbps(true, 2400, p2pBitrateCapMbps = 50, relayBitrateCapMbps = 0))

        // Manual 1M on 3M TURN stores in relayBitrateCapMbps and does NOT overwrite saved P2P 50M.
        val pick1M = applySessionBitrateSelection(
            requestedMbps = 1,
            isTurn = true,
            relayNodeMaxKbps = 2400,
            currentP2pBitrateCapMbps = 50,
        )
        assertFalse(pick1M.persistP2PPreference)
        assertEquals(50, pick1M.p2pBitrateCapMbps)
        assertEquals(1, pick1M.relayBitrateCapMbps)
        assertEquals(1000, pick1M.effectiveMaxBitrateKbps)

        val manual3M = resolveSessionBitrateDisplayState(
            isTurn = true,
            relayNodeMaxKbps = 2400,
            p2pBitrateCapMbps = pick1M.p2pBitrateCapMbps,
            relayBitrateCapMbps = pick1M.relayBitrateCapMbps,
        )
        assertFalse(manual3M.isAuto)
        assertEquals(1, manual3M.selectedMbps)
        assertEquals(1, manual3M.effectiveCapMbps)

        // Switching back to Auto on 3M TURN still preserves saved P2P 50M.
        val backAuto = applySessionBitrateSelection(
            requestedMbps = 0,
            isTurn = true,
            relayNodeMaxKbps = 2400,
            currentP2pBitrateCapMbps = 50,
        )
        assertFalse(backAuto.persistP2PPreference)
        assertEquals(50, backAuto.p2pBitrateCapMbps)
        assertEquals(0, backAuto.relayBitrateCapMbps)
        assertEquals(0, backAuto.effectiveMaxBitrateKbps)

        // Medium-BW 20M TURN (16 Mbps): clamps outgoing saved 50M to 16000 kbps; user pick persists.
        assertEquals(16000, resolveEffectiveMaxBitrateKbps(true, 16000, p2pBitrateCapMbps = 50, relayBitrateCapMbps = 0))
        val display20M = resolveSessionBitrateDisplayState(true, 16000, p2pBitrateCapMbps = 50, relayBitrateCapMbps = 0)
        assertFalse(display20M.isAuto)
        assertEquals(16, display20M.selectedMbps)
        val pick8M = applySessionBitrateSelection(8, true, 16000, currentP2pBitrateCapMbps = 50)
        assertTrue(pick8M.persistP2PPreference)
        assertEquals(8, pick8M.p2pBitrateCapMbps)
        assertEquals(8000, pick8M.effectiveMaxBitrateKbps)

        // High-BW 200M TURN (160 Mbps): unlocks full 4..100 Mbps, applies saved 50M, allows 100M.
        assertEquals(50000, resolveEffectiveMaxBitrateKbps(true, 160000, p2pBitrateCapMbps = 50, relayBitrateCapMbps = 0))
        val pick100M = applySessionBitrateSelection(100, true, 160000, currentP2pBitrateCapMbps = 50)
        assertTrue(pick100M.persistP2PPreference)
        assertEquals(100, pick100M.p2pBitrateCapMbps)
        assertEquals(100000, pick100M.effectiveMaxBitrateKbps)
    }

    @Test fun probeTurnNodesMeasuresLocalUdpStunAndTcpFallbackInOrder() = runBlocking {
        val slowResponder = startFakeStunResponder(delayMs = 90L)
        val fastResponder = startFakeStunResponder(delayMs = 0L)
        val tcpServer = ServerSocket(0, 8, InetAddress.getByName("127.0.0.1"))
        val tcpAcceptThread = thread(isDaemon = true, name = "test-turn-tcp") {
            while (!tcpServer.isClosed) {
                runCatching { tcpServer.accept().close() }.onFailure { break }
            }
        }

        try {
            val nodes = listOf(
                TurnNodeInfo(
                    host = "slow.turn.test",
                    label = "Slow",
                    urls = listOf("turn:127.0.0.1:${slowResponder.port}?transport=udp"),
                ),
                TurnNodeInfo(
                    host = "fast.turn.test",
                    label = "Fast",
                    urls = listOf("turn:127.0.0.1:${fastResponder.port}?transport=udp"),
                ),
                TurnNodeInfo(
                    host = "tcp.turn.test",
                    label = "TCP",
                    urls = listOf("turn:127.0.0.1:${tcpServer.localPort}?transport=tcp"),
                ),
            )

            val results = probeTurnNodes(nodes, timeoutMs = 1500)
            assertEquals(3, results.size)
            assertEquals("slow.turn.test", results[0].host)
            assertEquals("fast.turn.test", results[1].host)
            assertEquals("tcp.turn.test", results[2].host)

            assertTrue("slow UDP should be reachable", results[0].reachable)
            assertEquals("udp", results[0].transport)
            assertTrue("fast UDP should be reachable", results[1].reachable)
            assertEquals("udp", results[1].transport)
            assertTrue("TCP node should be reachable", results[2].reachable)
            assertEquals("tcp", results[2].transport)
            assertTrue(
                "expected fast RTT (${results[1].rttMs}ms) < slow RTT (${results[0].rttMs}ms)",
                results[1].rttMs < results[0].rttMs,
            )
            assertTrue(results[2].rttMs >= 1)
        } finally {
            slowResponder.close()
            fastResponder.close()
            runCatching { tcpServer.close() }
            tcpAcceptThread.join(500)
        }
    }

    @Test fun probeTurnNodesFallsBackToTcpWhenUdpResponseIsInvalidOrUnavailable() = runBlocking {
        // Bind a UDP socket that replies with invalid (non-STUN) bytes, and a TCP server
        // so probing a node with both UDP and TCP URLs exercises the UDP -> TCP fallback.
        val badUdpSocket = DatagramSocket(0, InetAddress.getByName("127.0.0.1"))
        val badUdpThread = thread(isDaemon = true, name = "test-bad-udp") {
            val buf = ByteArray(256)
            while (!badUdpSocket.isClosed) {
                val pkt = DatagramPacket(buf, buf.size)
                try {
                    badUdpSocket.receive(pkt)
                } catch (_: Throwable) {
                    break
                }
                val bogus = ByteArray(20) { 0x55 }
                runCatching { badUdpSocket.send(DatagramPacket(bogus, bogus.size, pkt.socketAddress)) }
            }
        }
        val tcpServer = ServerSocket(0, 8, InetAddress.getByName("127.0.0.1"))
        val tcpThread = thread(isDaemon = true, name = "test-fallback-tcp") {
            while (!tcpServer.isClosed) {
                runCatching { tcpServer.accept().close() }.onFailure { break }
            }
        }
        try {
            val nodes = listOf(
                TurnNodeInfo(
                    host = "fallback.turn.test",
                    label = "Fallback",
                    urls = listOf(
                        "turn:127.0.0.1:${badUdpSocket.localPort}?transport=udp",
                        "turn:127.0.0.1:${tcpServer.localPort}?transport=tcp",
                    ),
                ),
            )
            val results = probeTurnNodes(nodes, timeoutMs = 1000)
            assertEquals(1, results.size)
            assertTrue("expected TCP fallback to succeed", results[0].reachable)
            assertEquals("tcp", results[0].transport)
            assertTrue(results[0].rttMs >= 1)
        } finally {
            runCatching { badUdpSocket.close() }
            runCatching { tcpServer.close() }
            badUdpThread.join(500)
            tcpThread.join(500)
        }
    }

    private class FakeStunResponder(
        val port: Int,
        private val socket: DatagramSocket,
        private val worker: Thread,
    ) {
        fun close() {
            runCatching { socket.close() }
            worker.join(500)
        }
    }

    private fun startFakeStunResponder(delayMs: Long): FakeStunResponder {
        val socket = DatagramSocket(0, InetAddress.getByName("127.0.0.1"))
        val worker = thread(isDaemon = true, name = "test-stun-${socket.localPort}") {
            val buf = ByteArray(1500)
            while (!socket.isClosed) {
                val packet = DatagramPacket(buf, buf.size)
                try {
                    socket.receive(packet)
                } catch (_: Throwable) {
                    break
                }
                if (packet.length < 20) continue
                val magic = ((buf[4].toInt() and 0xFF) shl 24) or
                    ((buf[5].toInt() and 0xFF) shl 16) or
                    ((buf[6].toInt() and 0xFF) shl 8) or
                    (buf[7].toInt() and 0xFF)
                if (magic != 0x2112A442) continue
                val resp = ByteArray(20)
                resp[0] = 0x01
                resp[1] = 0x01
                resp[2] = 0x00
                resp[3] = 0x00
                System.arraycopy(buf, 4, resp, 4, 16)
                val targetAddr = packet.socketAddress
                if (delayMs > 0L) {
                    Thread.sleep(delayMs)
                }
                runCatching {
                    socket.send(DatagramPacket(resp, resp.size, targetAddr))
                }
            }
        }
        return FakeStunResponder(socket.localPort, socket, worker)
    }
}
