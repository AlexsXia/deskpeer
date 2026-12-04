package top.syngnat.deskpeer.core.security

import org.bouncycastle.crypto.params.Ed25519PrivateKeyParameters
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class SecureMessageCryptoTest {
    @Test fun unattendedPinRoundTrips() {
        val target = SecureMessageCrypto.generateIdentity()
        val publicBundle = SecureMessageCrypto.publicBundle(target)
        assertFalse(publicBundle.contains("x25519_private"))
        val context = SecureMessageCrypto.sessionContext("session-1", "controller-1", "target-1")
        val encrypted = SecureMessageCrypto.encrypt(publicBundle, "123456".toByteArray(), context)
        assertFalse(encrypted.contains("="))
        val decrypted = SecureMessageCrypto.decrypt(target, encrypted, context)
        assertArrayEquals("123456".toByteArray(), decrypted)
    }

    @Test fun rejectsDifferentSessionContext() {
        val target = SecureMessageCrypto.generateIdentity()
        val bundle = SecureMessageCrypto.publicBundle(target)
        val encrypted = SecureMessageCrypto.encrypt(bundle, "123456".toByteArray(), "session-1:controller-1:target-1")
        assertThrows(Exception::class.java) {
            SecureMessageCrypto.decrypt(target, encrypted, "session-2:controller-1:target-1")
        }
    }

    @Test fun extractsSortsAndDedupesSdpFingerprints() {
        val sdp = listOf(
            "v=0",
            "m=video 9 UDP/TLS/RTP/SAVPF 96",
            "A=Fingerprint:SHA-256 aa:bb:cc:dd",
            "m=application 9 UDP/DTLS/SCTP webrtc-datachannel",
            "a=fingerprint:sha-512 11:22:33",
            "a=fingerprint:sha-256 AA:BB:CC:DD",
        ).joinToString("\r\n")
        val extracted = SecureMessageCrypto.extractSdpFingerprints(sdp)
        assertEquals(
            listOf(
                "a=fingerprint:sha-256 AA:BB:CC:DD",
                "a=fingerprint:sha-512 11:22:33",
            ),
            extracted,
        )
    }

    @Test fun sdpFingerprintSignVerifyAndRejectsTampering() {
        val signer = SecureMessageCrypto.generateIdentity()
        val other = SecureMessageCrypto.generateIdentity()
        val bundle = SecureMessageCrypto.publicBundle(signer)
        val otherBundle = SecureMessageCrypto.publicBundle(other)
        assertTrue(SecureMessageCrypto.hasEd25519PublicKey(bundle))
        assertFalse(SecureMessageCrypto.hasEd25519PublicKey("x25519-public"))

        val sdp = "v=0\r\na=fingerprint:sha-256 01:02:03:04\r\n"
        val sig = SecureMessageCrypto.signSdpFingerprint(signer, "sess-1", "ctrl-1", "agent-1", "offer", sdp)
        assertTrue(SecureMessageCrypto.verifySdpFingerprint(bundle, "sess-1", "ctrl-1", "agent-1", "offer", sdp, sig))
        assertFalse(
            SecureMessageCrypto.verifySdpFingerprint(
                bundle,
                "sess-1",
                "ctrl-1",
                "agent-1",
                "offer",
                "v=0\r\na=fingerprint:sha-256 FF:EE:DD:CC\r\n",
                sig,
            ),
        )
        assertFalse(SecureMessageCrypto.verifySdpFingerprint(bundle, "sess-2", "ctrl-1", "agent-1", "offer", sdp, sig))
        assertFalse(SecureMessageCrypto.verifySdpFingerprint(bundle, "sess-1", "ctrl-1", "agent-1", "answer", sdp, sig))
        assertFalse(SecureMessageCrypto.verifySdpFingerprint(otherBundle, "sess-1", "ctrl-1", "agent-1", "offer", sdp, sig))
        assertFalse(SecureMessageCrypto.verifySdpFingerprint(bundle, "sess-1", "ctrl-1", "agent-1", "offer", sdp, ""))
    }

    @Test fun sdpFingerprintDeterministicVectorMatchesGo() {
        val seed = ByteArray(32) { (it + 1).toByte() }
        val priv = Ed25519PrivateKeyParameters(seed, 0)
        val identity = GeneratedIdentity(
            ed25519Private = SecureMessageCrypto.encodeRaw(seed),
            ed25519Public = SecureMessageCrypto.encodeRaw(priv.generatePublicKey().encoded),
            x25519Private = "",
            x25519Public = "",
            createdAt = 0L,
        )
        val bundle = SecureMessageCrypto.publicBundle(identity)
        val sdp = "v=0\r\na=fingerprint:sha-256 AA:BB:CC:DD\r\n"
        val sig = SecureMessageCrypto.signSdpFingerprint(identity, "sess-vec", "ctrl-1", "agent-1", "offer", sdp)
        assertEquals(
            "EcxQM19fxk/GA/IZvPZ4uGMpkbAM6BK5Iai5zxG9pDW9VWeXVsJ5R3OfvYPxbU+Jkx5DGxUjAlpwTrzmOcMhCQ",
            sig,
        )
        assertTrue(SecureMessageCrypto.verifySdpFingerprint(bundle, "sess-vec", "ctrl-1", "agent-1", "offer", sdp, sig))
    }

    @Test fun validatesIdentityCompletenessAndKeypairConsistency() {
        val valid = SecureMessageCrypto.generateIdentity()
        val other = SecureMessageCrypto.generateIdentity()
        assertTrue(SecureMessageCrypto.isValidIdentity(valid))
        assertFalse(SecureMessageCrypto.isValidIdentity(valid.copy(ed25519Private = "")))
        assertFalse(SecureMessageCrypto.isValidIdentity(valid.copy(ed25519Public = "")))
        assertFalse(SecureMessageCrypto.isValidIdentity(valid.copy(x25519Private = "")))
        assertFalse(SecureMessageCrypto.isValidIdentity(valid.copy(x25519Public = "")))
        assertFalse(SecureMessageCrypto.isValidIdentity(valid.copy(ed25519Private = "not-base64!")))
        assertFalse(SecureMessageCrypto.isValidIdentity(valid.copy(ed25519Public = other.ed25519Public)))
        assertFalse(SecureMessageCrypto.isValidIdentity(valid.copy(x25519Public = other.x25519Public)))
    }
}
