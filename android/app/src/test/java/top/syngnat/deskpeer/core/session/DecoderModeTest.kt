package top.syngnat.deskpeer.core.session

import org.junit.Assert.assertEquals
import org.junit.Test

class DecoderModeTest {
    @Test
    fun parsesPersistedModesAndMigratesLegacySoftwareFlag() {
        assertEquals(DecoderMode.AUTO, DecoderMode.fromPref(null))
        assertEquals(DecoderMode.AUTO, DecoderMode.fromPref(""))
        assertEquals(DecoderMode.AUTO, DecoderMode.fromPref("unknown"))
        assertEquals(DecoderMode.AUTO, DecoderMode.fromPref("auto"))
        assertEquals(DecoderMode.HARDWARE, DecoderMode.fromPref(" hardware "))
        assertEquals(DecoderMode.SOFTWARE, DecoderMode.fromPref("SOFTWARE"))
        assertEquals(DecoderMode.SOFTWARE, DecoderMode.fromPref(null, legacyForceSoftware = true))
    }

    @Test
    fun persistedModeWinsOverLegacyFlag() {
        assertEquals(DecoderMode.AUTO, DecoderMode.fromPref("auto", legacyForceSoftware = true))
        assertEquals(DecoderMode.HARDWARE, DecoderMode.fromPref("hardware", legacyForceSoftware = true))
        assertEquals(DecoderMode.SOFTWARE, DecoderMode.fromPref("software", legacyForceSoftware = false))
    }
}