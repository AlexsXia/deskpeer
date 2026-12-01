package top.syngnat.deskpeer.core.session

import top.syngnat.deskpeer.R

internal fun remoteErrorStringRes(code: String?): Int? = when (code) {
    "screen_permission_required" -> R.string.session_error_screen_permission
    "accessibility_permission_required" -> R.string.session_error_accessibility_permission
    "screen_capture_failed" -> R.string.session_error_screen_capture_failed
    "input_failed" -> R.string.session_error_input_failed
    "input_privilege_required" -> R.string.session_error_input_privilege
    "audio_capture_failed" -> R.string.session_error_audio_capture_failed
    "file_transfer_failed" -> R.string.session_error_file_transfer_failed
    else -> null
}
