package top.syngnat.deskpeer.core.session

import java.util.Locale

enum class SessionErrorKind {
    TARGET_OFFLINE,
    SIGNATURE_VERIFICATION_FAILED,
    LOCAL_IDENTITY_INVALID,
    TARGET_KEY_MISSING,
    REMOTE_AUTH_EXPIRED,
    OTHER,
}

object SessionErrorClassifier {
    fun classify(rawMessage: String?): SessionErrorKind {
        val trimmed = rawMessage?.trim().orEmpty()
        if (trimmed.isEmpty()) return SessionErrorKind.OTHER
        val lower = trimmed.lowercase(Locale.US)
        return when {
            lower == "target device is offline" ->
                SessionErrorKind.TARGET_OFFLINE
            lower.contains("target device has no encryption key") ||
                lower.contains("target device is missing signing key") ->
                SessionErrorKind.TARGET_KEY_MISSING
            lower.contains("dtls fingerprint") ||
                lower.contains("session security verification failed") ||
                lower.contains("missing signing key") ->
                SessionErrorKind.SIGNATURE_VERIFICATION_FAILED
            lower.contains("identity is incomplete") ||
                lower.contains("identity is corrupted") ||
                lower.contains("decode identity") ||
                lower.contains("invalid ed25519 private key") ||
                lower.contains("invalid x25519 private key") ||
                lower.contains("identity is required") ->
                SessionErrorKind.LOCAL_IDENTITY_INVALID
            lower.contains("remote device authentication expired") ->
                SessionErrorKind.REMOTE_AUTH_EXPIRED
            else -> SessionErrorKind.OTHER
        }
    }
}
