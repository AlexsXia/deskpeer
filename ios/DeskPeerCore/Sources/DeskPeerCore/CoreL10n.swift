import Foundation

/// Thread-safe localization hook for DeskPeerCore.
///
/// Chinese is the source language: by default `t(_:)` returns the key unchanged so headless/SwiftPM
/// unit tests stay deterministic. The iOS app registers `L10n.t` at startup via `CoreL10n.install(_:)`
/// so core error messages and media labels follow the active in-app language.
public enum CoreL10n {
    private static let lock = NSLock()
    private static var translator: ((String) -> String)?

    public static func install(_ handler: @escaping (String) -> String) {
        lock.lock()
        translator = handler
        lock.unlock()
    }

    public static func reset() {
        lock.lock()
        translator = nil
        lock.unlock()
    }

    public static func t(_ key: String) -> String {
        lock.lock()
        let fn = translator
        lock.unlock()
        return fn?(key) ?? key
    }

    public static func f(_ key: String, _ args: CVarArg...) -> String {
        String(format: t(key), arguments: args)
    }

    /// Marks a Chinese localization key constant without translating it immediately.
    public static func key(_ key: String) -> String {
        key
    }
}
