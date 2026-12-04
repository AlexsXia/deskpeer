package top.syngnat.deskpeer.core.security

import kotlinx.serialization.encodeToString
import org.bouncycastle.crypto.digests.SHA256Digest
import org.bouncycastle.crypto.generators.HKDFBytesGenerator
import org.bouncycastle.crypto.params.Ed25519PrivateKeyParameters
import org.bouncycastle.crypto.params.Ed25519PublicKeyParameters
import org.bouncycastle.crypto.params.HKDFParameters
import org.bouncycastle.crypto.params.X25519PrivateKeyParameters
import org.bouncycastle.crypto.params.X25519PublicKeyParameters
import org.bouncycastle.crypto.signers.Ed25519Signer
import top.syngnat.deskpeer.core.model.EncryptedMessage
import top.syngnat.deskpeer.core.model.PublicKeyBundle
import top.syngnat.deskpeer.core.model.Wire
import java.security.SecureRandom
import java.util.Base64
import java.util.Locale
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

    fun isValidIdentity(identity: GeneratedIdentity): Boolean = runCatching {
        if (identity.ed25519Private.isBlank() ||
            identity.ed25519Public.isBlank() ||
            identity.x25519Private.isBlank() ||
            identity.x25519Public.isBlank()
        ) {
            return false
        }
        val edSeed = decodeRawFlexible(identity.ed25519Private)
        val edPub = decodeRawFlexible(identity.ed25519Public)
        val xPrivRaw = decodeRawFlexible(identity.x25519Private)
        val xPub = decodeRawFlexible(identity.x25519Public)
        if (edSeed.size != 32 || edPub.size != 32 || xPrivRaw.size != 32 || xPub.size != 32) {
            return false
        }
        val edPriv = Ed25519PrivateKeyParameters(edSeed, 0)
        val xPriv = X25519PrivateKeyParameters(xPrivRaw, 0)
        edPriv.generatePublicKey().encoded.contentEquals(edPub) &&
            xPriv.generatePublicKey().encoded.contentEquals(xPub)
    }.getOrDefault(false)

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

    fun extractSdpFingerprints(sdp: String): List<String> {
        val prefix = "a=fingerprint:"
        val canonical = linkedSetOf<String>()
        sdp.split('\n').forEach { rawLine ->
            val line = rawLine.trimEnd('\r').trim()
            if (line.length < prefix.length || !line.startsWith(prefix, ignoreCase = true)) {
                return@forEach
            }
            val rest = line.substring(prefix.length).trim()
            val fields = if (rest.isEmpty()) emptyList() else rest.split(Regex("\\s+"))
            require(fields.size == 2 && fields[0].isNotEmpty() && fields[1].isNotEmpty()) {
                "malformed SDP fingerprint attribute"
            }
            canonical.add("$prefix${fields[0].lowercase(Locale.US)} ${fields[1].uppercase(Locale.US)}")
        }
        require(canonical.isNotEmpty()) { "sdp contains no DTLS fingerprint" }
        return canonical.sorted()
    }

    fun hasEd25519PublicKey(publicBundle: String): Boolean = runCatching {
        val trimmed = publicBundle.trim()
        if (trimmed.isEmpty()) return false
        val bundle = Wire.json.decodeFromString<PublicKeyBundle>(trimmed)
        decodeRawFlexible(bundle.ed25519).size == 32
    }.getOrDefault(false)

    fun signSdpFingerprint(
        identity: GeneratedIdentity,
        sessionId: String,
        fromDeviceId: String,
        toDeviceId: String,
        role: String,
        sdp: String,
    ): String {
        val seed = decodeRawFlexible(identity.ed25519Private)
        require(seed.size == 32) { "invalid ed25519 private key" }
        val privateKey = Ed25519PrivateKeyParameters(seed, 0)
        val input = sdpFingerprintSigningInput(sessionId, fromDeviceId, toDeviceId, role, sdp)
        val signer = Ed25519Signer()
        signer.init(true, privateKey)
        signer.update(input, 0, input.size)
        return encodeRaw(signer.generateSignature())
    }

    fun verifySdpFingerprint(
        publicBundle: String,
        sessionId: String,
        fromDeviceId: String,
        toDeviceId: String,
        role: String,
        sdp: String,
        signature: String,
    ): Boolean = runCatching {
        val trimmedSig = signature.trim()
        if (trimmedSig.isEmpty()) return false
        val rawSig = decodeRawFlexible(trimmedSig)
        if (rawSig.size != 64) return false
        val bundle = Wire.json.decodeFromString<PublicKeyBundle>(publicBundle.trim())
        val rawPub = decodeRawFlexible(bundle.ed25519)
        if (rawPub.size != 32) return false
        val publicKey = Ed25519PublicKeyParameters(rawPub, 0)
        val input = sdpFingerprintSigningInput(sessionId, fromDeviceId, toDeviceId, role, sdp)
        val verifier = Ed25519Signer()
        verifier.init(false, publicKey)
        verifier.update(input, 0, input.size)
        verifier.verifySignature(rawSig)
    }.getOrDefault(false)

    private fun sdpFingerprintSigningInput(
        sessionId: String,
        fromDeviceId: String,
        toDeviceId: String,
        role: String,
        sdp: String,
    ): ByteArray {
        val sid = sessionId.trim()
        val from = fromDeviceId.trim()
        val to = toDeviceId.trim()
        val normalizedRole = role.trim().lowercase(Locale.US)
        require(sid.isNotEmpty() && from.isNotEmpty() && to.isNotEmpty()) {
            "session and device identifiers are required"
        }
        require(normalizedRole == "offer" || normalizedRole == "answer") {
            "unsupported SDP role $role"
        }
        val fingerprints = extractSdpFingerprints(sdp)
        val parts = buildList(5 + fingerprints.size) {
            add("deskpeer.sdp.fingerprint.v1")
            add(sid)
            add(from)
            add(to)
            add(normalizedRole)
            addAll(fingerprints)
        }
        return parts.joinToString("\n").toByteArray(Charsets.UTF_8)
    }

    private fun deriveKey(shared: ByteArray, context: String): ByteArray {
        val hkdf = HKDFBytesGenerator(SHA256Digest())
        hkdf.init(HKDFParameters(shared, null, context.toByteArray(Charsets.UTF_8)))
        return ByteArray(32).also { hkdf.generateBytes(it, 0, it.size) }
    }

    fun encodeRaw(bytes: ByteArray): String =
        Base64.getEncoder().withoutPadding().encodeToString(bytes)

    fun decodeRaw(value: String): ByteArray = Base64.getDecoder().decode(value)

    private fun decodeRawFlexible(value: String): ByteArray =
        Base64.getDecoder().decode(value.trim().trimEnd('='))
}
