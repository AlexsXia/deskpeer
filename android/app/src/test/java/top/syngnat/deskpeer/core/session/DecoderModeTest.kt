package top.syngnat.deskpeer.core.session

import org.junit.Assert.assertEquals
import org.junit.Test

class DecoderModeTest {
    @Test
    fun parsesPersistedModesAndDefaultsAutoToHardware() {
        assertEquals(DecoderMode.HARDWARE, DecoderMode.fromPref(null))
        assertEquals(DecoderMode.HARDWARE, DecoderMode.fromPref(""))
        assertEquals(DecoderMode.HARDWARE, DecoderMode.fromPref("unknown"))
        assertEquals(DecoderMode.HARDWARE, DecoderMode.fromPref("auto"))
        assertEquals(DecoderMode.HARDWARE, DecoderMode.fromPref(" hardware "))
        assertEquals(DecoderMode.SOFTWARE, DecoderMode.fromPref("SOFTWARE"))
        assertEquals(DecoderMode.SOFTWARE, DecoderMode.fromPref(null, legacyForceSoftware = true))
        assertEquals(listOf(DecoderMode.HARDWARE, DecoderMode.SOFTWARE), DecoderMode.uiChoices)
    }

    @Test
    fun persistedModeWinsOverLegacyFlag() {
        assertEquals(DecoderMode.HARDWARE, DecoderMode.fromPref("auto", legacyForceSoftware = true))
        assertEquals(DecoderMode.HARDWARE, DecoderMode.fromPref("hardware", legacyForceSoftware = true))
        assertEquals(DecoderMode.SOFTWARE, DecoderMode.fromPref("software", legacyForceSoftware = false))
    }
}
