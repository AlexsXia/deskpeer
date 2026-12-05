package top.syngnat.deskpeer.core.session

import top.syngnat.deskpeer.R

/** Dedicated agent error code for a refused Ctrl+Alt+Del (Secure Attention Sequence). */
internal const val ERROR_CODE_INPUT_SAS_SERVICE = "input_sas_service_required"

/** Non-fatal agent error code for a transient desktop switch (UAC, lock screen, SAS). */
internal const val ERROR_CODE_DESKTOP_UNAVAILABLE = "desktop_unavailable"

/**
 * Window after a Ctrl+Alt+Del request in which a generic `input_privilege_required`
 * error is attributed to the SAS refusal (agents that predate the dedicated code
 * report it as a secure-desktop privilege error).
 */
internal const val SAS_ERROR_ATTRIBUTION_WINDOW_MS = 3_000L

private val BASE_FATAL_REMOTE_ERROR_CODES = setOf(
    "video_failed",
    "screen_permission_required",
    "screen_capture_failed",
)

internal fun isTransientDesktopUnavailableMessage(message: String?): Boolean {
    val lower = message?.trim()?.lowercase().orEmpty()
    if (lower.isEmpty()) return false
    return "temporarily unavailable" in lower || "waiting to resume" in lower
}

internal fun isTransientDesktopUnavailableError(code: String?, message: String?): Boolean {
    if (code == ERROR_CODE_DESKTOP_UNAVAILABLE) return true
    return code == "video_failed" && isTransientDesktopUnavailableMessage(message)
}

internal fun isFatalRemoteError(code: String?, message: String?): Boolean {
    if (isTransientDesktopUnavailableError(code, message)) return false
    return code in BASE_FATAL_REMOTE_ERROR_CODES
}

internal fun remoteErrorStringRes(
    code: String?,
    msSinceSasRequest: Long? = null,
    message: String? = null,
): Int? {
    if (isTransientDesktopUnavailableError(code, message)) {
        return R.string.session_error_desktop_unavailable
    }
    return when (code) {
        ERROR_CODE_INPUT_SAS_SERVICE -> R.string.session_error_sas_requires_service
        "screen_permission_required" -> R.string.session_error_screen_permission
        "accessibility_permission_required" -> R.string.session_error_accessibility_permission
        "screen_capture_failed" -> R.string.session_error_screen_capture_failed
        "input_failed" -> R.string.session_error_input_failed
        "input_privilege_required" ->
            if (msSinceSasRequest != null && msSinceSasRequest in 0..SAS_ERROR_ATTRIBUTION_WINDOW_MS) {
                R.string.session_error_sas_requires_service
            } else {
                R.string.session_error_input_privilege
            }
        "audio_capture_failed" -> R.string.session_error_audio_capture_failed
        "file_transfer_failed" -> R.string.session_error_file_transfer_failed
        else -> null
    }
}

/** True when a shortcut is the Windows Secure Attention Sequence (Ctrl+Alt+Del). */
internal fun isSecureAttentionShortcut(modifiers: List<String>, key: String): Boolean {
    val mods = modifiers.map { it.trim().lowercase() }.toSet()
    val hasCtrl = "ctrl" in mods || "control" in mods
    return hasCtrl && "alt" in mods && key.trim().lowercase() == "delete"
}
