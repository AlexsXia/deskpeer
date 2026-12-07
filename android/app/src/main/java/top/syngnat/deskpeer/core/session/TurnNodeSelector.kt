package top.syngnat.deskpeer.core.session

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.withContext
import top.syngnat.deskpeer.core.model.IceCredentials
import top.syngnat.deskpeer.core.model.TurnNodeInfo
import java.net.DatagramPacket
import java.net.DatagramSocket
import java.net.InetAddress
import java.net.InetSocketAddress
import java.net.Socket
import java.security.SecureRandom
import java.util.Locale

private const val STUN_BINDING_REQUEST = 0x0001
private const val STUN_MAGIC_COOKIE = 0x2112A442
private const val STUN_HEADER_SIZE = 20
private const val DEFAULT_TURN_PORT = 3478
private const val DEFAULT_TURNS_PORT = 5349
private const val TURN_MIN_MAX_KBPS = 1_000
private const val TURN_MAX_MAX_KBPS = 1_000_000
private const val TIGHT_TURN_RELAY_CAP_KBPS = 6_000

const val DEFAULT_RELAY_BITRATE_CAP_KBPS = 3_200
const val DEFAULT_UNCAPPED_CUSTOM_TURN_MAX_KBPS = 100_000
const val SHARP_TEXT_MIN_RELAY_KBPS = 12_000
const val P2P_DEFAULT_MIN_BITRATE_MBPS = 4
const val P2P_DEFAULT_MAX_BITRATE_MBPS = 100
const val P2P_DEFAULT_AUTO_BITRATE_MBPS = 16

private val turnProbeRandom = SecureRandom()

data class TurnNodeProbeResult(
    val host: String,
    val label: String = "",
    val reachable: Boolean,
    val rttMs: Int = 0,
    val transport: String = "",
)

internal data class ParsedTurnUrl(
    val host: String,
    val port: Int,
    val transport: String,
)

/**
 * Normalizes and validates an optional TURN node host string.
 * Returns "" for empty or invalid inputs (control/whitespace, URL delimiters, or >253 chars).
 */
fun normalizeTurnHost(raw: String?): String {
    if (raw.isNullOrBlank()) return ""
    val trimmed = raw.trim().trim('[', ']').trim().lowercase()
    if (trimmed.isEmpty() || trimmed.length > 253) return ""
    for (ch in trimmed) {
        if (ch <= '\u0020' || ch == '\u007f' || ch.isWhitespace() ||
            ch == '/' || ch == '?' || ch == '#' || ch == '@'
        ) {
            return ""
        }
    }
    return trimmed
}

internal fun parseTurnUrl(raw: String): ParsedTurnUrl? {
    val trimmed = raw.trim()
    val lower = trimmed.lowercase()
    val rest: String
    val defaultPort: Int
    val defaultTransport: String
    when {
        lower.startsWith("turns:") -> {
            rest = trimmed.substring("turns:".length)
            defaultPort = DEFAULT_TURNS_PORT
            defaultTransport = "tcp"
        }
        lower.startsWith("turn:") -> {
            rest = trimmed.substring("turn:".length)
            defaultPort = DEFAULT_TURN_PORT
            defaultTransport = "udp"
        }
        else -> return null
    }

    val queryIdx = rest.indexOf('?')
    val hostPort = (if (queryIdx >= 0) rest.substring(0, queryIdx) else rest).trim()
    val rawQuery = if (queryIdx >= 0) rest.substring(queryIdx + 1) else ""
    if (hostPort.isEmpty()) return null

    val rawHost: String
    val port: Int
    if (hostPort.startsWith("[")) {
        val closeIdx = hostPort.indexOf(']')
        if (closeIdx <= 1) return null
        rawHost = hostPort.substring(1, closeIdx)
        val remainder = hostPort.substring(closeIdx + 1)
        port = when {
            remainder.isEmpty() -> defaultPort
            remainder.startsWith(":") -> {
                val parsed = remainder.substring(1).trim().toIntOrNull() ?: return null
                if (parsed !in 1..65535) return null
                parsed
            }
            else -> return null
        }
    } else {
        val firstColon = hostPort.indexOf(':')
        val lastColon = hostPort.lastIndexOf(':')
        if (firstColon < 0) {
            rawHost = hostPort
            port = defaultPort
        } else if (firstColon == lastColon) {
            rawHost = hostPort.substring(0, firstColon)
            val portStr = hostPort.substring(firstColon + 1).trim()
            port = if (portStr.isEmpty()) {
                defaultPort
            } else {
                val parsed = portStr.toIntOrNull() ?: return null
                if (parsed !in 1..65535) return null
                parsed
            }
        } else {
            // Bare IPv6 address without brackets
            rawHost = hostPort
            port = defaultPort
        }
    }

    val host = normalizeTurnHost(rawHost)
    if (host.isEmpty()) return null

    var transport = defaultTransport
    if (rawQuery.isNotEmpty()) {
        for (pair in rawQuery.split('&')) {
            val eqIdx = pair.indexOf('=')
            if (eqIdx <= 0) continue
            val key = pair.substring(0, eqIdx).trim()
            val value = pair.substring(eqIdx + 1).trim().lowercase()
            if (key.equals("transport", ignoreCase = true)) {
                when (value) {
                    "tcp" -> transport = "tcp"
                    "udp" -> transport = "udp"
                }
            }
        }
    }
    return ParsedTurnUrl(host = host, port = port, transport = transport)
}

/**
 * Extracts TURN relay nodes from [creds]. Prefers structured [IceCredentials.turnNodes]
 * when non-empty, otherwise groups `turn:` / `turns:` URLs from [IceCredentials.urls]
 * by normalized lowercase host in insertion order.
 */
fun extractTurnNodes(creds: IceCredentials): List<TurnNodeInfo> {
    if (creds.turnNodes.isNotEmpty()) {
        val merged = LinkedHashMap<String, MutableTurnNode>()
        for (node in creds.turnNodes) {
            val host = normalizeTurnHost(node.host)
            if (host.isEmpty()) continue
            val urls = node.urls.mapNotNull { it.trim().takeIf(String::isNotEmpty) }
            if (urls.isEmpty()) continue
            val existing = merged[host]
            if (existing != null) {
                existing.urls.addAll(urls)
                if (existing.label.isEmpty() && node.label.trim().isNotEmpty()) {
                    existing.label = node.label.trim()
                }
                if (existing.maxKbps == 0 && node.maxKbps > 0) {
                    existing.maxKbps = node.maxKbps
                }
                if (existing.username.isEmpty() && node.username.isNotEmpty()) {
                    existing.username = node.username
                    existing.credential = node.credential
                }
                if (node.custom) {
                    existing.custom = true
                }
            } else {
                merged[host] = MutableTurnNode(
                    host = host,
                    label = node.label.trim(),
                    urls = urls.toMutableList(),
                    maxKbps = node.maxKbps,
                    username = node.username,
                    credential = node.credential,
                    custom = node.custom,
                )
            }
        }
        if (merged.isNotEmpty()) {
            return merged.values.map {
                TurnNodeInfo(
                    host = it.host,
                    label = it.label,
                    urls = it.urls.toList(),
                    maxKbps = it.maxKbps,
                    username = it.username,
                    credential = it.credential,
                    custom = it.custom,
                )
            }
        }
    }

    val grouped = LinkedHashMap<String, MutableList<String>>()
    for (raw in creds.urls) {
        val parsed = parseTurnUrl(raw) ?: continue
        grouped.getOrPut(parsed.host) { mutableListOf() }.add(raw.trim())
    }
    return grouped.entries.map { (host, urls) ->
        TurnNodeInfo(host = host, label = "", urls = urls.toList())
    }
}

private class MutableTurnNode(
    val host: String,
    var label: String,
    val urls: MutableList<String>,
    var maxKbps: Int = 0,
    var username: String = "",
    var credential: String = "",
    var custom: Boolean = false,
)

/**
 * Concurrently probes each TURN node's reachability and RTT on [Dispatchers.IO].
 * Tries a lightweight RFC 5389 UDP STUN Binding Request first and falls back to a
 * TCP handshake RTT if UDP fails or the node only advertises TCP/TLS endpoints.
 * Results are always returned in the exact order of [nodes].
 */
suspend fun probeTurnNodes(
    nodes: List<TurnNodeInfo>,
    timeoutMs: Int = 900,
): List<TurnNodeProbeResult> {
    if (nodes.isEmpty()) return emptyList()
    val effectiveTimeout = timeoutMs.coerceAtLeast(100)
    return withContext(Dispatchers.IO) {
        coroutineScope {
            nodes.map { node ->
                async { probeSingleTurnNode(node, effectiveTimeout) }
            }.awaitAll()
        }
    }
}

private fun probeSingleTurnNode(node: TurnNodeInfo, timeoutMs: Int): TurnNodeProbeResult {
    val host = normalizeTurnHost(node.host)
    val label = node.label.trim()
    val (udpEndpoint, tcpEndpoint) = probeEndpointsForNode(node)
    if (udpEndpoint == null && tcpEndpoint == null) {
        return TurnNodeProbeResult(host = host, label = label, reachable = false)
    }

    val deadlineNs = System.nanoTime() + timeoutMs.toLong() * 1_000_000L

    if (udpEndpoint != null) {
        val udpBudget = if (tcpEndpoint != null) {
            ((timeoutMs * 2) / 3).coerceAtLeast(150).coerceAtMost(timeoutMs)
        } else {
            timeoutMs
        }
        val rtt = probeUdpStun(udpEndpoint.first, udpEndpoint.second, udpBudget)
        if (rtt != null) {
            return TurnNodeProbeResult(
                host = host,
                label = label,
                reachable = true,
                rttMs = rtt,
                transport = "udp",
            )
        }
    }

    if (tcpEndpoint != null) {
        val remainingMs = ((deadlineNs - System.nanoTime()) / 1_000_000L).toInt()
        val tcpBudget = remainingMs.coerceAtLeast(120).coerceAtMost(timeoutMs)
        val rtt = probeTcpHandshake(tcpEndpoint.first, tcpEndpoint.second, tcpBudget)
        if (rtt != null) {
            return TurnNodeProbeResult(
                host = host,
                label = label,
                reachable = true,
                rttMs = rtt,
                transport = "tcp",
            )
        }
    }

    return TurnNodeProbeResult(host = host, label = label, reachable = false)
}

private fun probeEndpointsForNode(node: TurnNodeInfo): Pair<Pair<String, Int>?, Pair<String, Int>?> {
    var udpEndpoint: Pair<String, Int>? = null
    var tcpEndpoint: Pair<String, Int>? = null
    for (raw in node.urls) {
        val parsed = parseTurnUrl(raw) ?: continue
        when (parsed.transport) {
            "udp" -> if (udpEndpoint == null) udpEndpoint = parsed.host to parsed.port
            "tcp" -> if (tcpEndpoint == null) tcpEndpoint = parsed.host to parsed.port
        }
    }
    if (tcpEndpoint == null && udpEndpoint != null) {
        tcpEndpoint = udpEndpoint
    }
    return udpEndpoint to tcpEndpoint
}

private fun probeUdpStun(host: String, port: Int, timeoutMs: Int): Int? {
    val req = ByteArray(STUN_HEADER_SIZE)
    req[0] = ((STUN_BINDING_REQUEST ushr 8) and 0xFF).toByte()
    req[1] = (STUN_BINDING_REQUEST and 0xFF).toByte()
    req[2] = 0
    req[3] = 0
    req[4] = ((STUN_MAGIC_COOKIE ushr 24) and 0xFF).toByte()
    req[5] = ((STUN_MAGIC_COOKIE ushr 16) and 0xFF).toByte()
    req[6] = ((STUN_MAGIC_COOKIE ushr 8) and 0xFF).toByte()
    req[7] = (STUN_MAGIC_COOKIE and 0xFF).toByte()
    val txId = ByteArray(12)
    turnProbeRandom.nextBytes(txId)
    System.arraycopy(txId, 0, req, 8, 12)

    return runCatching {
        val addr = InetSocketAddress(InetAddress.getByName(host), port)
        DatagramSocket().use { socket ->
            socket.connect(addr)
            socket.soTimeout = timeoutMs.coerceAtLeast(50)
            val startNs = System.nanoTime()
            socket.send(DatagramPacket(req, req.size))
            val respBuf = ByteArray(1500)
            val respPacket = DatagramPacket(respBuf, respBuf.size)
            socket.receive(respPacket)
            val elapsedMs = ((System.nanoTime() - startNs) / 1_000_000L).toInt().coerceAtLeast(1)
            if (respPacket.length < STUN_HEADER_SIZE) return@use null
            if (!matchesStunMagicAndTxId(respBuf, txId)) return@use null
            elapsedMs
        }
    }.getOrNull()
}

private fun matchesStunMagicAndTxId(resp: ByteArray, txId: ByteArray): Boolean {
    val magic = ((resp[4].toInt() and 0xFF) shl 24) or
        ((resp[5].toInt() and 0xFF) shl 16) or
        ((resp[6].toInt() and 0xFF) shl 8) or
        (resp[7].toInt() and 0xFF)
    if (magic != STUN_MAGIC_COOKIE) return false
    for (i in 0 until 12) {
        if (resp[8 + i] != txId[i]) return false
    }
    return true
}

private fun probeTcpHandshake(host: String, port: Int, timeoutMs: Int): Int? {
    return runCatching {
        val addr = InetSocketAddress(InetAddress.getByName(host), port)
        Socket().use { socket ->
            val startNs = System.nanoTime()
            socket.connect(addr, timeoutMs.coerceAtLeast(50))
            ((System.nanoTime() - startNs) / 1_000_000L).toInt().coerceAtLeast(1)
        }
    }.getOrNull()
}

/**
 * Narrows [creds] to a single TURN node for TURN relay mode.
 *
 * - Manual: when [preferredHost] matches a discovered node, pin that node (filter `turn:`/`turns:`
 *   URLs to that host while preserving all `stun:`/`stuns:` URLs).
 * - Auto: when [preferredHost] is empty or stale/not found, pick the lowest-RTT reachable node
 *   from [probes] (tie-breaking UDP over TCP, then configured order).
 * - Fallback: if no reachable probe matches, return `creds to ""` (preserve all URLs).
 */
fun selectTurnCredentials(
    creds: IceCredentials,
    preferredHost: String,
    probes: List<TurnNodeProbeResult>,
): Pair<IceCredentials, String> {
    val nodes = extractTurnNodes(creds)
    if (nodes.isEmpty()) return creds to ""

    val nodeOrder = HashMap<String, Int>(nodes.size)
    nodes.forEachIndexed { index, node -> nodeOrder[node.host] = index }

    var targetHost = ""
    val pref = normalizeTurnHost(preferredHost)
    if (pref.isNotEmpty() && pref in nodeOrder) {
        targetHost = pref
    }

    if (targetHost.isEmpty()) {
        var bestHost = ""
        var bestRtt = Int.MAX_VALUE
        var bestIsUdp = false
        var bestOrder = nodes.size + 1
        for (probe in probes) {
            if (!probe.reachable || probe.rttMs <= 0) continue
            val host = normalizeTurnHost(probe.host)
            val order = nodeOrder[host] ?: continue
            val isUdp = probe.transport.equals("udp", ignoreCase = true)
            val better = bestHost.isEmpty() ||
                probe.rttMs < bestRtt ||
                (probe.rttMs == bestRtt && isUdp && !bestIsUdp) ||
                (probe.rttMs == bestRtt && isUdp == bestIsUdp && order < bestOrder)
            if (better) {
                bestHost = host
                bestRtt = probe.rttMs
                bestIsUdp = isUdp
                bestOrder = order
            }
        }
        targetHost = bestHost
    }

    if (targetHost.isEmpty()) return creds to ""

    val filteredUrls = ArrayList<String>(creds.urls.size)
    var matchedTurn = 0
    for (raw in creds.urls) {
        val parsed = parseTurnUrl(raw)
        if (parsed == null) {
            filteredUrls.add(raw)
        } else if (parsed.host == targetHost) {
            filteredUrls.add(raw)
            matchedTurn++
        }
    }
    if (matchedTurn == 0) {
        val matchedNode = nodes.firstOrNull { it.host == targetHost }
        val nodeUrls = matchedNode?.urls?.filter { parseTurnUrl(it) != null }.orEmpty()
        if (nodeUrls.isEmpty()) return creds to ""
        filteredUrls.addAll(nodeUrls)
    }

    var outUsername = creds.username
    var outCredential = creds.credential
    val filteredTurnNodes = if (creds.turnNodes.isNotEmpty()) {
        val exact = creds.turnNodes.filter { normalizeTurnHost(it.host) == targetHost }
        if (exact.isNotEmpty()) {
            val first = exact.first()
            val mergedCap = if (first.maxKbps > 0) first.maxKbps else exact.firstOrNull { it.maxKbps > 0 }?.maxKbps ?: 0
            val credNode = exact.firstOrNull { it.username.isNotEmpty() }
            val mergedUsername = first.username.ifEmpty { credNode?.username.orEmpty() }
            val mergedCredential = if (first.username.isNotEmpty()) first.credential else credNode?.credential.orEmpty()
            val mergedCustom = exact.any { it.custom }
            val mergedLabel = first.label.ifEmpty { exact.firstOrNull { it.label.isNotBlank() }?.label.orEmpty() }
            val mergedUrls = exact.flatMap { it.urls }.mapNotNull { it.trim().takeIf(String::isNotEmpty) }.distinct()
            if (mergedUsername.isNotEmpty()) {
                outUsername = mergedUsername
                outCredential = mergedCredential
            }
            listOf(
                first.copy(
                    label = mergedLabel,
                    urls = mergedUrls.ifEmpty { first.urls },
                    maxKbps = mergedCap,
                    username = mergedUsername,
                    credential = mergedCredential,
                    custom = mergedCustom,
                ),
            )
        } else {
            creds.turnNodes
        }
    } else {
        emptyList()
    }

    return creds.copy(
        urls = filteredUrls,
        username = outUsername,
        credential = outCredential,
        turnNodes = filteredTurnNodes,
    ) to targetHost
}

private fun effectiveTurnNodeMaxKbps(node: TurnNodeInfo): Int {
    if (node.maxKbps in TURN_MIN_MAX_KBPS..TURN_MAX_MAX_KBPS) {
        return node.maxKbps
    }
    if (node.custom && node.maxKbps == 0) {
        return DEFAULT_UNCAPPED_CUSTOM_TURN_MAX_KBPS
    }
    return 0
}

/**
 * Returns the effective relay video bitrate cap in kbps (`1_000..1_000_000`) for [host],
 * or `0` if unset/out of bounds on a non-custom node. Custom TURN nodes with `maxKbps == 0`
 * ("leave blank for unlimited") resolve to [DEFAULT_UNCAPPED_CUSTOM_TURN_MAX_KBPS] (`100_000`).
 * When [host] is empty and every non-empty-host node carries an effective cap, returns the
 * conservative minimum across nodes.
 */
fun turnNodeMaxKbps(creds: IceCredentials, host: String): Int {
    if (creds.turnNodes.isEmpty()) return 0
    val norm = normalizeTurnHost(host)
    if (norm.isNotEmpty()) {
        val match = creds.turnNodes.firstOrNull { normalizeTurnHost(it.host) == norm } ?: return 0
        return effectiveTurnNodeMaxKbps(match)
    }
    var minCap = 0
    for (node in creds.turnNodes) {
        if (normalizeTurnHost(node.host).isEmpty()) continue
        val capKbps = effectiveTurnNodeMaxKbps(node)
        if (capKbps == 0) return 0
        if (minCap == 0 || capKbps < minCap) {
            minCap = capKbps
        }
    }
    return minCap
}

fun resolveActiveTurnMaxKbps(
    creds: IceCredentials,
    activeTurnHost: String,
    preferredTurnNode: String = "",
): Int {
    if (creds.turnNodes.isEmpty()) return 0
    val activeNorm = normalizeTurnHost(activeTurnHost)
    if (activeNorm.isNotEmpty() && creds.turnNodes.any { normalizeTurnHost(it.host) == activeNorm }) {
        return turnNodeMaxKbps(creds, activeNorm)
    }
    val prefNorm = normalizeTurnHost(preferredTurnNode)
    if (prefNorm.isNotEmpty() && creds.turnNodes.any { normalizeTurnHost(it.host) == prefNorm }) {
        return turnNodeMaxKbps(creds, prefNorm)
    }
    return turnNodeMaxKbps(creds, "")
}

fun effectiveRelayCapKbps(isTurn: Boolean, relayNodeMaxKbps: Int): Int {
    if (!isTurn) return 0
    return if (relayNodeMaxKbps in TURN_MIN_MAX_KBPS..TURN_MAX_MAX_KBPS) {
        relayNodeMaxKbps
    } else {
        DEFAULT_RELAY_BITRATE_CAP_KBPS
    }
}

fun turnVideoPayloadCapKbps(relayCapKbps: Int): Int =
    if (relayCapKbps in 1..TIGHT_TURN_RELAY_CAP_KBPS) {
        relayCapKbps * 85 / 100
    } else {
        relayCapKbps
    }

fun isLowBandwidthRelay(
    isTurn: Boolean,
    relayNodeMaxKbps: Int,
    p2pMinMbps: Int = P2P_DEFAULT_MIN_BITRATE_MBPS,
): Boolean {
    val capKbps = effectiveRelayCapKbps(isTurn, relayNodeMaxKbps)
    return capKbps in 1..(p2pMinMbps.coerceAtLeast(1) * 1000)
}

fun isSharpTextDisabledForRelay(isTurn: Boolean, relayNodeMaxKbps: Int): Boolean {
    val capKbps = effectiveRelayCapKbps(isTurn, relayNodeMaxKbps)
    return capKbps in 1 until SHARP_TEXT_MIN_RELAY_KBPS
}

data class SessionBitrateRange(
    val minMbps: Int,
    val maxMbps: Int,
    val autoMbps: Int,
    val presets: List<Int>,
    val capLabel: String?,
)

fun resolveSessionBitrateRange(
    isTurn: Boolean,
    relayNodeMaxKbps: Int,
    p2pMinMbps: Int = P2P_DEFAULT_MIN_BITRATE_MBPS,
    p2pMaxMbps: Int = P2P_DEFAULT_MAX_BITRATE_MBPS,
    p2pAutoMbps: Int = P2P_DEFAULT_AUTO_BITRATE_MBPS,
): SessionBitrateRange {
    val safeP2pMin = p2pMinMbps.coerceAtLeast(1)
    val safeP2pMax = p2pMaxMbps.coerceAtLeast(safeP2pMin)
    val safeP2pAuto = p2pAutoMbps.coerceIn(safeP2pMin, safeP2pMax)
    if (!isTurn) {
        return SessionBitrateRange(
            minMbps = safeP2pMin,
            maxMbps = safeP2pMax,
            autoMbps = safeP2pAuto,
            presets = bitratePresetSteps(safeP2pMin, safeP2pMax),
            capLabel = null,
        )
    }
    val relayCapKbps = effectiveRelayCapKbps(isTurn = true, relayNodeMaxKbps = relayNodeMaxKbps)
    val relayMaxMbps = maxOf(1, turnVideoPayloadCapKbps(relayCapKbps) / 1000)
    val maxMbps = minOf(safeP2pMax, relayMaxMbps).coerceAtLeast(1)
    val minMbps = if (maxMbps <= safeP2pMin) 1 else safeP2pMin
    val autoKbps = maxOf(1000, relayCapKbps * 7 / 8)
    val autoMbps = ((autoKbps + 500) / 1000).coerceIn(minMbps, maxMbps).coerceAtMost(safeP2pAuto)
    val presets = bitratePresetSteps(minMbps, maxMbps)
    val effectiveKbps = if (relayCapKbps <= TIGHT_TURN_RELAY_CAP_KBPS || relayCapKbps < maxMbps * 1000 + 1000) {
        relayCapKbps
    } else {
        maxMbps * 1000
    }
    val capLabel = if (effectiveKbps % 1000 == 0) {
        "TURN ≤ ${effectiveKbps / 1000} Mbps"
    } else {
        String.format(Locale.US, "TURN ≤ %.1f Mbps", effectiveKbps / 1000.0)
    }
    return SessionBitrateRange(
        minMbps = minMbps,
        maxMbps = maxMbps,
        autoMbps = autoMbps,
        presets = presets,
        capLabel = capLabel,
    )
}

private fun bitratePresetSteps(minMbps: Int, maxMbps: Int): List<Int> {
    if (maxMbps < minMbps) return emptyList()
    val raw = when {
        maxMbps <= 4 -> (maxOf(1, minMbps)..maxMbps).toList()
        maxMbps <= 16 -> listOf(4, 8, maxMbps)
        else -> listOf(8, 24, 50, maxMbps)
    }
    return raw.filter { it in minMbps..maxMbps }.distinct()
}

fun resolveEffectiveMaxBitrateKbps(
    isTurn: Boolean,
    relayNodeMaxKbps: Int,
    p2pBitrateCapMbps: Int,
    relayBitrateCapMbps: Int,
    p2pMinMbps: Int = P2P_DEFAULT_MIN_BITRATE_MBPS,
): Int {
    val relayCapKbps = effectiveRelayCapKbps(isTurn, relayNodeMaxKbps)
    val videoCapKbps = turnVideoPayloadCapKbps(relayCapKbps)
    if (relayCapKbps in 1..(p2pMinMbps.coerceAtLeast(1) * 1000)) {
        return if (relayBitrateCapMbps > 0) {
            minOf(relayBitrateCapMbps * 1000, videoCapKbps)
        } else {
            0
        }
    }
    if (p2pBitrateCapMbps > 0) {
        val kbps = p2pBitrateCapMbps * 1000
        return if (videoCapKbps > 0 && kbps > videoCapKbps) videoCapKbps else kbps
    }
    return 0
}

data class SessionBitrateSelectionUpdate(
    val p2pBitrateCapMbps: Int,
    val relayBitrateCapMbps: Int,
    val persistP2PPreference: Boolean,
    val effectiveMaxBitrateKbps: Int,
)

fun applySessionBitrateSelection(
    requestedMbps: Int,
    isTurn: Boolean,
    relayNodeMaxKbps: Int,
    currentP2pBitrateCapMbps: Int,
    p2pMinMbps: Int = P2P_DEFAULT_MIN_BITRATE_MBPS,
    p2pMaxMbps: Int = P2P_DEFAULT_MAX_BITRATE_MBPS,
    p2pAutoMbps: Int = P2P_DEFAULT_AUTO_BITRATE_MBPS,
): SessionBitrateSelectionUpdate {
    val range = resolveSessionBitrateRange(
        isTurn = isTurn,
        relayNodeMaxKbps = relayNodeMaxKbps,
        p2pMinMbps = p2pMinMbps,
        p2pMaxMbps = p2pMaxMbps,
        p2pAutoMbps = p2pAutoMbps,
    )
    val lowBwRelay = isLowBandwidthRelay(
        isTurn = isTurn,
        relayNodeMaxKbps = relayNodeMaxKbps,
        p2pMinMbps = p2pMinMbps,
    )
    val nextMbps = if (requestedMbps <= 0) 0 else requestedMbps.coerceIn(range.minMbps, range.maxMbps)
    val nextP2p = if (lowBwRelay) currentP2pBitrateCapMbps else nextMbps
    val nextRelay = if (lowBwRelay) nextMbps else 0
    val effectiveKbps = resolveEffectiveMaxBitrateKbps(
        isTurn = isTurn,
        relayNodeMaxKbps = relayNodeMaxKbps,
        p2pBitrateCapMbps = nextP2p,
        relayBitrateCapMbps = nextRelay,
        p2pMinMbps = p2pMinMbps,
    )
    return SessionBitrateSelectionUpdate(
        p2pBitrateCapMbps = nextP2p,
        relayBitrateCapMbps = nextRelay,
        persistP2PPreference = !lowBwRelay,
        effectiveMaxBitrateKbps = effectiveKbps,
    )
}

data class SessionBitrateDisplayState(
    val range: SessionBitrateRange,
    val isAuto: Boolean,
    val selectedMbps: Int,
    val effectiveCapMbps: Int,
)

fun resolveSessionBitrateDisplayState(
    isTurn: Boolean,
    relayNodeMaxKbps: Int,
    p2pBitrateCapMbps: Int,
    relayBitrateCapMbps: Int,
    p2pMinMbps: Int = P2P_DEFAULT_MIN_BITRATE_MBPS,
    p2pMaxMbps: Int = P2P_DEFAULT_MAX_BITRATE_MBPS,
    p2pAutoMbps: Int = P2P_DEFAULT_AUTO_BITRATE_MBPS,
): SessionBitrateDisplayState {
    val range = resolveSessionBitrateRange(
        isTurn = isTurn,
        relayNodeMaxKbps = relayNodeMaxKbps,
        p2pMinMbps = p2pMinMbps,
        p2pMaxMbps = p2pMaxMbps,
        p2pAutoMbps = p2pAutoMbps,
    )
    val lowBwRelay = isLowBandwidthRelay(
        isTurn = isTurn,
        relayNodeMaxKbps = relayNodeMaxKbps,
        p2pMinMbps = p2pMinMbps,
    )
    val rawCap = if (lowBwRelay) relayBitrateCapMbps else p2pBitrateCapMbps
    val isAuto = rawCap <= 0
    val clamped = if (isAuto) 0 else rawCap.coerceIn(range.minMbps, range.maxMbps)
    return SessionBitrateDisplayState(
        range = range,
        isAuto = isAuto,
        selectedMbps = if (isAuto) range.autoMbps else clamped,
        effectiveCapMbps = clamped,
    )
}

internal fun hasProbeForAllTurnNodes(
    probes: List<TurnNodeProbeResult>,
    nodes: List<TurnNodeInfo>,
): Boolean {
    if (nodes.isEmpty()) return true
    val probedHosts = probes.mapNotNull { normalizeTurnHost(it.host).takeIf(String::isNotEmpty) }.toSet()
    return nodes.all { normalizeTurnHost(it.host) in probedHosts }
}

/**
 * Returns the list of TURN nodes to display in Settings / Session UI, appending a
 * synthetic entry if [preferredHost] is pinned to a host not currently in [nodes].
 */
fun buildDisplayTurnNodes(
    nodes: List<TurnNodeInfo>,
    preferredHost: String,
): List<TurnNodeInfo> {
    val pref = normalizeTurnHost(preferredHost)
    if (pref.isEmpty() || nodes.any { normalizeTurnHost(it.host) == pref }) {
        return nodes
    }
    return nodes + TurnNodeInfo(host = pref, label = pref, urls = emptyList())
}

data class IceServerSpec(
    val urls: List<String>,
    val username: String = "",
    val credential: String = "",
)

/**
 * Builds WebRTC ICE server entries for [creds] and [forceTurn].
 *
 * When any entry in [IceCredentials.turnNodes] carries per-node credentials (`username`/`credential`),
 * emits separate [IceServerSpec] entries per TURN node using that node's credentials (falling back to
 * top-level [IceCredentials.username]/[IceCredentials.credential]), alongside STUN servers.
 * Keeps legacy per-URL single-credential behavior when no per-node credentials are present.
 */
fun buildIceServerSpecs(
    creds: IceCredentials,
    forceTurn: Boolean,
): List<IceServerSpec> {
    val urls = p2pIceServerUrls(creds.urls, forceTurn)
    return buildIceServerSpecsForUrls(urls, creds)
}

fun buildIceServerSpecsForUrls(
    urls: List<String>,
    creds: IceCredentials,
): List<IceServerSpec> {
    val stunUrls = mutableListOf<String>()
    val turnUrls = mutableListOf<String>()
    val turnUrlSet = LinkedHashSet<String>()
    for (raw in urls) {
        val trimmed = raw.trim()
        if (trimmed.isEmpty()) continue
        if (isTurnIceUrl(trimmed)) {
            if (turnUrlSet.add(trimmed)) {
                turnUrls += trimmed
            }
        } else {
            stunUrls += trimmed
        }
    }

    val hasPerNodeCreds = creds.turnNodes.any { it.username.isNotBlank() || it.credential.isNotBlank() }
    if (!hasPerNodeCreds) {
        return urls.mapNotNull { raw ->
            val trimmed = raw.trim()
            if (trimmed.isEmpty()) return@mapNotNull null
            if (isTurnIceUrl(trimmed) && creds.username.isNotBlank()) {
                IceServerSpec(urls = listOf(trimmed), username = creds.username, credential = creds.credential)
            } else {
                IceServerSpec(urls = listOf(trimmed))
            }
        }
    }

    val specs = ArrayList<IceServerSpec>(stunUrls.size + creds.turnNodes.size + 1)
    for (stunUrl in stunUrls) {
        specs += IceServerSpec(urls = listOf(stunUrl))
    }
    if (turnUrls.isEmpty()) {
        return specs
    }

    val covered = HashSet<String>(turnUrls.size)
    for (node in creds.turnNodes) {
        val nodeUrls = ArrayList<String>(node.urls.size)
        for (raw in node.urls) {
            val trimmed = raw.trim()
            if (trimmed in turnUrlSet && covered.add(trimmed)) {
                nodeUrls += trimmed
            }
        }
        if (nodeUrls.isEmpty()) continue
        val hasNodeCred = node.username.isNotBlank() || node.credential.isNotBlank()
        val u = if (hasNodeCred) node.username else creds.username
        val c = if (hasNodeCred) node.credential else creds.credential
        specs += if (u.isNotBlank()) {
            IceServerSpec(urls = nodeUrls, username = u, credential = c)
        } else {
            IceServerSpec(urls = nodeUrls)
        }
    }

    val remaining = turnUrls.filter { it !in covered }
    if (remaining.isNotEmpty()) {
        specs += if (creds.username.isNotBlank()) {
            IceServerSpec(urls = remaining, username = creds.username, credential = creds.credential)
        } else {
            IceServerSpec(urls = remaining)
        }
    }
    return specs
}
