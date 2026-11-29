package top.syngnat.deskpeer.core.net

import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import kotlinx.coroutines.runBlocking
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import top.syngnat.deskpeer.core.security.SecureStore

@RunWith(AndroidJUnit4::class)
class ApiClientRequestTest {
    @Test
    fun guestJoinStopsAfterFirstSuccessfulResponse() = runBlocking {
        val server = MockWebServer()
        server.enqueue(
            MockResponse()
                .setResponseCode(200)
                .setHeader("Content-Type", "application/json")
                .setBody(
                    """{"device_id":"guest-1","token":"guest-token","expires_at":1893456000,"target":{"id":"target-1","name":"Test PC","platform":"windows","role":"target"}}""",
                ),
        )
        server.start()
        val api = ApiClient(SecureStore(InstrumentationRegistry.getInstrumentation().targetContext))
        try {
            api.configure(server.url("/").toString().trimEnd('/'))
            val result = api.joinGuest("123456789")
            assertEquals("guest-1", result.deviceId)
            assertEquals("target-1", result.target.id)
            assertEquals(1, server.requestCount)
            assertEquals("/api/v1/guest/join", server.takeRequest().path)
            assertTrue(api.signalUrl().startsWith("http://"))
            assertTrue(api.signalUrl().endsWith("/ws/guest"))
        } finally {
            server.shutdown()
        }
    }
}
