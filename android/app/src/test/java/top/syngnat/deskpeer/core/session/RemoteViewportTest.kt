package top.syngnat.deskpeer.core.session

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Test

class RemoteViewportTest {
    @Test fun centersLetterboxedVideo() {
        val rect = RemoteViewport.fitRect(1000f, 500f, 1920, 1080)
        assertEquals(55.55f, rect.left, 0.1f)
        assertEquals(0f, rect.top, 0.1f)
        assertEquals(888.88f, rect.width, 0.1f)
        assertEquals(500f, rect.height, 0.1f)
    }

    @Test fun mapsCenterToNormalizedCenter() {
        val point = RemoteViewport.mapLocalToRemote(500f, 250f, 1000f, 500f, 1920, 1080)
        assertNotNull(point)
        assertEquals(0.5, point!!.x, 0.001)
        assertEquals(0.5, point.y, 0.001)
    }

    @Test fun rejectsTapsOutsideVideo() {
        assertNull(RemoteViewport.mapLocalToRemote(5f, 10f, 1000f, 500f, 1920, 1080))
    }

    @Test fun clampsTinyEdgeOvershoot() {
        val point = RemoteViewport.mapLocalToRemote(55f, 0f, 1000f, 500f, 1920, 1080)
        assertNotNull(point)
        assertEquals(0.0, point!!.x, 0.001)
        assertEquals(0.0, point.y, 0.001)
    }
}
