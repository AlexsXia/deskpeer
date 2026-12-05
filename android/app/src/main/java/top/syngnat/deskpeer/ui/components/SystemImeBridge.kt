package top.syngnat.deskpeer.ui.components

import android.content.Context
import android.view.KeyEvent
import android.view.inputmethod.EditorInfo
import android.view.inputmethod.InputConnection
import android.view.inputmethod.InputConnectionWrapper
import android.view.inputmethod.InputMethodManager
import android.widget.EditText
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import top.syngnat.deskpeer.core.session.ImeConnectionState
import top.syngnat.deskpeer.core.session.LiveInputAction
import top.syngnat.deskpeer.core.session.RemoteImeInputPolicy

/**
 * Transparent native Android EditText that connects directly to the user's
 * configured default system IME (Gboard, Doubao, Sogou, WeChat IME, etc.)
 * without rendering any custom DeskPeer keyboard or text box.
 */
class RemoteImeEditText(context: Context) : EditText(context) {
    var hasActiveModifiers: () -> Boolean = { false }
    var onLiveAction: (LiveInputAction) -> Unit = {}
    var onSpecialKey: (String) -> Unit = {}

    private val imeState = ImeConnectionState()
    private var modifiersLatched = false

    init {
        isFocusable = true
        isFocusableInTouchMode = true
        isSingleLine = true
        background = null
        alpha = 0f
        isCursorVisible = false
        setPadding(0, 0, 0, 0)
        inputType = RemoteImeInputPolicy.inputType(modifiersLatched = false)
    }

    /**
     * Switches the IME to a non-composing Latin layout while modifier chips are
     * latched so the next key arrives as a raw character the bridge can turn into
     * a shortcut; restores the normal layout (Pinyin etc.) once released.
     */
    fun setModifiersLatched(latched: Boolean) {
        if (modifiersLatched == latched) return
        modifiersLatched = latched
        imeState.reset()
        // TextView.setInputType restarts the active InputConnection itself.
        inputType = RemoteImeInputPolicy.inputType(latched)
    }

    override fun onCreateInputConnection(outAttrs: EditorInfo): InputConnection? {
        val base = super.onCreateInputConnection(outAttrs) ?: return null
        outAttrs.inputType = RemoteImeInputPolicy.inputType(modifiersLatched)
        outAttrs.imeOptions =
            EditorInfo.IME_FLAG_NO_EXTRACT_UI or
                EditorInfo.IME_FLAG_NO_FULLSCREEN or
                EditorInfo.IME_ACTION_NONE
        return object : InputConnectionWrapper(base, true) {
            override fun setComposingText(text: CharSequence?, newCursorPosition: Int): Boolean {
                val shortcut = imeState.onSetComposingText(text, hasActiveModifiers())
                if (shortcut != null) {
                    // Latched modifier + composed letter: fire now and drop the composition,
                    // because many IMEs never commit a lone composing character.
                    onLiveAction(shortcut)
                    super.setComposingText("", 1)
                    return super.finishComposingText()
                }
                return super.setComposingText(text, newCursorPosition)
            }

            override fun commitText(text: CharSequence?, newCursorPosition: Int): Boolean {
                val action = imeState.onCommitText(text, hasActiveModifiers())
                if (action.textToSend != null || action.shortcutKey != null || action.sendEnter) {
                    onLiveAction(action)
                }
                // Replace the active composing span cleanly with empty text without triggering restartInput.
                return super.commitText("", 1)
            }

            override fun finishComposingText(): Boolean {
                val action = imeState.onFinishComposingText(hasActiveModifiers())
                if (action != null && (action.textToSend != null || action.shortcutKey != null || action.sendEnter)) {
                    onLiveAction(action)
                    super.setComposingText("", 1)
                }
                return super.finishComposingText()
            }

            override fun deleteSurroundingText(beforeLength: Int, afterLength: Int): Boolean {
                if (imeState.isComposing() || (editableText?.isNotEmpty() == true)) {
                    return super.deleteSurroundingText(beforeLength, afterLength)
                }
                val count = imeState.onDeleteSurrounding(beforeLength)
                repeat(count) { onSpecialKey("backspace") }
                return true
            }

            override fun deleteSurroundingTextInCodePoints(beforeLength: Int, afterLength: Int): Boolean {
                if (imeState.isComposing() || (editableText?.isNotEmpty() == true)) {
                    return super.deleteSurroundingTextInCodePoints(beforeLength, afterLength)
                }
                val count = imeState.onDeleteSurrounding(beforeLength)
                repeat(count) { onSpecialKey("backspace") }
                return true
            }

            override fun sendKeyEvent(event: KeyEvent): Boolean {
                if (imeState.isComposing()) {
                    return super.sendKeyEvent(event)
                }
                val mapped = mapAndroidKeyCode(event.keyCode)
                if (mapped != null) {
                    if (event.action == KeyEvent.ACTION_DOWN) {
                        onSpecialKey(mapped)
                    }
                    return true
                }
                return super.sendKeyEvent(event)
            }

            override fun performEditorAction(editorAction: Int): Boolean {
                if (!imeState.isComposing()) {
                    onSpecialKey("enter")
                    return true
                }
                return super.performEditorAction(editorAction)
            }
        }
    }

    fun showSystemIme() {
        imeState.reset()
        requestFocus()
        val imm = context.getSystemService(Context.INPUT_METHOD_SERVICE) as? InputMethodManager ?: return
        post {
            requestFocus()
            imm.showSoftInput(this, InputMethodManager.SHOW_IMPLICIT)
        }
        postDelayed({
            if (isAttachedToWindow) {
                requestFocus()
                imm.showSoftInput(this, InputMethodManager.SHOW_IMPLICIT)
            }
        }, 120L)
    }

    fun hideSystemIme() {
        imeState.reset()
        val imm = context.getSystemService(Context.INPUT_METHOD_SERVICE) as? InputMethodManager
        imm?.hideSoftInputFromWindow(windowToken, 0)
        clearFocus()
    }
}

private fun mapAndroidKeyCode(keyCode: Int): String? = when (keyCode) {
    KeyEvent.KEYCODE_DEL -> "backspace"
    KeyEvent.KEYCODE_FORWARD_DEL -> "delete"
    KeyEvent.KEYCODE_ENTER, KeyEvent.KEYCODE_NUMPAD_ENTER -> "enter"
    KeyEvent.KEYCODE_TAB -> "tab"
    KeyEvent.KEYCODE_ESCAPE -> "escape"
    KeyEvent.KEYCODE_DPAD_LEFT -> "left"
    KeyEvent.KEYCODE_DPAD_RIGHT -> "right"
    KeyEvent.KEYCODE_DPAD_UP -> "up"
    KeyEvent.KEYCODE_DPAD_DOWN -> "down"
    else -> null
}

@Composable
fun SystemImeHost(
    hasActiveModifiers: () -> Boolean,
    onLiveAction: (LiveInputAction) -> Unit,
    onSpecialKey: (String) -> Unit,
    modifier: Modifier = Modifier,
    modifiersLatched: Boolean = false,
) {
    val latestHasMods by rememberUpdatedState(hasActiveModifiers)
    val latestOnLiveAction by rememberUpdatedState(onLiveAction)
    val latestOnSpecialKey by rememberUpdatedState(onSpecialKey)
    val editTextRef = remember { arrayOfNulls<RemoteImeEditText>(1) }

    DisposableEffect(Unit) {
        onDispose {
            editTextRef[0]?.hideSystemIme()
        }
    }

    AndroidView(
        modifier = modifier.size(1.dp),
        factory = { ctx ->
            RemoteImeEditText(ctx).apply {
                editTextRef[0] = this
                this.hasActiveModifiers = { latestHasMods() }
                this.onLiveAction = { latestOnLiveAction(it) }
                this.onSpecialKey = { latestOnSpecialKey(it) }
                showSystemIme()
            }
        },
        update = { view ->
            editTextRef[0] = view
            view.hasActiveModifiers = { latestHasMods() }
            view.onLiveAction = { latestOnLiveAction(it) }
            view.onSpecialKey = { latestOnSpecialKey(it) }
            view.setModifiersLatched(modifiersLatched)
        },
    )
}
