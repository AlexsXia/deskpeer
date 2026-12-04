package top.syngnat.deskpeer.core.session

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class InputMappingsTest {
    @Test fun systemActionFallbackShortcutsMatchTargetPlatform() {
        val winAll = InputMappings.systemActionFallbackShortcut("windows", InputMappings.SYSTEM_ACTION_SHOW_ALL_WINDOWS)
        assertEquals(listOf("win"), winAll?.modifiers)
        assertEquals("tab", winAll?.key)

        val winDesktop = InputMappings.systemActionFallbackShortcut("windows", InputMappings.SYSTEM_ACTION_SHOW_DESKTOP)
        assertEquals(listOf("win"), winDesktop?.modifiers)
        assertEquals("d", winDesktop?.key)

        val macAll = InputMappings.systemActionFallbackShortcut("darwin", InputMappings.SYSTEM_ACTION_SHOW_ALL_WINDOWS)
        assertEquals(listOf("ctrl"), macAll?.modifiers)
        assertEquals("up", macAll?.key)

        val macDesktop = InputMappings.systemActionFallbackShortcut("macos", InputMappings.SYSTEM_ACTION_SHOW_DESKTOP)
        assertEquals(emptyList<String>(), macDesktop?.modifiers)
        assertEquals("f11", macDesktop?.key)

        val linuxAll = InputMappings.systemActionFallbackShortcut("linux", InputMappings.SYSTEM_ACTION_SHOW_ALL_WINDOWS)
        assertEquals(emptyList<String>(), linuxAll?.modifiers)
        assertEquals("win", linuxAll?.key)

        val linuxDesktop = InputMappings.systemActionFallbackShortcut("linux", InputMappings.SYSTEM_ACTION_SHOW_DESKTOP)
        assertEquals(listOf("win"), linuxDesktop?.modifiers)
        assertEquals("d", linuxDesktop?.key)

        assertNull(InputMappings.systemActionFallbackShortcut("windows", "unknown"))
    }

    @Test fun resolveSystemActionDispatchPrefersControlChannelWhenAdvertised() {
        val advertised = setOf(
            InputMappings.SYSTEM_ACTION_SHOW_ALL_WINDOWS,
            InputMappings.SYSTEM_ACTION_SHOW_DESKTOP,
        )
        assertEquals(
            InputMappings.SystemActionDispatch.CONTROL_CHANNEL,
            InputMappings.resolveSystemActionDispatch(advertised, controlReady = true, action = InputMappings.SYSTEM_ACTION_SHOW_DESKTOP),
        )
        assertEquals(
            InputMappings.SystemActionDispatch.KEYBOARD_FALLBACK,
            InputMappings.resolveSystemActionDispatch(advertised, controlReady = false, action = InputMappings.SYSTEM_ACTION_SHOW_DESKTOP),
        )
        assertEquals(
            InputMappings.SystemActionDispatch.KEYBOARD_FALLBACK,
            InputMappings.resolveSystemActionDispatch(emptySet(), controlReady = true, action = InputMappings.SYSTEM_ACTION_SHOW_ALL_WINDOWS),
        )
    }
}
