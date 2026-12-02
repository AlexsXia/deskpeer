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
}
