package top.syngnat.deskpeer.core.security

import kotlinx.serialization.decodeFromString
import top.syngnat.deskpeer.core.model.PublicKeyBundle

class IdentityManager(private val secureStore: IdentityStorage) {
    fun publicBundle(): String = SecureMessageCrypto.publicBundle(loadOrCreate().toCryptoIdentity())

    fun targetPublicBundle(): String = SecureMessageCrypto.publicBundle(loadOrCreateTarget().toCryptoIdentity())

    fun encryptUnattendedPin(pin: String, targetPublicBundle: String, context: String): String {
        require(pin.length == 6 && pin.all(Char::isDigit)) { "PIN must be exactly 6 digits" }
        runCatching {
            top.syngnat.deskpeer.core.model.Wire.json.decodeFromString<PublicKeyBundle>(targetPublicBundle)
        }.getOrElse { throw IllegalArgumentException("Target device encryption key is invalid") }
        return SecureMessageCrypto.encrypt(
            publicBundle = targetPublicBundle,
            plaintext = pin.toByteArray(Charsets.UTF_8),
            context = context,
        )
    }

    fun decryptUnattendedPin(encoded: String, context: String): String {
        val raw = SecureMessageCrypto.decrypt(
            identity = loadOrCreateTarget().toCryptoIdentity(),
            encoded = encoded,
            context = context,
        )
        try {
            return String(raw, Charsets.UTF_8)
        } finally {
            raw.fill(0)
        }
    }

    fun sessionContext(sessionId: String, controllerId: String, targetId: String): String =
        SecureMessageCrypto.sessionContext(sessionId, controllerId, targetId)

    fun hasEd25519PublicKey(publicBundle: String): Boolean =
        SecureMessageCrypto.hasEd25519PublicKey(publicBundle)

    fun signSdpFingerprint(
        sessionId: String,
        fromDeviceId: String,
        toDeviceId: String,
        role: String,
        sdp: String,
    ): String = SecureMessageCrypto.signSdpFingerprint(
        identity = loadOrCreate().toCryptoIdentity(),
        sessionId = sessionId,
        fromDeviceId = fromDeviceId,
        toDeviceId = toDeviceId,
        role = role,
        sdp = sdp,
    )

    fun signTargetSdpFingerprint(
        sessionId: String,
        fromDeviceId: String,
        toDeviceId: String,
        role: String,
        sdp: String,
    ): String = SecureMessageCrypto.signSdpFingerprint(
        identity = loadOrCreateTarget().toCryptoIdentity(),
        sessionId = sessionId,
        fromDeviceId = fromDeviceId,
        toDeviceId = toDeviceId,
        role = role,
        sdp = sdp,
    )

    fun verifySdpFingerprint(
        publicBundle: String,
        sessionId: String,
        fromDeviceId: String,
        toDeviceId: String,
        role: String,
        sdp: String,
        signature: String,
    ): Boolean = SecureMessageCrypto.verifySdpFingerprint(
        publicBundle = publicBundle,
        sessionId = sessionId,
        fromDeviceId = fromDeviceId,
        toDeviceId = toDeviceId,
        role = role,
        sdp = sdp,
        signature = signature,
    )

    @Synchronized
    private fun loadOrCreate(): IdentityMaterial {
        secureStore.loadIdentity()?.let { existing ->
            if (SecureMessageCrypto.isValidIdentity(existing.toCryptoIdentity())) return existing
        }
        val identity = generateMaterial()
        secureStore.saveIdentity(identity)
        return identity
    }

    @Synchronized
    private fun loadOrCreateTarget(): IdentityMaterial {
        secureStore.loadTargetIdentity()?.let { existing ->
            if (SecureMessageCrypto.isValidIdentity(existing.toCryptoIdentity())) return existing
        }
        val identity = generateMaterial()
        secureStore.saveTargetIdentity(identity)
        return identity
    }

    private fun generateMaterial(): IdentityMaterial {
        val generated = SecureMessageCrypto.generateIdentity()
        return IdentityMaterial(
            ed25519Private = generated.ed25519Private,
            ed25519Public = generated.ed25519Public,
            x25519Private = generated.x25519Private,
            x25519Public = generated.x25519Public,
            createdAt = generated.createdAt,
        )
    }

    private fun IdentityMaterial.toCryptoIdentity(): GeneratedIdentity = GeneratedIdentity(
        ed25519Private = ed25519Private,
        ed25519Public = ed25519Public,
        x25519Private = x25519Private,
        x25519Public = x25519Public,
        createdAt = createdAt,
    )
}
