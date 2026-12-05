import Foundation

public enum DecoderMode: String, CaseIterable, Sendable {
    case auto
    case hardware
    case software

    public static func fromPref(_ value: String?) -> DecoderMode {
        let normalized = value?.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() ?? ""
        return DecoderMode(rawValue: normalized) ?? .auto
    }
}