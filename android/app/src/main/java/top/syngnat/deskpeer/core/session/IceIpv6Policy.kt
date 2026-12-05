package top.syngnat.deskpeer.core.session

/**
 * IPv6 candidate validation and priority shaping for dual-stack ICE direct connections.
 *
 * Ensures global unicast IPv6 candidates strictly outrank IPv4 host/srflx candidates
 * while filtering out ULA (fc00::/7 including proxy Fake-IPv6), link-local (fe80::/10),
 * Teredo (2001:0000::/32), and deprecated 6to4 (2002::/16) addresses without triggering DNS lookups.
 */
object IceIpv6Policy {
    private const val IPV6_HOST_TYPE_PREF = 126L
    private const val IPV6_SRFLX_TYPE_PREF = 116L
    private const val IPV4_HOST_TYPE_PREF_CAP = 112L
    private const val IPV4_TCP_HOST_TYPE_PREF_CAP = 99L
    private val WHITESPACE_REGEX = Regex("\\s+")

    fun isGlobalUnicastIpv6(rawHost: String): Boolean {
        val bytes = parseIpv6Bytes(rawHost) ?: return false
        val b0 = bytes[0].toInt() and 0xff
        val b1 = bytes[1].toInt() and 0xff
        val b2 = bytes[2].toInt() and 0xff
        val b3 = bytes[3].toInt() and 0xff
        val b4 = bytes[4].toInt() and 0xff
        val b5 = bytes[5].toInt() and 0xff
        // Global Unicast space 2000::/3
        if ((b0 and 0xe0) != 0x20) return false
        // Teredo 2001:0000::/32
        if (b0 == 0x20 && b1 == 0x01 && b2 == 0x00 && b3 == 0x00) return false
        // Benchmarking 2001:2::/48 (RFC 5180)
        if (b0 == 0x20 && b1 == 0x01 && b2 == 0x00 && b3 == 0x02 && b4 == 0x00 && b5 == 0x00) return false
        // ORCHID 2001:10::/28 (RFC 4843) & ORCHIDv2 2001:20::/28 (RFC 7343)
        if (b0 == 0x20 && b1 == 0x01 && b2 == 0x00 && ((b3 and 0xf0) == 0x10 || (b3 and 0xf0) == 0x20)) return false
        // Documentation 2001:db8::/32 (RFC 3849)
        if (b0 == 0x20 && b1 == 0x01 && b2 == 0x0d && b3 == 0xb8) return false
        // Deprecated 6to4 2002::/16
        if (b0 == 0x20 && b1 == 0x02) return false
        // Documentation 3fff::/20 (RFC 9637)
        if (b0 == 0x3f && b1 == 0xff && (b2 and 0xf0) == 0x00) return false
        return true
    }

    fun isIpv4Literal(rawHost: String): Boolean {
        val clean = rawHost.trim()
        if (clean.isEmpty() || ':' in clean) return false
        val octets = clean.split('.')
        if (octets.size != 4) return false
        for (p in octets) {
            if (!isValidStrictDecimalOctet(p)) return false
        }
        return true
    }

    fun isDisallowedIpv6Candidate(candidate: String): Boolean {
        val host = extractCandidateHost(candidate) ?: return false
        if (':' !in host) return false
        return !isGlobalUnicastIpv6(host)
    }

    fun isGlobalIpv6Candidate(candidate: String): Boolean {
        val host = extractCandidateHost(candidate) ?: return false
        return ':' in host && isGlobalUnicastIpv6(host)
    }

    fun prioritizeIceCandidateSdp(candidate: String): String {
        val trimmed = candidate.trim()
        if (trimmed.isEmpty()) return candidate
        val hasAttrPrefix = trimmed.startsWith("a=")
        val body = if (hasAttrPrefix) trimmed.substring(2) else trimmed
        val fields = body.split(WHITESPACE_REGEX).toMutableList()
        if (fields.size < 8) return candidate
        val proto = fields[2].lowercase()
        if (proto != "udp" && proto != "tcp") return candidate
        val component = fields[1].toIntOrNull() ?: return candidate
        val origPrio = fields[3].toLongOrNull() ?: return candidate
        if (origPrio < 0L) return candidate

        var candType = ""
        for (i in 6 until fields.size - 1) {
            if (fields[i].equals("typ", ignoreCase = true)) {
                candType = fields[i + 1].lowercase()
                break
            }
        }
        if (candType.isEmpty()) return candidate

        val host = fields[4].trim()
        val compOffset = (256 - component.coerceIn(1, 256)).toLong()
        val isIpv6 = ':' in host
        val isIpv4 = !isIpv6 && isIpv4Literal(host)
        val newPrio = if (proto == "tcp") {
            if (isIpv4 && candType == "host") {
                val capped = (IPV4_TCP_HOST_TYPE_PREF_CAP shl 24) or (65535L shl 8) or compOffset
                minOf(origPrio, capped)
            } else {
                return candidate
            }
        } else {
            when {
                isIpv6 && isGlobalUnicastIpv6(host) && candType == "host" -> {
                    val desired = (IPV6_HOST_TYPE_PREF shl 24) or (65535L shl 8) or compOffset
                    maxOf(origPrio, desired)
                }
                isIpv6 && isGlobalUnicastIpv6(host) && candType == "srflx" -> {
                    val desired = (IPV6_SRFLX_TYPE_PREF shl 24) or (65535L shl 8) or compOffset
                    maxOf(origPrio, desired)
                }
                isIpv4 && candType == "host" -> {
                    val capped = (IPV4_HOST_TYPE_PREF_CAP shl 24) or (65535L shl 8) or compOffset
                    minOf(origPrio, capped)
                }
                else -> return candidate
            }
        }
        if (newPrio == origPrio) return candidate
        fields[3] = newPrio.toString()
        val rebuilt = fields.joinToString(" ")
        return if (hasAttrPrefix) "a=$rebuilt" else rebuilt
    }

    /**
     * Filters disallowed embedded `a=candidate:` lines from an SDP offer/answer and rewrites
     * priorities on kept candidates using [prioritizeIceCandidateSdp], preserving exact `\r\n`
     * or `\n` line endings and leaving `a=fingerprint:` lines untouched.
     */
    fun prioritizeAndFilterSdp(sdp: String, forceRelay: Boolean, p2pOnly: Boolean): String {
        if (sdp.isEmpty()) return sdp
        val out = StringBuilder(sdp.length)
        var i = 0
        while (i < sdp.length) {
            val nl = sdp.indexOf('\n', i)
            val lineEnd: Int
            val eol: String
            if (nl < 0) {
                lineEnd = sdp.length
                eol = ""
            } else if (nl > i && sdp[nl - 1] == '\r') {
                lineEnd = nl - 1
                eol = "\r\n"
            } else {
                lineEnd = nl
                eol = "\n"
            }
            val line = sdp.substring(i, lineEnd)
            i = lineEnd + eol.length

            if (line.startsWith("a=candidate:")) {
                val candAttr = line.substring(2)
                if (!isEmbeddedCandidateAllowed(candAttr, forceRelay = forceRelay, p2pOnly = p2pOnly)) {
                    continue
                }
                out.append(prioritizeIceCandidateSdp(line)).append(eol)
            } else {
                out.append(line).append(eol)
            }
        }
        return out.toString()
    }

    /**
     * Filters and prioritizes an incoming remote SDP (answer) from the host agent.
     * In forced TURN mode (`p2pOnly = false`), the local PeerConnection already uses
     * `IceTransportsType.RELAY`, so accepting non-relay remote candidates lets ICE
     * establish a single-leg TURN path (controller-relay <-> agent-srflx) that halves
     * TURN server bandwidth while keeping relay <-> relay as fallback.
     */
    fun prioritizeAndFilterRemoteSdp(sdp: String, p2pOnly: Boolean): String =
        prioritizeAndFilterSdp(sdp = sdp, forceRelay = false, p2pOnly = p2pOnly)

    private fun isEmbeddedCandidateAllowed(candAttr: String, forceRelay: Boolean, p2pOnly: Boolean): Boolean {
        if (isFakeIpIceCandidate(candAttr) || isLoopbackOrUnspecifiedIceCandidate(candAttr) || isDisallowedIpv6Candidate(candAttr)) {
            return false
        }
        val isRelay = candAttr.lowercase().contains(" typ relay")
        if (forceRelay) return isRelay
        if (p2pOnly && isRelay) return false
        return true
    }

    private fun extractCandidateHost(candidate: String): String? {
        val trimmed = candidate.trim().let { if (it.startsWith("a=")) it.substring(2) else it }
        val fields = trimmed.split(WHITESPACE_REGEX)
        if (fields.size <= 4) return null
        return fields[4].trim()
    }

    private fun isAsciiDigit(c: Char): Boolean = c in '0'..'9'

    private fun isAsciiHex(c: Char): Boolean =
        c in '0'..'9' || c in 'a'..'f' || c in 'A'..'F'

    private fun isValidStrictDecimalOctet(part: String): Boolean {
        if (part.isEmpty() || part.length > 3) return false
        if (part.length > 1 && part[0] == '0') return false
        for (ch in part) {
            if (!isAsciiDigit(ch)) return false
        }
        val v = part.toIntOrNull() ?: return false
        return v in 0..255
    }

    private fun parseIpv6Bytes(rawHost: String): ByteArray? {
        var clean = rawHost.trim()
        if (clean.startsWith("[") && clean.endsWith("]") && clean.length >= 2) {
            clean = clean.substring(1, clean.length - 1)
        }
        val zoneIdx = clean.indexOf('%')
        if (zoneIdx >= 0) {
            clean = clean.substring(0, zoneIdx)
        }
        if (':' !in clean || clean.isEmpty()) return null

        val doubleColonSplit = clean.split("::")
        if (doubleColonSplit.size > 2) return null

        val leftParts = parseGroupList(doubleColonSplit[0], allowEmbeddedV4 = doubleColonSplit.size == 1) ?: return null
        val rightParts = if (doubleColonSplit.size == 2) {
            parseGroupList(doubleColonSplit[1], allowEmbeddedV4 = true) ?: return null
        } else {
            emptyList()
        }

        val totalGroups = leftParts.size + rightParts.size
        val missingGroups = if (doubleColonSplit.size == 2) {
            if (totalGroups >= 8) return null
            8 - totalGroups
        } else {
            if (totalGroups != 8) return null
            0
        }

        val out = ByteArray(16)
        var outIdx = 0
        fun putGroup(g: Int) {
            out[outIdx++] = ((g ushr 8) and 0xff).toByte()
            out[outIdx++] = (g and 0xff).toByte()
        }
        leftParts.forEach(::putGroup)
        repeat(missingGroups) { putGroup(0) }
        rightParts.forEach(::putGroup)
        return if (outIdx == 16) out else null
    }

    private fun parseGroupList(segment: String, allowEmbeddedV4: Boolean): List<Int>? {
        if (segment.isEmpty()) return emptyList()
        val rawTokens = segment.split(':')
        val groups = ArrayList<Int>(rawTokens.size + 1)
        for ((idx, tok) in rawTokens.withIndex()) {
            if (tok.isEmpty()) return null
            if ('.' in tok) {
                if (!allowEmbeddedV4 || idx != rawTokens.lastIndex) return null
                val octets = tok.split('.')
                if (octets.size != 4) return null
                val v = IntArray(4)
                for (i in 0 until 4) {
                    val p = octets[i]
                    if (!isValidStrictDecimalOctet(p)) return null
                    v[i] = p.toInt()
                }
                groups += (v[0] shl 8) or v[1]
                groups += (v[2] shl 8) or v[3]
            } else {
                if (tok.length > 4) return null
                for (ch in tok) {
                    if (!isAsciiHex(ch)) return null
                }
                val value = tok.toIntOrNull(16) ?: return null
                if (value !in 0..0xffff) return null
                groups += value
            }
        }
        return groups
    }
}
