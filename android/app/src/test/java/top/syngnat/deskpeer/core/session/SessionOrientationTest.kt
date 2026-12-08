package top.syngnat.deskpeer.core.session

import android.content.pm.ActivityInfo
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class SessionOrientationTest {
    @Test
    fun defaultsToAutoSensorRotation() {
        assertEquals(SessionOrientation.AUTO, SessionOrientation.DEFAULT)
        assertTrue(SessionOrientation.DEFAULT.isAuto)
        assertFalse(SessionOrientation.DEFAULT.isLandscape)
        assertEquals(
            ActivityInfo.SCREEN_ORIENTATION_SENSOR,
            SessionOrientation.DEFAULT.toAndroidRequestedOrientation(),
        )
        assertFalse(SessionOrientation.AUTO.isEffectivelyLandscape(viewportIsLandscape = false))
        assertTrue(SessionOrientation.AUTO.isEffectivelyLandscape(viewportIsLandscape = true))
    }

    @Test
    fun togglesFromAutoAndBetweenPortraitAndSensorLandscape() {
        assertEquals(SessionOrientation.LANDSCAPE, SessionOrientation.AUTO.toggled(currentlyLandscape = false))
        assertEquals(SessionOrientation.PORTRAIT, SessionOrientation.AUTO.toggled(currentlyLandscape = true))

        val landscape = SessionOrientation.PORTRAIT.toggled()
        assertEquals(SessionOrientation.LANDSCAPE, landscape)
        assertTrue(landscape.isLandscape)
        assertTrue(landscape.isEffectivelyLandscape(viewportIsLandscape = false))
        assertEquals(
            ActivityInfo.SCREEN_ORIENTATION_SENSOR_LANDSCAPE,
            landscape.toAndroidRequestedOrientation(),
        )

        val backToPortrait = landscape.toggled()
        assertEquals(SessionOrientation.PORTRAIT, backToPortrait)
        assertFalse(backToPortrait.isLandscape)
        assertFalse(backToPortrait.isEffectivelyLandscape(viewportIsLandscape = true))
        assertEquals(
            ActivityInfo.SCREEN_ORIENTATION_PORTRAIT,
            backToPortrait.toAndroidRequestedOrientation(),
        )

        assertEquals(SessionOrientation.AUTO, backToPortrait.withAutoRotate(enabled = true, currentlyLandscape = false))
        assertEquals(SessionOrientation.LANDSCAPE, SessionOrientation.AUTO.withAutoRotate(enabled = false, currentlyLandscape = true))
        assertEquals(SessionOrientation.PORTRAIT, SessionOrientation.AUTO.withAutoRotate(enabled = false, currentlyLandscape = false))
    }
}
