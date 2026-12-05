import Foundation

/// UI language preference shared with desktop and account sync.
/// Wire values match `internal/store` / desktop `normalizeLangTag`: `system`, `zh-Hans`, `en`.
public enum AppLanguage: String, CaseIterable, Equatable, Sendable {
    case system = "system"
    case zhHans = "zh-Hans"
    case english = "en"

    /// Normalizes any raw account / local preference value; unknown values mean "follow system".
    public static func normalize(_ raw: String?) -> AppLanguage {
        switch (raw ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased() {
        case "zh-hans", "zh", "zh-cn":
            return .zhHans
        case "en", "en-us":
            return .english
        default:
            return .system
        }
    }

    /// Whether UI text should render in Chinese. `system` follows the first preferred system language.
    public func usesChinese(systemPreferred: [String]) -> Bool {
        switch self {
        case .zhHans:
            return true
        case .english:
            return false
        case .system:
            let first = (systemPreferred.first ?? "").lowercased()
            return first.hasPrefix("zh")
        }
    }
}
