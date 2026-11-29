package top.syngnat.deskpeer.core.security

import kotlinx.serialization.encodeToString
import org.bouncycastle.crypto.digests.SHA256Digest
import org.bouncycastle.crypto.generators.HKDFBytesGenerator
import org.bouncycastle.crypto.params.Ed25519PrivateKeyParameters
import org.bouncycastle.crypto.params.HKDFParameters
import org.bouncycastle.crypto.params.X25519PrivateKeyParameters
import org.bouncycastle.crypto.params.X25519PublicKeyParameters
import top.syngnat.deskpeer.core.model.EncryptedMessage
import top.syngnat.deskpeer.core.model.PublicKeyBundle
import top.syngnat.deskpeer.core.model.Wire
import java.security.SecureRandom
import java.util.Base64
import javax.crypto.Cipher
import javax.crypto.spec.GCMParameterSpec
import javax.crypto.spec.SecretKeySpec

data class GeneratedIdentity(
    val ed25519Private: String,
    val ed25519Public: String,
    val x25519Private: String,
    val x25519Public: String,
    val createdAt: Long,
)

object SecureMessageCrypto {
    fun generateIdentity(random: SecureRandom = SecureRandom()): GeneratedIdentity {
        val edPrivate = Ed25519PrivateKeyParameters(random)
        val xPrivate = X25519PrivateKeyParameters(random)
        return GeneratedIdentity(
            ed25519Private = encodeRaw(edPrivate.encoded),
            ed25519Public = encodeRaw(edPrivate.generatePublicKey().encoded),
            x25519Private = encodeRaw(xPrivate.encoded),
            x25519Public = encodeRaw(xPrivate.generatePublicKey().encoded),
            createdAt = System.currentTimeMillis(),
        )
    }

    fun publicBundle(identity: GeneratedIdentity): String = Wire.json.encodeToString(
        PublicKeyBundle(identity.ed25519Public, identity.x25519Public),
    )

    fun encrypt(publicBundle: String, plaintext: ByteArray, context: String, random: SecureRandom = SecureRandom()): String {
        val bundle = Wire.json.decodeFromString<PublicKeyBundle>(publicBundle)
        val remote = X25519PublicKeyParameters(decodeRaw(bundle.x25519), 0)
        val ephemeral = X25519PrivateKeyParameters(random)
        val ephemeralPublic = ephemeral.generatePublicKey()
        val shared = ByteArray(32)
        ephemeral.generateSecret(remote, shared, 0)
        val key = deriveKey(shared, "deskpeer-unattended-v1\u0000$context")
        try {
            val nonce = ByteArray(12).also(random::nextBytes)
            val cipher = Cipher.getInstance("AES/GCM/NoPadding")
            cipher.init(Cipher.ENCRYPT_MODE, SecretKeySpec(key, "AES"), GCMParameterSpec(128, nonce))
            cipher.updateAAD(context.toByteArray(Charsets.UTF_8))
            val ciphertext = cipher.doFinal(plaintext)
            val envelope = EncryptedMessage(
                ephemeral = encodeRaw(ephemeralPublic.encoded),
                nonce = encodeRaw(nonce),
                ciphertext = encodeRaw(ciphertext),
            )
            return encodeRaw(Wire.json.encodeToString(envelope).toByteArray(Charsets.UTF_8))
        } finally {
            shared.fill(0)
            key.fill(0)
        }
    }

    fun decrypt(identity: GeneratedIdentity, encoded: String, context: String): ByteArray {
        val envelope = Wire.json.decodeFromString<EncryptedMessage>(
            decodeRaw(encoded).toString(Charsets.UTF_8),
        )
        val local = X25519PrivateKeyParameters(decodeRaw(identity.x25519Private), 0)
        val remote = X25519PublicKeyParameters(decodeRaw(envelope.ephemeral), 0)
        val shared = ByteArray(32)
        local.generateSecret(remote, shared, 0)
        val key = deriveKey(shared, "deskpeer-unattended-v1\u0000$context")
        try {
            val cipher = Cipher.getInstance("AES/GCM/NoPadding")
            cipher.init(
                Cipher.DECRYPT_MODE,
                SecretKeySpec(key, "AES"),
                GCMParameterSpec(128, decodeRaw(envelope.nonce)),
            )
            cipher.updateAAD(context.toByteArray(Charsets.UTF_8))
            return cipher.doFinal(decodeRaw(envelope.ciphertext))
        } finally {
            shared.fill(0)
            key.fill(0)
        }
    }

    fun sessionContext(sessionId: String, controllerId: String, targetId: String): String =
        "$sessionId:$controllerId:$targetId"

    private fun deriveKey(shared: ByteArray, context: String): ByteArray {
        val hkdf = HKDFBytesGenerator(SHA256Digest())
        hkdf.init(HKDFParameters(shared, null, context.toByteArray(Charsets.UTF_8)))
        return ByteArray(32).also { hkdf.generateBytes(it, 0, it.size) }
    }

    fun encodeRaw(bytes: ByteArray): String =
        Base64.getEncoder().withoutPadding().encodeToString(bytes)

    fun decodeRaw(value: String): ByteArray = Base64.getDecoder().decode(value)
}
