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
    fun leavesUnknownErrorsForFallbackMessage() {
        assertNull(remoteErrorStringRes("unknown_error"))
        assertNull(remoteErrorStringRes(null))
    }
}
