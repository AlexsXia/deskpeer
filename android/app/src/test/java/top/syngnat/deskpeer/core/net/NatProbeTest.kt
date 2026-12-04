package top.syngnat.deskpeer.core.net

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Test
import java.net.DatagramPacket
import java.net.DatagramSocket
import java.net.InetAddress
import java.nio.ByteBuffer
import java.nio.ByteOrder
import java.util.concurrent.atomic.AtomicInteger
import kotlin.concurrent.thread

class NatProbeTest {
    @Test fun probeEndpointsSucceedsUnderHighCrossBorderLatency() {
        NatProbe.clearCacheForTest()
        val calls1 = AtomicInteger(0)
        val sock1 = DatagramSocket(0, InetAddress.getByName("127.0.0.1"))
        val sock2 = DatagramSocket(0, InetAddress.getByName("127.0.0.1"))
        val pubIp = byteArrayOf(198.toByte(), 51, 100, 88)

        val t1 = thread(isDaemon = true) {
            val buf = ByteArray(512)
            while (!sock1.isClosed) {
                val pkt = DatagramPacket(buf, buf.size)
                runCatching { sock1.receive(pkt) }.onFailure { break }
                Thread.sleep(300)
                val txId = pkt.data.copyOfRange(8, 20)
                val port = if (calls1.incrementAndGet() == 1) 41000 else 41004
                val resp = buildMockStunResponse(txId, pubIp, port, xor = true)
                sock1.send(DatagramPacket(resp, resp.size, pkt.address, pkt.port))
            }
        }
        val t2 = thread(isDaemon = true) {
            val buf = ByteArray(512)
            while (!sock2.isClosed) {
                val pkt = DatagramPacket(buf, buf.size)
                runCatching { sock2.receive(pkt) }.onFailure { break }
                Thread.sleep(300)
                val txId = pkt.data.copyOfRange(8, 20)
                val resp = buildMockStunResponse(txId, pubIp, 41002, xor = true)
                sock2.send(DatagramPacket(resp, resp.size, pkt.address, pkt.port))
            }
        }
        try {
            val res = NatProbe.probeEndpoints(
                StunEndpoint("127.0.0.1", sock1.localPort),
                StunEndpoint("127.0.0.1", sock2.localPort),
                timeoutMs = 2200L,
            )
            assertEquals(NatProbeResult.TYPE_SYMMETRIC_SEQUENTIAL, res.type)
            assertEquals(2, res.portStep)
            assertEquals("198.51.100.88", res.publicIp)
        } finally {
            sock1.close()
            sock2.close()
            t1.join(500)
            t2.join(500)
        }
    }

    @Test fun repairFakeIceUrlsRewritesFakeIpWithSiblingRealIp() {
        val urls = listOf(
            "stun:stun.syngnat.top:3478",
            "turn:turn.syngnat.top:3478?transport=udp",
            "turns:turn.syngnat.top:5349?transport=tcp",
        )
        val lookup: (String) -> List<String> = { host ->
            when (host.lowercase()) {
                "turn.syngnat.top" -> listOf("198.18.0.5")
                "stun.syngnat.top" -> listOf("104.21.93.193", "23.132.252.108")
                else -> emptyList()
            }
        }
        val repaired = NatProbe.repairFakeIceUrls(urls, lookup)
        assertEquals(
            listOf(
                "stun:stun.syngnat.top:3478",
                "turn:23.132.252.108:3478?transport=udp",
                "turns:turn.syngnat.top:5349?transport=tcp",
            ),
            repaired,
        )

        val bothFake = NatProbe.repairFakeIceUrls(listOf("stun:stun.syngnat.top:3478")) { host ->
            when (host.lowercase()) {
                "stun.syngnat.top" -> listOf("198.19.1.2")
                "turn.syngnat.top" -> listOf("172.67.214.46", "23.132.252.108")
                else -> emptyList()
            }
        }
        assertEquals(listOf("stun:23.132.252.108:3478"), bothFake)
    }
    @Test fun resolveStunPairPrefersStunAndDerivesTurnFallback() {
        val pair = NatProbe.resolveStunPair(
            listOf("stun:stun.syngnat.top:3478?transport=udp", "turn:turn.syngnat.top:3478"),
        )
        assertNotNull(pair)
        assertEquals(StunEndpoint("stun.syngnat.top", 3478), pair!!.first)
        assertEquals(StunEndpoint("stun.syngnat.top", 3479), pair.second)

        val derived = NatProbe.resolveStunPair(
            listOf("turn:turn.syngnat.top:3478?transport=tcp"),
        )
        assertNotNull(derived)
        assertEquals(StunEndpoint("stun.syngnat.top", 3478), derived!!.first)
        assertEquals(StunEndpoint("stun.syngnat.top", 3479), derived.second)

        val dualHost = NatProbe.resolveStunPair(
            listOf("stun:43.139.148.5:3478", "stun:43.139.148.5:3479", "stun:23.132.252.108:3478"),
        )
        assertNotNull(dualHost)
        assertEquals(StunEndpoint("43.139.148.5", 3478), dualHost!!.first)
        assertEquals(StunEndpoint("23.132.252.108", 3478), dualHost.second)

        assertNull(NatProbe.resolveStunPair(emptyList()))
    }

    @Test fun bindingCodecRoundTripsXorAndMappedAddresses() {
        val (req, txId) = NatProbe.buildBindingRequest()
        assertEquals(20, req.size)

        val xorResp = buildMockStunResponse(txId, byteArrayOf(198.toByte(), 51, 100, 77), 35059, xor = true)
        val parsedXor = NatProbe.parseBindingResponse(xorResp, xorResp.size, txId)
        assertEquals("198.51.100.77" to 35059, parsedXor)

        val mappedResp = buildMockStunResponse(txId, byteArrayOf(198.toByte(), 51, 100, 78), 40001, xor = false)
        val parsedMapped = NatProbe.parseBindingResponse(mappedResp, mappedResp.size, txId)
        assertEquals("198.51.100.78" to 40001, parsedMapped)

        val badTx = ByteArray(12) { 0x42 }
        assertNull(NatProbe.parseBindingResponse(xorResp, xorResp.size, badTx))
    }

    @Test fun classifySymmetricDetectsSequentialAndRandom() {
        assertEquals(
            NatProbeResult.TYPE_SYMMETRIC_SEQUENTIAL to 4,
            NatProbe.classifySymmetric("203.0.113.1", 35000, 35004, "203.0.113.1", 35008, true),
        )
        assertEquals(
            NatProbeResult.TYPE_SYMMETRIC_RANDOM to 0,
            NatProbe.classifySymmetric("203.0.113.1", 15000, 29000, "203.0.113.1", 49100, true),
        )
    }

    @Test fun probeEndpointsWorksAgainstLoopbackMockStunServers() {
        NatProbe.clearCacheForTest()
        val calls1 = AtomicInteger(0)
        val sock1 = DatagramSocket(0, InetAddress.getByName("127.0.0.1"))
        val sock2 = DatagramSocket(0, InetAddress.getByName("127.0.0.1"))
        val pubIp = byteArrayOf(198.toByte(), 51, 100, 99)

        val t1 = thread(isDaemon = true) {
            val buf = ByteArray(512)
            while (!sock1.isClosed) {
                val pkt = DatagramPacket(buf, buf.size)
                runCatching { sock1.receive(pkt) }.onFailure { break }
                val txId = pkt.data.copyOfRange(8, 20)
                val port = if (calls1.incrementAndGet() == 1) 42000 else 42004
                val resp = buildMockStunResponse(txId, pubIp, port, xor = true)
                sock1.send(DatagramPacket(resp, resp.size, pkt.address, pkt.port))
            }
        }
        val t2 = thread(isDaemon = true) {
            val buf = ByteArray(512)
            while (!sock2.isClosed) {
                val pkt = DatagramPacket(buf, buf.size)
                runCatching { sock2.receive(pkt) }.onFailure { break }
                val txId = pkt.data.copyOfRange(8, 20)
                val resp = buildMockStunResponse(txId, pubIp, 42002, xor = true)
                sock2.send(DatagramPacket(resp, resp.size, pkt.address, pkt.port))
            }
        }
        try {
            val res = NatProbe.probeEndpoints(
                StunEndpoint("127.0.0.1", sock1.localPort),
                StunEndpoint("127.0.0.1", sock2.localPort),
                timeoutMs = 800L,
            )
            assertEquals(NatProbeResult.TYPE_SYMMETRIC_SEQUENTIAL, res.type)
            assertEquals(2, res.portStep)
            assertEquals("198.51.100.99", res.publicIp)
        } finally {
            sock1.close()
            sock2.close()
            t1.join(300)
            t2.join(300)
        }
    }

    @Test fun onNetworkChangedInvalidatesCachedProbeResult() {
        NatProbe.clearCacheForTest()
        val hits = AtomicInteger(0)
        val sock1 = DatagramSocket(0, InetAddress.getByName("127.0.0.1"))
        val sock2 = DatagramSocket(0, InetAddress.getByName("127.0.0.1"))
        val t1 = thread(isDaemon = true) {
            val buf = ByteArray(512)
            while (!sock1.isClosed) {
                val pkt = DatagramPacket(buf, buf.size)
                runCatching { sock1.receive(pkt) }.onFailure { break }
                val n = hits.incrementAndGet()
                val txId = pkt.data.copyOfRange(8, 20)
                val ip = byteArrayOf(198.toByte(), 51, 100, (10 + n).toByte())
                val resp = buildMockStunResponse(txId, ip, 43000, xor = true)
                sock1.send(DatagramPacket(resp, resp.size, pkt.address, pkt.port))
            }
        }
        val t2 = thread(isDaemon = true) {
            val buf = ByteArray(512)
            while (!sock2.isClosed) {
                val pkt = DatagramPacket(buf, buf.size)
                runCatching { sock2.receive(pkt) }.onFailure { break }
                val txId = pkt.data.copyOfRange(8, 20)
                val ip = byteArrayOf(198.toByte(), 51, 100, (10 + hits.get()).toByte())
                val resp = buildMockStunResponse(txId, ip, 43000, xor = true)
                sock2.send(DatagramPacket(resp, resp.size, pkt.address, pkt.port))
            }
        }
        try {
            val urls = listOf("stun:127.0.0.1:${sock1.localPort}", "stun:127.0.0.1:${sock2.localPort}")
            val first = NatProbe.probeCached(urls, timeoutMs = 800L)
            assertEquals("198.51.100.11", first.publicIp)

            val cached = NatProbe.probeCached(urls, timeoutMs = 800L)
            assertEquals("198.51.100.11", cached.publicIp)
            assertEquals(1, hits.get())

            NatProbe.onNetworkChanged()
            val refreshed = NatProbe.probeCached(urls, timeoutMs = 800L)
            assertEquals("198.51.100.12", refreshed.publicIp)
            assertEquals(2, hits.get())

            // Concurrent probeCached calls for the same key share one inflight STUN probe.
            NatProbe.clearCacheForTest()
            hits.set(0)
            val r1 = arrayOfNulls<NatProbeResult>(1)
            val r2 = arrayOfNulls<NatProbeResult>(1)
            val c1 = thread { r1[0] = NatProbe.probeCached(urls, timeoutMs = 1500L) }
            val c2 = thread { r2[0] = NatProbe.probeCached(urls, timeoutMs = 1500L) }
            c1.join(1500)
            c2.join(1500)
            assertEquals(1, hits.get())
            assertEquals(r1[0]?.publicIp, r2[0]?.publicIp)
        } finally {
            sock1.close()
            sock2.close()
            t1.join(300)
            t2.join(300)
        }
    }

    private fun buildMockStunResponse(txId: ByteArray, ip4: ByteArray, port: Int, xor: Boolean): ByteArray {
        val cookie = 0x2112A442
        return ByteBuffer.allocate(32).order(ByteOrder.BIG_ENDIAN).apply {
            putShort(0x0101)
            putShort(12)
            putInt(cookie)
            put(txId)
            putShort(if (xor) 0x0020 else 0x0001)
            putShort(8)
            put(0)
            put(1)
            if (xor) {
                putShort((port xor (cookie ushr 16)).toShort())
                put((ip4[0].toInt() xor 0x21).toByte())
                put((ip4[1].toInt() xor 0x12).toByte())
                put((ip4[2].toInt() xor 0xa4).toByte())
                put((ip4[3].toInt() xor 0x42).toByte())
            } else {
                putShort(port.toShort())
                put(ip4)
            }
        }.array()
    }
}
