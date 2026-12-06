package top.syngnat.deskpeer.core.session

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import top.syngnat.deskpeer.core.model.CustomIceConstants

class CustomIceFormHelperTest {
    @Test
    fun shouldShowCustomIceFieldsHidesInDefaultModeAndShowsInCustomModes() {
        assertFalse(shouldShowCustomIceFields(CustomIceConstants.MODE_OFF))
        assertFalse(shouldShowCustomIceFields(""))
        assertTrue(shouldShowCustomIceFields(CustomIceConstants.MODE_CUSTOM_ONLY))
        assertTrue(shouldShowCustomIceFields(CustomIceConstants.MODE_MERGE))
    }

    @Test
    fun shouldShowCustomIceActionsHidesOnlyWhenCleanServerDefault() {
        assertFalse(
            shouldShowCustomIceActions(
                mode = CustomIceConstants.MODE_OFF,
                savedMode = CustomIceConstants.MODE_OFF,
                draftNodes = emptyList(),
                stunText = "",
            ),
        )
        assertFalse(
            shouldShowCustomIceActions(
                mode = CustomIceConstants.MODE_OFF,
                savedMode = CustomIceConstants.MODE_OFF,
                draftNodes = emptyList(),
                stunText = "   ",
            ),
        )
    }

    @Test
    fun shouldShowCustomIceActionsStaysVisibleWhenSwitchingBackToOffOrCustomConfigured() {
        assertTrue(
            shouldShowCustomIceActions(
                mode = CustomIceConstants.MODE_OFF,
                savedMode = CustomIceConstants.MODE_CUSTOM_ONLY,
                draftNodes = emptyList(),
                stunText = "",
            ),
        )
        assertTrue(
            shouldShowCustomIceActions(
                mode = CustomIceConstants.MODE_OFF,
                savedMode = CustomIceConstants.MODE_MERGE,
                draftNodes = emptyList(),
                stunText = "",
            ),
        )
        assertTrue(
            shouldShowCustomIceActions(
                mode = CustomIceConstants.MODE_OFF,
                savedMode = CustomIceConstants.MODE_OFF,
                draftNodes = listOf(CustomTurnNodeDraft(address = "turn.example.com:3478")),
                stunText = "",
            ),
        )
        assertTrue(
            shouldShowCustomIceActions(
                mode = CustomIceConstants.MODE_OFF,
                savedMode = CustomIceConstants.MODE_OFF,
                draftNodes = emptyList(),
                stunText = "stun:turn.example.com:3478",
            ),
        )
        assertTrue(
            shouldShowCustomIceActions(
                mode = CustomIceConstants.MODE_CUSTOM_ONLY,
                savedMode = CustomIceConstants.MODE_OFF,
                draftNodes = emptyList(),
                stunText = "",
            ),
        )
    }

    @Test
    fun prepareCustomIceSubmitInOffModeIgnoresHiddenInvalidEditorDraft() {
        val hiddenBadEditor = CustomTurnNodeEditorState(
            address = "turn.example.com:3478",
            mbpsText = "99999",
        )
        val res = prepareCustomIceSubmit(
            mode = CustomIceConstants.MODE_OFF,
            stunText = "",
            nodes = emptyList(),
            editor = hiddenBadEditor,
        )
        assertTrue(res is PrepareCustomIceSubmitResult.Ready)
        val ready = res as PrepareCustomIceSubmitResult.Ready
        assertEquals(CustomIceConstants.MODE_OFF, ready.request.mode)
        assertTrue(ready.updatedNodes.isEmpty())
    }
}
