package top.syngnat.deskpeer.core.model

import kotlinx.serialization.decodeFromString
import kotlinx.serialization.encodeToString
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ProtocolModelsTest {
    @Test fun envelopeRoundTripsSessionRequest() {
        val payload = SessionRequestPayload(
            mode = Wire.MODE_ATTENDED,
            capabilities = listOf("screen", "input"),
            videoCodecs = listOf("vp9", "vp8", "av1"),
            videoCodec = "auto",
        )
        val envelope = protocolEnvelope(
            type = Wire.TYPE_SESSION_REQUEST,
            sessionId = "session-1",
            deviceId = "device-1",
            targetDeviceId = "target-1",
            payload = payloadOf(payload),
        )
        val encoded = Wire.json.encodeToString(Envelope.serializer(), envelope)
        assertTrue(encoded.contains("\"v\":1"))
        assertTrue(encoded.contains("\"id\":\""))
        assertTrue(encoded.contains("\"ts\":"))
        val decoded = Wire.json.decodeFromString<Envelope>(encoded)
        val request = Wire.json.decodeFromString<SessionRequestPayload>(decoded.payload.toString())
        assertEquals(Wire.TYPE_SESSION_REQUEST, decoded.type)
        assertEquals(Wire.MODE_ATTENDED, request.mode)
        assertEquals(listOf("screen", "input"), request.capabilities)
        assertEquals(listOf("vp9", "vp8", "av1"), request.videoCodecs)
        assertEquals("auto", request.videoCodec)
    }

    @Test fun sessionAcceptAndVideoStatusDecodeCodecFields() {
        val accept = Wire.json.decodeFromString<SessionAcceptPayload>(
            """{"accepted":true,"video_codecs":["vp9","vp8"],"video_codec":"vp9"}""",
        )
        assertEquals(listOf("vp9", "vp8"), accept.videoCodecs)
        assertEquals("vp9", accept.videoCodec)

        val status = Wire.json.decodeFromString<ControlMessage>(
            """{"type":"video.status","transport":"vp8-rtp","codec":"vp8","codecs":["vp9","vp8"],"video":{"fps":60,"width":1920,"height":1080,"codec":"vp8"}}""",
        )
        assertEquals("vp8-rtp", status.transport)
        assertEquals("vp8", status.codec)
        assertEquals(listOf("vp9", "vp8"), status.codecs)
        assertEquals("vp8", status.video?.codec)

        val settingsJson = Wire.json.encodeToString(
            ControlMessage.serializer(),
            ControlMessage(type = "video.settings", video = VideoSettings(fps = 60, width = 1920, height = 1080, codec = "vp9", maxBitrateKbps = 24_000)),
        )
        assertTrue(settingsJson.contains("\"max_bitrate_kbps\":24000"))
        val decodedSettings = Wire.json.decodeFromString<ControlMessage>(settingsJson)
        assertEquals(24_000, decodedSettings.video?.maxBitrateKbps)
    }

    @Test fun inputEventOmitsUnusedFields() {
        val encoded = Wire.json.encodeToString(InputEvent.serializer(), InputEvent(type = "text", text = "你好"))
        assertTrue(encoded.contains("\"text\""))
        assertFalse(encoded.contains("\"x\""))
        assertFalse(encoded.contains("null"))
    }

    @Test fun remoteCodeDisplayGroupsDigits() {
        assertEquals("123-456-789", top.syngnat.deskpeer.core.net.ApiClient.displayRemoteCode("123 456 789"))
    }

    @Test fun deviceAndGuestJoinDecodeOmittedAndPresentFields() {
        val deviceOmitted = Wire.json.decodeFromString<Device>(
            """{"id":"dev-1","name":"Workstation","platform":"windows"}""",
        )
        assertEquals("", deviceOmitted.deviceCode)

        val devicePresent = Wire.json.decodeFromString<Device>(
            """{"id":"dev-1","name":"Workstation","platform":"windows","device_code":"987654321"}""",
        )
        assertEquals("987654321", devicePresent.deviceCode)

        val joinOmitted = Wire.json.decodeFromString<GuestJoinResponse>(
            """{"device_id":"guest-1","token":"tok-1","expires_at":1795847247,"target":{"id":"dev-1","name":"Workstation"}}""",
        )
        assertFalse(joinOmitted.allowUnattended)
        assertEquals("", joinOmitted.target.deviceCode)

        val joinPresent = Wire.json.decodeFromString<GuestJoinResponse>(
            """{"device_id":"guest-2","token":"tok-2","expires_at":1795847247,"allow_unattended":true,"target":{"id":"dev-2","name":"Mini","device_code":"112233445"}}""",
        )
        assertTrue(joinPresent.allowUnattended)
        assertEquals("112233445", joinPresent.target.deviceCode)
    }

    @Test fun controlMessageRoundTripsSystemActionsAndLegacyPermissions() {
        val actionJson = Wire.json.encodeToString(
            ControlMessage.serializer(),
            ControlMessage(type = "system.action", action = "show_all_windows"),
        )
        assertTrue(actionJson.contains("\"action\":\"show_all_windows\""))
        assertFalse(actionJson.contains("null"))
        val decodedAction = Wire.json.decodeFromString<ControlMessage>(actionJson)
        assertEquals("system.action", decodedAction.type)
        assertEquals("show_all_windows", decodedAction.action)

        val permsWithActions = Wire.json.decodeFromString<ControlMessage>(
            """{"type":"permissions","permissions":{"screen":true,"mouse":true,"keyboard":true},"system_actions":["show_all_windows","show_desktop"]}""",
        )
        assertEquals(listOf("show_all_windows", "show_desktop"), permsWithActions.systemActions)

        val legacyPerms = Wire.json.decodeFromString<ControlMessage>(
            """{"type":"permissions","permissions":{"screen":true,"mouse":true,"keyboard":true}}""",
        )
        assertEquals(null, legacyPerms.systemActions)
    }

    @Test fun iceCredentialsAndSessionRequestDecodeTurnNodesAndTurnHost() {
        val legacyIce = Wire.json.decodeFromString<IceCredentials>(
            """{"urls":["turn:43.139.148.5:3478?transport=udp"],"username":"u","credential":"c","expires_at":123}""",
        )
        assertTrue(legacyIce.turnNodes.isEmpty())

        val multiIce = Wire.json.decodeFromString<IceCredentials>(
            """{"urls":["turn:43.139.148.5:3478?transport=udp"],"username":"u","credential":"c","expires_at":123,"turn_nodes":[{"host":"43.139.148.5","label":"广州 1","urls":["turn:43.139.148.5:3478?transport=udp"],"max_kbps":3200},{"host":"129.204.155.85","label":"广州 MH","urls":["turn:129.204.155.85:3478?transport=udp"]}]}""",
        )
        assertEquals(2, multiIce.turnNodes.size)
        assertEquals("广州 1", multiIce.turnNodes[0].displayName())
        assertEquals(3200, multiIce.turnNodes[0].maxKbps)
        assertEquals("广州 MH", multiIce.turnNodes[1].displayName())
        assertEquals(0, multiIce.turnNodes[1].maxKbps)

        val reqWithTurnHost = Wire.json.encodeToString(
            SessionRequestPayload.serializer(),
            SessionRequestPayload(
                mode = Wire.MODE_TRUSTED,
                capabilities = listOf("screen"),
                transport = "turn",
                turnHost = "43.139.148.5",
            ),
        )
        assertTrue(reqWithTurnHost.contains("\"turn_host\":\"43.139.148.5\""))
        val decodedReq = Wire.json.decodeFromString<SessionRequestPayload>(reqWithTurnHost)
        assertEquals("43.139.148.5", decodedReq.turnHost)

        val reqWithoutTurnHost = Wire.json.encodeToString(
            SessionRequestPayload.serializer(),
            SessionRequestPayload(
                mode = Wire.MODE_TRUSTED,
                capabilities = listOf("screen"),
                transport = "p2p",
            ),
        )
        assertFalse(reqWithoutTurnHost.contains("turn_host"))
    }

    @Test fun turnNodeInfoDecodesPerNodeCredentialsAndCustomWhenPresentOrOmitted() {
        val omitted = Wire.json.decodeFromString<TurnNodeInfo>(
            """{"host":"43.139.148.5","label":"Official GZ","urls":["turn:43.139.148.5:3478?transport=udp"]}""",
        )
        assertEquals("43.139.148.5", omitted.host)
        assertEquals("", omitted.username)
        assertEquals("", omitted.credential)
        assertFalse(omitted.custom)

        val present = Wire.json.decodeFromString<TurnNodeInfo>(
            """{"host":"203.0.113.50","label":"My HK 200M","urls":["turn:203.0.113.50:3478?transport=udp","turn:203.0.113.50:3478?transport=tcp"],"max_kbps":200000,"username":"1795847247:u1:abc","credential":"hmac-cred","custom":true}""",
        )
        assertEquals("203.0.113.50", present.host)
        assertEquals("My HK 200M", present.displayName())
        assertEquals(200000, present.maxKbps)
        assertEquals("1795847247:u1:abc", present.username)
        assertEquals("hmac-cred", present.credential)
        assertTrue(present.custom)
    }

    @Test fun customIceModelsDecodeOmittedAndPresentFieldsAndEncodeRequest() {
        val omittedResp = Wire.json.decodeFromString<CustomIceResponse>("""{"mode":"off"}""")
        assertEquals(CustomIceConstants.MODE_OFF, omittedResp.mode)
        assertTrue(omittedResp.stunUrls.isEmpty())
        assertTrue(omittedResp.turnNodes.isEmpty())
        assertEquals("", omittedResp.updatedAt)

        val fullResp = Wire.json.decodeFromString<CustomIceResponse>(
            """{"mode":"merge","stun_urls":["stun:203.0.113.50:3478"],"turn_nodes":[{"host":"203.0.113.50","label":"HK 200M","urls":["turn:203.0.113.50:3478?transport=udp"],"max_kbps":200000,"auth_type":"secret","has_secret":true},{"host":"198.51.100.10","urls":["turns:198.51.100.10:5349?transport=tcp"],"auth_type":"static","username":"alice","has_password":true}],"updated_at":"2026-12-05T08:00:00Z"}""",
        )
        assertEquals(CustomIceConstants.MODE_MERGE, fullResp.mode)
        assertEquals(listOf("stun:203.0.113.50:3478"), fullResp.stunUrls)
        assertEquals(2, fullResp.turnNodes.size)
        assertEquals("HK 200M", fullResp.turnNodes[0].displayName())
        assertEquals(200000, fullResp.turnNodes[0].maxKbps)
        assertEquals(CustomIceConstants.AUTH_SECRET, fullResp.turnNodes[0].authType)
        assertTrue(fullResp.turnNodes[0].hasSecret)
        assertFalse(fullResp.turnNodes[0].hasPassword)
        assertEquals("198.51.100.10", fullResp.turnNodes[1].displayName())
        assertEquals(CustomIceConstants.AUTH_STATIC, fullResp.turnNodes[1].authType)
        assertEquals("alice", fullResp.turnNodes[1].username)
        assertTrue(fullResp.turnNodes[1].hasPassword)
        assertEquals("2026-12-05T08:00:00Z", fullResp.updatedAt)

        val req = CustomIceRequest(
            mode = CustomIceConstants.MODE_CUSTOM_ONLY,
            stunUrls = listOf("stun:203.0.113.50:3478"),
            turnNodes = listOf(
                CustomTurnNodeInput(
                    host = "203.0.113.50:3478",
                    label = "HK 200M",
                    maxKbps = 200000,
                    authType = CustomIceConstants.AUTH_SECRET,
                    authSecret = "super-secret-value",
                ),
                CustomTurnNodeInput(
                    urls = listOf("turns:198.51.100.10:5349?transport=tcp"),
                    authType = CustomIceConstants.AUTH_STATIC,
                    username = "alice",
                    password = "pw-value",
                ),
            ),
        )
        val encoded = Wire.json.encodeToString(CustomIceRequest.serializer(), req)
        assertTrue(encoded.contains("\"mode\":\"custom_only\""))
        assertTrue(encoded.contains("\"stun_urls\":[\"stun:203.0.113.50:3478\"]"))
        assertTrue(encoded.contains("\"max_kbps\":200000"))
        assertTrue(encoded.contains("\"auth_type\":\"secret\""))
        assertTrue(encoded.contains("\"auth_secret\":\"super-secret-value\""))
        assertTrue(encoded.contains("\"auth_type\":\"static\""))
        val roundTripped = Wire.json.decodeFromString<CustomIceRequest>(encoded)
        assertEquals(req, roundTripped)
    }

    @Test fun androidPreferencesUpdateOmitsHostAutoLockOnDisconnect() {
        val prefs = AccountPreferences(
            themePreset = "n4",
            colorMode = "dark",
            autoLockOnDisconnect = false,
        )
        val encoded = Wire.json.encodeToString(
            UpdatePreferencesRequest.serializer(),
            prefs.toUpdateRequest(),
        )
        assertFalse(
            "Android preferences update must omit auto_lock_on_disconnect so mobile theme edits never disable Windows host auto-lock",
            encoded.contains("auto_lock_on_disconnect"),
        )
    }
}
