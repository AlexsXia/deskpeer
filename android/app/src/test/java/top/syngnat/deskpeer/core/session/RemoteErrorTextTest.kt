package top.syngnat.deskpeer.core.session

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import top.syngnat.deskpeer.R

class RemoteErrorTextTest {
    @Test
    fun mapsPermissionErrorsToLocalizedResources() {
        assertEquals(
            R.string.session_error_screen_permission,
            remoteErrorStringRes("screen_permission_required"),
        )
        assertEquals(
            R.string.session_error_accessibility_permission,
            remoteErrorStringRes("accessibility_permission_required"),
        )
        assertEquals(
            R.string.session_error_input_privilege,
            remoteErrorStringRes("input_privilege_required"),
        )
        assertEquals(
            R.string.session_error_input_secure_desktop,
            remoteErrorStringRes(ERROR_CODE_INPUT_SECURE_DESKTOP),
        )
        assertEquals(
            R.string.session_error_input_secure_desktop,
            remoteErrorStringRes(
                "input_privilege_required",
                message = "Remote PC is on the Windows lock screen or UAC prompt. Enable DeskPeer System Service in Settings.",
            ),
        )
    }

    @Test
    fun ctrlAltDeleteRefusalShowsSystemServiceHint() {
        assertEquals(
            R.string.session_error_sas_requires_service,
            remoteErrorStringRes(ERROR_CODE_INPUT_SAS_SERVICE),
        )
        assertEquals(
            R.string.session_error_sas_requires_service,
            remoteErrorStringRes("input_privilege_required", msSinceSasRequest = 400),
        )
        assertEquals(
            R.string.session_error_input_privilege,
            remoteErrorStringRes("input_privilege_required", msSinceSasRequest = SAS_ERROR_ATTRIBUTION_WINDOW_MS + 1),
        )
        assertEquals(
            R.string.session_error_input_privilege,
            remoteErrorStringRes("input_privilege_required", msSinceSasRequest = null),
        )
        assertTrue(isSecureAttentionShortcut(listOf("ctrl", "alt"), "delete"))
        assertFalse(isSecureAttentionShortcut(listOf("win", "alt"), "escape"))
        assertFalse(isSecureAttentionShortcut(listOf("ctrl"), "delete"))
    }

    @Test
    fun transientDesktopUnavailableIsNonFatalAndMapsToLocalizedString() {
        val transientMsg = "Remote desktop is temporarily unavailable (UAC or lock screen). Waiting to resume..."
        assertFalse(isFatalRemoteError(ERROR_CODE_DESKTOP_UNAVAILABLE, transientMsg))
        assertTrue(isTransientDesktopUnavailableError(ERROR_CODE_DESKTOP_UNAVAILABLE, transientMsg))
        assertEquals(
            R.string.session_error_desktop_unavailable,
            remoteErrorStringRes(ERROR_CODE_DESKTOP_UNAVAILABLE, message = transientMsg),
        )

        // Backward compatibility: v0.0.55 agents emitted the transient warning under "video_failed".
        assertFalse(isFatalRemoteError("video_failed", transientMsg))
        assertTrue(isTransientDesktopUnavailableError("video_failed", transientMsg))
        assertEquals(
            R.string.session_error_desktop_unavailable,
            remoteErrorStringRes("video_failed", message = transientMsg),
        )

        // Genuine fatal video errors still terminate the session.
        assertTrue(isFatalRemoteError("video_failed", "RTP screen video failed: encoder crashed"))
        assertTrue(isFatalRemoteError("screen_capture_failed", "capture failed"))
        assertTrue(isFatalRemoteError("screen_permission_required", "permission denied"))
        assertFalse(isFatalRemoteError(ERROR_CODE_INPUT_SAS_SERVICE, "Ctrl+Alt+Del requires service"))
    }

    @Test
    fun leavesUnknownErrorsForFallbackMessage() {
        assertNull(remoteErrorStringRes("unknown_error"))
        assertNull(remoteErrorStringRes(null))
    }
}
