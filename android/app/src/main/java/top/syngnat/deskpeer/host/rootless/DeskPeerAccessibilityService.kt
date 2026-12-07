package top.syngnat.deskpeer.host.rootless

import android.accessibilityservice.AccessibilityService
import android.accessibilityservice.GestureDescription
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Intent
import android.graphics.Path
import android.media.AudioManager
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.os.SystemClock
import android.view.accessibility.AccessibilityEvent
import android.view.accessibility.AccessibilityNodeInfo
import top.syngnat.deskpeer.core.model.InputEvent
import top.syngnat.deskpeer.core.model.Wire
import java.util.concurrent.atomic.AtomicReference

/**
 * Rootless AccessibilityService executing touch gestures, navigation/system actions,
 * and focused-field text input for DeskPeer Android Host.
 */
class DeskPeerAccessibilityService : AccessibilityService() {
    private val mainHandler = Handler(Looper.getMainLooper())
    private val gestureLock = Any()
    private var activeDragStroke: GestureDescription.StrokeDescription? = null
    private var dragInFlight = false
    private var lastDragX = 0f
    private var lastDragY = 0f
    private var pendingDragMove: Pair<Float, Float>? = null
    private var pendingDragEnd: Pair<Float, Float>? = null

    override fun onServiceConnected() {
        super.onServiceConnected()
        instanceRef.set(this)
    }

    override fun onAccessibilityEvent(event: AccessibilityEvent?) = Unit

    override fun onInterrupt() = Unit

    override fun onUnbind(intent: Intent?): Boolean {
        clearActiveDrag()
        instanceRef.compareAndSet(this, null)
        return super.onUnbind(intent)
    }

    override fun onDestroy() {
        clearActiveDrag()
        instanceRef.compareAndSet(this, null)
        super.onDestroy()
    }

    fun executeGesture(gesture: TranslatedGesture): Result<Unit> = when (gesture) {
        is TranslatedGesture.SystemAction -> performSystemAction(gesture.action)
        is TranslatedGesture.Tap -> dispatchSimplePath(
            Path().apply { moveTo(gesture.x, gesture.y) },
            gesture.durationMs,
        )
        is TranslatedGesture.LongPress -> dispatchSimplePath(
            Path().apply { moveTo(gesture.x, gesture.y) },
            gesture.durationMs,
        )
        is TranslatedGesture.Swipe -> dispatchSimplePath(
            Path().apply {
                moveTo(gesture.startX, gesture.startY)
                lineTo(gesture.endX, gesture.endY)
            },
            gesture.durationMs,
        )
        is TranslatedGesture.DragStart -> dispatchDragStart(gesture)
        is TranslatedGesture.DragMove -> dispatchDragContinue(gesture.fromX, gesture.fromY, gesture.toX, gesture.toY, gesture.durationMs, willContinue = true)
        is TranslatedGesture.DragEnd -> dispatchDragContinue(gesture.fromX, gesture.fromY, gesture.toX, gesture.toY, gesture.durationMs, willContinue = false)
    }

    fun performSystemAction(action: String): Result<Unit> {
        val normalized = action.trim().lowercase()
        val ok = when (normalized) {
            Wire.SYSTEM_ACTION_NAV_BACK -> performGlobalAction(GLOBAL_ACTION_BACK)
            Wire.SYSTEM_ACTION_NAV_HOME -> performGlobalAction(GLOBAL_ACTION_HOME)
            Wire.SYSTEM_ACTION_NAV_RECENTS -> performGlobalAction(GLOBAL_ACTION_RECENTS)
            Wire.SYSTEM_ACTION_NAV_NOTIFICATIONS -> performGlobalAction(GLOBAL_ACTION_NOTIFICATIONS)
            Wire.SYSTEM_ACTION_NAV_QUICK_SETTINGS -> performGlobalAction(GLOBAL_ACTION_QUICK_SETTINGS)
            Wire.SYSTEM_ACTION_SCREEN_LOCK -> {
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
                    performGlobalAction(GLOBAL_ACTION_LOCK_SCREEN)
                } else {
                    false
                }
            }
            Wire.SYSTEM_ACTION_VOLUME_UP -> adjustMediaVolume(AudioManager.ADJUST_RAISE)
            Wire.SYSTEM_ACTION_VOLUME_DOWN -> adjustMediaVolume(AudioManager.ADJUST_LOWER)
            else -> return Result.failure(UnsupportedOperationException("Unsupported rootless action: $normalized"))
        }
        return if (ok) Result.success(Unit) else Result.failure(IllegalStateException("Global action failed: $normalized"))
    }

    fun injectKey(event: InputEvent): Result<Unit> {
        if (!event.action.equals("down", ignoreCase = true)) return Result.success(Unit)
        val key = event.key?.trim().orEmpty()
        return when (key.lowercase()) {
            "escape", "browserback" -> performSystemAction(Wire.SYSTEM_ACTION_NAV_BACK)
            "gohome" -> performSystemAction(Wire.SYSTEM_ACTION_NAV_HOME)
            "audiovolumeup" -> performSystemAction(Wire.SYSTEM_ACTION_VOLUME_UP)
            "audiovolumedown" -> performSystemAction(Wire.SYSTEM_ACTION_VOLUME_DOWN)
            "backspace" -> performBackspaceOnFocusedNode()
            "enter" -> performEnterOnFocusedNode()
            else -> Result.success(Unit)
        }
    }

    fun injectText(text: String): Result<Unit> {
        if (text.isEmpty()) return Result.success(Unit)
        val node = findFocusedEditableNode()
            ?: return Result.failure(IllegalStateException("No focused editable input node"))
        try {
            if (pasteViaClipboard(node, text)) {
                return Result.success(Unit)
            }
            val current = node.text?.toString().orEmpty()
            val args = Bundle().apply {
                putCharSequence(AccessibilityNodeInfo.ACTION_ARGUMENT_SET_TEXT_CHARSEQUENCE, current + text)
            }
            return if (node.performAction(AccessibilityNodeInfo.ACTION_SET_TEXT, args)) {
                Result.success(Unit)
            } else {
                Result.failure(IllegalStateException("ACTION_SET_TEXT failed"))
            }
        } finally {
            @Suppress("DEPRECATION")
            node.recycle()
        }
    }

    private fun pasteViaClipboard(node: AccessibilityNodeInfo, text: String): Boolean {
        val cm = getSystemService(ClipboardManager::class.java) ?: return false
        suppressClipboardBriefly(500L)
        val previous = runCatching { cm.primaryClip }.getOrNull()
        val copied = runCatching {
            cm.setPrimaryClip(ClipData.newPlainText("DeskPeerInput", text))
            true
        }.getOrDefault(false)
        if (!copied) return false
        val pasted = runCatching { node.performAction(AccessibilityNodeInfo.ACTION_PASTE) }.getOrDefault(false)
        if (previous != null) {
            mainHandler.postDelayed({
                suppressClipboardBriefly(400L)
                runCatching { cm.setPrimaryClip(previous) }
            }, 180L)
        }
        return pasted
    }

    private fun performBackspaceOnFocusedNode(): Result<Unit> {
        val node = findFocusedEditableNode() ?: return Result.success(Unit)
        try {
            val current = node.text?.toString().orEmpty()
            if (current.isEmpty()) return Result.success(Unit)
            val updated = current.dropLast(1)
            val args = Bundle().apply {
                putCharSequence(AccessibilityNodeInfo.ACTION_ARGUMENT_SET_TEXT_CHARSEQUENCE, updated)
            }
            return if (node.performAction(AccessibilityNodeInfo.ACTION_SET_TEXT, args)) {
                Result.success(Unit)
            } else {
                Result.failure(IllegalStateException("Backspace failed"))
            }
        } finally {
            @Suppress("DEPRECATION")
            node.recycle()
        }
    }

    private fun performEnterOnFocusedNode(): Result<Unit> {
        val node = findFocusedEditableNode() ?: return Result.success(Unit)
        try {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                if (node.performAction(AccessibilityNodeInfo.AccessibilityAction.ACTION_IME_ENTER.id)) {
                    return Result.success(Unit)
                }
            }
            return injectText("\n")
        } finally {
            @Suppress("DEPRECATION")
            node.recycle()
        }
    }

    private fun findFocusedEditableNode(): AccessibilityNodeInfo? {
        val root = rootInActiveWindow ?: return null
        val focused = root.findFocus(AccessibilityNodeInfo.FOCUS_INPUT)
        @Suppress("DEPRECATION")
        root.recycle()
        return focused
    }

    private fun adjustMediaVolume(direction: Int): Boolean {
        val am = getSystemService(AudioManager::class.java) ?: return false
        am.adjustStreamVolume(AudioManager.STREAM_MUSIC, direction, AudioManager.FLAG_SHOW_UI)
        return true
    }

    private fun dispatchSimplePath(path: Path, durationMs: Long): Result<Unit> {
        clearActiveDrag()
        val stroke = GestureDescription.StrokeDescription(path, 0L, durationMs.coerceIn(10L, 10_000L))
        val desc = GestureDescription.Builder().addStroke(stroke).build()
        val ok = dispatchGesture(desc, null, null)
        return if (ok) Result.success(Unit) else Result.failure(IllegalStateException("dispatchGesture failed"))
    }

    private fun dispatchDragStart(gesture: TranslatedGesture.DragStart): Result<Unit> {
        val path = Path().apply { moveTo(gesture.x, gesture.y) }
        val duration = gesture.durationMs.coerceIn(10L, 500L)
        val stroke = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            GestureDescription.StrokeDescription(path, 0L, duration, true)
        } else {
            GestureDescription.StrokeDescription(path, 0L, duration)
        }
        synchronized(gestureLock) {
            activeDragStroke = null
            dragInFlight = true
            lastDragX = gesture.x
            lastDragY = gesture.y
            pendingDragMove = null
            pendingDragEnd = null
        }
        val ok = dispatchGesture(GestureDescription.Builder().addStroke(stroke).build(), dragCallback, mainHandler)
        synchronized(gestureLock) {
            if (ok) {
                activeDragStroke = stroke
            } else {
                activeDragStroke = null
                dragInFlight = false
            }
        }
        return if (ok) Result.success(Unit) else Result.failure(IllegalStateException("drag start failed"))
    }

    private fun dispatchDragContinue(
        fromX: Float,
        fromY: Float,
        toX: Float,
        toY: Float,
        durationMs: Long,
        willContinue: Boolean,
    ): Result<Unit> {
        synchronized(gestureLock) {
            if (dragInFlight) {
                if (willContinue) {
                    pendingDragMove = toX to toY
                } else {
                    pendingDragEnd = toX to toY
                }
                return Result.success(Unit)
            }
        }
        return dispatchDragSegmentNow(fromX, fromY, toX, toY, durationMs, willContinue)
    }

    private fun dispatchDragSegmentNow(
        fromX: Float,
        fromY: Float,
        toX: Float,
        toY: Float,
        durationMs: Long,
        willContinue: Boolean,
    ): Result<Unit> {
        val path = Path().apply {
            moveTo(fromX, fromY)
            lineTo(toX, toY)
        }
        val duration = durationMs.coerceIn(10L, 500L)
        val nextStroke = synchronized(gestureLock) {
            val prev = activeDragStroke
            dragInFlight = true
            lastDragX = toX
            lastDragY = toY
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O && prev != null) {
                prev.continueStroke(path, 0L, duration, willContinue)
            } else if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                GestureDescription.StrokeDescription(path, 0L, duration, willContinue)
            } else {
                GestureDescription.StrokeDescription(path, 0L, duration)
            }
        }
        val ok = dispatchGesture(GestureDescription.Builder().addStroke(nextStroke).build(), dragCallback, mainHandler)
        synchronized(gestureLock) {
            if (ok) {
                activeDragStroke = if (willContinue) nextStroke else null
            } else {
                activeDragStroke = null
                dragInFlight = false
                pendingDragMove = null
                pendingDragEnd = null
            }
        }
        return if (ok) Result.success(Unit) else Result.failure(IllegalStateException("drag stroke failed"))
    }

    private val dragCallback = object : GestureResultCallback() {
        override fun onCompleted(gestureDescription: GestureDescription?) {
            val nextOp: Triple<Pair<Float, Float>, Pair<Float, Float>, Boolean>? = synchronized(gestureLock) {
                dragInFlight = false
                val endPt = pendingDragEnd
                val movePt = pendingDragMove
                when {
                    endPt != null -> {
                        pendingDragEnd = null
                        pendingDragMove = null
                        Triple(lastDragX to lastDragY, endPt, false)
                    }
                    movePt != null && activeDragStroke != null -> {
                        pendingDragMove = null
                        Triple(lastDragX to lastDragY, movePt, true)
                    }
                    else -> null
                }
            }
            if (nextOp != null) {
                val (from, to, cont) = nextOp
                dispatchDragSegmentNow(from.first, from.second, to.first, to.second, TranslatedGesture.DEFAULT_DRAG_SEGMENT_MS, cont)
            }
        }

        override fun onCancelled(gestureDescription: GestureDescription?) {
            clearActiveDrag()
        }
    }

    private fun clearActiveDrag() {
        synchronized(gestureLock) {
            activeDragStroke = null
            dragInFlight = false
            pendingDragMove = null
            pendingDragEnd = null
        }
    }

    companion object {
        private val instanceRef = AtomicReference<DeskPeerAccessibilityService?>(null)
        @Volatile
        private var clipboardSuppressUntilMs: Long = 0L

        fun current(): DeskPeerAccessibilityService? = instanceRef.get()

        fun isRunning(): Boolean = instanceRef.get() != null

        fun suppressClipboardBriefly(durationMs: Long) {
            clipboardSuppressUntilMs = maxOf(clipboardSuppressUntilMs, SystemClock.uptimeMillis() + durationMs)
        }

        fun isClipboardPasteSuppressed(): Boolean = SystemClock.uptimeMillis() < clipboardSuppressUntilMs
    }
}
