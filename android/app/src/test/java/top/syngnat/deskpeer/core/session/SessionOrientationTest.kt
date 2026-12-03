package top.syngnat.deskpeer.core.session

import android.content.pm.ActivityInfo
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class SessionOrientationTest {
    @Test
    fun defaultsToPortrait() {
        assertEquals(SessionOrientation.PORTRAIT, SessionOrientation.DEFAULT)
        assertFalse(SessionOrientation.DEFAULT.isLandscape)
        assertEquals(
            ActivityInfo.SCREEN_ORIENTATION_PORTRAIT,
            SessionOrientation.DEFAULT.toAndroidRequestedOrientation(),
        )
    }

    @Test
    fun togglesBetweenPortraitAndSensorLandscape() {
        val landscape = SessionOrientation.PORTRAIT.toggled()
        assertEquals(SessionOrientation.LANDSCAPE, landscape)
        assertTrue(landscape.isLandscape)
        assertEquals(
            ActivityInfo.SCREEN_ORIENTATION_SENSOR_LANDSCAPE,
            landscape.toAndroidRequestedOrientation(),
        )

        val backToPortrait = landscape.toggled()
        assertEquals(SessionOrientation.PORTRAIT, backToPortrait)
        assertFalse(backToPortrait.isLandscape)
        assertEquals(
            ActivityInfo.SCREEN_ORIENTATION_PORTRAIT,
            backToPortrait.toAndroidRequestedOrientation(),
        )
    }
}
