package top.syngnat.deskpeer.core.update

import okhttp3.OkHttpClient
import okhttp3.Request
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.DataInputStream
import java.net.InetAddress
import java.net.ServerSocket
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicReference
import kotlin.concurrent.thread

class UpdateProxyConfigTest {

    @Test
    fun normalizeAndValidateParsesUrlsAndRejectsInvalidInputs() {
        val parsed = UpdateProxyConfig(
            mode = "MANUAL",
            address = "socks5h://alice:s3cr3t@127.0.0.1:1080/",
        ).normalized()
        assertEquals(UpdateProxyConfig.MODE_MANUAL, parsed.mode)
        assertEquals(UpdateProxyConfig.SCHEME_SOCKS5, parsed.scheme)
        assertEquals("127.0.0.1:1080", parsed.address)
        assertEquals("alice", parsed.username)
        assertEquals("s3cr3t", parsed.password)
        assertNull(parsed.validate())
        assertEquals("socks5://127.0.0.1:1080", parsed.displaySummary())
        assertFalse(parsed.displaySummary().contains("s3cr3t"))
        assertFalse(parsed.redactMessage("failed with s3cr3t").contains("s3cr3t"))

        val ipv6 = UpdateProxyConfig(mode = UpdateProxyConfig.MODE_MANUAL, address = "[::1]:7890")
        assertEquals("::1" to 7890, ipv6.parseHostPort())
        assertNull(ipv6.validate())

        listOf("", "127.0.0.1", "127.0.0.1:0", "127.0.0.1:70000", "bad host:7890").forEach { bad ->
            assertNotNull("expected error for $bad", UpdateProxyConfig(mode = UpdateProxyConfig.MODE_MANUAL, address = bad).validate())
        }
    }

    @Test
    fun socks5SocketFactoryPerformsRfc1929AuthAndRemoteDomainConnect() {
        val gotDomain = AtomicReference<String>()
        val gotPort = AtomicReference<Int>()
        val gotUserPass = AtomicReference<String>()
        val okHttpHit = AtomicBoolean(false)

        val server = ServerSocket(0, 1, InetAddress.getByName("127.0.0.1"))
        val proxyPort = server.localPort
        val worker = thread(start = true) {
            server.use { srv ->
                srv.accept().use { sock ->
                    val inp = DataInputStream(sock.getInputStream())
                    val out = sock.getOutputStream()
                    // 1. Greeting: VER=5, NMETHODS=2, [0x00, 0x02]
                    assertEquals(5, inp.readUnsignedByte())
                    val nMethods = inp.readUnsignedByte()
                    val methods = ByteArray(nMethods)
                    inp.readFully(methods)
                    // Require username/password auth (0x02)
                    out.write(byteArrayOf(0x05, 0x02))
                    out.flush()

                    // 2. RFC 1929 auth
                    assertEquals(1, inp.readUnsignedByte())
                    val uLen = inp.readUnsignedByte()
                    val uBytes = ByteArray(uLen)
                    inp.readFully(uBytes)
                    val pLen = inp.readUnsignedByte()
                    val pBytes = ByteArray(pLen)
                    inp.readFully(pBytes)
                    gotUserPass.set("${String(uBytes)}:${String(pBytes)}")
                    out.write(byteArrayOf(0x01, 0x00))
                    out.flush()

                    // 3. CONNECT request with ATYP=0x03 remote domain name
                    assertEquals(5, inp.readUnsignedByte())
                    assertEquals(1, inp.readUnsignedByte())
                    assertEquals(0, inp.readUnsignedByte())
                    val atyp = inp.readUnsignedByte()
                    assertEquals(3, atyp)
                    val dLen = inp.readUnsignedByte()
                    val dBytes = ByteArray(dLen)
                    inp.readFully(dBytes)
                    gotDomain.set(String(dBytes))
                    gotPort.set(inp.readUnsignedShort())

                    // Reply success (0x00)
                    out.write(byteArrayOf(0x05, 0x00, 0x00, 0x01, 127, 0, 0, 1, 0, 80))
                    out.flush()

                    // Serve minimal HTTP 200 over the tunneled stream
                    val reqLine = sock.getInputStream().bufferedReader().readLine()
                    if (reqLine?.startsWith("GET ") == true) {
                        okHttpHit.set(true)
                    }
                    val resp = "HTTP/1.1 200 OK\r\nContent-Length: 2\r\nConnection: close\r\n\r\nOK"
                    out.write(resp.toByteArray())
                    out.flush()
                }
            }
        }

        val cfg = UpdateProxyConfig(
            mode = UpdateProxyConfig.MODE_MANUAL,
            scheme = UpdateProxyConfig.SCHEME_SOCKS5,
            address = "127.0.0.1:$proxyPort",
            username = "bob",
            password = "pw!",
        )
        val client = cfg.applyTo(
            OkHttpClient.Builder()
                .connectTimeout(5, TimeUnit.SECONDS)
                .readTimeout(5, TimeUnit.SECONDS),
        ).build()

        val req = Request.Builder().url("http://updates.example.test/check").build()
        client.newCall(req).execute().use { resp ->
            assertEquals(200, resp.code)
            assertEquals("OK", resp.body?.string())
        }
        worker.join(3000)
        assertTrue(okHttpHit.get())
        assertEquals("bob:pw!", gotUserPass.get())
        assertEquals("updates.example.test", gotDomain.get())
        assertEquals(80, gotPort.get())
    }
}
