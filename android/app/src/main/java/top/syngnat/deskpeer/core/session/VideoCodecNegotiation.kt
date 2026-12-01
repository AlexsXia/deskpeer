package top.syngnat.deskpeer.core.session

import org.webrtc.RtpCapabilities

enum class VideoCodec(val wireValue: String, val transport: String) {
    AUTO("auto", ""),
    VP9("vp9", "vp9-rtp"),
    VP8("vp8", "vp8-rtp"),
    AV1("av1", "av1-rtp");

    val isRtp: Boolean
        get() = this == VP9 || this == VP8 || this == AV1

    val hudLabel: String
        get() = if (this == AUTO) "—" else name

    companion object {
        fun fromWire(value: String?): VideoCodec? = entries.firstOrNull {
            it.wireValue.equals(value?.trim(), ignoreCase = true)
        }

        fun fromTransport(value: String?): VideoCodec? = entries.firstOrNull {
            it.transport.isNotEmpty() && it.transport.equals(value?.trim(), ignoreCase = true)
        }

        fun fromRtpName(value: String?): VideoCodec? = when (value?.trim()?.uppercase()) {
            "VP9" -> VP9
            "VP8" -> VP8
            "AV1" -> AV1
            else -> null
        }
    }
}

fun videoCodecNegotiationOrder(
    local: Collection<VideoCodec>,
    remote: Collection<VideoCodec>,
): List<VideoCodec> {
    val localSet = local.toSet()
    val remoteSet = remote.toSet()
    val base = listOf(VideoCodec.VP9, VideoCodec.VP8)
        .filter { it in localSet && it in remoteSet }
    if (base.isEmpty()) return emptyList()
    return if (VideoCodec.AV1 in localSet && VideoCodec.AV1 in remoteSet) {
        base + VideoCodec.AV1
    } else {
        base
    }
}

fun automaticVideoCodec(negotiated: Collection<VideoCodec>): VideoCodec? {
    // VP8 has the broadest hardware/software decoder coverage on Android.
    // Keep VP9 available for explicit selection and automatic fallback.
    return when {
        VideoCodec.VP8 in negotiated -> VideoCodec.VP8
        VideoCodec.VP9 in negotiated -> VideoCodec.VP9
        else -> null
    }
}

fun nextVideoCodecFallback(active: VideoCodec, negotiated: Collection<VideoCodec>): VideoCodec? {
    return when (active) {
        VideoCodec.VP9, VideoCodec.AV1 -> {
            if (VideoCodec.VP8 in negotiated) VideoCodec.VP8 else null
        }
        else -> null
    }
}

fun videoCodecPreferences(
    primary: List<RtpCapabilities.CodecCapability>,
    all: List<RtpCapabilities.CodecCapability>,
): List<RtpCapabilities.CodecCapability> {
    if (primary.isEmpty()) return emptyList()
    val primaryPayloadTypes = primary.map { it.preferredPayloadType }.toSet()
    val rtx = all.filter { capability ->
        capability.name?.equals("RTX", ignoreCase = true) == true &&
            capability.parameters?.get("apt")?.toIntOrNull() in primaryPayloadTypes
    }
    return primary + rtx
}

fun selectIceUrls(urls: List<String>, forceTurn: Boolean): List<String> {
    val selected = urls.filter { url ->
        val value = url.trim().lowercase()
        if (forceTurn) {
            value.startsWith("turn:") || value.startsWith("turns:")
        } else {
            value.startsWith("stun:") || value.startsWith("stuns:")
        }
    }
    if (!forceTurn && selected.isEmpty()) {
        stunUrlFromTurn(urls)?.let { return listOf(it) }
    }
    return selected
}

private fun stunUrlFromTurn(urls: List<String>): String? {
    for (raw in urls) {
        val value = raw.trim()
        val lower = value.lowercase()
        val rest = when {
            lower.startsWith("turns:") -> value.substring("turns:".length)
            lower.startsWith("turn:") -> value.substring("turn:".length)
            else -> continue
        }
        val hostPort = rest.substringBefore('?')
        val host = extractIceHost(hostPort)?.takeIf { it.isNotEmpty() } ?: continue
        val stunHost = if (isIpLiteral(host)) {
            host
        } else {
            "stun." + host.lowercase().removePrefix("turn.")
        }
        return "stun:$stunHost:3478"
    }
    return null
}

private fun isIpLiteral(host: String): Boolean {
    if (host.startsWith("[") && host.endsWith("]")) return true
    if (':' in host) return true
    val parts = host.split('.')
    if (parts.size != 4) return false
    return parts.all { part ->
        part.isNotEmpty() && part.all { it.isDigit() } && (part.toIntOrNull() ?: -1) in 0..255
    }
}

private fun extractIceHost(hostPort: String): String? {
    val trimmed = hostPort.trim()
    if (trimmed.isEmpty()) return null
    if (trimmed.startsWith("[")) {
        val end = trimmed.indexOf(']')
        if (end <= 1) return null
        return trimmed.substring(0, end + 1)
    }
    val colon = trimmed.lastIndexOf(':')
    if (colon <= 0) return null
    return trimmed.substring(0, colon)
}

fun isTurnIceUrl(url: String): Boolean {
    val value = url.trim().lowercase()
    return value.startsWith("turn:") || value.startsWith("turns:")
}

fun isFakeIpIceCandidate(candidate: String): Boolean {
    val tokens = candidate.trim().split(Regex("\\s+"))
    if (tokens.size <= 4) return false
    val parts = tokens[4].split('.')
    if (parts.size != 4) return false
    val octets = parts.map { it.toIntOrNull() ?: return false }
    if (octets.any { it !in 0..255 }) return false
    return octets[0] == 198 && (octets[1] == 18 || octets[1] == 19)
}

fun isLoopbackOrUnspecifiedIceCandidate(candidate: String): Boolean {
    val tokens = candidate.trim().split(Regex("\\s+"))
    if (tokens.size <= 4) return false
    val host = tokens[4].removePrefix("[").removeSuffix("]").lowercase()
    if (host == "::1" || host == "::" || host == "0:0:0:0:0:0:0:1" || host == "0:0:0:0:0:0:0:0") {
        return true
    }
    val parts = host.split('.')
    if (parts.size != 4) return false
    val octets = parts.map { it.toIntOrNull() ?: return false }
    if (octets.any { it !in 0..255 }) return false
    return octets[0] == 127 || octets.all { it == 0 }
}

fun isIceCandidateAllowed(candidate: String, forceTurn: Boolean): Boolean {
    if (isFakeIpIceCandidate(candidate) || isLoopbackOrUnspecifiedIceCandidate(candidate)) return false
    val isRelay = candidate.lowercase().contains(" typ relay")
    return if (forceTurn) isRelay else !isRelay
}
