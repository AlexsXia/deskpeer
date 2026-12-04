import Foundation

public enum ResolutionPreset: String, CaseIterable, Equatable, Sendable {
    case p720
    case p1080
    case native

    public var label: String {
        switch self {
        case .p720: return "720p"
        case .p1080: return "1080p"
        case .native: return "原始分辨率"
        }
    }

    public func targetDimensions(monitorWidth: Int?, monitorHeight: Int?) -> (width: Int, height: Int) {
        let nativeWidth = (monitorWidth ?? 0) > 0 ? monitorWidth! : 1920
        let nativeHeight = (monitorHeight ?? 0) > 0 ? monitorHeight! : 1080
        let maxHeight: Int
        switch self {
        case .p720: maxHeight = 720
        case .p1080: maxHeight = 1080
        case .native: maxHeight = nativeHeight
        }
        let targetHeight = min(maxHeight, nativeHeight)
        let rawWidth = max(2, Int((Double(nativeWidth) * Double(targetHeight) / Double(nativeHeight)).rounded()))
        let evenWidth = rawWidth & ~1
        let evenHeight = max(2, targetHeight & ~1)
        return (width: evenWidth, height: evenHeight)
    }
}

public struct SessionMediaPolicy {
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
        return min(max(mbps, 4), 100)
    }
}
