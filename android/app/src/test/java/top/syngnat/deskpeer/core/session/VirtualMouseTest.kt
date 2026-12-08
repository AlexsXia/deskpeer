package top.syngnat.deskpeer.core.session

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class VirtualMouseTest {
    @Test
    fun pointerModeDefaultsToDirectTouchAndToggles() {
        assertEquals(PointerControlMode.DIRECT_TOUCH, PointerControlMode.DEFAULT)
        assertFalse(PointerControlMode.DEFAULT.isVirtualMouse)
        val mouse = PointerControlMode.DIRECT_TOUCH.toggled()
        assertEquals(PointerControlMode.VIRTUAL_MOUSE, mouse)
        assertTrue(mouse.isVirtualMouse)
        assertEquals(PointerControlMode.DIRECT_TOUCH, mouse.toggled())
    }

    @Test
    fun clampPadOffsetRespectsSafeInsetsAndViewportEdges() {
        val clampedLow = VirtualMouseMath.clampPadOffset(
            xPx = -100f,
            yPx = -50f,
            containerWidthPx = 1080f,
            containerHeightPx = 2400f,
            padWidthPx = 220f,
            padHeightPx = 136f,
            insetLeftPx = 20f,
            insetTopPx = 40f,
            insetRightPx = 20f,
            insetBottomPx = 60f,
            marginPx = 12f,
        )
        assertEquals(32f, clampedLow.xPx, 0.01f)
        assertEquals(52f, clampedLow.yPx, 0.01f)

        val clampedHigh = VirtualMouseMath.clampPadOffset(
            xPx = 5000f,
            yPx = 5000f,
            containerWidthPx = 1080f,
            containerHeightPx = 2400f,
            padWidthPx = 220f,
            padHeightPx = 136f,
            insetLeftPx = 20f,
            insetTopPx = 40f,
            insetRightPx = 20f,
            insetBottomPx = 60f,
            marginPx = 12f,
        )
        assertEquals(1080f - 20f - 12f - 220f, clampedHigh.xPx, 0.01f)
        assertEquals(2400f - 60f - 12f - 136f, clampedHigh.yPx, 0.01f)
    }

    @Test
    fun cursorScreenPositionProjectsNormalizedCoordsWithZoomAndPan() {
        assertNull(
            VirtualMouseMath.cursorScreenPosition(
                normalizedX = 0.5f,
                normalizedY = 0.5f,
                viewWidthPx = 0f,
                viewHeightPx = 800f,
                remoteWidth = 1920,
                remoteHeight = 1080,
                zoomScale = 1f,
                panXPx = 0f,
                panYPx = 0f,
            ),
        )

        val center = VirtualMouseMath.cursorScreenPosition(
            normalizedX = 0.5f,
            normalizedY = 0.5f,
            viewWidthPx = 1000f,
            viewHeightPx = 500f,
            remoteWidth = 1920,
            remoteHeight = 1080,
            zoomScale = 2f,
            panXPx = 40f,
            panYPx = -20f,
        )
        assertNotNull(center)
        assertEquals(540f, center!!.xPx, 0.5f)
        assertEquals(230f, center.yPx, 0.5f)
    }

    @Test
    fun padTrackpadNormalizedDeltaScalesSmoothlyAndGuardsZeroSize() {
        val zero = VirtualMouseMath.padTrackpadNormalizedDelta(10f, 10f, 0f, 82f, 1f)
        assertEquals(0.0, zero.dx, 0.0001)
        assertEquals(0.0, zero.dy, 0.0001)

        val d1 = VirtualMouseMath.padTrackpadNormalizedDelta(200f, 82f, 200f, 82f, 1f)
        assertEquals(1.0 / 1.15, d1.dx, 0.001)
        assertEquals(1.0 / 1.35, d1.dy, 0.001)

        val d2 = VirtualMouseMath.padTrackpadNormalizedDelta(100f, -41f, 200f, 82f, 2f)
        assertEquals(d1.dx, d2.dx, 0.001)
        assertEquals(-d1.dy, d2.dy, 0.001)
    }
}
