package top.syngnat.deskpeer.core.session

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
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
    fun leavesUnknownErrorsForFallbackMessage() {
        assertNull(remoteErrorStringRes("unknown_error"))
        assertNull(remoteErrorStringRes(null))
    }
}
