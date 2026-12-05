import Darwin
import Foundation

public enum IceIpv6Policy {
    private static let ipv6HostTypePref: UInt32 = 126
    private static let ipv6SrflxTypePref: UInt32 = 116
    private static let ipv4HostTypePrefCap: UInt32 = 112
    private static let ipv4TcpHostTypePrefCap: UInt32 = 99

    public static func isGlobalUnicastIpv6(_ host: String) -> Bool {
        var clean = host.trimmingCharacters(in: .whitespacesAndNewlines)
        if clean.hasPrefix("[") && clean.hasSuffix("]") && clean.count >= 2 {
            clean = String(clean.dropFirst().dropLast())
        }
        if let zoneIdx = clean.firstIndex(of: "%") {
            clean = String(clean[..<zoneIdx])
        }
        guard clean.contains(":") else { return false }

        var addr = in6_addr()
        guard Darwin.inet_pton(AF_INET6, clean, &addr) == 1 else {
            return false
        }
        let bytes: [UInt8] = withUnsafeBytes(of: &addr) { Array($0) }
        guard bytes.count == 16 else { return false }
        // Global Unicast space 2000::/3
        guard (bytes[0] & 0xe0) == 0x20 else { return false }
        // Reject Teredo 2001:0000::/32
        if bytes[0] == 0x20 && bytes[1] == 0x01 && bytes[2] == 0x00 && bytes[3] == 0x00 {
            return false
        }
        // Reject Benchmarking 2001:2::/48 (RFC 5180)
        if bytes[0] == 0x20 && bytes[1] == 0x01 && bytes[2] == 0x00 && bytes[3] == 0x02 && bytes[4] == 0x00 && bytes[5] == 0x00 {
            return false
        }
        // Reject ORCHID 2001:10::/28 (RFC 4843) & ORCHIDv2 2001:20::/28 (RFC 7343)
        if bytes[0] == 0x20 && bytes[1] == 0x01 && bytes[2] == 0x00 && ((bytes[3] & 0xf0) == 0x10 || (bytes[3] & 0xf0) == 0x20) {
            return false
        }
        // Reject Documentation 2001:db8::/32 (RFC 3849)
        if bytes[0] == 0x20 && bytes[1] == 0x01 && bytes[2] == 0x0d && bytes[3] == 0xb8 {
            return false
        }
        // Reject deprecated 6to4 2002::/16
        if bytes[0] == 0x20 && bytes[1] == 0x02 {
            return false
        }
        // Reject Documentation 3fff::/20 (RFC 9637)
        if bytes[0] == 0x3f && bytes[1] == 0xff && (bytes[2] & 0xf0) == 0x00 {
            return false
        }
        return true
    }

    public static func isIpv4Literal(_ host: String) -> Bool {
        let clean = host.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !clean.isEmpty, !clean.contains(":") else { return false }
        var addr = in_addr()
        return clean.withCString { Darwin.inet_pton(AF_INET, $0, &addr) == 1 }
    }

    public static func isDisallowedIpv6Candidate(_ candidate: String) -> Bool {
        guard let host = extractCandidateHost(candidate), host.contains(":") else {
            return false
        }
        return !isGlobalUnicastIpv6(host)
    }

    public static func isGlobalIpv6Candidate(_ candidate: String) -> Bool {
        guard let host = extractCandidateHost(candidate), host.contains(":") else {
            return false
        }
        return isGlobalUnicastIpv6(host)
    }

    public static func prioritizeIceCandidateSdp(_ candidate: String) -> String {
        let trimmed = candidate.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return candidate }
        let hasAttrPrefix = trimmed.hasPrefix("a=")
        let body = hasAttrPrefix ? String(trimmed.dropFirst(2)) : trimmed
        var fields = body.split(whereSeparator: { $0.isWhitespace }).map(String.init)
        guard fields.count >= 8 else { return candidate }
        let proto = fields[2].lowercased()
        guard proto == "udp" || proto == "tcp",
              let component = Int(fields[1]),
              let origPrio = UInt32(fields[3]) else {
            return candidate
        }

        var candType = ""
        for idx in 6..<(fields.count - 1) {
            if fields[idx].lowercased() == "typ" {
                candType = fields[idx + 1].lowercased()
                break
            }
        }
        guard !candType.isEmpty else { return candidate }

        let host = fields[4]
        let clampedComp = min(max(component, 1), 256)
        let compOffset = UInt32(256 - clampedComp)
        let isIpv6 = host.contains(":")
        let isIpv4 = !isIpv6 && isIpv4Literal(host)

        let newPrio: UInt32
        if proto == "tcp" {
            if isIpv4 && candType == "host" {
                let capped = (ipv4TcpHostTypePrefCap << 24) | (65535 << 8) | compOffset
                newPrio = min(origPrio, capped)
            } else {
                return candidate
            }
        } else if isIpv6 && isGlobalUnicastIpv6(host) && candType == "host" {
            let desired = (ipv6HostTypePref << 24) | (65535 << 8) | compOffset
            newPrio = max(origPrio, desired)
        } else if isIpv6 && isGlobalUnicastIpv6(host) && candType == "srflx" {
            let desired = (ipv6SrflxTypePref << 24) | (65535 << 8) | compOffset
            newPrio = max(origPrio, desired)
        } else if isIpv4 && candType == "host" {
            let capped = (ipv4HostTypePrefCap << 24) | (65535 << 8) | compOffset
            newPrio = min(origPrio, capped)
        } else {
            return candidate
        }

        guard newPrio != origPrio else { return candidate }
        fields[3] = String(newPrio)
        let rebuilt = fields.joined(separator: " ")
        return hasAttrPrefix ? "a=\(rebuilt)" : rebuilt
    }

    public static func prioritizeAndFilterSdp(sdp: String, forceRelay: Bool, p2pOnly: Bool) -> String {
        guard !sdp.isEmpty else { return sdp }
        var out = ""
        out.reserveCapacity(sdp.count)

        let scalars = sdp.unicodeScalars
        var idx = scalars.startIndex
        let end = scalars.endIndex
        while idx < end {
            let lineStart = idx
            var lineEnd = idx
            while lineEnd < end && scalars[lineEnd] != "\n" {
                lineEnd = scalars.index(after: lineEnd)
            }
            let eol: String
            let contentEnd: String.UnicodeScalarView.Index
            if lineEnd < end {
                if lineEnd > lineStart && scalars[scalars.index(before: lineEnd)] == "\r" {
                    contentEnd = scalars.index(before: lineEnd)
                    eol = "\r\n"
                } else {
                    contentEnd = lineEnd
                    eol = "\n"
                }
                idx = scalars.index(after: lineEnd)
            } else {
                contentEnd = end
                eol = ""
                idx = end
            }

            let line = String(scalars[lineStart..<contentEnd])
            if line.hasPrefix("a=candidate:") {
                let candAttr = String(line.dropFirst(2))
                if !isEmbeddedCandidateAllowed(candAttr, forceRelay: forceRelay, p2pOnly: p2pOnly) {
                    continue
                }
                out.append(prioritizeIceCandidateSdp(line))
                out.append(eol)
            } else {
                out.append(line)
                out.append(eol)
            }
        }
        return out
    }

    /// Filters an incoming remote SDP (answer) from the host agent.
    /// In forced TURN mode (`p2pOnly = false`), the local peer uses `.relay`
    /// transport policy, so accepting remote host/srflx candidates lets ICE use
    /// a single-leg TURN path (controller-relay <-> agent-srflx) while keeping
    /// relay <-> relay as fallback.
    public static func prioritizeAndFilterRemoteSdp(sdp: String, p2pOnly: Bool) -> String {
        prioritizeAndFilterSdp(sdp: sdp, forceRelay: false, p2pOnly: p2pOnly)
    }

    private static func isEmbeddedCandidateAllowed(_ candAttr: String, forceRelay: Bool, p2pOnly: Bool) -> Bool {
        if VideoCodecNegotiation.isFakeIpIceCandidate(candAttr) ||
            VideoCodecNegotiation.isLoopbackOrUnspecifiedIceCandidate(candAttr) ||
            isDisallowedIpv6Candidate(candAttr) {
            return false
        }
        let isRelay = candAttr.lowercased().contains(" typ relay")
        if forceRelay {
            return isRelay
        }
        if p2pOnly && isRelay {
            return false
        }
        return true
    }

    private static func extractCandidateHost(_ candidate: String) -> String? {
        let trimmed = candidate.trimmingCharacters(in: .whitespacesAndNewlines)
        let body = trimmed.hasPrefix("a=") ? String(trimmed.dropFirst(2)) : trimmed
        let fields = body.split(whereSeparator: { $0.isWhitespace })
        guard fields.count > 4 else { return nil }
        return String(fields[4])
    }
}
