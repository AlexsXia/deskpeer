package top.syngnat.deskpeer.core.security

import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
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
}
