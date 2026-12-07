package top.syngnat.deskpeer.host.core

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import top.syngnat.deskpeer.core.security.HostPinHasher
import top.syngnat.deskpeer.core.security.HostSettings
import top.syngnat.deskpeer.core.security.IdentityManager
import top.syngnat.deskpeer.core.security.IdentityMaterial
import top.syngnat.deskpeer.core.security.IdentityStorage

class HostTargetIdentityStoreTest {
    private class FakeIdentityStorage : IdentityStorage {
        var controller: IdentityMaterial? = null
        var target: IdentityMaterial? = null
        var targetDevId: String? = null
        var shareDevId: String? = null
        var settings: HostSettings = HostSettings()

        override fun loadIdentity(): IdentityMaterial? = controller
        override fun saveIdentity(identity: IdentityMaterial) { controller = identity }
        override fun loadTargetIdentity(): IdentityMaterial? = target
        override fun saveTargetIdentity(identity: IdentityMaterial) { target = identity }
        override fun loadTargetDeviceId(): String? = targetDevId
        override fun saveTargetDeviceId(deviceId: String?) { targetDevId = deviceId }
        override fun loadShareDeviceId(): String? = shareDevId
        override fun saveShareDeviceId(deviceId: String?) { shareDevId = deviceId }
        override fun loadHostSettings(): HostSettings = settings
        override fun saveHostSettings(settings: HostSettings) { this.settings = settings }
    }

    @Test fun targetIdentityIsDecoupledFromControllerAndRoundTripsPinAndSdpSignature() {
        val store = FakeIdentityStorage()
        val manager = IdentityManager(store)

        val controllerBundle = manager.publicBundle()
        val targetBundle = manager.targetPublicBundle()
        assertNotEquals(controllerBundle, targetBundle)
        assertTrue(manager.hasEd25519PublicKey(controllerBundle))
        assertTrue(manager.hasEd25519PublicKey(targetBundle))
        assertEquals(targetBundle, manager.targetPublicBundle())

        val ctx = manager.sessionContext("sess-42", "ctrl-1", "target-1")
        val encrypted = manager.encryptUnattendedPin("019283", targetBundle, ctx)
        assertEquals("019283", manager.decryptUnattendedPin(encrypted, ctx))

        val wrongCtxFailed = runCatching {
            manager.decryptUnattendedPin(encrypted, manager.sessionContext("sess-99", "ctrl-1", "target-1"))
        }.isFailure
        assertTrue(wrongCtxFailed)

        val sampleSdp = "v=0\r\na=fingerprint:sha-256 AA:BB:CC:DD\r\n"
        val sig = manager.signTargetSdpFingerprint("sess-42", "target-1", "ctrl-1", "answer", sampleSdp)
        assertTrue(manager.verifySdpFingerprint(targetBundle, "sess-42", "target-1", "ctrl-1", "answer", sampleSdp, sig))
        assertFalse(manager.verifySdpFingerprint(controllerBundle, "sess-42", "target-1", "ctrl-1", "answer", sampleSdp, sig))
    }

    @Test fun hostPinHasherHashesAndVerifiesSixDigitPinsAndRejectsInvalidInputs() {
        val (hash, salt) = HostPinHasher.hashPin("482910")
        assertTrue(HostPinHasher.verifyPin("482910", hash, salt))
        assertFalse(HostPinHasher.verifyPin("482911", hash, salt))
        assertFalse(HostPinHasher.verifyPin("12345", hash, salt))
        assertFalse(HostPinHasher.verifyPin("abcdef", hash, salt))
        assertFalse(HostPinHasher.verifyPin("482910", "", salt))

        val defaults = HostSettings()
        assertEquals(HostBackendPreference.AUTO, defaults.backendPreference)
        assertFalse(defaults.hasUnattendedPin)
        assertTrue(defaults.allowTrustedSameAccount)
        assertTrue(defaults.rightClickBack)
        assertFalse(defaults.allowRootSystemFs)
    }
}
