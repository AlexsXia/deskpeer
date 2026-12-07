package top.syngnat.deskpeer.host.privileged

import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Test
import top.syngnat.deskpeer.host.privileged.client.PrivilegedAuthHandshake
import top.syngnat.deskpeer.host.privileged.client.PrivilegedFrameProtocol
import java.io.ByteArrayInputStream
import java.io.IOException
import java.nio.ByteBuffer
import java.nio.ByteOrder

class PrivilegedAuthHandshakeTest {
    @Test
    fun acceptsMatchingUidAndSecret() {
        val secret = PrivilegedAuthHandshake.generateSecret()
        assertEquals(PrivilegedAuthHandshake.SECRET_BYTES, secret.size)
        val result = PrivilegedAuthHandshake.verifyPeer(
            peerUid = 10234,
            expectedAppUid = 10234,
            receivedSecret = secret.copyOf(),
            expectedSecret = secret,
        )
        assertEquals(PrivilegedAuthHandshake.Result.ACCEPTED, result)
    }

    @Test
    fun rejectsWrongUidEvenWithValidSecret() {
        val secret = PrivilegedAuthHandshake.generateSecret()
        val result = PrivilegedAuthHandshake.verifyPeer(
            peerUid = 10999,
            expectedAppUid = 10234,
            receivedSecret = secret.copyOf(),
            expectedSecret = secret,
        )
        assertEquals(PrivilegedAuthHandshake.Result.WRONG_UID, result)
    }

    @Test
    fun rejectsInvalidExpectedUidAndRootUidZero() {
        val secret = PrivilegedAuthHandshake.generateSecret()
        assertEquals(
            PrivilegedAuthHandshake.Result.INVALID_EXPECTED_UID,
            PrivilegedAuthHandshake.verifyPeer(-1, -1, secret, secret),
        )
        assertEquals(
            PrivilegedAuthHandshake.Result.INVALID_EXPECTED_UID,
            PrivilegedAuthHandshake.verifyPeer(0, 0, secret, secret),
        )
        assertEquals(
            PrivilegedAuthHandshake.Result.INVALID_EXPECTED_UID,
            PrivilegedAuthHandshake.verifyPeer(10234, 0, secret, secret),
        )
        assertEquals(
            PrivilegedAuthHandshake.Result.WRONG_UID,
            PrivilegedAuthHandshake.verifyPeer(0, 10234, secret, secret),
        )
        assertEquals(
            PrivilegedAuthHandshake.Result.INVALID_EXPECTED_UID,
            PrivilegedAuthHandshake.verifyPeerUid(0, 0),
        )
        assertEquals(
            PrivilegedAuthHandshake.Result.WRONG_UID,
            PrivilegedAuthHandshake.verifyPeerUid(0, 10234),
        )
        assertEquals(
            PrivilegedAuthHandshake.Result.ACCEPTED,
            PrivilegedAuthHandshake.verifyPeerUid(10234, 10234),
        )
    }

    @Test
    fun readAuthFrameAcceptsSmallPayloadsAndRejectsOver256Bytes() {
        val valid = PrivilegedFrameProtocol.encode(
            PrivilegedFrameProtocol.Frame(
                type = PrivilegedFrameProtocol.TYPE_AUTH,
                payload = PrivilegedAuthHandshake.generateSecret(),
            ),
        )
        val decoded = PrivilegedFrameProtocol.readAuthFrame(ByteArrayInputStream(valid))
        assertNotNull(decoded)
        assertEquals(PrivilegedFrameProtocol.TYPE_AUTH, decoded!!.type)
        assertEquals(PrivilegedAuthHandshake.SECRET_BYTES, decoded.payload.size)

        val maxAllowed = PrivilegedFrameProtocol.encode(
            PrivilegedFrameProtocol.Frame(
                type = PrivilegedFrameProtocol.TYPE_AUTH,
                payload = ByteArray(PrivilegedFrameProtocol.MAX_AUTH_PAYLOAD_BYTES),
            ),
        )
        assertEquals(
            PrivilegedFrameProtocol.MAX_AUTH_PAYLOAD_BYTES,
            PrivilegedFrameProtocol.readAuthFrame(ByteArrayInputStream(maxAllowed))!!.payload.size,
        )

        val tooBig257 = PrivilegedFrameProtocol.encode(
            PrivilegedFrameProtocol.Frame(
                type = PrivilegedFrameProtocol.TYPE_AUTH,
                payload = ByteArray(PrivilegedFrameProtocol.MAX_AUTH_PAYLOAD_BYTES + 1),
            ),
        )
        assertThrowsIO { PrivilegedFrameProtocol.readAuthFrame(ByteArrayInputStream(tooBig257)) }

        // Header-only 1 MiB claim must be rejected immediately without reading or allocating payload.
        val fakeLargeHeader = valid.copyOf(PrivilegedFrameProtocol.HEADER_SIZE)
        ByteBuffer.wrap(fakeLargeHeader, 28, 4).order(ByteOrder.BIG_ENDIAN).putInt(1024 * 1024)
        assertThrowsIO { PrivilegedFrameProtocol.readAuthFrame(ByteArrayInputStream(fakeLargeHeader)) }
    }

    @Test
    fun rejectsWrongSecretAndWrongLength() {
        val secret = PrivilegedAuthHandshake.generateSecret()
        val tampered = secret.copyOf().apply { this[31] = (this[31].toInt() xor 0x01).toByte() }

        assertEquals(
            PrivilegedAuthHandshake.Result.WRONG_SECRET,
            PrivilegedAuthHandshake.verifyPeer(10234, 10234, tampered, secret),
        )
        assertEquals(
            PrivilegedAuthHandshake.Result.INVALID_SECRET_LENGTH,
            PrivilegedAuthHandshake.verifyPeer(10234, 10234, secret.copyOf(16), secret),
        )
        assertEquals(
            PrivilegedAuthHandshake.Result.INVALID_SECRET_LENGTH,
            PrivilegedAuthHandshake.verifyPeer(10234, 10234, ByteArray(0), secret),
        )
    }

    @Test
    fun hexEncodingRoundTripsAndRejectsMalformedInput() {
        val secret = PrivilegedAuthHandshake.generateSecret()
        val hex = PrivilegedAuthHandshake.encodeSecretHex(secret)
        assertEquals(64, hex.length)
        val decoded = PrivilegedAuthHandshake.decodeSecretHex(hex)
        assertNotNull(decoded)
        assertArrayEquals(secret, decoded)

        assertNull(PrivilegedAuthHandshake.decodeSecretHex("abcd"))
        assertNull(PrivilegedAuthHandshake.decodeSecretHex("z".repeat(64)))
    }

    private fun assertThrowsIO(block: () -> Unit) {
        try {
            block()
            fail("expected IOException")
        } catch (ex: Throwable) {
            assertTrue("unexpected exception ${ex.javaClass.name}", ex is IOException)
        }
    }
}
