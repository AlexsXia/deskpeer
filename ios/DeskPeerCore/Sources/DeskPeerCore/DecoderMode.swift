import Foundation

public enum DecoderMode: String, CaseIterable, Sendable {
    case auto
    case hardware
    case software

    public static let uiChoices: [DecoderMode] = [.hardware, .software]

    public static func fromPref(_ value: String?) -> DecoderMode {
        let normalized = value?.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() ?? ""
        if normalized == DecoderMode.software.rawValue {
            return .software
        }
        return .hardware
    }
}
