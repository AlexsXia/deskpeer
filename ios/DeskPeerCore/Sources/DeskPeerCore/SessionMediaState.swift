import Foundation

public enum ResolutionPreset: String, CaseIterable, Equatable, Sendable {
    case p720
    case p1080
    case p1440
    case p2160
    case native

    public var label: String {
        switch self {
        case .p720: return "720p"
        case .p1080: return "1080p"
        case .p1440: return "2K"
        case .p2160: return "4K"
        case .native: return CoreL10n.t("原始分辨率")
        }
    }

    public func targetDimensions(monitorWidth: Int?, monitorHeight: Int?) -> (width: Int, height: Int) {
        let nativeWidth = (monitorWidth ?? 0) > 0 ? monitorWidth! : 1920
        let nativeHeight = (monitorHeight ?? 0) > 0 ? monitorHeight! : 1080
        let maxHeight: Int
        switch self {
        case .p720: maxHeight = 720
        case .p1080: maxHeight = 1080
        case .p1440: maxHeight = 1440
        case .p2160: maxHeight = 2160
        case .native: maxHeight = nativeHeight
        }
        let targetHeight = min(maxHeight, nativeHeight)
        let rawWidth = max(2, Int((Double(nativeWidth) * Double(targetHeight) / Double(nativeHeight)).rounded()))
        let evenWidth = rawWidth & ~1
        let evenHeight = max(2, targetHeight & ~1)
        return (width: evenWidth, height: evenHeight)
    }
}

public enum EncoderSpeed: String, CaseIterable, Equatable, Sendable {
    case auto
    case quality
    case balanced
    case fast

    public var wireValue: String? {
        switch self {
        case .auto: return nil
        case .quality: return "quality"
        case .balanced: return "balanced"
        case .fast: return "fast"
        }
    }

    public var label: String {
        switch self {
        case .auto: return CoreL10n.t("自动")
        case .quality: return CoreL10n.t("清晰优先")
        case .balanced: return CoreL10n.t("均衡")
        case .fast: return CoreL10n.t("流畅优先")
        }
    }

    public static func fromWire(_ value: String?) -> EncoderSpeed {
        switch value?.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() {
        case "quality": return .quality
        case "balanced": return .balanced
        case "fast": return .fast
        default: return .auto
        }
    }

    public static func fromWireActive(_ value: String?) -> EncoderSpeed? {
        switch value?.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() {
        case "quality": return .quality
        case "balanced": return .balanced
        case "fast": return .fast
        default: return nil
        }
    }
}

public struct SessionBitrateRange: Equatable, Sendable {
    public let minMbps: Int
    public let maxMbps: Int
    public let autoMbps: Int
    public let presets: [Int]
    public let capLabel: String?
    public let relayCapKbps: Int
    public let isLowBandwidthRelay: Bool

    public init(
        minMbps: Int,
        maxMbps: Int,
        autoMbps: Int,
        presets: [Int],
        capLabel: String?,
        relayCapKbps: Int,
        isLowBandwidthRelay: Bool
    ) {
        self.minMbps = minMbps
        self.maxMbps = maxMbps
        self.autoMbps = autoMbps
        self.presets = presets
        self.capLabel = capLabel
        self.relayCapKbps = relayCapKbps
        self.isLowBandwidthRelay = isLowBandwidthRelay
    }
}

public struct SessionMediaPolicy {
    public static let minBitrateCapMbps = 4
    public static let maxBitrateCapMbps = 100
    public static let defaultP2PAutoBitrateMbps = 16
    public static let defaultRelayFallbackCapKbps = 3_200
    public static let tightTURNRelayCapKbps = 6_000
    public static let sharpTextRelayMinCapKbps = 12_000

    /// Returns the safe video payload cap (in kbps) for a TURN relay wire cap.
    /// On narrow TURN relays (`<= 6 Mbps`), reserves 15% headroom for RTP/SRTP/TURN
    /// overhead, audio, and RTCP so manual selections cannot overrun the relay policer.
    public static func turnVideoPayloadCapKbps(_ relayCapKbps: Int) -> Int {
        if (1...tightTURNRelayCapKbps).contains(relayCapKbps) {
            return relayCapKbps * 85 / 100
        }
        return relayCapKbps
    }

    public static func shouldApplyPolicyFps(videoFrameSeen: Bool, currentFps: Int?) -> Bool {
        if videoFrameSeen {
            return false
        }
        return currentFps == nil || currentFps == 0
    }

    public static func shouldApplyPolicyDimensions(videoFrameSeen: Bool, currentWidth: Int?, currentHeight: Int?) -> Bool {
        if videoFrameSeen, let w = currentWidth, let h = currentHeight, w > 0, h > 0 {
            return false
        }
        return true
    }

    public static func normalizeBitrateCapMbps(_ mbps: Int) -> Int {
        if mbps <= 0 {
            return 0
        }
        return min(max(mbps, minBitrateCapMbps), maxBitrateCapMbps)
    }

    public static func normalizeBitrateCapMbps(_ mbps: Int, range: SessionBitrateRange) -> Int {
        if mbps <= 0 {
            return 0
        }
        return min(max(mbps, range.minMbps), range.maxMbps)
    }

    public static func bitrateRange(
        isTurn: Bool,
        relayNodeMaxKbps: Int,
        p2pMinMbps: Int = minBitrateCapMbps,
        p2pMaxMbps: Int = maxBitrateCapMbps,
        p2pAutoMbps: Int = defaultP2PAutoBitrateMbps
    ) -> SessionBitrateRange {
        let safeMin = max(1, p2pMinMbps)
        let safeMax = p2pMaxMbps < safeMin ? max(safeMin, maxBitrateCapMbps) : p2pMaxMbps
        let safeAuto = min(max(p2pAutoMbps, safeMin), safeMax)

        if !isTurn {
            let presets = deduplicatedPresets(raw: [8, 24, 50, safeMax], minMbps: safeMin, maxMbps: safeMax)
            return SessionBitrateRange(
                minMbps: safeMin,
                maxMbps: safeMax,
                autoMbps: safeAuto,
                presets: presets,
                capLabel: nil,
                relayCapKbps: 0,
                isLowBandwidthRelay: false
            )
        }

        let relayCapKbps = (1_000...1_000_000).contains(relayNodeMaxKbps)
            ? relayNodeMaxKbps
            : defaultRelayFallbackCapKbps
        let relayMaxMbps = max(1, turnVideoPayloadCapKbps(relayCapKbps) / 1000)
        let maxMbps = max(1, min(safeMax, relayMaxMbps))
        let minMbps = (maxMbps <= safeMin) ? 1 : safeMin
        let autoKbps = max(1000, relayCapKbps * 7 / 8)
        let autoMbps = min(safeAuto, min(maxMbps, max(minMbps, (autoKbps + 500) / 1000)))

        let rawPresets: [Int]
        if maxMbps <= 4 {
            rawPresets = Array(minMbps...maxMbps)
        } else if maxMbps <= 16 {
            rawPresets = [4, 8, maxMbps]
        } else {
            rawPresets = [8, 24, 50, maxMbps]
        }
        let presets = deduplicatedPresets(raw: rawPresets, minMbps: minMbps, maxMbps: maxMbps)

        let effectiveKbps = (relayCapKbps <= tightTURNRelayCapKbps || relayCapKbps < maxMbps * 1000 + 1000)
            ? relayCapKbps
            : maxMbps * 1000
        let capLabel: String
        if effectiveKbps % 1000 == 0 {
            capLabel = "TURN ≤ \(effectiveKbps / 1000) Mbps"
        } else {
            capLabel = String(
                format: "TURN ≤ %.1f Mbps",
                locale: Locale(identifier: "en_US_POSIX"),
                Double(effectiveKbps) / 1000.0
            )
        }

        return SessionBitrateRange(
            minMbps: minMbps,
            maxMbps: maxMbps,
            autoMbps: autoMbps,
            presets: presets,
            capLabel: capLabel,
            relayCapKbps: relayCapKbps,
            isLowBandwidthRelay: relayCapKbps <= safeMin * 1000
        )
    }

    public static func effectiveMaxBitrateKbps(
        savedP2PCapMbps: Int,
        relayBitrateCapMbps: Int,
        range: SessionBitrateRange
    ) -> Int {
        let videoCapKbps = turnVideoPayloadCapKbps(range.relayCapKbps)
        if range.isLowBandwidthRelay {
            guard relayBitrateCapMbps > 0 else { return 0 }
            let clamped = min(max(relayBitrateCapMbps, range.minMbps), range.maxMbps)
            return min(clamped * 1000, videoCapKbps)
        }
        guard savedP2PCapMbps > 0 else { return 0 }
        let normalizedMbps = normalizeBitrateCapMbps(savedP2PCapMbps)
        if videoCapKbps > 0 {
            let ceilingKbps = (range.relayCapKbps <= tightTURNRelayCapKbps || range.relayCapKbps < range.maxMbps * 1000 + 1000)
                ? videoCapKbps
                : range.maxMbps * 1000
            return min(normalizedMbps * 1000, ceilingKbps)
        }
        return min(normalizedMbps, range.maxMbps) * 1000
    }

    public static func sharpTextDisabledForRelay(isTurn: Bool, relayNodeMaxKbps: Int) -> Bool {
        guard isTurn else { return false }
        let range = bitrateRange(isTurn: true, relayNodeMaxKbps: relayNodeMaxKbps)
        return range.relayCapKbps < sharpTextRelayMinCapKbps
    }

    private static func deduplicatedPresets(raw: [Int], minMbps: Int, maxMbps: Int) -> [Int] {
        var seen: Set<Int> = []
        var out: [Int] = []
        for mbps in raw {
            if mbps < minMbps || mbps > maxMbps || seen.contains(mbps) {
                continue
            }
            seen.insert(mbps)
            out.append(mbps)
        }
        return out
    }
}
