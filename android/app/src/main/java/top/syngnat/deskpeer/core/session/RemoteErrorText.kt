package top.syngnat.deskpeer.core.session

import top.syngnat.deskpeer.R

/** Dedicated agent error code for a refused Ctrl+Alt+Del (Secure Attention Sequence). */
internal const val ERROR_CODE_INPUT_SAS_SERVICE = "input_sas_service_required"

/**
 * Window after a Ctrl+Alt+Del request in which a generic `input_privilege_required`
 * error is attributed to the SAS refusal (agents that predate the dedicated code
 * report it as a secure-desktop privilege error).
 */
internal const val SAS_ERROR_ATTRIBUTION_WINDOW_MS = 3_000L

internal fun remoteErrorStringRes(code: String?, msSinceSasRequest: Long? = null): Int? = when (code) {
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

/** True when a shortcut is the Windows Secure Attention Sequence (Ctrl+Alt+Del). */
internal fun isSecureAttentionShortcut(modifiers: List<String>, key: String): Boolean {
    val mods = modifiers.map { it.trim().lowercase() }.toSet()
    val hasCtrl = "ctrl" in mods || "control" in mods
    return hasCtrl && "alt" in mods && key.trim().lowercase() == "delete"
}
