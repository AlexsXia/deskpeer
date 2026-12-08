package top.syngnat.deskpeer.core.session

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class FloatingDockMathTest {
    @Test fun clampsOffsetsWithinSafeAreaMargins() {
        val topLeft = FloatingDockMath.clampOffset(
            xPx = -100f,
            yPx = -50f,
            containerWidthPx = 2400f,
            containerHeightPx = 1080f,
            dockWidthPx = 120f,
            dockHeightPx = 220f,
            insetLeftPx = 80f,
            insetTopPx = 40f,
            insetRightPx = 30f,
            insetBottomPx = 50f,
            marginPx = 20f,
        )
        assertEquals(100f, topLeft.xPx, 0.01f)
        assertEquals(60f, topLeft.yPx, 0.01f)

        val bottomRight = FloatingDockMath.clampOffset(
            xPx = 5000f,
            yPx = 5000f,
            containerWidthPx = 2400f,
            containerHeightPx = 1080f,
            dockWidthPx = 120f,
            dockHeightPx = 220f,
            insetLeftPx = 80f,
            insetTopPx = 40f,
            insetRightPx = 30f,
            insetBottomPx = 50f,
            marginPx = 20f,
        )
        assertEquals(2230f, bottomRight.xPx, 0.01f)
        assertEquals(790f, bottomRight.yPx, 0.01f)
    }

    @Test fun snapsToNearestHorizontalEdgeAndPreservesYFraction() {
        val leftAnchor = FloatingDockMath.snapToEdge(
            xPx = 400f,
            yPx = 425f,
            containerWidthPx = 2400f,
            containerHeightPx = 1080f,
            dockWidthPx = 120f,
            dockHeightPx = 220f,
            insetLeftPx = 80f,
            insetTopPx = 40f,
            insetRightPx = 30f,
            insetBottomPx = 50f,
            marginPx = 20f,
        )
        assertFalse(leftAnchor.onRightEdge)
        assertEquals(0.5f, leftAnchor.yFraction, 0.01f)

        val rightAnchor = FloatingDockMath.snapToEdge(
            xPx = 1800f,
            yPx = 790f,
            containerWidthPx = 2400f,
            containerHeightPx = 1080f,
            dockWidthPx = 120f,
            dockHeightPx = 220f,
            insetLeftPx = 80f,
            insetTopPx = 40f,
            insetRightPx = 30f,
            insetBottomPx = 50f,
            marginPx = 20f,
        )
        assertTrue(rightAnchor.onRightEdge)
        assertEquals(1f, rightAnchor.yFraction, 0.01f)
    }

    @Test fun reclampsAnchorWhenViewportShrinksOnRotation() {
        val portraitOffset = FloatingDockMath.anchorToOffset(
            anchor = DockAnchor(onRightEdge = true, yFraction = 0.8f),
            containerWidthPx = 1080f,
            containerHeightPx = 2000f,
            dockWidthPx = 120f,
            dockHeightPx = 220f,
            insetLeftPx = 0f,
            insetTopPx = 60f,
            insetRightPx = 0f,
            insetBottomPx = 80f,
            marginPx = 24f,
        )
        assertEquals(936f, portraitOffset.xPx, 0.01f)
        val expectedY = 84f + 0.8f * (1676f - 84f)
        assertEquals(expectedY, portraitOffset.yPx, 0.01f)
    }

    @Test fun showsEdgeMouseHoldBarOnlyInLandscapeWithMousePermissionAndNoKeyboard() {
        assertTrue(
            FloatingDockMath.shouldShowEdgeMouseHoldBar(
                isLandscape = true,
                canControlMouse = true,
                keyboardOpen = false,
                showEdgeMouseButtons = true,
                portraitSplitDeckVisible = false,
                stageWidthPx = 2400,
                stageHeightPx = 1080,
            ),
        )
        assertFalse(
            FloatingDockMath.shouldShowEdgeMouseHoldBar(
                isLandscape = false,
                canControlMouse = true,
                keyboardOpen = false,
                showEdgeMouseButtons = true,
                portraitSplitDeckVisible = false,
                stageWidthPx = 1080,
                stageHeightPx = 2400,
            ),
        )
        assertFalse(
            FloatingDockMath.shouldShowEdgeMouseHoldBar(
                isLandscape = true,
                canControlMouse = false,
                keyboardOpen = false,
                showEdgeMouseButtons = true,
                portraitSplitDeckVisible = false,
                stageWidthPx = 2400,
                stageHeightPx = 1080,
            ),
        )
        assertFalse(
            FloatingDockMath.shouldShowEdgeMouseHoldBar(
                isLandscape = true,
                canControlMouse = true,
                keyboardOpen = true,
                showEdgeMouseButtons = true,
                portraitSplitDeckVisible = false,
                stageWidthPx = 2400,
                stageHeightPx = 1080,
            ),
        )
        assertFalse(
            FloatingDockMath.shouldShowEdgeMouseHoldBar(
                isLandscape = true,
                canControlMouse = true,
                keyboardOpen = false,
                showEdgeMouseButtons = true,
                portraitSplitDeckVisible = false,
                stageWidthPx = 2400,
                stageHeightPx = 1080,
                isVirtualMouse = true,
            ),
        )
        assertTrue(FloatingDockMath.edgeMouseHoldOnLeftEdge(dockOnRight = true))
        assertFalse(FloatingDockMath.edgeMouseHoldOnLeftEdge(dockOnRight = false))
    }
}
