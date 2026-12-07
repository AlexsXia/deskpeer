package top.syngnat.deskpeer.core.security

import kotlinx.serialization.Serializable
import top.syngnat.deskpeer.host.core.HostBackendPreference
import java.security.MessageDigest
import java.security.SecureRandom
import java.util.Base64
import javax.crypto.SecretKeyFactory
import javax.crypto.spec.PBEKeySpec

@Serializable
data class HostSettings(
    val backendPreference: HostBackendPreference = HostBackendPreference.AUTO,
    val unattendedPinHash: String = "",
    val unattendedPinSalt: String = "",
    val allowTrustedSameAccount: Boolean = true,
    val allowExternalPin: Boolean = false,
    val autoLockOnDisconnect: Boolean = false,
    val defaultScreenOff: Boolean = false,
    val rightClickBack: Boolean = true,
    val allowRootSystemFs: Boolean = false,
) {
    val hasUnattendedPin: Boolean
        get() = unattendedPinHash.isNotBlank() && unattendedPinSalt.isNotBlank()
}

object HostPinHasher {
    private const val ALGORITHM = "PBKDF2WithHmacSHA256"
    private const val ITERATIONS = 120_000
    private const val KEY_LENGTH_BITS = 256
    private const val SALT_BYTES = 16

    fun hashPin(pin: String, random: SecureRandom = SecureRandom()): Pair<String, String> {
        require(pin.length == 6 && pin.all(Char::isDigit)) { "PIN must be exactly 6 digits" }
        val salt = ByteArray(SALT_BYTES).also(random::nextBytes)
        val derived = derive(pin, salt)
        return Base64.getEncoder().encodeToString(derived) to Base64.getEncoder().encodeToString(salt)
    }

    fun verifyPin(candidate: String, hashBase64: String, saltBase64: String): Boolean {
        if (candidate.length != 6 || !candidate.all(Char::isDigit)) return false
        if (hashBase64.isBlank() || saltBase64.isBlank()) return false
        return runCatching {
            val expected = Base64.getDecoder().decode(hashBase64)
            val salt = Base64.getDecoder().decode(saltBase64)
            if (expected.isEmpty() || salt.size < 8) return false
            val actual = derive(candidate, salt)
            MessageDigest.isEqual(expected, actual)
        }.getOrDefault(false)
    }

    private fun derive(pin: String, salt: ByteArray): ByteArray {
        val spec = PBEKeySpec(pin.toCharArray(), salt, ITERATIONS, KEY_LENGTH_BITS)
        try {
            val factory = SecretKeyFactory.getInstance(ALGORITHM)
            return factory.generateSecret(spec).encoded
        } finally {
            spec.clearPassword()
        }
    }
}
