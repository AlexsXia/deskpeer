package top.syngnat.deskpeer.core.net

import top.syngnat.deskpeer.core.model.IceCredentials
import top.syngnat.deskpeer.core.model.TurnNodeInfo
import top.syngnat.deskpeer.core.session.normalizeTurnHost
import java.net.DatagramPacket
import java.net.DatagramSocket
import java.net.Inet4Address
import java.net.InetAddress
import java.net.InetSocketAddress
import java.nio.ByteBuffer
import java.nio.ByteOrder
import java.security.SecureRandom
import java.util.concurrent.Callable
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.ThreadFactory
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicLong
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlin.math.abs

data class NatProbeResult(
    val type: String = TYPE_UNKNOWN,
    val portStep: Int = 0,
    val publicIp: String = "",
    val secondaryPublicIp: String = "",
    val primaryPort: Int = 0,
    val secondaryPort: Int = 0,
) {
    val isMultiIp: Boolean
        get() = publicIp.isNotEmpty() && secondaryPublicIp.isNotEmpty() && publicIp != secondaryPublicIp

    companion object {
        const val TYPE_UNKNOWN = "unknown"
        const val TYPE_CONE = "cone"
        const val TYPE_SYMMETRIC_SEQUENTIAL = "symmetric-sequential"
        const val TYPE_SYMMETRIC_RANDOM = "symmetric-random"
    }
}

data class StunEndpoint(val host: String, val port: Int)

object NatProbe {
    private const val DEFAULT_STUN_PORT = 3478
    private const val STUN_HEADER_SIZE = 20
    private const val STUN_BINDING_REQUEST = 0x0001
    private const val STUN_BINDING_SUCCESS = 0x0101
    private const val STUN_MAGIC_COOKIE = 0x2112A442
    private const val ATTR_MAPPED_ADDRESS = 0x0001
    private const val ATTR_XOR_MAPPED_ADDRESS = 0x0020
    private const val POSITIVE_TTL_MS = 5 * 60 * 1000L
    private const val NEGATIVE_TTL_MS = 60 * 1000L
    private val FALLBACK_STUN_ENDPOINTS = listOf(
        StunEndpoint("stun.chat.bilibili.com", DEFAULT_STUN_PORT),
        StunEndpoint("stun.cloudflare.com", DEFAULT_STUN_PORT),
    )

    private class InflightProbe(val key: String, val gen: Long) {
        val latch = CountDownLatch(1)
        @Volatile var result: NatProbeResult = NatProbeResult()
    }

    private val random = SecureRandom()
    private val cacheLock = Any()
    private val networkGeneration = AtomicLong(0L)
    private val dnsExecutor = Executors.newCachedThreadPool(
        ThreadFactory { runnable ->
            Thread(runnable, "deskpeer-natprobe-dns").apply { isDaemon = true }
        },
    )
    private var cacheGen: Long = 0L
    private var cachedKey: String? = null
    private var cachedAtMs: Long = 0L
    private var cachedNetGen: Long = -1L
    private var cachedResult: NatProbeResult? = null
    private var lastGoodKey: String? = null
    private var lastGoodAtMs: Long = 0L
    private var lastGoodNetGen: Long = -1L
    private var lastGoodResult: NatProbeResult? = null
    private var inflightProbe: InflightProbe? = null

    @Volatile internal var primaryFallbackPort: Int = DEFAULT_STUN_PORT
    @Volatile internal var fallbackEndpointsForTest: List<StunEndpoint>? = null
    @Volatile internal var probeEndpointsOverrideForTest: ((StunEndpoint, StunEndpoint, Long) -> NatProbeResult)? = null
    @Volatile internal var dnsLookupOverrideForTest: ((String) -> Array<InetAddress>)? = null

    fun resolveStunPair(iceUrls: List<String>): Pair<StunEndpoint, StunEndpoint>? {
        val stunCands = mutableListOf<StunEndpoint>()
        val stunsCands = mutableListOf<StunEndpoint>()
        var fallbackHost: String? = null
        for (raw in iceUrls) {
            val trimmed = raw.trim()
            val lower = trimmed.lowercase()
            when {
                lower.startsWith("stun:") -> {
                    parseIceEndpoint(trimmed.substring(5), DEFAULT_STUN_PORT)?.let { stunCands += it }
                }
                lower.startsWith("stuns:") -> {
                    parseIceEndpoint(trimmed.substring(6), DEFAULT_STUN_PORT)?.let { ep ->
                        val udpPort = if (ep.port == 5349) DEFAULT_STUN_PORT else ep.port
                        stunsCands += StunEndpoint(ep.host, udpPort)
                    }
                }
                lower.startsWith("turn:") || lower.startsWith("turns:") -> {
                    if (fallbackHost == null) {
                        val idx = trimmed.indexOf(':')
                        val ep = if (idx >= 0) parseIceEndpoint(trimmed.substring(idx + 1), DEFAULT_STUN_PORT) else null
                        if (ep != null) {
                            fallbackHost = deriveStunHost(ep.host)
                        }
                    }
                }
            }
        }
        val allCands = stunCands + stunsCands
        val first = allCands.firstOrNull() ?: fallbackHost?.let { StunEndpoint(it, DEFAULT_STUN_PORT) } ?: return null
        val diffHost = allCands.drop(1).firstOrNull { !it.host.equals(first.host, ignoreCase = true) }
        if (diffHost != null) {
            return first to diffHost
        }
        if (first.port >= 65535) return null
        val second = StunEndpoint(first.host, first.port + 1)
        return first to second
    }

    fun invalidate() {
        synchronized(cacheLock) {
            cacheGen++
            cachedKey = null
            cachedAtMs = 0L
            cachedNetGen = -1L
            cachedResult = null
            lastGoodKey = null
            lastGoodAtMs = 0L
            lastGoodNetGen = -1L
            lastGoodResult = null
            inflightProbe = null
        }
    }

    fun cachedType(): String {
        val now = System.currentTimeMillis()
        val curNetGen = networkGeneration.get()
        synchronized(cacheLock) {
            val prev = cachedResult
            if (prev != null && cachedNetGen == curNetGen && prev.type != NatProbeResult.TYPE_UNKNOWN && now - cachedAtMs < POSITIVE_TTL_MS) {
                return prev.type
            }
            val good = lastGoodResult
            if (good != null && lastGoodNetGen == curNetGen && good.type != NatProbeResult.TYPE_UNKNOWN && now - lastGoodAtMs < POSITIVE_TTL_MS * 6) {
                return good.type
            }
            return NatProbeResult.TYPE_UNKNOWN
        }
    }

    fun hasKnownCachedResult(): Boolean = cachedType() != NatProbeResult.TYPE_UNKNOWN

    fun onNetworkChanged() {
        networkGeneration.incrementAndGet()
        invalidate()
    }

    fun probeCached(iceUrls: List<String>, timeoutMs: Long = 2200L, forceRefresh: Boolean = false): NatProbeResult {
        val pair = resolveStunPair(iceUrls) ?: return NatProbeResult()
        val netGen = networkGeneration.get()
        val key = "${pair.first.host}:${pair.first.port}->${pair.second.host}:${pair.second.port}|net=$netGen"
        val now = System.currentTimeMillis()
        var staleFallback: NatProbeResult? = null
        var joinInflight: InflightProbe? = null
        var mine: InflightProbe? = null
        var startedGen = 0L
        synchronized(cacheLock) {
            startedGen = cacheGen
            val good = lastGoodResult
            if (!forceRefresh && good != null && lastGoodKey == key && lastGoodNetGen == netGen && good.type != NatProbeResult.TYPE_UNKNOWN && now - lastGoodAtMs < POSITIVE_TTL_MS * 6) {
                staleFallback = good
            }
            val prev = cachedResult
            if (!forceRefresh && prev != null && cachedKey == key && cachedNetGen == netGen) {
                val ttl = if (prev.type == NatProbeResult.TYPE_UNKNOWN) NEGATIVE_TTL_MS else POSITIVE_TTL_MS
                if (now - cachedAtMs < ttl) {
                    if (prev.type != NatProbeResult.TYPE_UNKNOWN) return prev
                    if (staleFallback != null) return staleFallback!!
                    return prev
                }
            }
            val active = inflightProbe
            if (!forceRefresh && active != null && active.key == key && active.gen == startedGen) {
                joinInflight = active
            } else {
                mine = InflightProbe(key, startedGen)
                inflightProbe = mine
            }
        }
        joinInflight?.let { existing ->
            val finished = runCatching { existing.latch.await(timeoutMs.coerceAtLeast(150L), TimeUnit.MILLISECONDS) }.getOrDefault(false)
            if (finished) {
                val joined = existing.result
                if (joined.type == NatProbeResult.TYPE_UNKNOWN && staleFallback != null) {
                    return staleFallback!!
                }
                return joined
            }
            return staleFallback ?: NatProbeResult()
        }
        val activeMine = mine!!
        var result = NatProbeResult()
        var completed = false
        try {
            val probeFn = probeEndpointsOverrideForTest
            result = runCatching {
                if (probeFn != null) {
                    probeFn(pair.first, pair.second, timeoutMs)
                } else {
                    probeEndpoints(pair.first, pair.second, timeoutMs)
                }
            }.getOrDefault(NatProbeResult())
            completed = true
        } finally {
            activeMine.result = result
            synchronized(cacheLock) {
                if (inflightProbe === activeMine) {
                    inflightProbe = null
                }
                if (completed && cacheGen == startedGen && networkGeneration.get() == netGen) {
                    val updatedAt = System.currentTimeMillis()
                    cachedKey = key
                    cachedAtMs = updatedAt
                    cachedNetGen = netGen
                    cachedResult = result
                    if (result.type != NatProbeResult.TYPE_UNKNOWN) {
                        lastGoodKey = key
                        lastGoodAtMs = updatedAt
                        lastGoodNetGen = netGen
                        lastGoodResult = result
                    }
                }
            }
            activeMine.latch.countDown()
        }
        if (result.type == NatProbeResult.TYPE_UNKNOWN && staleFallback != null) {
            return staleFallback!!
        }
        return result
    }

    internal fun clearCacheForTest() {
        primaryFallbackPort = DEFAULT_STUN_PORT
        fallbackEndpointsForTest = null
        probeEndpointsOverrideForTest = null
        dnsLookupOverrideForTest = null
        invalidate()
    }

    internal fun probeEndpoints(
        primary: StunEndpoint,
        secondary: StunEndpoint,
        timeoutMs: Long = 2200L,
    ): NatProbeResult {
        val deadlineMs = System.currentTimeMillis() + timeoutMs.coerceAtLeast(150L)
        var pAddr = resolveUdp4(primary, deadlineMs) ?: return NatProbeResult()
        val sAddr = if (secondary.host.equals(primary.host, ignoreCase = true)) {
            InetSocketAddress(pAddr.address, secondary.port)
        } else {
            resolveUdp4(secondary, deadlineMs)
        }
        var sameHostAlt = if ((sAddr == null || sAddr.address != pAddr.address) && pAddr.port < 65535) {
            InetSocketAddress(pAddr.address, pAddr.port + 1)
        } else {
            null
        }

        DatagramSocket(0).use { sock1 ->
            var r1 = queryStun(sock1, pAddr, remainingSlice(deadlineMs, 650))
            if (r1 == null && pAddr.port == primaryFallbackPort && pAddr.port < 65535) {
                val altPrimary = InetSocketAddress(pAddr.address, pAddr.port + 1)
                val altHit = queryStun(sock1, altPrimary, remainingSlice(deadlineMs, 420))
                if (altHit != null) {
                    r1 = altHit
                    pAddr = altPrimary
                    if (sameHostAlt != null && sameHostAlt.address == altPrimary.address && sameHostAlt.port == altPrimary.port) {
                        sameHostAlt = null
                    }
                }
            }
            if (r1 == null) return NatProbeResult()

            var r2: Pair<String, Int>? = null
            if (sAddr != null && !(sAddr.address == pAddr.address && sAddr.port == pAddr.port)) {
                r2 = queryStun(sock1, sAddr, remainingSlice(deadlineMs, 420))
            }
            var usedFallback = false
            val fallbacks = fallbackEndpointsForTest ?: FALLBACK_STUN_ENDPOINTS
            fun queryFallback(): Pair<String, Int>? {
                var mismatch: Pair<String, Int>? = null
                for (endpoint in fallbacks) {
                    val left = deadlineMs - System.currentTimeMillis()
                    if (left <= 60L) break
                    if (pAddr.address.isLoopbackAddress && !isLoopbackEndpoint(endpoint)) continue
                    val candAddr = resolveUdp4(endpoint, deadlineMs) ?: continue
                    if (candAddr.address == pAddr.address && candAddr.port == pAddr.port) continue
                    if (pAddr.address.isLoopbackAddress && !candAddr.address.isLoopbackAddress) continue
                    if (sAddr != null && candAddr.address == sAddr.address && candAddr.port == sAddr.port) continue
                    val hit = queryStun(sock1, candAddr, remainingSlice(deadlineMs, 400))
                    if (hit != null) {
                        if (hit.first == r1.first) {
                            return hit
                        }
                        if (mismatch == null) {
                            mismatch = hit
                        }
                    }
                }
                return mismatch
            }
            if (r2 == null) {
                usedFallback = true
                r2 = queryFallback()
            }
            if (r2 == null && sameHostAlt != null) {
                val altHit = queryStun(sock1, sameHostAlt, remainingSlice(deadlineMs, 400))
                if (altHit != null && altHit.first == r1.first && altHit.second != r1.second) {
                    r2 = altHit
                }
            }
            if (r2 != null && r2.first != r1.first && sAddr != null && sAddr.address != pAddr.address && !usedFallback) {
                val cand = queryFallback()
                if (cand != null && cand.first == r1.first) {
                    r2 = cand
                }
            }
            if (r2 != null && r2.first != r1.first && sameHostAlt != null) {
                val altHit = queryStun(sock1, sameHostAlt, remainingSlice(deadlineMs, 400))
                if (altHit != null && altHit.first == r1.first && altHit.second != r1.second) {
                    r2 = altHit
                }
            }
            if (r2 == null) {
                return NatProbeResult(publicIp = r1.first, primaryPort = r1.second)
            }

            if (r1.first == r2.first && r1.second == r2.second) {
                return NatProbeResult(
                    type = NatProbeResult.TYPE_CONE,
                    portStep = 0,
                    publicIp = r1.first,
                    secondaryPublicIp = r2.first,
                    primaryPort = r1.second,
                    secondaryPort = r2.second,
                )
            }
            if (r1.first != r2.first) {
                return NatProbeResult(
                    type = NatProbeResult.TYPE_SYMMETRIC_RANDOM,
                    portStep = 0,
                    publicIp = r1.first,
                    secondaryPublicIp = r2.first,
                    primaryPort = r1.second,
                    secondaryPort = r2.second,
                )
            }

            val r3 = if (deadlineMs - System.currentTimeMillis() >= 150L) {
                runCatching {
                    DatagramSocket(0).use { sock2 ->
                        queryStun(sock2, pAddr, remainingSlice(deadlineMs, 800))
                    }
                }.getOrNull()
            } else {
                null
            }
            val (type, step) = classifySymmetric(r1.first, r1.second, r2.second, r3?.first, r3?.second ?: 0, r3 != null)
            return NatProbeResult(
                type = type,
                portStep = step,
                publicIp = r1.first,
                secondaryPublicIp = r2.first,
                primaryPort = r1.second,
                secondaryPort = r2.second,
            )
        }
    }

    internal fun classifySymmetric(
        ip1: String,
        port1: Int,
        port2: Int,
        ip3: String?,
        port3: Int,
        hasThird: Boolean,
    ): Pair<String, Int> {
        val d1 = port2 - port1
        if (hasThird && ip3 == ip1) {
            val d2 = port3 - port2
            val sameSign = (d1 > 0 && d2 > 0) || (d1 < 0 && d2 < 0)
            if (sameSign && abs(d1) <= 16 && abs(d2) <= 16) {
                val chosen = if (abs(d1) <= abs(d2)) d1 else d2
                return NatProbeResult.TYPE_SYMMETRIC_SEQUENTIAL to chosen
            }
            if (sameSign && abs(d1) <= 16 && abs(d2) <= 32) {
                return NatProbeResult.TYPE_SYMMETRIC_SEQUENTIAL to d1
            }
            return NatProbeResult.TYPE_SYMMETRIC_RANDOM to 0
        }
        return if (d1 != 0 && abs(d1) <= 16) {
            NatProbeResult.TYPE_SYMMETRIC_SEQUENTIAL to d1
        } else {
            NatProbeResult.TYPE_SYMMETRIC_RANDOM to 0
        }
    }

    internal fun buildBindingRequest(): Pair<ByteArray, ByteArray> {
        val txId = ByteArray(12)
        random.nextBytes(txId)
        val pkt = ByteBuffer.allocate(STUN_HEADER_SIZE).order(ByteOrder.BIG_ENDIAN).apply {
            putShort(STUN_BINDING_REQUEST.toShort())
            putShort(0)
            putInt(STUN_MAGIC_COOKIE)
            put(txId)
        }.array()
        return pkt to txId
    }

    internal fun parseBindingResponse(pkt: ByteArray, len: Int, txId: ByteArray): Pair<String, Int>? {
        if (len < STUN_HEADER_SIZE || len > pkt.size || txId.size != 12) return null
        val buf = ByteBuffer.wrap(pkt, 0, len).order(ByteOrder.BIG_ENDIAN)
        val msgType = buf.short.toInt() and 0xffff
        val msgLen = buf.short.toInt() and 0xffff
        val cookie = buf.int
        if (msgType != STUN_BINDING_SUCCESS || cookie != STUN_MAGIC_COOKIE) return null
        if (STUN_HEADER_SIZE + msgLen > len) return null
        val gotTx = ByteArray(12)
        buf.get(gotTx)
        if (!gotTx.contentEquals(txId)) return null

        var fallback: Pair<String, Int>? = null
        val end = STUN_HEADER_SIZE + msgLen
        var off = STUN_HEADER_SIZE
        while (off + 4 <= end) {
            val attrType = ((pkt[off].toInt() and 0xff) shl 8) or (pkt[off + 1].toInt() and 0xff)
            val attrLen = ((pkt[off + 2].toInt() and 0xff) shl 8) or (pkt[off + 3].toInt() and 0xff)
            val valStart = off + 4
            val valEnd = valStart + attrLen
            if (valEnd > end) break

            if (attrLen >= 8 && (pkt[valStart + 1].toInt() and 0xff) == 0x01) {
                if (attrType == ATTR_XOR_MAPPED_ADDRESS) {
                    val xPort = ((pkt[valStart + 2].toInt() and 0xff) shl 8) or (pkt[valStart + 3].toInt() and 0xff)
                    val port = xPort xor (STUN_MAGIC_COOKIE ushr 16)
                    val b0 = (pkt[valStart + 4].toInt() and 0xff) xor 0x21
                    val b1 = (pkt[valStart + 5].toInt() and 0xff) xor 0x12
                    val b2 = (pkt[valStart + 6].toInt() and 0xff) xor 0xa4
                    val b3 = (pkt[valStart + 7].toInt() and 0xff) xor 0x42
                    if (port in 1..65535) return "$b0.$b1.$b2.$b3" to port
                } else if (attrType == ATTR_MAPPED_ADDRESS) {
                    val port = ((pkt[valStart + 2].toInt() and 0xff) shl 8) or (pkt[valStart + 3].toInt() and 0xff)
                    val b0 = pkt[valStart + 4].toInt() and 0xff
                    val b1 = pkt[valStart + 5].toInt() and 0xff
                    val b2 = pkt[valStart + 6].toInt() and 0xff
                    val b3 = pkt[valStart + 7].toInt() and 0xff
                    if (port in 1..65535) fallback = "$b0.$b1.$b2.$b3" to port
                }
            }
            off = valStart + ((attrLen + 3) and 3.inv())
        }
        return fallback
    }

    private fun isLoopbackEndpoint(endpoint: StunEndpoint): Boolean {
        val h = endpoint.host.trim().trim('[', ']')
        if (h.equals("localhost", ignoreCase = true) || h == "::1") return true
        return h.startsWith("127.")
    }

    private fun queryStun(socket: DatagramSocket, dst: InetSocketAddress, sliceMs: Int): Pair<String, Int>? {
        if (sliceMs <= 0) return null
        val (req, txId) = buildBindingRequest()
        val buf = ByteArray(512)
        val recv = DatagramPacket(buf, buf.size)
        return runCatching {
            val totalUntil = System.currentTimeMillis() + sliceMs
            val firstSlice = minOf(420, (sliceMs / 2).coerceAtLeast(150))
            for (attempt in 0..1) {
                val now = System.currentTimeMillis()
                if (now >= totalUntil) break
                val attemptUntil = if (attempt == 0 && sliceMs > 180) minOf(totalUntil, now + firstSlice) else totalUntil
                socket.send(DatagramPacket(req, req.size, dst))
                while (System.currentTimeMillis() < attemptUntil) {
                    val left = (attemptUntil - System.currentTimeMillis()).toInt().coerceAtLeast(1)
                    socket.soTimeout = left
                    recv.length = buf.size
                    val receivedOk = runCatching { socket.receive(recv) }.isSuccess
                    if (!receivedOk) break
                    val parsed = parseBindingResponse(buf, recv.length, txId)
                    if (parsed != null) return@runCatching parsed
                }
            }
            null
        }.getOrNull()
    }

    private fun remainingSlice(deadlineMs: Long, maxSliceMs: Int): Int {
        val left = (deadlineMs - System.currentTimeMillis()).toInt()
        return left.coerceAtMost(maxSliceMs).coerceAtLeast(0)
    }

    private fun resolveUdp4(ep: StunEndpoint, deadlineMs: Long): InetSocketAddress? {
        if (isIpv4Literal(ep.host)) {
            return runCatching {
                val addr = InetAddress.getByName(ep.host) as? Inet4Address ?: return null
                InetSocketAddress(addr, ep.port)
            }.getOrNull()
        }
        val budgetMs = (deadlineMs - System.currentTimeMillis()).coerceAtMost(600L)
        if (budgetMs <= 0L) return null
        val lookup = dnsLookupOverrideForTest
        val future = dnsExecutor.submit(
            Callable<InetSocketAddress?> {
                val addrs = if (lookup != null) lookup(ep.host) else InetAddress.getAllByName(ep.host)
                val addr = addrs.firstOrNull { it is Inet4Address } ?: return@Callable null
                InetSocketAddress(addr, ep.port)
            },
        )
        return try {
            future.get(budgetMs, TimeUnit.MILLISECONDS)
        } catch (_: Throwable) {
            future.cancel(true)
            null
        }
    }

    private fun parseIceEndpoint(raw: String, fallbackPort: Int): StunEndpoint? {
        val hostPort = raw.substringBefore('?').trim()
        if (hostPort.isEmpty()) return null
        if (hostPort.startsWith("[")) {
            val closeIdx = hostPort.indexOf(']')
            if (closeIdx <= 1) return null
            val host = hostPort.substring(1, closeIdx)
            val rest = hostPort.substring(closeIdx + 1)
            val port = if (rest.startsWith(":")) rest.substring(1).toIntOrNull() else fallbackPort
            if (port == null || port !in 1..65535) return null
            return StunEndpoint(host, port)
        }
        val colonIdx = hostPort.indexOf(':')
        if (colonIdx < 0) {
            return StunEndpoint(hostPort, fallbackPort)
        }
        if (hostPort.indexOf(':', colonIdx + 1) >= 0) {
            return null
        }
        val host = hostPort.substring(0, colonIdx).trim()
        val port = hostPort.substring(colonIdx + 1).trim().toIntOrNull()
        if (host.isEmpty() || port == null || port !in 1..65535) return null
        return StunEndpoint(host, port)
    }

    fun warmUpAsync(iceUrls: List<String>, scope: CoroutineScope) {
        scope.launch(Dispatchers.IO) {
            runCatching { probeCached(iceUrls) }
        }
    }

    fun repairFakeIceCredentials(creds: IceCredentials): IceCredentials {
        return repairFakeIceCredentials(creds) { host ->
            runCatching {
                InetAddress.getAllByName(host)
                    .filterIsInstance<Inet4Address>()
                    .mapNotNull { it.hostAddress }
            }.getOrDefault(emptyList())
        }
    }

    internal fun repairFakeIceCredentials(
        creds: IceCredentials,
        lookup: (String) -> List<String>,
    ): IceCredentials {
        val allUrls = ArrayList<String>(creds.urls.size + creds.turnNodes.sumOf { it.urls.size })
        allUrls.addAll(creds.urls)
        creds.turnNodes.forEach { allUrls.addAll(it.urls) }
        val replacements = computeFakeIceHostReplacements(allUrls, lookup)
        if (replacements.isEmpty()) return creds
        val rewrittenUrls = applyFakeIceHostReplacements(creds.urls, replacements)
        val rewrittenNodes = creds.turnNodes.map { node ->
            val mappedHost = replacements[node.host.trim()]?.let(::normalizeTurnHost)?.takeIf(String::isNotEmpty)
                ?: replacements[normalizeTurnHost(node.host)]?.let(::normalizeTurnHost)?.takeIf(String::isNotEmpty)
                ?: node.host
            TurnNodeInfo(
                host = mappedHost,
                label = node.label,
                urls = applyFakeIceHostReplacements(node.urls, replacements),
                maxKbps = node.maxKbps,
            )
        }
        return creds.copy(urls = rewrittenUrls, turnNodes = rewrittenNodes)
    }

    fun repairFakeIceUrls(urls: List<String>): List<String> {
        return repairFakeIceUrls(urls) { host ->
            runCatching {
                InetAddress.getAllByName(host)
                    .filterIsInstance<Inet4Address>()
                    .mapNotNull { it.hostAddress }
            }.getOrDefault(emptyList())
        }
    }

    internal fun repairFakeIceUrls(
        urls: List<String>,
        lookup: (String) -> List<String>,
    ): List<String> {
        val replacements = computeFakeIceHostReplacements(urls, lookup)
        if (replacements.isEmpty()) {
            return urls
        }
        return applyFakeIceHostReplacements(urls, replacements)
    }

    private fun computeFakeIceHostReplacements(
        urls: List<String>,
        lookup: (String) -> List<String>,
    ): Map<String, String> {
        val replacements = HashMap<String, String>()
        val checked = HashSet<String>()
        for (raw in urls) {
            val parsed = parsePlainIceUrl(raw) ?: continue
            val host = parsed.host
            if (isIpv4Literal(host) || host.contains(':') || !checked.add(host)) {
                continue
            }
            val addresses = runCatching { lookup(host) }.getOrDefault(emptyList())
            if (addresses.none(::isFakeIpv4)) {
                continue
            }
            val resolved = resolveSiblingRealIpv4(host, lookup)
            if (resolved != null) {
                replacements[host] = resolved
            }
        }
        return replacements
    }

    private fun applyFakeIceHostReplacements(
        urls: List<String>,
        replacements: Map<String, String>,
    ): List<String> {
        return urls.map { raw ->
            val parsed = parsePlainIceUrl(raw) ?: return@map raw
            val replacement = replacements[parsed.host] ?: return@map raw
            "${parsed.scheme}$replacement:${parsed.port}${parsed.query}"
        }
    }

    private data class PlainIceUrl(
        val scheme: String,
        val host: String,
        val port: String,
        val query: String,
    )

    private fun parsePlainIceUrl(raw: String): PlainIceUrl? {
        val trimmed = raw.trim()
        val lower = trimmed.lowercase()
        val scheme: String
        val rest: String
        when {
            lower.startsWith("turn:") && !lower.startsWith("turns:") -> {
                scheme = "turn:"
                rest = trimmed.substring("turn:".length)
            }
            lower.startsWith("stun:") && !lower.startsWith("stuns:") -> {
                scheme = "stun:"
                rest = trimmed.substring("stun:".length)
            }
            else -> return null
        }
        val qIdx = rest.indexOf('?')
        val hostPort = (if (qIdx >= 0) rest.substring(0, qIdx) else rest).trim()
        val query = if (qIdx >= 0) rest.substring(qIdx) else ""
        if (hostPort.isEmpty() || hostPort.startsWith("[")) {
            return null
        }
        val colonIdx = hostPort.indexOf(':')
        val host: String
        val port: String
        if (colonIdx < 0) {
            if (hostPort.contains('/')) return null
            host = hostPort
            port = DEFAULT_STUN_PORT.toString()
        } else {
            if (hostPort.indexOf(':', colonIdx + 1) >= 0) return null
            host = hostPort.substring(0, colonIdx).trim()
            port = hostPort.substring(colonIdx + 1).trim()
        }
        if (host.isEmpty() || port.isEmpty()) return null
        return PlainIceUrl(scheme, host, port, query)
    }

    private fun resolveSiblingRealIpv4(host: String, lookup: (String) -> List<String>): String? {
        var domain = host.trim().lowercase()
        for (prefix in listOf("turn.", "stun.", "signal.")) {
            if (domain.startsWith(prefix)) {
                domain = domain.removePrefix(prefix)
                break
            }
        }
        if (domain.isEmpty()) return null
        for (sibling in listOf("stun.$domain", "turn.$domain")) {
            if (sibling.equals(host, ignoreCase = true)) continue
            val candidates = runCatching { lookup(sibling) }.getOrDefault(emptyList())
            val real = candidates.firstOrNull { ip ->
                isIpv4Literal(ip) && !isFakeIpv4(ip) && !isCloudflareProxyIpv4(ip)
            }
            if (real != null) return real
        }
        return null
    }

    private fun isIpv4Literal(host: String): Boolean = parseIpv4Int(host) != null

    private fun isFakeIpv4(ip: String): Boolean {
        val v = parseIpv4Int(ip) ?: return false
        val b0 = (v ushr 24) and 0xff
        val b1 = (v ushr 16) and 0xff
        return b0 == 198 && (b1 == 18 || b1 == 19)
    }

    private fun isCloudflareProxyIpv4(ip: String): Boolean {
        val v = parseIpv4Int(ip) ?: return false
        for ((net, mask) in CLOUDFLARE_IPV4_CIDRS) {
            if ((v and mask) == net) return true
        }
        return false
    }

    private fun parseIpv4Int(ip: String): Int? {
        val parts = ip.trim().split('.')
        if (parts.size != 4) return null
        var acc = 0
        for (part in parts) {
            if (part.isEmpty() || part.any { !it.isDigit() }) return null
            val octet = part.toIntOrNull() ?: return null
            if (octet !in 0..255) return null
            acc = (acc shl 8) or octet
        }
        return acc
    }

    private fun cidr(a: Int, b: Int, c: Int, d: Int, prefixLen: Int): Pair<Int, Int> {
        val net = ((a and 0xff) shl 24) or ((b and 0xff) shl 16) or ((c and 0xff) shl 8) or (d and 0xff)
        val mask = if (prefixLen == 0) 0 else (-1 shl (32 - prefixLen))
        return (net and mask) to mask
    }

    private val CLOUDFLARE_IPV4_CIDRS = listOf(
        cidr(104, 16, 0, 0, 12),
        cidr(172, 64, 0, 0, 13),
        cidr(162, 158, 0, 0, 15),
        cidr(108, 162, 192, 0, 18),
        cidr(188, 114, 96, 0, 20),
        cidr(190, 93, 240, 0, 20),
        cidr(197, 234, 240, 0, 22),
        cidr(198, 41, 128, 0, 17),
        cidr(141, 101, 64, 0, 18),
        cidr(173, 245, 48, 0, 20),
        cidr(103, 21, 244, 0, 22),
        cidr(103, 22, 200, 0, 22),
        cidr(103, 31, 4, 0, 22),
        cidr(131, 0, 72, 0, 22),
    )

    private fun deriveStunHost(host: String): String {
        val isIp = host.all { it.isDigit() || it == '.' } || host.contains(':')
        if (isIp) return host
        val lower = host.lowercase()
        if (lower.startsWith("stun.")) return host
        val stripped = if (lower.startsWith("turn.")) host.substring(5) else host
        return "stun.$stripped"
    }
}
