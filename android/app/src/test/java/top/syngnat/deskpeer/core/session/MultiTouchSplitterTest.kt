package top.syngnat.deskpeer.core.session

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class MultiTouchSplitterTest {
    @Test fun secondaryFingerReleaseEmitsUpAndPrunesSlotWithoutSticking() {
        val tracker = MultiTouchTracker()

        // Finger 1 down
        val f0 = tracker.onInitialDown(RawPointerSample(101L, pressed = true, previousPressed = false, x = 0.2, y = 0.3))
        assertEquals(1, f0.size)
        assertEquals("down", f0[0].action)
        assertEquals(listOf(0), f0[0].pointers.map { it.id })

        // Finger 2 down while Finger 1 stays down
        val (f1, done1) = tracker.onEvent(
            listOf(
                RawPointerSample(101L, pressed = true, previousPressed = true, x = 0.21, y = 0.31),
                RawPointerSample(202L, pressed = true, previousPressed = false, x = 0.7, y = 0.8),
            ),
        )
        assertFalse(done1)
        assertEquals("down", f1[0].action)
        assertEquals(listOf(1), f1[0].pointers.map { it.id })
        assertEquals("move", f1[1].action)
        assertEquals(listOf(0, 1), f1[1].pointers.map { it.id })

        // Finger 2 lifts while Finger 1 remains down -> MUST emit explicit "up" for slot 1!
        val (f2, done2) = tracker.onEvent(
            listOf(
                RawPointerSample(101L, pressed = true, previousPressed = true, x = 0.25, y = 0.35),
                RawPointerSample(202L, pressed = false, previousPressed = true, x = 0.72, y = 0.82),
            ),
        )
        assertFalse(done2)
        assertEquals("up", f2[0].action)
        assertEquals(listOf(1), f2[0].pointers.map { it.id })
        assertEquals("move", f2[1].action)
        assertEquals(listOf(0), f2[1].pointers.map { it.id })

        // Finger 3 touches down -> must reuse pruned slot 1
        val (f3, done3) = tracker.onEvent(
            listOf(
                RawPointerSample(101L, pressed = true, previousPressed = true, x = 0.26, y = 0.36),
                RawPointerSample(303L, pressed = true, previousPressed = false, x = 0.5, y = 0.5),
            ),
        )
        assertFalse(done3)
        assertEquals("down", f3[0].action)
        assertEquals(listOf(1), f3[0].pointers.map { it.id })

        // Both fingers lift -> emits "up" for slots 0 and 1 and marks gesture finished
        val (f4, done4) = tracker.onEvent(
            listOf(
                RawPointerSample(101L, pressed = false, previousPressed = true, x = 0.26, y = 0.36),
                RawPointerSample(303L, pressed = false, previousPressed = true, x = 0.5, y = 0.5),
            ),
        )
        assertTrue(done4)
        assertEquals(1, f4.size)
        assertEquals("up", f4[0].action)
        assertEquals(listOf(0, 1), f4[0].pointers.map { it.id })
    }
}
