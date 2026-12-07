package top.syngnat.deskpeer.host.rootless

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import top.syngnat.deskpeer.core.model.InputEvent
import top.syngnat.deskpeer.core.model.Wire

class MouseGestureTranslatorTest {
    @Test fun translatesShortClickToTapAndHeldClickToLongPress() {
        var now = 1_000L
        val translator = MouseGestureTranslator(nowMsProvider = { now })

        val down = translator.onMouseEvent(InputEvent(type = "mouse", action = "down", button = "left", x = 0.5, y = 0.5), 1080, 2400)
        assertTrue(down.isEmpty())
        now += 120L
        val up = translator.onMouseEvent(InputEvent(type = "mouse", action = "up", button = "left", x = 0.5, y = 0.5), 1080, 2400)
        assertEquals(1, up.size)
        val tap = up.first() as TranslatedGesture.Tap
        assertEquals(539.5f, tap.x, 1.0f)
        assertEquals(1199.5f, tap.y, 1.0f)

        translator.onMouseEvent(InputEvent(type = "mouse", action = "down", button = "left", x = 0.25, y = 0.75), 1080, 2400)
        now += 600L
        val longUp = translator.onMouseEvent(InputEvent(type = "mouse", action = "up", button = "left", x = 0.25, y = 0.75), 1080, 2400)
        assertEquals(1, longUp.size)
        assertTrue(longUp.first() is TranslatedGesture.LongPress)
    }

    @Test fun translatesDragSequenceAndWheelSwipesAndRightClickBackToggle() {
        var rightClickBack = true
        val translator = MouseGestureTranslator(rightClickBackProvider = { rightClickBack })

        // Right-click maps to nav_back when enabled
        val back = translator.onMouseEvent(InputEvent(type = "mouse", action = "down", button = "right", x = 0.5, y = 0.5), 1080, 2400)
        assertEquals(listOf(TranslatedGesture.SystemAction(Wire.SYSTEM_ACTION_NAV_BACK)), back)

        rightClickBack = false
        assertTrue(translator.onMouseEvent(InputEvent(type = "mouse", action = "down", button = "right", x = 0.5, y = 0.5), 1080, 2400).isEmpty())

        // Drag start -> move -> end
        assertTrue(translator.onMouseEvent(InputEvent(type = "mouse", action = "down", button = "left", x = 0.2, y = 0.2), 1000, 2000).isEmpty())
        val dragStart = translator.onMouseEvent(InputEvent(type = "mouse", action = "move", x = 0.3, y = 0.25), 1000, 2000)
        assertEquals(2, dragStart.size)
        assertTrue(dragStart[0] is TranslatedGesture.DragStart)
        assertTrue(dragStart[1] is TranslatedGesture.DragMove)

        val dragMove = translator.onMouseEvent(InputEvent(type = "mouse", action = "move", x = 0.5, y = 0.4), 1000, 2000)
        assertEquals(1, dragMove.size)
        assertTrue(dragMove[0] is TranslatedGesture.DragMove)

        val dragEnd = translator.onMouseEvent(InputEvent(type = "mouse", action = "up", button = "left", x = 0.6, y = 0.5), 1000, 2000)
        assertEquals(1, dragEnd.size)
        assertTrue(dragEnd[0] is TranslatedGesture.DragEnd)

        // Wheel scroll up (delta > 0) produces downward swipe to scroll content up
        val wheelUp = translator.onMouseEvent(InputEvent(type = "mouse", action = "wheel", x = 0.5, y = 0.5, delta = 1), 1080, 2400)
        assertEquals(1, wheelUp.size)
        val swipeUp = wheelUp.first() as TranslatedGesture.Swipe
        assertTrue(swipeUp.endY > swipeUp.startY)

        // Wheel scroll down (delta < 0) produces upward swipe
        val wheelDown = translator.onMouseEvent(InputEvent(type = "mouse", action = "wheel", x = 0.5, y = 0.5, delta = -1), 1080, 2400)
        val swipeDown = wheelDown.first() as TranslatedGesture.Swipe
        assertTrue(swipeDown.endY < swipeDown.startY)
    }
}
