package top.syngnat.deskpeer.core.session

import org.junit.Assert.assertEquals
import org.junit.Test

class SessionErrorClassifierTest {
    @Test fun classifiesIdentityAndSecurityErrors() {
        assertEquals(
            SessionErrorKind.TARGET_OFFLINE,
            SessionErrorClassifier.classify(" target device is offline "),
        )
        assertEquals(
            SessionErrorKind.SIGNATURE_VERIFICATION_FAILED,
            SessionErrorClassifier.classify("Session security verification failed (DTLS fingerprint mismatch)."),
        )
        assertEquals(
            SessionErrorKind.SIGNATURE_VERIFICATION_FAILED,
            SessionErrorClassifier.classify("verify controller DTLS fingerprint: missing signing key"),
        )
        assertEquals(
            SessionErrorKind.LOCAL_IDENTITY_INVALID,
            SessionErrorClassifier.classify("identity is incomplete"),
        )
        assertEquals(
            SessionErrorKind.TARGET_KEY_MISSING,
            SessionErrorClassifier.classify("target device has no encryption key"),
        )
        assertEquals(
            SessionErrorKind.REMOTE_AUTH_EXPIRED,
            SessionErrorClassifier.classify("Remote device authentication expired. Sign in again on the target PC."),
        )
        assertEquals(
            SessionErrorKind.OTHER,
            SessionErrorClassifier.classify("some custom error"),
        )
        assertEquals(
            SessionErrorKind.OTHER,
            SessionErrorClassifier.classify(null),
        )
    }
}
