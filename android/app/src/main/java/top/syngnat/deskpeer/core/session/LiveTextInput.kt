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
        if (isComposing) {
            return LiveInputAction(nextText = text)
        }
        if (text.isEmpty()) {
            return LiveInputAction(nextText = "")
        }
        if (hasActiveModifiers && text.length == 1 && text[0].code in 32..126 && text[0].isLetterOrDigit()) {
            return LiveInputAction(
                nextText = "",
                shortcutKey = text.lowercase(),
                consumeModifiers = true,
            )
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

    fun onSetComposingText(text: CharSequence?) {
        composingText = text?.toString().orEmpty()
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
