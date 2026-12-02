package top.syngnat.deskpeer.core.net

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class QrAuthParserTest {
    @Test
    fun extractsQrSessionIdFromSchemeUrlAndRawId() {
        assertEquals(
            "qr_1234567890",
            ApiClient.extractQrSessionId("deskpeer://qr-approve?id=qr_1234567890"),
        )
        assertEquals(
            "0123456789abcdef0123456789abcdef",
            ApiClient.extractQrSessionId("  deskpeer://qr-approve?id=0123456789abcdef0123456789abcdef&server=https://signal.syngnat.top  "),
        )
        assertEquals(
            "qr-session-42",
            ApiClient.extractQrSessionId("deskpeer://qr-auth?id=qr-session-42"),
        )
        assertEquals(
            "web-qr-9988",
            ApiClient.extractQrSessionId("https://signal.syngnat.top:8443/qr?id=web-qr-9988"),
        )
        assertEquals(
            "raw_qr_id_01",
            ApiClient.extractQrSessionId("raw_qr_id_01"),
        )
    }

    @Test
    fun rejectsEmptyOrInvalidQrPayloads() {
        assertNull(ApiClient.extractQrSessionId(""))
        assertNull(ApiClient.extractQrSessionId("   "))
        assertNull(ApiClient.extractQrSessionId("https://example.com/hello"))
        assertNull(ApiClient.extractQrSessionId("deskpeer://qr-approve?id=ab"))
        assertNull(ApiClient.extractQrSessionId("not a qr id with spaces"))
    }
}
