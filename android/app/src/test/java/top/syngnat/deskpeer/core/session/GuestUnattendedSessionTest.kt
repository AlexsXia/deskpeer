package top.syngnat.deskpeer.core.session

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.core.model.Device
import top.syngnat.deskpeer.core.model.GuestJoinResponse
import top.syngnat.deskpeer.core.model.Wire
import top.syngnat.deskpeer.core.security.SecureMessageCrypto

class GuestUnattendedSessionTest {
    @Test fun guestWithoutPinBuildsAttendedPayload() {
        val target = Device(id = "target-1", name = "PC", platform = "windows")
        val payload = buildSessionRequestPayload(
            guest = true,
            pin = null,
            target = target,
            sessionId = "sess-1",
            localDeviceId = "guest-1",
            capabilities = listOf("screen", "input"),
            videoCodecs = listOf("vp9", "vp8"),
            videoCodec = "auto",
            transport = "p2p",
        )
        assertEquals(Wire.MODE_ATTENDED, payload.mode)
        assertNull(payload.unattended)
    }

    @Test fun guestWithPinEncryptsUnattendedPayloadForTarget() {
        val targetIdentity = SecureMessageCrypto.generateIdentity()
        val target = Device(
            id = "target-1",
            name = "PC",
            platform = "windows",
            publicKey = SecureMessageCrypto.publicBundle(targetIdentity),
            deviceCode = "123456789",
        )
        val payload = buildSessionRequestPayload(
            guest = true,
            pin = "654321",
            target = target,
            sessionId = "sess-guest-pin",
            localDeviceId = "guest-abc",
            capabilities = listOf("screen", "input"),
            videoCodecs = listOf("av1", "vp9", "vp8"),
            videoCodec = "auto",
            transport = "p2p",
        )
        assertEquals(Wire.MODE_UNATTENDED, payload.mode)
        val encrypted = payload.unattended
        assertNotNull(encrypted)
        val context = SecureMessageCrypto.sessionContext("sess-guest-pin", "guest-abc", "target-1")
        val plaintext = SecureMessageCrypto.decrypt(targetIdentity, encrypted!!, context).toString(Charsets.UTF_8)
        assertEquals("654321", plaintext)
        assertThrows(Exception::class.java) {
            SecureMessageCrypto.decrypt(
                targetIdentity,
                encrypted,
                SecureMessageCrypto.sessionContext("sess-other", "guest-abc", "target-1"),
            )
        }
    }

    @Test fun guestWithInvalidPinOrMissingKeyThrowsSessionSetupException() {
        val targetIdentity = SecureMessageCrypto.generateIdentity()
        val targetWithKey = Device(
            id = "target-1",
            name = "PC",
            publicKey = SecureMessageCrypto.publicBundle(targetIdentity),
        )
        assertThrows(SessionSetupException::class.java) {
            buildSessionRequestPayload(
                guest = true,
                pin = "1234",
                target = targetWithKey,
                sessionId = "sess-1",
                localDeviceId = "guest-1",
                capabilities = emptyList(),
                videoCodecs = listOf("vp8"),
                videoCodec = "auto",
                transport = "p2p",
            )
        }

        val targetWithoutKey = Device(id = "target-2", name = "PC", publicKey = null)
        assertThrows(SessionSetupException::class.java) {
            buildSessionRequestPayload(
                guest = true,
                pin = "123456",
                target = targetWithoutKey,
                sessionId = "sess-1",
                localDeviceId = "guest-1",
                capabilities = emptyList(),
                videoCodecs = listOf("vp8"),
                videoCodec = "auto",
                transport = "p2p",
            )
        }
    }

    @Test fun nonGuestWithoutPinBuildsTrustedPayload() {
        val target = Device(id = "target-1", name = "PC")
        val payload = buildSessionRequestPayload(
            guest = false,
            pin = "   ",
            target = target,
            sessionId = "sess-1",
            localDeviceId = "ctrl-1",
            capabilities = emptyList(),
            videoCodecs = listOf("vp8"),
            videoCodec = "auto",
            transport = "turn",
        )
        assertEquals(Wire.MODE_TRUSTED, payload.mode)
        assertNull(payload.unattended)
    }

    @Test fun joinGuestValidatorValidatesCodePinAndAllowUnattended() {
        val shortCode = GuestJoinValidator.validateInputs("123-45", "")
        assertEquals(GuestJoinInputValidation.Invalid(R.string.error_remote_code_length), shortCode)

        val badPin = GuestJoinValidator.validateInputs("123-456-789", "1234")
        assertEquals(GuestJoinInputValidation.Invalid(R.string.session_error_pin_invalid), badPin)

        val tooLongPin = GuestJoinValidator.validateInputs("123-456-789", "1234567")
        assertEquals(GuestJoinInputValidation.Invalid(R.string.session_error_pin_invalid), tooLongPin)

        val validNoPin = GuestJoinValidator.validateInputs("123-456-789", "")
        assertTrue(validNoPin is GuestJoinInputValidation.Valid)
        assertEquals("123456789", (validNoPin as GuestJoinInputValidation.Valid).code)
        assertNull(validNoPin.pin)

        val validWithPin = GuestJoinValidator.validateInputs("123 456 789", " 654321 ")
        assertTrue(validWithPin is GuestJoinInputValidation.Valid)
        assertEquals("654321", (validWithPin as GuestJoinInputValidation.Valid).pin)

        val target = Device(id = "target-1", name = "PC")
        val temporaryJoin = GuestJoinResponse(
            deviceId = "guest-1",
            token = "tok",
            expiresAt = 100L,
            allowUnattended = false,
            target = target,
        )
        assertEquals(
            R.string.error_guest_code_no_unattended,
            GuestJoinValidator.validateJoinResponse("654321", temporaryJoin),
        )
        assertNull(GuestJoinValidator.validateJoinResponse(null, temporaryJoin))

        val fixedJoin = temporaryJoin.copy(allowUnattended = true)
        assertNull(GuestJoinValidator.validateJoinResponse("654321", fixedJoin))

        val unattendedShortCode = GuestJoinValidator.validateInputs("12345", "654321", requireUnattended = true)
        assertEquals(GuestJoinInputValidation.Invalid(R.string.error_device_code_length), unattendedShortCode)

        val unattendedMissingPin = GuestJoinValidator.validateInputs("123-456-789", "", requireUnattended = true)
        assertEquals(GuestJoinInputValidation.Invalid(R.string.session_error_pin_invalid), unattendedMissingPin)

        val unattendedValid = GuestJoinValidator.validateInputs("123-456-789", "654321", requireUnattended = true)
        assertTrue(unattendedValid is GuestJoinInputValidation.Valid)
        assertEquals("123456789", (unattendedValid as GuestJoinInputValidation.Valid).code)
        assertEquals("654321", unattendedValid.pin)
    }
}
