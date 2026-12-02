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

    public static let modifiers: [(label: String, wire: String)] = [
        ("Ctrl", "ctrl"),
        ("Alt", "alt"),
        ("Shift", "shift"),
        ("Win", "win"),
    ]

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
