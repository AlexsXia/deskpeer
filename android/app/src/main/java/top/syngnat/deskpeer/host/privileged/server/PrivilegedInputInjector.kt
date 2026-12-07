package top.syngnat.deskpeer.host.privileged.server

import android.os.IBinder
import android.os.SystemClock
import android.view.InputDevice
import android.view.InputEvent
import android.view.KeyCharacterMap
import android.view.KeyEvent
import android.view.MotionEvent
import java.util.concurrent.Executors
import java.util.concurrent.ScheduledExecutorService
import java.util.concurrent.TimeUnit

/**
 * Privileged Android input injector using `InputManagerGlobal` (API 34+) /
 * `InputManager` (API 26–33) reflection with `INJECT_INPUT_EVENT_MODE_ASYNC`.
 * Supports multi-touch (up to 10 pointers), full hardware keycodes/modifiers,
 * mobile system actions, and scrcpy-style ASCII + clipboard-paste CJK text.
 */
class PrivilegedInputInjector(
    private val clipboard: PrivilegedClipboard = PrivilegedClipboard(),
    private val displayCompat: DisplayCompat? = null,
) {
    private val restoreExecutor: ScheduledExecutorService = Executors.newSingleThreadScheduledExecutor { r ->
        Thread(r, "deskpeer-clip-restore").apply { isDaemon = true }
    }
    @Volatile private var activeDownTimeMs: Long = 0L

    fun injectTouchRaw(
        action: Int,
        pointerCount: Int,
        ids: IntArray,
        xs: FloatArray,
        ys: FloatArray,
        pressures: FloatArray,
    ): Boolean {
        val count = minOf(pointerCount, ids.size, xs.size, ys.size, pressures.size, PrivilegedInputMapping.MAX_POINTERS)
        if (count <= 0) return false
        val now = SystemClock.uptimeMillis()
        val masked = action and MotionEvent.ACTION_MASK
        if (masked == MotionEvent.ACTION_DOWN || activeDownTimeMs == 0L) {
            activeDownTimeMs = now
        }
        val props = Array(count) { i ->
            MotionEvent.PointerProperties().apply {
                id = ids[i]
                toolType = MotionEvent.TOOL_TYPE_FINGER
            }
        }
        val coords = Array(count) { i ->
            MotionEvent.PointerCoords().apply {
                x = xs[i]
                y = ys[i]
                pressure = if (pressures[i] > 0f) pressures[i] else 1f
                size = 1f
            }
        }
        val event = MotionEvent.obtain(
            activeDownTimeMs,
            now,
            action,
            count,
            props,
            coords,
            0,
            0,
            1f,
            1f,
            0,
            0,
            InputDevice.SOURCE_TOUCHSCREEN,
            0,
        )
        return try {
            val ok = injectInputEvent(event)
            if (masked == MotionEvent.ACTION_UP || masked == MotionEvent.ACTION_CANCEL) {
                activeDownTimeMs = 0L
            }
            ok
        } finally {
            event.recycle()
        }
    }

    fun injectKey(action: Int, keyCode: Int, metaState: Int): Boolean {
        if (keyCode <= 0) return false
        val now = SystemClock.uptimeMillis()
        val event = KeyEvent(
            now,
            now,
            action,
            keyCode,
            0,
            metaState,
            KeyCharacterMap.VIRTUAL_KEYBOARD,
            0,
            0,
            InputDevice.SOURCE_KEYBOARD,
        )
        return injectInputEvent(event)
    }

    fun tapKey(keyCode: Int, metaState: Int = 0): Boolean {
        val down = injectKey(KeyEvent.ACTION_DOWN, keyCode, metaState)
        val up = injectKey(KeyEvent.ACTION_UP, keyCode, metaState)
        return down && up
    }

    fun injectText(text: String): Boolean {
        if (text.isEmpty()) return true
        if (PrivilegedInputMapping.isPurePrintableAscii(text)) {
            val kcm = runCatching { KeyCharacterMap.load(KeyCharacterMap.VIRTUAL_KEYBOARD) }.getOrNull()
            val events = kcm?.getEvents(text.toCharArray())
            if (events != null && events.isNotEmpty()) {
                var allOk = true
                for (ev in events) {
                    if (!injectInputEvent(ev)) allOk = false
                }
                if (allOk) return true
            }
        }
        return injectTextViaClipboardPaste(text)
    }

    fun performSystemAction(action: String): Boolean {
        return when (val plan = PrivilegedInputMapping.planSystemAction(action)) {
            is PrivilegedInputMapping.SystemActionPlan.KeyPress -> tapKey(plan.keyCode)
            is PrivilegedInputMapping.SystemActionPlan.StatusBar -> expandStatusBar(plan.quickSettings)
            PrivilegedInputMapping.SystemActionPlan.RotateScreen -> toggleScreenRotation()
            null -> false
        }
    }

    fun close() {
        restoreExecutor.shutdownNow()
    }

    private fun injectTextViaClipboardPaste(text: String): Boolean {
        val previous = clipboard.getText()
        if (!clipboard.setText(text)) return false
        val pasted = tapKey(KeyEvent.KEYCODE_PASTE) ||
            tapKey(KeyEvent.KEYCODE_V, KeyEvent.META_CTRL_ON or KeyEvent.META_CTRL_LEFT_ON)
        if (previous != null && previous != text) {
            runCatching {
                restoreExecutor.schedule({
                    runCatching { clipboard.setText(previous) }
                }, CLIPBOARD_RESTORE_DELAY_MS, TimeUnit.MILLISECONDS)
            }
        }
        return pasted
    }

    private fun expandStatusBar(quickSettings: Boolean): Boolean {
        val reflected = runCatching {
            val sm = Class.forName("android.os.ServiceManager")
            val binder = sm.getMethod("getService", String::class.java).invoke(null, "statusbar") as? IBinder
                ?: return@runCatching false
            val stub = Class.forName("com.android.internal.statusbar.IStatusBarService\$Stub")
            val service = stub.getMethod("asInterface", IBinder::class.java).invoke(null, binder) ?: return@runCatching false
            val methodName = if (quickSettings) "expandSettingsPanel" else "expandNotificationsPanel"
            val m = service.javaClass.methods.firstOrNull { it.name == methodName } ?: return@runCatching false
            val args = Array<Any?>(m.parameterTypes.size) { null }
            m.invoke(service, *args)
            true
        }.getOrDefault(false)
        if (reflected) return true
        val cmd = if (quickSettings) "expand-settings" else "expand-notifications"
        return runShellQuietly("cmd", "statusbar", cmd)
    }

    private fun toggleScreenRotation(): Boolean {
        val currentDeg = displayCompat?.queryDisplayInfo()?.rotation ?: 0
        val nextSurfaceRot = if (currentDeg == 0 || currentDeg == 180) 1 else 0
        val okDisableAuto = runShellQuietly("settings", "put", "system", "accelerometer_rotation", "0")
        val okPutRot = runShellQuietly("settings", "put", "system", "user_rotation", nextSurfaceRot.toString())
        return okDisableAuto && okPutRot
    }

    private fun runShellQuietly(vararg args: String): Boolean = runCatching {
        val proc = ProcessBuilder(*args).redirectErrorStream(true).start()
        proc.waitFor(2, TimeUnit.SECONDS) && proc.exitValue() == 0
    }.getOrDefault(false)

    private fun injectInputEvent(event: InputEvent): Boolean {
        val mgr = getInputManager() ?: return false
        return runCatching {
            val method = mgr.javaClass.getMethod(
                "injectInputEvent",
                InputEvent::class.java,
                Int::class.javaPrimitiveType,
            )
            (method.invoke(mgr, event, INJECT_INPUT_EVENT_MODE_ASYNC) as? Boolean) ?: true
        }.getOrDefault(false)
    }

    private fun getInputManager(): Any? {
        val global = runCatching {
            val cls = Class.forName("android.hardware.input.InputManagerGlobal")
            cls.getMethod("getInstance").invoke(null)
        }.getOrNull()
        if (global != null) return global
        return runCatching {
            val cls = Class.forName("android.hardware.input.InputManager")
            cls.getMethod("getInstance").invoke(null)
        }.getOrNull()
    }

    companion object {
        private const val INJECT_INPUT_EVENT_MODE_ASYNC = 0
        private const val CLIPBOARD_RESTORE_DELAY_MS = 180L
    }
}
