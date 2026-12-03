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
}
