package top.syngnat.deskpeer.host.privileged

import android.view.KeyEvent
import android.view.MotionEvent
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import top.syngnat.deskpeer.host.privileged.server.PrivilegedInputMapping

class PrivilegedInputMappingTest {
    @Test
    fun pointerStateMachineHandlesTwoFingerPinchAndCancel() {
        val sm = PrivilegedInputMapping.PointerStateMachine()

        // Finger 0 down -> ACTION_DOWN
        val d0 = sm.applyTouch("down", listOf(PrivilegedInputMapping.TouchSample(0, 100f, 200f, 0.8f)), nowMs = 1000L)
        assertEquals(1, d0.size)
        assertEquals(MotionEvent.ACTION_DOWN, d0[0].action)
        assertEquals(1, d0[0].pointerCount)
        assertEquals(1000L, d0[0].downTimeMs)

        // Finger 1 down -> ACTION_POINTER_DOWN with index 1
        val d1 = sm.applyTouch("down", listOf(PrivilegedInputMapping.TouchSample(1, 300f, 400f, 0.9f)), nowMs = 1016L)
        assertEquals(1, d1.size)
        assertEquals(
            MotionEvent.ACTION_POINTER_DOWN or (1 shl MotionEvent.ACTION_POINTER_INDEX_SHIFT),
            d1[0].action,
        )
        assertEquals(2, d1[0].pointerCount)
        assertEquals(1000L, d1[0].downTimeMs)

        // Both fingers move -> ACTION_MOVE with both pointers
        val mv = sm.applyTouch(
            "move",
            listOf(
                PrivilegedInputMapping.TouchSample(0, 120f, 220f, 0.8f),
                PrivilegedInputMapping.TouchSample(1, 280f, 380f, 0.9f),
            ),
            nowMs = 1032L,
        )
        assertEquals(1, mv.size)
        assertEquals(MotionEvent.ACTION_MOVE, mv[0].action)
        assertEquals(2, mv[0].pointerCount)
        assertEquals(120f, mv[0].xs[0], 0.01f)
        assertEquals(280f, mv[0].xs[1], 0.01f)

        // Finger 0 lifts -> ACTION_POINTER_UP (index 0)
        val u0 = sm.applyTouch("up", listOf(PrivilegedInputMapping.TouchSample(0, 120f, 220f, 0f)), nowMs = 1048L)
        assertEquals(1, u0.size)
        assertEquals(
            MotionEvent.ACTION_POINTER_UP or (0 shl MotionEvent.ACTION_POINTER_INDEX_SHIFT),
            u0[0].action,
        )
        assertEquals(1, sm.activeCount)

        // Finger 1 lifts -> ACTION_UP
        val u1 = sm.applyTouch("up", listOf(PrivilegedInputMapping.TouchSample(1, 280f, 380f, 0f)), nowMs = 1064L)
        assertEquals(1, u1.size)
        assertEquals(MotionEvent.ACTION_UP, u1[0].action)
        assertEquals(0, sm.activeCount)

        // Cancel clears active fingers
        sm.applyTouch("down", listOf(PrivilegedInputMapping.TouchSample(3, 50f, 60f, 1f)), nowMs = 2000L)
        val cancel = sm.applyTouch("cancel", emptyList(), nowMs = 2020L)
        assertEquals(1, cancel.size)
        assertEquals(MotionEvent.ACTION_CANCEL, cancel[0].action)
        assertEquals(0, sm.activeCount)
    }

    @Test
    fun keyCodeAndModifierMappingCoversShortcutsNavigationAndPinDigits() {
        val mods = PrivilegedInputMapping.ModifierTracker()

        val ctrl = PrivilegedInputMapping.mapKeyName("ctrl")
        assertNotNull(ctrl)
        assertEquals(KeyEvent.KEYCODE_CTRL_LEFT, ctrl!!.keyCode)
        val metaDown = mods.update(ctrl.keyCode, isDown = true)
        assertTrue((metaDown and KeyEvent.META_CTRL_ON) != 0)

        val keyC = PrivilegedInputMapping.mapKeyName("c")
        assertEquals(KeyEvent.KEYCODE_C, keyC?.keyCode)
        assertEquals(KeyEvent.KEYCODE_V, PrivilegedInputMapping.mapKeyName("v")?.keyCode)
        assertEquals(KeyEvent.KEYCODE_A, PrivilegedInputMapping.mapKeyName("a")?.keyCode)
        assertEquals(KeyEvent.KEYCODE_X, PrivilegedInputMapping.mapKeyName("x")?.keyCode)
        assertEquals(KeyEvent.KEYCODE_Z, PrivilegedInputMapping.mapKeyName("z")?.keyCode)

        val metaUp = mods.update(ctrl.keyCode, isDown = false)
        assertEquals(0, metaUp)

        // Esc maps to Android BACK; navigation & lock-screen PIN digits work.
        assertEquals(KeyEvent.KEYCODE_BACK, PrivilegedInputMapping.mapKeyName("Escape")?.keyCode)
        assertEquals(KeyEvent.KEYCODE_BACK, PrivilegedInputMapping.mapKeyName("esc")?.keyCode)
        assertEquals(KeyEvent.KEYCODE_ENTER, PrivilegedInputMapping.mapKeyName("Enter")?.keyCode)
        assertEquals(KeyEvent.KEYCODE_DEL, PrivilegedInputMapping.mapKeyName("Backspace")?.keyCode)
        assertEquals(KeyEvent.KEYCODE_TAB, PrivilegedInputMapping.mapKeyName("Tab")?.keyCode)
        assertEquals(KeyEvent.KEYCODE_DPAD_UP, PrivilegedInputMapping.mapKeyName("ArrowUp")?.keyCode)
        assertEquals(KeyEvent.KEYCODE_DPAD_DOWN, PrivilegedInputMapping.mapKeyName("down")?.keyCode)
        assertEquals(KeyEvent.KEYCODE_0, PrivilegedInputMapping.mapKeyName("0")?.keyCode)
        assertEquals(KeyEvent.KEYCODE_9, PrivilegedInputMapping.mapKeyName("9")?.keyCode)

        val upperA = PrivilegedInputMapping.mapKeyName("A")
        assertEquals(KeyEvent.KEYCODE_A, upperA?.keyCode)
        assertEquals(KeyEvent.META_SHIFT_ON, upperA?.impliedMeta)
    }

    @Test
    fun systemActionPlansAndAsciiDetectionWork() {
        assertEquals(
            PrivilegedInputMapping.SystemActionPlan.KeyPress(KeyEvent.KEYCODE_BACK),
            PrivilegedInputMapping.planSystemAction("nav_back"),
        )
        assertEquals(
            PrivilegedInputMapping.SystemActionPlan.KeyPress(KeyEvent.KEYCODE_HOME),
            PrivilegedInputMapping.planSystemAction("nav_home"),
        )
        assertEquals(
            PrivilegedInputMapping.SystemActionPlan.KeyPress(KeyEvent.KEYCODE_APP_SWITCH),
            PrivilegedInputMapping.planSystemAction("nav_recents"),
        )
        assertEquals(
            PrivilegedInputMapping.SystemActionPlan.StatusBar(quickSettings = false),
            PrivilegedInputMapping.planSystemAction("nav_notifications"),
        )
        assertEquals(
            PrivilegedInputMapping.SystemActionPlan.StatusBar(quickSettings = true),
            PrivilegedInputMapping.planSystemAction("nav_quick_settings"),
        )
        assertEquals(
            PrivilegedInputMapping.SystemActionPlan.KeyPress(KeyEvent.KEYCODE_POWER),
            PrivilegedInputMapping.planSystemAction("power_toggle"),
        )
        assertEquals(
            PrivilegedInputMapping.SystemActionPlan.KeyPress(KeyEvent.KEYCODE_WAKEUP),
            PrivilegedInputMapping.planSystemAction("screen_wake"),
        )
        assertEquals(
            PrivilegedInputMapping.SystemActionPlan.KeyPress(KeyEvent.KEYCODE_SLEEP),
            PrivilegedInputMapping.planSystemAction("screen_lock"),
        )
        assertEquals(
            PrivilegedInputMapping.SystemActionPlan.KeyPress(KeyEvent.KEYCODE_VOLUME_UP),
            PrivilegedInputMapping.planSystemAction("volume_up"),
        )
        assertEquals(
            PrivilegedInputMapping.SystemActionPlan.KeyPress(KeyEvent.KEYCODE_VOLUME_DOWN),
            PrivilegedInputMapping.planSystemAction("volume_down"),
        )
        assertEquals(
            PrivilegedInputMapping.SystemActionPlan.RotateScreen,
            PrivilegedInputMapping.planSystemAction("rotate_screen"),
        )
        assertNull(PrivilegedInputMapping.planSystemAction("unknown_action"))

        assertTrue(PrivilegedInputMapping.isPurePrintableAscii("Hello, DeskPeer 123!\n"))
        assertFalse(PrivilegedInputMapping.isPurePrintableAscii("你好 DeskPeer"))
        assertFalse(PrivilegedInputMapping.isPurePrintableAscii(""))
    }
}
