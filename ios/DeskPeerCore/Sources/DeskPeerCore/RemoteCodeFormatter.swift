import Foundation

public enum RemoteCodeFormatter {
    public static func normalize(_ raw: String) -> String {
        String(raw.filter { $0 >= "0" && $0 <= "9" }.prefix(9))
    }

    public static func format(_ raw: String) -> String {
        let digits = normalize(raw)
        var groups: [String] = []
        var idx = digits.startIndex
        while idx < digits.endIndex {
            let next = digits.index(idx, offsetBy: 3, limitedBy: digits.endIndex) ?? digits.endIndex
            groups.append(String(digits[idx..<next]))
            idx = next
        }
        return groups.joined(separator: "-")
    }

    public static func formatSpaced(_ raw: String) -> String {
        let digits = normalize(raw)
        var groups: [String] = []
        var idx = digits.startIndex
        while idx < digits.endIndex {
            let next = digits.index(idx, offsetBy: 3, limitedBy: digits.endIndex) ?? digits.endIndex
            groups.append(String(digits[idx..<next]))
            idx = next
        }
        return groups.joined(separator: " ")
    }
}

public enum InputMappings {
    public static let keyboardCapabilities = ["screen", "input"]
    public static let systemActionShowAllWindows = "show_all_windows"
    public static let systemActionShowDesktop = "show_desktop"

    public enum SystemActionDispatch: Equatable, Sendable {
        case controlChannel
        case keyboardFallback
    }

    public static let modifiers: [(label: String, wire: String)] = [
        ("Ctrl", "ctrl"),
        ("Alt", "alt"),
        ("Shift", "shift"),
        ("Win", "win"),
    ]

    public static func isMacPlatform(_ platform: String) -> Bool {
        let normalized = platform.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        return normalized == "darwin" || normalized == "macos"
    }

    public static func isLinuxPlatform(_ platform: String) -> Bool {
        platform.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() == "linux"
    }

    public static func resolveSystemActionDispatch(
        supportedActions: Set<String>,
        controlReady: Bool,
        action: String
    ) -> SystemActionDispatch {
        let normalized = action.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        if controlReady && supportedActions.contains(normalized) {
            return .controlChannel
        }
        return .keyboardFallback
    }

    public static func systemActionFallbackShortcut(forPlatform platform: String, action: String) -> Shortcut? {
        switch action.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() {
        case systemActionShowAllWindows:
            if isMacPlatform(platform) {
                return Shortcut(label: "Ctrl+↑", modifiers: ["ctrl"], key: "up")
            }
            if isLinuxPlatform(platform) {
                return Shortcut(label: "Super", modifiers: [], key: "win")
            }
            return Shortcut(label: "Win+Tab", modifiers: ["win"], key: "tab")
        case systemActionShowDesktop:
            if isMacPlatform(platform) {
                return Shortcut(label: "F11", modifiers: [], key: "f11")
            }
            if isLinuxPlatform(platform) {
                return Shortcut(label: "Super+D", modifiers: ["win"], key: "d")
            }
            return Shortcut(label: "Win+D", modifiers: ["win"], key: "d")
        default:
            return nil
        }
    }

    public static func modifiers(forPlatform platform: String) -> [(label: String, wire: String)] {
        if isMacPlatform(platform) {
            return [
                ("Cmd", "win"),
                ("Ctrl", "ctrl"),
                ("Opt", "alt"),
                ("Shift", "shift"),
            ]
        }
        return modifiers
    }

    public struct Shortcut: Identifiable, Sendable {
        public let id: String
        public let label: String
        public let modifiers: [String]
        public let key: String

        public init(label: String, modifiers: [String], key: String) {
            self.id = label
            self.label = label
            self.modifiers = modifiers
            self.key = key
        }
    }

    public static let shortcuts: [Shortcut] = [
        Shortcut(label: "Ctrl+C", modifiers: ["ctrl"], key: "c"),
        Shortcut(label: "Ctrl+V", modifiers: ["ctrl"], key: "v"),
        Shortcut(label: "Ctrl+X", modifiers: ["ctrl"], key: "x"),
        Shortcut(label: "Ctrl+Z", modifiers: ["ctrl"], key: "z"),
        Shortcut(label: "Ctrl+A", modifiers: ["ctrl"], key: "a"),
        Shortcut(label: "Alt+Tab", modifiers: ["alt"], key: "tab"),
        Shortcut(label: "Win", modifiers: [], key: "win"),
        Shortcut(label: "Esc", modifiers: [], key: "escape"),
        Shortcut(label: "Enter", modifiers: [], key: "enter"),
        Shortcut(label: "Tab", modifiers: [], key: "tab"),
    ]

    public static let macShortcuts: [Shortcut] = [
        Shortcut(label: "Cmd+C", modifiers: ["win"], key: "c"),
        Shortcut(label: "Cmd+V", modifiers: ["win"], key: "v"),
        Shortcut(label: "Cmd+X", modifiers: ["win"], key: "x"),
        Shortcut(label: "Cmd+Z", modifiers: ["win"], key: "z"),
        Shortcut(label: "Cmd+A", modifiers: ["win"], key: "a"),
        Shortcut(label: "Cmd+Space", modifiers: ["win"], key: "space"),
        Shortcut(label: "Cmd+Tab", modifiers: ["win"], key: "tab"),
        Shortcut(label: "Esc", modifiers: [], key: "escape"),
        Shortcut(label: "Enter", modifiers: [], key: "enter"),
        Shortcut(label: "Tab", modifiers: [], key: "tab"),
    ]

    public static func shortcuts(forPlatform platform: String) -> [Shortcut] {
        isMacPlatform(platform) ? macShortcuts : shortcuts
    }

    /// Session quick strip for the target host OS. The agent maps "win" to
    /// Command and "alt" to Option on macOS, so Windows combos (Ctrl+C,
    /// Alt+Tab, Ctrl+Alt+Del) do nothing there. Unknown platforms use Windows.
    public static func quickStrip(forPlatform platform: String) -> [Shortcut] {
        let esc = Shortcut(label: "Esc", modifiers: [], key: "escape")
        let tab = Shortcut(label: "Tab", modifiers: [], key: "tab")
        if isMacPlatform(platform) {
            return [
                esc, tab,
                Shortcut(label: "Cmd+C", modifiers: ["win"], key: "c"),
                Shortcut(label: "Cmd+V", modifiers: ["win"], key: "v"),
                Shortcut(label: "Cmd+Tab", modifiers: ["win"], key: "tab"),
                Shortcut(label: "Cmd+Space", modifiers: ["win"], key: "space"),
                Shortcut(label: "Cmd+Opt+Esc", modifiers: ["win", "alt"], key: "escape"),
            ]
        }
        let common = [
            esc, tab,
            Shortcut(label: "Ctrl+C", modifiers: ["ctrl"], key: "c"),
            Shortcut(label: "Ctrl+V", modifiers: ["ctrl"], key: "v"),
            Shortcut(label: "Alt+Tab", modifiers: ["alt"], key: "tab"),
        ]
        if isLinuxPlatform(platform) {
            return common + [Shortcut(label: "Super", modifiers: [], key: "win")]
        }
        return common + [
            Shortcut(label: "Win", modifiers: [], key: "win"),
            Shortcut(label: "Ctrl+Alt+Del", modifiers: ["ctrl", "alt"], key: "delete"),
        ]
    }

    public static let specialKeys: [(label: String, wire: String)] = [
        ("Esc", "escape"),
        ("Tab", "tab"),
        ("Space", "space"),
        ("Enter", "enter"),
        ("Backspace", "backspace"),
        ("Delete", "delete"),
        ("←", "left"),
        ("↑", "up"),
        ("↓", "down"),
        ("→", "right"),
        ("Home", "home"),
        ("End", "end"),
        ("PgUp", "pageup"),
        ("PgDn", "pagedown"),
    ]
}

public enum TextInputHelper {
    public enum Action: Equatable, Sendable {
        case text(String)
        case enter
    }

    /// Normalizes CRLF/CR to LF and splits committed text into alternating text chunks and Enter key actions.
    public static func splitCommitEvents(_ raw: String) -> [Action] {
        guard !raw.isEmpty else { return [] }
        let normalized = raw
            .replacingOccurrences(of: "\r\n", with: "\n")
            .replacingOccurrences(of: "\r", with: "\n")
        let parts = normalized.split(separator: "\n", omittingEmptySubsequences: false)
        var actions: [Action] = []
        for (idx, part) in parts.enumerated() {
            if !part.isEmpty {
                actions.append(.text(String(part)))
            }
            if idx + 1 < parts.count {
                actions.append(.enter)
            }
        }
        return actions
    }
}
