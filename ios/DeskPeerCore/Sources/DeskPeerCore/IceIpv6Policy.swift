import Darwin
import Foundation

public enum IceIpv6Policy {
    private static let ipv6HostTypePref: UInt32 = 126
    private static let ipv4HostTypePrefCap: UInt32 = 108
    private static let ipv6SrflxTypePref: UInt32 = 112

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
        // Reject deprecated 6to4 2002::/16
        if bytes[0] == 0x20 && bytes[1] == 0x02 {
            return false
        }
        return true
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
        guard fields.count >= 8,
              fields[2].lowercased() == "udp",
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
        let isIpv4 = !isIpv6 && host.contains(".")

        let newPrio: UInt32
        if isIpv6 && isGlobalUnicastIpv6(host) && candType == "host" {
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

    private static func extractCandidateHost(_ candidate: String) -> String? {
        let trimmed = candidate.trimmingCharacters(in: .whitespacesAndNewlines)
        let body = trimmed.hasPrefix("a=") ? String(trimmed.dropFirst(2)) : trimmed
        let fields = body.split(whereSeparator: { $0.isWhitespace })
        guard fields.count > 4 else { return nil }
        return String(fields[4])
    }
}
