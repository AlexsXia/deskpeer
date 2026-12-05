import DeskPeerCore
import Foundation

/// Runtime UI localization for the app target.
///
/// Chinese is the source language: every user-visible string is written as its Chinese text and acts as the
/// lookup key. English lives in `en.lproj/Localizable.strings`; a missing key falls back to the key itself.
/// Use `L10n.t` for plain text and `L10n.f` for format strings (`%@`, `%ld`, `%lld`), never string interpolation.
enum L10n {
    static let defaultsKey = "deskpeer.app_language"

    private static let lock = NSLock()
    private static var language: AppLanguage = AppLanguage.normalize(UserDefaults.standard.string(forKey: defaultsKey))

    private static let englishBundle: Bundle = {
        if let path = Bundle.main.path(forResource: "en", ofType: "lproj"), let bundle = Bundle(path: path) {
            return bundle
        }
        return Bundle.main
    }()

    /// Current language preference (not the resolved language).
    static var current: AppLanguage {
        lock.lock()
        defer { lock.unlock() }
        return language
    }

    static func setLanguage(_ value: AppLanguage) {
        lock.lock()
        language = value
        lock.unlock()
        UserDefaults.standard.set(value.rawValue, forKey: defaultsKey)
    }

    /// Whether text currently renders in Chinese (resolves `system` against the device language).
    static var usesChinese: Bool {
        current.usesChinese(systemPreferred: Locale.preferredLanguages)
    }

    /// Locale for SwiftUI formatting, aligned with the resolved UI language.
    static var locale: Locale {
        Locale(identifier: usesChinese ? "zh-Hans" : "en")
    }

    static func t(_ key: String) -> String {
        guard !usesChinese else { return key }
        return englishText(key)
    }

    static func f(_ key: String, _ args: CVarArg...) -> String {
        String(format: t(key), arguments: args)
    }

    /// True when `text` equals the key in either language, so state set before a language switch still matches.
    static func matches(_ text: String?, _ key: String) -> Bool {
        guard let text else { return false }
        return text == key || text == englishText(key)
    }

    private static func englishText(_ key: String) -> String {
        englishBundle.localizedString(forKey: key, value: key, table: nil)
    }
}
