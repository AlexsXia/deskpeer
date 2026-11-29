package top.syngnat.deskpeer.core.model

import kotlinx.serialization.decodeFromString
import kotlinx.serialization.encodeToString
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ProtocolModelsTest {
    @Test fun envelopeRoundTripsSessionRequest() {
        val payload = SessionRequestPayload(mode = Wire.MODE_ATTENDED, capabilities = listOf("screen", "input"))
        val envelope = protocolEnvelope(
            type = Wire.TYPE_SESSION_REQUEST,
            sessionId = "session-1",
            deviceId = "device-1",
            targetDeviceId = "target-1",
            payload = payloadOf(payload),
        )
        val encoded = Wire.json.encodeToString(Envelope.serializer(), envelope)
        assertTrue(encoded.contains("\"v\":1"))
        assertTrue(encoded.contains("\"id\":\""))
        assertTrue(encoded.contains("\"ts\":"))
        val decoded = Wire.json.decodeFromString<Envelope>(encoded)
        val request = Wire.json.decodeFromString<SessionRequestPayload>(decoded.payload.toString())
        assertEquals(Wire.TYPE_SESSION_REQUEST, decoded.type)
        assertEquals(Wire.MODE_ATTENDED, request.mode)
        assertEquals(listOf("screen", "input"), request.capabilities)
    }

    @Test fun inputEventOmitsUnusedFields() {
        val encoded = Wire.json.encodeToString(InputEvent.serializer(), InputEvent(type = "text", text = "你好"))
        assertTrue(encoded.contains("\"text\""))
        assertFalse(encoded.contains("\"x\""))
        assertFalse(encoded.contains("null"))
    }

    @Test fun remoteCodeDisplayGroupsDigits() {
        assertEquals("123-456-789", top.syngnat.deskpeer.core.net.ApiClient.displayRemoteCode("123 456 789"))
    }
}
