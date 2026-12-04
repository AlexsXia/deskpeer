package top.syngnat.deskpeer.core.session

object InputMappings {
    val keyboardCapabilities = listOf("screen", "input")

    const val SYSTEM_ACTION_SHOW_ALL_WINDOWS = "show_all_windows"
    const val SYSTEM_ACTION_SHOW_DESKTOP = "show_desktop"

    enum class SystemActionDispatch {
        CONTROL_CHANNEL,
        KEYBOARD_FALLBACK,
    }

    val modifiers: Map<String, String> = linkedMapOf(
        "Ctrl" to "ctrl",
        "Alt" to "alt",
        "Shift" to "shift",
        "Win" to "win",
    )

    data class Shortcut(val label: String, val modifiers: List<String>, val key: String)

    fun isMacPlatform(platform: String): Boolean {
        val normalized = platform.trim().lowercase()
        return normalized == "darwin" || normalized == "macos"
    }

    fun isLinuxPlatform(platform: String): Boolean =
        platform.trim().lowercase() == "linux"

    fun resolveSystemActionDispatch(
        supportedActions: Set<String>,
        controlReady: Boolean,
        action: String,
    ): SystemActionDispatch {
        val normalized = action.trim().lowercase()
        return if (controlReady && normalized in supportedActions) {
            SystemActionDispatch.CONTROL_CHANNEL
        } else {
            SystemActionDispatch.KEYBOARD_FALLBACK
        }
    }

    fun systemActionFallbackShortcut(platform: String, action: String): Shortcut? =
        when (action.trim().lowercase()) {
            SYSTEM_ACTION_SHOW_ALL_WINDOWS -> when {
                isMacPlatform(platform) -> Shortcut("Ctrl+↑", listOf("ctrl"), "up")
                isLinuxPlatform(platform) -> Shortcut("Super", emptyList(), "win")
                else -> Shortcut("Win+Tab", listOf("win"), "tab")
            }
            SYSTEM_ACTION_SHOW_DESKTOP -> when {
                isMacPlatform(platform) -> Shortcut("F11", emptyList(), "f11")
                isLinuxPlatform(platform) -> Shortcut("Super+D", listOf("win"), "d")
                else -> Shortcut("Win+D", listOf("win"), "d")
            }
            else -> null
        }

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
