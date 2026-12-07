package top.syngnat.deskpeer.host.privileged.server

import android.view.KeyEvent
import android.view.MotionEvent

/**
 * Pure-Kotlin testable multi-touch pointer tracker, DeskPeer/DOM key mapper,
 * and mobile system-action mapper shared by both the Shizuku service and the
 * Root/ADB `app_process` server.
 */
object PrivilegedInputMapping {
    const val MAX_POINTERS = 10
    const val MAX_POINTER_ID = 31

    data class TouchSample(
        val id: Int,
        val x: Float,
        val y: Float,
        val pressure: Float = 1f,
    )

    data class SynthesizedMotion(
        val action: Int,
        val downTimeMs: Long,
        val eventTimeMs: Long,
        val ids: IntArray,
        val xs: FloatArray,
        val ys: FloatArray,
        val pressures: FloatArray,
    ) {
        val pointerCount: Int get() = ids.size
    }

    /**
     * Maintains up to 10 active fingers and synthesizes exact Android
     * `MotionEvent` actions (`ACTION_DOWN`, `ACTION_POINTER_DOWN`,
     * `ACTION_MOVE`, `ACTION_POINTER_UP`, `ACTION_UP`, `ACTION_CANCEL`) from
     * DeskPeer wire `touch` events (`down` / `move` / `up` / `cancel`).
     */
    class PointerStateMachine {
        private val active = LinkedHashMap<Int, TouchSample>()
        private var downTimeMs: Long = 0L

        val activeCount: Int get() = active.size

        fun reset() {
            active.clear()
            downTimeMs = 0L
        }

        fun applyTouch(
            wireAction: String,
            pointers: List<TouchSample>,
            nowMs: Long,
        ): List<SynthesizedMotion> {
            val normalized = wireAction.trim().lowercase()
            if (normalized == "cancel") {
                if (active.isEmpty()) return emptyList()
                val snapshot = buildMotion(MotionEvent.ACTION_CANCEL, nowMs)
                reset()
                return listOf(snapshot)
            }
            val valid = pointers
                .filter { it.id in 0..MAX_POINTER_ID }
                .take(MAX_POINTERS)
            if (valid.isEmpty()) return emptyList()

            return when (normalized) {
                "down" -> applyDown(valid, nowMs)
                "move" -> applyMove(valid, nowMs)
                "up" -> applyUp(valid, nowMs)
                else -> emptyList()
            }
        }

        private fun applyDown(pointers: List<TouchSample>, nowMs: Long): List<SynthesizedMotion> {
            val events = ArrayList<SynthesizedMotion>(pointers.size)
            for (pt in pointers) {
                val existed = active.containsKey(pt.id)
                if (existed) {
                    active[pt.id] = pt
                    continue
                }
                if (active.size >= MAX_POINTERS) continue
                val wasEmpty = active.isEmpty()
                if (wasEmpty) {
                    downTimeMs = nowMs
                }
                active[pt.id] = pt
                val index = indexOfId(pt.id)
                val action = if (wasEmpty) {
                    MotionEvent.ACTION_DOWN
                } else {
                    MotionEvent.ACTION_POINTER_DOWN or (index shl MotionEvent.ACTION_POINTER_INDEX_SHIFT)
                }
                events.add(buildMotion(action, nowMs))
            }
            if (events.isEmpty() && active.isNotEmpty()) {
                events.add(buildMotion(MotionEvent.ACTION_MOVE, nowMs))
            }
            return events
        }

        private fun applyMove(pointers: List<TouchSample>, nowMs: Long): List<SynthesizedMotion> {
            val events = ArrayList<SynthesizedMotion>(2)
            for (pt in pointers) {
                if (!active.containsKey(pt.id)) {
                    if (active.size >= MAX_POINTERS) continue
                    val wasEmpty = active.isEmpty()
                    if (wasEmpty) downTimeMs = nowMs
                    active[pt.id] = pt
                    val idx = indexOfId(pt.id)
                    val act = if (wasEmpty) {
                        MotionEvent.ACTION_DOWN
                    } else {
                        MotionEvent.ACTION_POINTER_DOWN or (idx shl MotionEvent.ACTION_POINTER_INDEX_SHIFT)
                    }
                    events.add(buildMotion(act, nowMs))
                } else {
                    active[pt.id] = pt
                }
            }
            if (active.isNotEmpty()) {
                events.add(buildMotion(MotionEvent.ACTION_MOVE, nowMs))
            }
            return events
        }

        private fun applyUp(pointers: List<TouchSample>, nowMs: Long): List<SynthesizedMotion> {
            val events = ArrayList<SynthesizedMotion>(pointers.size)
            for (pt in pointers) {
                if (!active.containsKey(pt.id)) continue
                active[pt.id] = pt
                val idx = indexOfId(pt.id)
                val action = if (active.size == 1) {
                    MotionEvent.ACTION_UP
                } else {
                    MotionEvent.ACTION_POINTER_UP or (idx shl MotionEvent.ACTION_POINTER_INDEX_SHIFT)
                }
                events.add(buildMotion(action, nowMs))
                active.remove(pt.id)
                if (active.isEmpty()) {
                    downTimeMs = 0L
                }
            }
            return events
        }

        private fun indexOfId(id: Int): Int {
            var i = 0
            for (k in active.keys) {
                if (k == id) return i
                i++
            }
            return 0
        }

        private fun buildMotion(action: Int, nowMs: Long): SynthesizedMotion {
            val n = active.size
            val ids = IntArray(n)
            val xs = FloatArray(n)
            val ys = FloatArray(n)
            val ps = FloatArray(n)
            var i = 0
            for (pt in active.values) {
                ids[i] = pt.id
                xs[i] = pt.x
                ys[i] = pt.y
                ps[i] = if (pt.pressure > 0f) pt.pressure else 1f
                i++
            }
            val start = if (downTimeMs > 0L) downTimeMs else nowMs
            return SynthesizedMotion(action, start, nowMs, ids, xs, ys, ps)
        }
    }

    data class KeyMapping(val keyCode: Int, val impliedMeta: Int = 0)

    class ModifierTracker {
        private var metaState: Int = 0

        fun currentMetaState(): Int = metaState

        fun reset() {
            metaState = 0
        }

        fun update(keyCode: Int, isDown: Boolean): Int {
            val flag = modifierFlagForKeyCode(keyCode)
            if (flag != 0) {
                metaState = if (isDown) (metaState or flag) else (metaState and flag.inv())
            }
            return metaState
        }
    }

    fun modifierFlagForKeyCode(keyCode: Int): Int = when (keyCode) {
        KeyEvent.KEYCODE_CTRL_LEFT -> KeyEvent.META_CTRL_ON or KeyEvent.META_CTRL_LEFT_ON
        KeyEvent.KEYCODE_CTRL_RIGHT -> KeyEvent.META_CTRL_ON or KeyEvent.META_CTRL_RIGHT_ON
        KeyEvent.KEYCODE_SHIFT_LEFT -> KeyEvent.META_SHIFT_ON or KeyEvent.META_SHIFT_LEFT_ON
        KeyEvent.KEYCODE_SHIFT_RIGHT -> KeyEvent.META_SHIFT_ON or KeyEvent.META_SHIFT_RIGHT_ON
        KeyEvent.KEYCODE_ALT_LEFT -> KeyEvent.META_ALT_ON or KeyEvent.META_ALT_LEFT_ON
        KeyEvent.KEYCODE_ALT_RIGHT -> KeyEvent.META_ALT_ON or KeyEvent.META_ALT_RIGHT_ON
        KeyEvent.KEYCODE_META_LEFT -> KeyEvent.META_META_ON or KeyEvent.META_META_LEFT_ON
        KeyEvent.KEYCODE_META_RIGHT -> KeyEvent.META_META_ON or KeyEvent.META_META_RIGHT_ON
        else -> 0
    }

    fun mapKeyName(rawKey: String?): KeyMapping? {
        val raw = rawKey?.takeIf { it.isNotEmpty() } ?: return null
        if (raw.length == 1) {
            return mapSingleChar(raw[0])
        }
        return when (raw.trim().lowercase()) {
            "enter", "return", "numpadenter" -> KeyMapping(KeyEvent.KEYCODE_ENTER)
            "backspace" -> KeyMapping(KeyEvent.KEYCODE_DEL)
            "delete", "del" -> KeyMapping(KeyEvent.KEYCODE_FORWARD_DEL)
            "tab" -> KeyMapping(KeyEvent.KEYCODE_TAB)
            "escape", "esc" -> KeyMapping(KeyEvent.KEYCODE_BACK)
            "space", "spacebar" -> KeyMapping(KeyEvent.KEYCODE_SPACE)
            "up", "arrowup" -> KeyMapping(KeyEvent.KEYCODE_DPAD_UP)
            "down", "arrowdown" -> KeyMapping(KeyEvent.KEYCODE_DPAD_DOWN)
            "left", "arrowleft" -> KeyMapping(KeyEvent.KEYCODE_DPAD_LEFT)
            "right", "arrowright" -> KeyMapping(KeyEvent.KEYCODE_DPAD_RIGHT)
            "home" -> KeyMapping(KeyEvent.KEYCODE_MOVE_HOME)
            "end" -> KeyMapping(KeyEvent.KEYCODE_MOVE_END)
            "pageup", "pgup" -> KeyMapping(KeyEvent.KEYCODE_PAGE_UP)
            "pagedown", "pgdn" -> KeyMapping(KeyEvent.KEYCODE_PAGE_DOWN)
            "insert" -> KeyMapping(KeyEvent.KEYCODE_INSERT)
            "ctrl", "control", "controlleft", "lcontrol" -> KeyMapping(KeyEvent.KEYCODE_CTRL_LEFT)
            "controlright", "rcontrol" -> KeyMapping(KeyEvent.KEYCODE_CTRL_RIGHT)
            "shift", "shiftleft", "lshift" -> KeyMapping(KeyEvent.KEYCODE_SHIFT_LEFT)
            "shiftright", "rshift" -> KeyMapping(KeyEvent.KEYCODE_SHIFT_RIGHT)
            "alt", "altleft", "lalt", "option" -> KeyMapping(KeyEvent.KEYCODE_ALT_LEFT)
            "altright", "ralt" -> KeyMapping(KeyEvent.KEYCODE_ALT_RIGHT)
            "meta", "win", "super", "command", "cmd", "metaleft" -> KeyMapping(KeyEvent.KEYCODE_META_LEFT)
            "metaright" -> KeyMapping(KeyEvent.KEYCODE_META_RIGHT)
            "f1" -> KeyMapping(KeyEvent.KEYCODE_F1)
            "f2" -> KeyMapping(KeyEvent.KEYCODE_F2)
            "f3" -> KeyMapping(KeyEvent.KEYCODE_F3)
            "f4" -> KeyMapping(KeyEvent.KEYCODE_F4)
            "f5" -> KeyMapping(KeyEvent.KEYCODE_F5)
            "f6" -> KeyMapping(KeyEvent.KEYCODE_F6)
            "f7" -> KeyMapping(KeyEvent.KEYCODE_F7)
            "f8" -> KeyMapping(KeyEvent.KEYCODE_F8)
            "f9" -> KeyMapping(KeyEvent.KEYCODE_F9)
            "f10" -> KeyMapping(KeyEvent.KEYCODE_F10)
            "f11" -> KeyMapping(KeyEvent.KEYCODE_F11)
            "f12" -> KeyMapping(KeyEvent.KEYCODE_F12)
            else -> null
        }
    }

    private fun mapSingleChar(ch: Char): KeyMapping? {
        if (ch in 'a'..'z') {
            return KeyMapping(KeyEvent.KEYCODE_A + (ch - 'a'))
        }
        if (ch in 'A'..'Z') {
            return KeyMapping(KeyEvent.KEYCODE_A + (ch - 'A'), KeyEvent.META_SHIFT_ON)
        }
        if (ch in '0'..'9') {
            return KeyMapping(KeyEvent.KEYCODE_0 + (ch - '0'))
        }
        return when (ch) {
            ' ' -> KeyMapping(KeyEvent.KEYCODE_SPACE)
            '-' -> KeyMapping(KeyEvent.KEYCODE_MINUS)
            '_' -> KeyMapping(KeyEvent.KEYCODE_MINUS, KeyEvent.META_SHIFT_ON)
            '=' -> KeyMapping(KeyEvent.KEYCODE_EQUALS)
            '+' -> KeyMapping(KeyEvent.KEYCODE_EQUALS, KeyEvent.META_SHIFT_ON)
            '[' -> KeyMapping(KeyEvent.KEYCODE_LEFT_BRACKET)
            '{' -> KeyMapping(KeyEvent.KEYCODE_LEFT_BRACKET, KeyEvent.META_SHIFT_ON)
            ']' -> KeyMapping(KeyEvent.KEYCODE_RIGHT_BRACKET)
            '}' -> KeyMapping(KeyEvent.KEYCODE_RIGHT_BRACKET, KeyEvent.META_SHIFT_ON)
            '\\' -> KeyMapping(KeyEvent.KEYCODE_BACKSLASH)
            '|' -> KeyMapping(KeyEvent.KEYCODE_BACKSLASH, KeyEvent.META_SHIFT_ON)
            ';' -> KeyMapping(KeyEvent.KEYCODE_SEMICOLON)
            ':' -> KeyMapping(KeyEvent.KEYCODE_SEMICOLON, KeyEvent.META_SHIFT_ON)
            '\'' -> KeyMapping(KeyEvent.KEYCODE_APOSTROPHE)
            '"' -> KeyMapping(KeyEvent.KEYCODE_APOSTROPHE, KeyEvent.META_SHIFT_ON)
            ',' -> KeyMapping(KeyEvent.KEYCODE_COMMA)
            '<' -> KeyMapping(KeyEvent.KEYCODE_COMMA, KeyEvent.META_SHIFT_ON)
            '.' -> KeyMapping(KeyEvent.KEYCODE_PERIOD)
            '>' -> KeyMapping(KeyEvent.KEYCODE_PERIOD, KeyEvent.META_SHIFT_ON)
            '/' -> KeyMapping(KeyEvent.KEYCODE_SLASH)
            '?' -> KeyMapping(KeyEvent.KEYCODE_SLASH, KeyEvent.META_SHIFT_ON)
            '`' -> KeyMapping(KeyEvent.KEYCODE_GRAVE)
            '~' -> KeyMapping(KeyEvent.KEYCODE_GRAVE, KeyEvent.META_SHIFT_ON)
            '!' -> KeyMapping(KeyEvent.KEYCODE_1, KeyEvent.META_SHIFT_ON)
            '@' -> KeyMapping(KeyEvent.KEYCODE_2, KeyEvent.META_SHIFT_ON)
            '#' -> KeyMapping(KeyEvent.KEYCODE_3, KeyEvent.META_SHIFT_ON)
            '$' -> KeyMapping(KeyEvent.KEYCODE_4, KeyEvent.META_SHIFT_ON)
            '%' -> KeyMapping(KeyEvent.KEYCODE_5, KeyEvent.META_SHIFT_ON)
            '^' -> KeyMapping(KeyEvent.KEYCODE_6, KeyEvent.META_SHIFT_ON)
            '&' -> KeyMapping(KeyEvent.KEYCODE_7, KeyEvent.META_SHIFT_ON)
            '*' -> KeyMapping(KeyEvent.KEYCODE_8, KeyEvent.META_SHIFT_ON)
            '(' -> KeyMapping(KeyEvent.KEYCODE_9, KeyEvent.META_SHIFT_ON)
            ')' -> KeyMapping(KeyEvent.KEYCODE_0, KeyEvent.META_SHIFT_ON)
            else -> null
        }
    }

    sealed class SystemActionPlan {
        data class KeyPress(val keyCode: Int) : SystemActionPlan()
        data class StatusBar(val quickSettings: Boolean) : SystemActionPlan()
        data object RotateScreen : SystemActionPlan()
    }

    fun planSystemAction(action: String): SystemActionPlan? = when (action.trim().lowercase()) {
        "nav_back" -> SystemActionPlan.KeyPress(KeyEvent.KEYCODE_BACK)
        "nav_home" -> SystemActionPlan.KeyPress(KeyEvent.KEYCODE_HOME)
        "nav_recents" -> SystemActionPlan.KeyPress(KeyEvent.KEYCODE_APP_SWITCH)
        "nav_notifications" -> SystemActionPlan.StatusBar(quickSettings = false)
        "nav_quick_settings" -> SystemActionPlan.StatusBar(quickSettings = true)
        "screen_lock" -> SystemActionPlan.KeyPress(KeyEvent.KEYCODE_SLEEP)
        "screen_wake" -> SystemActionPlan.KeyPress(KeyEvent.KEYCODE_WAKEUP)
        "power_toggle" -> SystemActionPlan.KeyPress(KeyEvent.KEYCODE_POWER)
        "volume_up" -> SystemActionPlan.KeyPress(KeyEvent.KEYCODE_VOLUME_UP)
        "volume_down" -> SystemActionPlan.KeyPress(KeyEvent.KEYCODE_VOLUME_DOWN)
        "rotate_screen" -> SystemActionPlan.RotateScreen
        else -> null
    }

    fun isPurePrintableAscii(text: String): Boolean =
        text.isNotEmpty() && text.all { ch -> ch == '\n' || ch == '\t' || ch in ' '..'~' }
}
