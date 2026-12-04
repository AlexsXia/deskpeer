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
    private const val IPV4_HOST_TYPE_PREF_CAP = 108L
    private const val IPV6_SRFLX_TYPE_PREF = 112L
    private val WHITESPACE_REGEX = Regex("\\s+")

    fun isGlobalUnicastIpv6(rawHost: String): Boolean {
        val bytes = parseIpv6Bytes(rawHost) ?: return false
        val b0 = bytes[0].toInt() and 0xff
        val b1 = bytes[1].toInt() and 0xff
        val b2 = bytes[2].toInt() and 0xff
        val b3 = bytes[3].toInt() and 0xff
        if ((b0 and 0xe0) != 0x20) return false
        if (b0 == 0x20 && b1 == 0x01 && b2 == 0x00 && b3 == 0x00) return false
        if (b0 == 0x20 && b1 == 0x02) return false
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
        if (fields.size < 8 || !fields[2].equals("udp", ignoreCase = true)) return candidate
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
        val isIpv4 = !isIpv6 && '.' in host
        val newPrio = when {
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
        if (newPrio == origPrio) return candidate
        fields[3] = newPrio.toString()
        val rebuilt = fields.joinToString(" ")
        return if (hasAttrPrefix) "a=$rebuilt" else rebuilt
    }

    private fun extractCandidateHost(candidate: String): String? {
        val trimmed = candidate.trim().let { if (it.startsWith("a=")) it.substring(2) else it }
        val fields = trimmed.split(WHITESPACE_REGEX)
        if (fields.size <= 4) return null
        return fields[4].trim()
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
                val v = octets.map { p ->
                    if (p.isEmpty() || p.any { !it.isDigit() }) return null
                    val n = p.toIntOrNull() ?: return null
                    if (n !in 0..255) return null
                    n
                }
                groups += (v[0] shl 8) or v[1]
                groups += (v[2] shl 8) or v[3]
            } else {
                if (tok.length > 4) return null
                val value = tok.toIntOrNull(16) ?: return null
                if (value !in 0..0xffff) return null
                groups += value
            }
        }
        return groups
    }
}
