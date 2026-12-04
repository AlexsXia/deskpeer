package top.syngnat.deskpeer.core.net

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import top.syngnat.deskpeer.BuildConfig

class ServerUrlConfigTest {
    @Test
    fun defaultServerUrlIsHiddenFromEditableField() {
        assertTrue(ApiClient.isDefaultServerUrl(""))
        assertTrue(ApiClient.isDefaultServerUrl("   "))
        assertTrue(ApiClient.isDefaultServerUrl(BuildConfig.DEFAULT_SERVER_URL))
        assertTrue(ApiClient.isDefaultServerUrl(BuildConfig.DEFAULT_SERVER_URL.uppercase() + "/"))
        assertFalse(ApiClient.isDefaultServerUrl("https://custom.example:8443"))

        assertEquals("", ApiClient.editableServerUrl(""))
        assertEquals("", ApiClient.editableServerUrl(BuildConfig.DEFAULT_SERVER_URL + "/"))
        assertEquals(
            "https://custom.example:8443",
            ApiClient.editableServerUrl("  https://custom.example:8443/ "),
        )
    }

    @Test
    fun legacyDefaultServerUrlsMigrateToCurrentDefault() {
        val currentDefault = ApiClient.validateAndNormalizeBaseUrl(BuildConfig.DEFAULT_SERVER_URL)
        val legacyUrls = listOf(
            "https://signal.syngnat.top:8443",
            "HTTPS://SIGNAL.SYNGNAT.TOP:8443/",
            "https://signal.syngnat.top",
            "https://signal-direct.syngnat.top:8443",
            "https://signal-direct.syngnat.top/",
        )
        for (legacy in legacyUrls) {
            assertTrue("expected legacy URL recognized: $legacy", ApiClient.isLegacyDefaultServerUrl(legacy))
            assertTrue("expected legacy URL treated as default: $legacy", ApiClient.isDefaultServerUrl(legacy))
            assertEquals("expected legacy URL cleared in editable field: $legacy", "", ApiClient.editableServerUrl(legacy))
            assertEquals("expected legacy URL resolved to current default: $legacy", currentDefault, ApiClient.resolveBaseUrl(legacy))
        }
        assertFalse(ApiClient.isLegacyDefaultServerUrl("https://custom.example:8443"))
        assertFalse(ApiClient.isLegacyDefaultServerUrl(currentDefault))
        assertEquals("https://custom.example:8443", ApiClient.resolveBaseUrl("https://custom.example:8443/"))
    }
}
