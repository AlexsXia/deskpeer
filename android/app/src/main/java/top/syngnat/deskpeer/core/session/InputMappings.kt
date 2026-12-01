package top.syngnat.deskpeer.core.session

object InputMappings {
    val keyboardCapabilities = listOf("screen", "input")

    val modifiers: Map<String, String> = linkedMapOf(
        "Ctrl" to "ctrl",
        "Alt" to "alt",
        "Shift" to "shift",
        "Win" to "win",
    )

    data class Shortcut(val label: String, val modifiers: List<String>, val key: String)

    val shortcuts: List<Shortcut> = listOf(
        Shortcut("Ctrl+C", listOf("ctrl"), "c"),
        Shortcut("Ctrl+V", listOf("ctrl"), "v"),
        Shortcut("Ctrl+X", listOf("ctrl"), "x"),
        Shortcut("Ctrl+Z", listOf("ctrl"), "z"),
        Shortcut("Ctrl+A", listOf("ctrl"), "a"),
        Shortcut("Alt+Tab", listOf("alt"), "tab"),
        Shortcut("Win", emptyList(), "win"),
        Shortcut("Esc", emptyList(), "escape"),
        Shortcut("Enter", emptyList(), "enter"),
        Shortcut("Tab", emptyList(), "tab"),
    )

    val specialKeys: List<Pair<String, String>> = listOf(
        "Esc" to "escape",
        "Tab" to "tab",
        "Space" to "space",
        "Enter" to "enter",
        "Backspace" to "backspace",
        "Delete" to "delete",
        "←" to "left",
        "↑" to "up",
        "↓" to "down",
        "→" to "right",
        "Home" to "home",
        "End" to "end",
        "PgUp" to "pageup",
        "PgDn" to "pagedown",
    )
}
