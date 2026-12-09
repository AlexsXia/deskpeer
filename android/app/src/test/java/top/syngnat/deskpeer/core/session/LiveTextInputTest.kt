package top.syngnat.deskpeer.core.session

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class LiveTextInputTest {
    @Test fun defersSendingWhileImeCompositionIsActive() {
        val action = LiveTextInput.processChange(
            text = "nihao",
            isComposing = true,
            hasActiveModifiers = false,
        )
        assertEquals("nihao", action.nextText)
        assertNull(action.textToSend)
        assertNull(action.shortcutKey)
        assertFalse(action.sendEnter)
    }

    @Test fun flushesCommittedChineseTextImmediately() {
        val action = LiveTextInput.processChange(
            text = "你好世界",
            isComposing = false,
            hasActiveModifiers = false,
        )
        assertEquals("", action.nextText)
        assertEquals("你好世界", action.textToSend)
        assertNull(action.shortcutKey)
        assertFalse(action.sendEnter)
    }

    @Test fun sendsEnglishCharacterImmediatelyWhenCommitted() {
        val action = LiveTextInput.processChange(
            text = "a",
            isComposing = false,
            hasActiveModifiers = false,
        )
        assertEquals("", action.nextText)
        assertEquals("a", action.textToSend)
    }

    @Test fun convertsSingleAsciiCharacterIntoShortcutWhenModifierIsActive() {
        val action = LiveTextInput.processChange(
            text = "C",
            isComposing = false,
            hasActiveModifiers = true,
        )
        assertEquals("", action.nextText)
        assertNull(action.textToSend)
        assertEquals("c", action.shortcutKey)
        assertTrue(action.consumeModifiers)
    }

    @Test fun handlesNewlineAsEnterAndPreservesTrailingText() {
        val pureNewline = LiveTextInput.processChange("\n", isComposing = false, hasActiveModifiers = false)
        assertTrue(pureNewline.sendEnter)
        assertNull(pureNewline.textToSend)

        val textAndNewline = LiveTextInput.processChange("hello\n", isComposing = false, hasActiveModifiers = false)
        assertTrue(textAndNewline.sendEnter)
        assertEquals("hello", textAndNewline.textToSend)
        assertEquals("", textAndNewline.nextText)
    }

    @Test fun processSubmitIsSafeDuringCompositionAndSendsEnterWhenEmpty() {
        val composingSubmit = LiveTextInput.processSubmit(text = "zhongwen", isComposing = true)
        assertEquals("zhongwen", composingSubmit.nextText)
        assertNull(composingSubmit.textToSend)
        assertFalse(composingSubmit.sendEnter)

        val flushPending = LiveTextInput.processSubmit(text = "测试", isComposing = false)
        assertEquals("", flushPending.nextText)
        assertEquals("测试", flushPending.textToSend)
        assertFalse(flushPending.sendEnter)

        val emptyEnter = LiveTextInput.processSubmit(text = "", isComposing = false)
        assertEquals("", emptyEnter.nextText)
        assertNull(emptyEnter.textToSend)
        assertTrue(emptyEnter.sendEnter)
    }

    @Test fun imeConnectionDoesNotDoubleSendAfterCommit() {
        val state = ImeConnectionState()
        state.onSetComposingText("nihao")
        assertTrue(state.isComposing())
        assertEquals(0, state.onDeleteSurrounding(1))

        val committed = state.onCommitText("你好", hasActiveModifiers = false)
        assertEquals("你好", committed.textToSend)
        assertFalse(state.isComposing())

        assertNull(state.onFinishComposingText(hasActiveModifiers = false))
        assertEquals(1, state.onDeleteSurrounding(1))
    }

    @Test fun imeConnectionFlushesOnFinishWhenCommitSkippedAndHandlesShortcuts() {
        val state = ImeConnectionState()
        state.onSetComposingText("豆包语音")
        val flushed = state.onFinishComposingText(hasActiveModifiers = false)
        assertEquals("豆包语音", flushed?.textToSend)
        assertFalse(state.isComposing())

        val shortcut = state.onCommitText("c", hasActiveModifiers = true)
        assertNull(shortcut.textToSend)
        assertEquals("c", shortcut.shortcutKey)
        assertTrue(shortcut.consumeModifiers)
    }

    @Test fun composingSingleLetterWithLatchedModifierFiresShortcutImmediately() {
        // Gboard / Pinyin IMEs deliver "c" via setComposingText, never commitText.
        val action = LiveTextInput.processChange(text = "C", isComposing = true, hasActiveModifiers = true)
        assertEquals("", action.nextText)
        assertNull(action.textToSend)
        assertEquals("c", action.shortcutKey)
        assertTrue(action.consumeModifiers)
    }

    @Test fun composingMultiCharacterTextStillDefersWithLatchedModifier() {
        val action = LiveTextInput.processChange(text = "ni", isComposing = true, hasActiveModifiers = true)
        assertEquals("ni", action.nextText)
        assertNull(action.shortcutKey)
        assertFalse(action.consumeModifiers)
    }

    @Test fun punctuationAndSpaceWithLatchedModifierBecomeShortcuts() {
        val slash = LiveTextInput.processChange(text = "/", isComposing = false, hasActiveModifiers = true)
        assertEquals("/", slash.shortcutKey)
        assertNull(slash.textToSend)
        assertTrue(slash.consumeModifiers)

        val space = LiveTextInput.processChange(text = " ", isComposing = false, hasActiveModifiers = true)
        assertEquals("space", space.shortcutKey)
        assertNull(space.textToSend)

        val plain = LiveTextInput.processChange(text = "/", isComposing = false, hasActiveModifiers = false)
        assertEquals("/", plain.textToSend)
        assertNull(plain.shortcutKey)
    }

    @Test fun imeConnectionFiresShortcutFromComposingTextWhenModifiersLatched() {
        val state = ImeConnectionState()
        val action = state.onSetComposingText("c", hasActiveModifiers = true)
        assertEquals("c", action?.shortcutKey)
        assertTrue(action?.consumeModifiers == true)
        assertFalse(state.isComposing())
        assertNull(state.onFinishComposingText(hasActiveModifiers = false))

        val plain = ImeConnectionState()
        assertNull(plain.onSetComposingText("c", hasActiveModifiers = false))
        assertTrue(plain.isComposing())
    }

    @Test fun imeInputTypeDisablesCompositionWhileModifiersLatched() {
        val latched = RemoteImeInputPolicy.inputType(modifiersLatched = true)
        val direct = RemoteImeInputPolicy.inputType(modifiersLatched = false, directInput = true)
        val normal = RemoteImeInputPolicy.inputType(modifiersLatched = false)
        assertEquals(android.text.InputType.TYPE_CLASS_TEXT, normal)
        assertEquals(android.text.InputType.TYPE_CLASS_TEXT, latched and android.text.InputType.TYPE_MASK_CLASS)
        assertTrue(latched and android.text.InputType.TYPE_TEXT_VARIATION_VISIBLE_PASSWORD != 0)
        assertTrue(latched and android.text.InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS != 0)
        assertEquals(latched, direct)

        val directOpts = RemoteImeInputPolicy.imeOptions(modifiersLatched = false, directInput = true)
        assertTrue(directOpts and android.view.inputmethod.EditorInfo.IME_FLAG_FORCE_ASCII != 0)
        assertTrue(directOpts and android.view.inputmethod.EditorInfo.IME_FLAG_NO_PERSONALIZED_LEARNING != 0)

        assertTrue(
            RemoteImeInputPolicy.shouldRestartImeAfterFinish(
                LiveInputAction(nextText = "", textToSend = "mima"),
            ),
        )
        assertFalse(RemoteImeInputPolicy.shouldRestartImeAfterFinish(null))
        assertFalse(RemoteImeInputPolicy.shouldRestartImeAfterFinish(LiveInputAction(nextText = "")))
    }
}
