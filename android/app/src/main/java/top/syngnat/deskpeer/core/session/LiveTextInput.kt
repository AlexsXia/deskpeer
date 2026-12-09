package top.syngnat.deskpeer.core.session

data class LiveInputAction(
    val nextText: String,
    val textToSend: String? = null,
    val shortcutKey: String? = null,
    val sendEnter: Boolean = false,
    val consumeModifiers: Boolean = false,
)

/**
 * Coordinates live Android IME input -> remote PC input events while ensuring
 * active Pinyin / CJK composition is never flushed prematurely.
 */
object LiveTextInput {
    fun processChange(
        text: String,
        isComposing: Boolean,
        hasActiveModifiers: Boolean,
    ): LiveInputAction {
        // A latched modifier + one printable ASCII char is a shortcut even while the
        // IME is still composing (Gboard / Pinyin deliver "c" via setComposingText).
        if (hasActiveModifiers) {
            shortcutKeyFor(text)?.let { key ->
                return LiveInputAction(nextText = "", shortcutKey = key, consumeModifiers = true)
            }
        }
        if (isComposing) {
            return LiveInputAction(nextText = text)
        }
        if (text.isEmpty()) {
            return LiveInputAction(nextText = "")
        }
        if (text == "\n" || text == "\r\n") {
            return LiveInputAction(nextText = "", sendEnter = true)
        }
        if (text.endsWith("\n")) {
            val trimmed = text.trimEnd('\r', '\n')
            return LiveInputAction(
                nextText = "",
                textToSend = trimmed.takeIf { it.isNotEmpty() },
                sendEnter = true,
            )
        }
        return LiveInputAction(nextText = "", textToSend = text)
    }

    /** Wire key for a single printable ASCII character typed while modifiers are latched. */
    private fun shortcutKeyFor(text: String): String? {
        if (text.length != 1) return null
        val ch = text[0]
        return when {
            ch == ' ' -> "space"
            ch.code in 33..126 -> ch.lowercaseChar().toString()
            else -> null
        }
    }

    fun processSubmit(
        text: String,
        isComposing: Boolean,
    ): LiveInputAction {
        if (isComposing) {
            return LiveInputAction(nextText = text)
        }
        return if (text.isNotEmpty()) {
            LiveInputAction(nextText = "", textToSend = text)
        } else {
            LiveInputAction(nextText = "", sendEnter = true)
        }
    }
}

/**
 * Pure state machine backing Android InputConnectionWrapper so third-party
 * system IMEs (Gboard, Doubao, Sogou, etc.) flush committed text, voice
 * dictation, sticky shortcuts, and Backspace cleanly without leaking Pinyin.
 */
class ImeConnectionState {
    private var composingText: String = ""

    fun isComposing(): Boolean = composingText.isNotEmpty()

    /**
     * Records composing text. Returns a shortcut action (and drops the
     * composition) when modifiers are latched and the IME composes a single
     * printable character, because many IMEs never commit it.
     */
    fun onSetComposingText(text: CharSequence?, hasActiveModifiers: Boolean = false): LiveInputAction? {
        val raw = text?.toString().orEmpty()
        if (hasActiveModifiers && raw.isNotEmpty()) {
            val action = LiveTextInput.processChange(text = raw, isComposing = true, hasActiveModifiers = true)
            if (action.shortcutKey != null) {
                composingText = ""
                return action
            }
        }
        composingText = raw
        return null
    }

    fun onCommitText(text: CharSequence?, hasActiveModifiers: Boolean): LiveInputAction {
        composingText = ""
        val raw = text?.toString().orEmpty()
        return LiveTextInput.processChange(
            text = raw,
            isComposing = false,
            hasActiveModifiers = hasActiveModifiers,
        )
    }

    fun onFinishComposingText(hasActiveModifiers: Boolean): LiveInputAction? {
        val pending = composingText
        if (pending.isEmpty()) {
            return null
        }
        composingText = ""
        return LiveTextInput.processChange(
            text = pending,
            isComposing = false,
            hasActiveModifiers = hasActiveModifiers,
        )
    }

    fun onDeleteSurrounding(beforeLength: Int): Int {
        if (composingText.isNotEmpty()) {
            return 0
        }
        return beforeLength.coerceIn(0, 8)
    }

    fun reset() {
        composingText = ""
    }
}

object RemoteImeInputPolicy {
    /**
     * Returns true when predictive/Pinyin candidate composition should be
     * disabled so every key goes straight through (e.g. modifiers latched or
     * direct/password input mode).
     */
    fun isRawKeyMode(modifiersLatched: Boolean, directInput: Boolean = false): Boolean =
        modifiersLatched || directInput

    /**
     * Returns whether finishing composition flushed uncommitted composing text
     * asynchronously, requiring an IME restart so leftover candidate words do not
     * stay visible above the keyboard and double-commit on tap.
     */
    fun shouldRestartImeAfterFinish(flushedAction: LiveInputAction?): Boolean =
        flushedAction != null &&
            (flushedAction.textToSend != null || flushedAction.shortcutKey != null || flushedAction.sendEnter)

    /**
     * Selects a candidate-free ASCII password/no-suggestions layout when raw key
     * mode is active (modifiers latched or Direct mode); restores the user's
     * normal Pinyin/system IME otherwise.
     */
    fun inputType(modifiersLatched: Boolean, directInput: Boolean = false): Int =
        if (isRawKeyMode(modifiersLatched, directInput)) {
            android.text.InputType.TYPE_CLASS_TEXT or
                android.text.InputType.TYPE_TEXT_VARIATION_VISIBLE_PASSWORD or
                android.text.InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS
        } else {
            android.text.InputType.TYPE_CLASS_TEXT
        }

    fun imeOptions(modifiersLatched: Boolean, directInput: Boolean = false): Int {
        var opts =
            android.view.inputmethod.EditorInfo.IME_FLAG_NO_EXTRACT_UI or
                android.view.inputmethod.EditorInfo.IME_FLAG_NO_FULLSCREEN or
                android.view.inputmethod.EditorInfo.IME_ACTION_NONE
        if (isRawKeyMode(modifiersLatched, directInput)) {
            opts = opts or
                android.view.inputmethod.EditorInfo.IME_FLAG_FORCE_ASCII or
                android.view.inputmethod.EditorInfo.IME_FLAG_NO_PERSONALIZED_LEARNING
        }
        return opts
    }
}
