import CryptoKit
import DeskPeerCore
import Foundation

func expect(_ condition: Bool, _ message: String) {
    if !condition {
        fputs("FAIL: \(message)\n", stderr)
        exit(1)
    }
}

@main
struct DeskPeerCoreVerify {
    static func main() async throws {
        // 1. X25519 + HKDF + AES-GCM round trip
        let targetId = SecureMessageCrypto.generateIdentity()
        let bundle = try SecureMessageCrypto.publicBundle(for: targetId)
        expect(SecureMessageCrypto.hasEd25519PublicKey(publicBundle: bundle), "hasEd25519PublicKey")

        let ctx = SecureMessageCrypto.sessionContext(sessionId: "sess-1", controllerId: "ctrl-1", targetId: "tgt-1")
        let secret = Data("482910".utf8)
        let sealed = try SecureMessageCrypto.encrypt(publicBundle: bundle, plaintext: secret, context: ctx)
        let opened = try SecureMessageCrypto.decrypt(identity: targetId, encoded: sealed, context: ctx)
        expect(opened == secret, "AES-GCM decrypt matches plaintext")

        var wrongCtxFailed = false
        do {
            _ = try SecureMessageCrypto.decrypt(identity: targetId, encoded: sealed, context: "wrong")
        } catch {
            wrongCtxFailed = true
        }
        expect(wrongCtxFailed, "wrong AAD context rejected")

        // 2. Ed25519 SDP fingerprint sign & verify (including standard RFC 4566 CRLF SDPs)
        let sdp = "v=0\r\no=- 123 2 IN IP4 127.0.0.1\r\nm=video 9 UDP/TLS/RTP/SAVPF 96 98 45\r\na=rtpmap:45 video/AV1X/90000\r\na=fingerprint:sha-256 AA:BB:CC:DD:11:22:33:44\r\n"
        let pinnedCrlfOffer = VideoCodecNegotiation.pinVideoOfferSdp(sdp: sdp, codecs: [.av1])
        let sig = try SecureMessageCrypto.signSdpFingerprint(
            identity: targetId,
            sessionId: "s-1",
            fromDeviceId: "dev-a",
            toDeviceId: "dev-b",
            role: "offer",
            sdp: pinnedCrlfOffer
        )
        expect(
            SecureMessageCrypto.verifySdpFingerprint(
                publicBundle: bundle,
                sessionId: "s-1",
                fromDeviceId: "dev-a",
                toDeviceId: "dev-b",
                role: "offer",
                sdp: pinnedCrlfOffer,
                signature: sig
            ),
            "valid CRLF SDP signature verifies"
        )
        expect(
            !SecureMessageCrypto.verifySdpFingerprint(
                publicBundle: bundle,
                sessionId: "s-1",
                fromDeviceId: "dev-a",
                toDeviceId: "dev-b",
                role: "answer",
                sdp: pinnedCrlfOffer,
                signature: sig
            ),
            "mismatched role fails verification"
        )
        expect(VideoCodec.fromRtpName("video/AV1X") == .av1, "fromRtpName handles MIME prefix and AV1X")
        expect(CryptoError.missingSdpFingerprint.errorDescription?.isEmpty == false, "CryptoError provides localized error description")

        // 2b. SessionBackgroundPolicy transitions & auto-reconnect eligibility
        var bgPolicy = SessionBackgroundPolicy()
        expect(bgPolicy.onTransportEvent(.failed) == .handleNormally, "pre-connect failures are not deferred")
        bgPolicy.markConnected()
        bgPolicy.onEnterBackground()
        expect(bgPolicy.onTransportEvent(.disconnected) == .deferUntilForeground, "background disconnected defers until foreground")
        expect(bgPolicy.onTransportEvent(.closed) == .deferUntilForeground, "background closed defers until foreground")
        expect(bgPolicy.onEnterForeground(isPeerConnected: false) == .reconnectSession, "foreground triggers reconnect after background drop")
        var activePolicy = SessionBackgroundPolicy()
        activePolicy.markConnected()
        activePolicy.onEnterBackground()
        expect(activePolicy.onEnterForeground(isPeerConnected: true) == .resumeInPlace, "foreground resumes in place while peer still connected")
        expect(SessionBackgroundPolicy.shouldAutoReconnect(isGuest: false, hasPin: false), "trusted account auto-reconnects")
        expect(SessionBackgroundPolicy.shouldAutoReconnect(isGuest: true, hasPin: true), "unattended PIN guest auto-reconnects")
        expect(!SessionBackgroundPolicy.shouldAutoReconnect(isGuest: true, hasPin: false), "manual approval guest skips silent reconnect")

        // 3. Protocol models + Device fingerprint
        let dev = Device(id: "dev-1", name: "Office-PC", platform: "windows", publicKey: "{\"ed25519\":\"abc\"}")
        expect(dev.fingerprintShort() != "UNVERIFIED", "device fingerprint non-empty")
        expect(dev.fingerprintShort().split(separator: "·").count == 4, "device fingerprint formatted as 4 blocks")
        let env = try Envelope.make(
            type: Wire.typeSessionRequest,
            sessionId: "s-99",
            deviceId: "ctrl-1",
            targetDeviceId: "dev-1",
            payloadObject: SessionRequestPayload(mode: Wire.modeTrusted, capabilities: ["screen", "input"], videoCodecs: ["vp9", "vp8"], transport: "p2p")
        )
        let decoded = try env.decodePayload(SessionRequestPayload.self)
        expect(decoded?.mode == Wire.modeTrusted && decoded?.videoCodecs == ["vp9", "vp8"], "envelope payload round-trip")

        // 3b. Defensive Go-omitempty decoding checks
        let iceData = Data(#"{"candidate":"candidate:1 1 udp 2122 203.0.113.10 50000 typ srflx","sdp_mid":"0"}"#.utf8)
        let decodedIce = try Wire.decoder.decode(IcePayload.self, from: iceData)
        expect(decodedIce.sdpMLineIndex == 0 && decodedIce.sdpMid == "0", "IcePayload defaults omitted sdp_mline_index to 0")

        let permsData = Data(#"{"accepted":true,"permissions":{"screen":true,"mouse":true}}"#.utf8)
        let acceptEnvData = Data(#"{"type":"session.accept","payload":{"accepted":true,"video_codecs":["av1","vp9"]}}"#.utf8)
        let decodedAcceptEnv = try Wire.decoder.decode(Envelope.self, from: acceptEnvData)
        let decodedAccept = try decodedAcceptEnv.decodePayload(SessionAcceptPayload.self)
        expect(
            decodedAccept?.accepted == true && decodedAccept?.videoCodecs == ["av1", "vp9"] && decodedAccept?.natType == nil && decodedAccept?.natPortStep == nil,
            "SessionAcceptPayload decodes without optional fields"
        )
        let acceptWithNatData = Data(#"{"type":"session.accept","payload":{"accepted":true,"video_codecs":["av1"],"nat_type":"symmetric-sequential","nat_port_step":2}}"#.utf8)
        let decodedAcceptWithNat = try Wire.decoder.decode(Envelope.self, from: acceptWithNatData).decodePayload(SessionAcceptPayload.self)
        expect(
            decodedAcceptWithNat?.accepted == true && decodedAcceptWithNat?.natType == "symmetric-sequential" && decodedAcceptWithNat?.natPortStep == 2,
            "SessionAcceptPayload decodes nat_type and nat_port_step"
        )
        _ = permsData

        let partialPerms = try Wire.decoder.decode(Permissions.self, from: Data(#"{"screen":true,"mouse":true}"#.utf8))
        expect(partialPerms.screen && partialPerms.mouse && !partialPerms.keyboard && !partialPerms.clipboard && !partialPerms.files && !partialPerms.audioSystem, "Permissions defaults omitted Go omitempty bools to false")

        let stunOnlyIce = try Wire.decoder.decode(IceCredentials.self, from: Data(#"{"urls":["stun:stun.example:3478"]}"#.utf8))
        expect(stunOnlyIce.urls == ["stun:stun.example:3478"] && stunOnlyIce.username.isEmpty && stunOnlyIce.credential.isEmpty && stunOnlyIce.expiresAt == 0, "IceCredentials handles omitted credentials")

        let ctrlMsg = try Wire.decoder.decode(ControlMessage.self, from: Data(#"{"type":"monitors","monitors":[{"name":"Display 1","width":1920,"height":1080,"primary":true}]}"#.utf8))
        expect(ctrlMsg.monitors?.count == 1 && ctrlMsg.monitors?.first?.id == 0 && ctrlMsg.monitors?.first?.name == "Display 1", "MonitorInfo defaults omitted id 0")

        let relayStatusMsg = try Wire.decoder.decode(ControlMessage.self, from: Data(#"{"type":"video.status","relay":true,"codec":"vp9"}"#.utf8))
        expect(relayStatusMsg.relay == true && relayStatusMsg.codec == "vp9", "ControlMessage decodes relay field")

        let reqWithMeta = SessionRequestPayload(
            mode: Wire.modeTrusted,
            capabilities: ["screen", "input"],
            controllerName: "iPhone 16",
            controllerOS: "iOS",
            controllerEmail: "user@example.com"
        )
        let reqData = try Wire.encoder.encode(reqWithMeta)
        let decodedReqMeta = try Wire.decoder.decode(SessionRequestPayload.self, from: reqData)
        expect(decodedReqMeta.controllerName == "iPhone 16" && decodedReqMeta.controllerOS == "iOS" && decodedReqMeta.controllerEmail == "user@example.com", "SessionRequestPayload round-trips controller metadata")

        let iosCtrlDevice = Device(id: "ios-1", name: "iPhone", platform: "ios", role: "controller", online: true)
        let winTargetDevice = Device(id: "win-1", name: "Workstation", platform: "windows", role: "target", online: true, deviceCode: "482910374")
        expect(iosCtrlDevice.isMobilePlatform && !iosCtrlDevice.isRemoteControllable, "iOS controller is mobile & not controllable")
        expect(!winTargetDevice.isMobilePlatform && winTargetDevice.isRemoteControllable && winTargetDevice.deviceCode == "482910374", "Windows target is controllable with deviceCode")

        let decodedDeviceWithCode = try Wire.decoder.decode(
            Device.self,
            from: Data(#"{"id":"dev-9","name":"Studio-Mac","platform":"darwin","device_code":"482910374"}"#.utf8)
        )
        let decodedDeviceWithoutCode = try Wire.decoder.decode(
            Device.self,
            from: Data(#"{"id":"dev-ctrl","name":"iPhone","platform":"ios"}"#.utf8)
        )
        expect(decodedDeviceWithCode.deviceCode == "482910374" && decodedDeviceWithoutCode.deviceCode.isEmpty, "Device decodes device_code when present and defaults empty when omitted")

        let decodedGuestJoinTrue = try Wire.decoder.decode(
            GuestJoinResponse.self,
            from: Data(#"{"device_id":"guest-1","token":"tok-1","expires_at":1700000000,"target":{"id":"dev-9","name":"Studio-Mac","device_code":"482910374"},"allow_unattended":true}"#.utf8)
        )
        let decodedGuestJoinOmitted = try Wire.decoder.decode(
            GuestJoinResponse.self,
            from: Data(#"{"device_id":"guest-2","token":"tok-2","target":{"id":"dev-2","name":"Temp-PC"}}"#.utf8)
        )
        let constructedGuestJoin = GuestJoinResponse(deviceId: "guest-3", token: "tok-3", target: winTargetDevice)
        expect(decodedGuestJoinTrue.allowUnattended && decodedGuestJoinTrue.target.deviceCode == "482910374", "GuestJoinResponse decodes allow_unattended=true")
        expect(!decodedGuestJoinOmitted.allowUnattended && decodedGuestJoinOmitted.expiresAt == 0 && decodedGuestJoinOmitted.target.deviceCode.isEmpty && !constructedGuestJoin.allowUnattended, "GuestJoinResponse defaults omitted allow_unattended=false for Go omitempty")

        // 4. Remote code formatting, Touch math, Codec negotiation & ICE filtering
        expect(RemoteCodeFormatter.normalize("482-910-374abc") == "482910374", "normalize guest code")
        expect(RemoteCodeFormatter.format("482910374") == "482-910-374", "format guest code")
        expect(RemoteCodeFormatter.formatSpaced("482910374") == "482 910 374", "spaced guest code")

        let wheel = TouchGestureMath.naturalWheelSteps(accumX: 5, accumY: -90, stepPx: 40, deltaPerStep: 60)
        expect(wheel.deltaY == -120 && wheel.deltaX == 0, "natural wheel step")

        let allOrder = VideoCodecNegotiation.negotiationOrder(local: [.vp8, .vp9, .av1], remote: [.vp8, .vp9, .av1])
        expect(allOrder == [.av1, .vp9, .vp8] && VideoCodecNegotiation.automaticCodec(negotiated: allOrder) == .av1, "AV1-first codec negotiation")
        expect(VideoCodecNegotiation.nextFallback(active: .av1, negotiated: allOrder) == .vp9, "AV1 -> VP9 fallback")
        expect(VideoCodecNegotiation.nextFallback(active: .vp9, negotiated: allOrder) == .vp8, "VP9 -> VP8 fallback")
        expect(VideoCodecNegotiation.nextFallback(active: .vp8, negotiated: allOrder) == nil, "VP8 fallback terminates")
        expect(
            VideoCodecNegotiation.firstFrameWatchdogSeconds(for: .av1) == 17.0 &&
            VideoCodecNegotiation.firstFrameWatchdogSeconds(for: .vp9) == 12.0 &&
            VideoCodecNegotiation.firstFrameWatchdogSeconds(for: .vp8) == 12.0,
            "firstFrameWatchdogSeconds stays above agent first-frame timeouts"
        )
        expect(
            VideoCodecNegotiation.supportedFpsOptions == [30, 60, 90, 120] &&
            VideoCodecNegotiation.normalizeFps(30) == 30 &&
            VideoCodecNegotiation.normalizeFps(60) == 60 &&
            VideoCodecNegotiation.normalizeFps(90) == 90 &&
            VideoCodecNegotiation.normalizeFps(120) == 120 &&
            VideoCodecNegotiation.normalizeFps(144) == 60 &&
            VideoCodecNegotiation.normalizeFps(0) == 60,
            "supportedFpsOptions and normalizeFps support 30/60/90/120"
        )
        expect(
            SessionMediaPolicy.normalizeBitrateCapMbps(0) == 0 &&
            SessionMediaPolicy.normalizeBitrateCapMbps(-1) == 0 &&
            SessionMediaPolicy.normalizeBitrateCapMbps(2) == 4 &&
            SessionMediaPolicy.normalizeBitrateCapMbps(4) == 4 &&
            SessionMediaPolicy.normalizeBitrateCapMbps(24) == 24 &&
            SessionMediaPolicy.normalizeBitrateCapMbps(100) == 100 &&
            SessionMediaPolicy.normalizeBitrateCapMbps(500) == 100,
            "normalizeBitrateCapMbps allows 0 (auto) and clamps manual cap to 4..100"
        )
        expect(
            VideoCodecNegotiation.shouldIgnoreStalePendingCodecStatus(
                reported: .vp9, pending: .av1, previous: .vp9, statusCodecs: [.av1, .vp9, .vp8], elapsedSeconds: 0.3
            ) &&
            VideoCodecNegotiation.shouldIgnoreStalePendingCodecStatus(
                reported: .vp9, pending: .av1, previous: .vp9, statusCodecs: [], elapsedSeconds: 0.3
            ) &&
            !VideoCodecNegotiation.shouldIgnoreStalePendingCodecStatus(
                reported: .vp9, pending: .av1, previous: .vp9, statusCodecs: [.vp9, .vp8], elapsedSeconds: 0.3
            ) &&
            !VideoCodecNegotiation.shouldIgnoreStalePendingCodecStatus(
                reported: .vp9, pending: .av1, previous: .vp9, statusCodecs: [.av1, .vp9], elapsedSeconds: 1.6
            ) &&
            !VideoCodecNegotiation.shouldIgnoreStalePendingCodecStatus(
                reported: .vp8, pending: .av1, previous: .vp9, statusCodecs: [.av1, .vp9, .vp8], elapsedSeconds: 0.3
            ),
            "shouldIgnoreStalePendingCodecStatus allows fast host fallback when pending codec is removed"
        )

        let order = VideoCodecNegotiation.negotiationOrder(local: [.vp8, .vp9, .av1], remote: [.vp8, .vp9])
        expect(order == [.vp9, .vp8] && VideoCodecNegotiation.automaticCodec(negotiated: order) == .vp9, "VP9/VP8 fallback order")

        let sampleSdp = "v=0\r\nm=video 9 UDP/TLS/RTP/SAVPF 96 98 45 46\r\na=rtcp-fb:* transport-cc\r\na=rtpmap:96 VP8/90000\r\na=rtpmap:98 VP9/90000\r\na=rtpmap:45 AV1/90000\r\na=rtpmap:46 rtx/90000\r\na=fmtp:46 apt=45\r\n"
        expect(VideoCodecNegotiation.codecsPresentInOfferSdp(sampleSdp) == [.vp8, .vp9, .av1], "codecsPresentInOfferSdp parses active video codecs")
        let pinnedSdp = VideoCodecNegotiation.pinVideoOfferSdp(sdp: sampleSdp, codecs: [.av1])
        expect(pinnedSdp.contains("m=video 9 UDP/TLS/RTP/SAVPF 45 46\r\n") && pinnedSdp.contains("a=rtcp-fb:* transport-cc") && !pinnedSdp.contains("VP8/90000"), "SDP pinning keeps target codec, RTX, and wildcard rtcp-fb")

        // 7. RemoteViewport aspect-fit & zoomed mapping
        // Portrait screen (400x800) displaying 1920x1080 (16:9) -> fitted rect: 400x225 at top=(800-225)/2 = 287.5
        let fit = RemoteViewport.fitRect(viewWidth: 400, viewHeight: 800, remoteWidth: 1920, remoteHeight: 1080)
        expect(abs(fit.left - 0) < 0.01 && abs(fit.top - 287.5) < 0.01 && abs(fit.width - 400) < 0.01 && abs(fit.height - 225) < 0.01, "portrait letterbox fitRect")
        let topLeft = RemoteViewport.mapLocalToRemote(localX: 0, localY: 287.5, viewWidth: 400, viewHeight: 800, remoteWidth: 1920, remoteHeight: 1080)
        expect(topLeft != nil && abs(topLeft!.x) < 0.01 && abs(topLeft!.y) < 0.01, "portrait letterbox top-left maps to (0, 0)")
        expect(RemoteViewport.mapLocalToRemote(localX: 200, localY: 100, viewWidth: 400, viewHeight: 800, remoteWidth: 1920, remoteHeight: 1080) == nil, "letterbox bar outside tolerance returns nil")
        // Zoom 2x centered (pan=0,0) on 400x800: view center (200, 400) maps to (0.5, 0.5)
        let zoomedCenter = RemoteViewport.mapZoomedLocalToRemote(localX: 200, localY: 400, viewWidth: 400, viewHeight: 800, remoteWidth: 1920, remoteHeight: 1080, zoomScale: 2.0, panX: 0, panY: 0)
        expect(zoomedCenter != nil && abs(zoomedCenter!.x - 0.5) < 0.01 && abs(zoomedCenter!.y - 0.5) < 0.01, "zoomed center maps to (0.5, 0.5)")
        // Landscape pillarbox (1000x400 displaying 400x400 square -> 400x400 centered at left=300)
        let pillar = RemoteViewport.fitRect(viewWidth: 1000, viewHeight: 400, remoteWidth: 400, remoteHeight: 400)
        expect(abs(pillar.left - 300) < 0.01 && abs(pillar.width - 400) < 0.01, "landscape pillarbox fitRect")
        expect(RemoteViewport.mapLocalToRemote(localX: 50, localY: 200, viewWidth: 1000, viewHeight: 400, remoteWidth: 400, remoteHeight: 400) == nil, "pillarbox bar returns nil")

        // 8. TextInputHelper & platform-specific modifiers/shortcuts
        expect(TextInputHelper.splitCommitEvents("hello") == [.text("hello")], "single line text")
        expect(TextInputHelper.splitCommitEvents("hello\n") == [.text("hello"), .enter], "trailing newline splits enter")
        expect(TextInputHelper.splitCommitEvents("a\r\nb\nc") == [.text("a"), .enter, .text("b"), .enter, .text("c")], "multiline CRLF+LF text splits chunks")
        expect(TextInputHelper.splitCommitEvents("\r\n") == [.enter], "lone CRLF emits enter")
        expect(InputMappings.modifiers(forPlatform: "darwin").first?.label == "Cmd" && InputMappings.modifiers(forPlatform: "darwin").first?.wire == "win", "macOS displays Cmd with win wire")
        expect(InputMappings.modifiers(forPlatform: "macos").first?.label == "Cmd" && InputMappings.shortcuts(forPlatform: "macos").contains(where: { $0.label == "Cmd+C" }), "macos alias also resolves Cmd shortcuts")
        expect(InputMappings.shortcuts(forPlatform: "darwin").contains(where: { $0.label == "Cmd+C" && $0.modifiers == ["win"] && $0.key == "c" }), "macOS shortcut Cmd+C")
        expect(InputMappings.modifiers(forPlatform: "windows").first?.label == "Ctrl", "Windows displays Ctrl first")
        expect(InputMappings.shortcuts(forPlatform: "linux").contains(where: { $0.label == "Ctrl+C" && $0.modifiers == ["ctrl"] && $0.key == "c" }), "Linux shortcut Ctrl+C")
        expect(
            InputMappings.systemActionFallbackShortcut(forPlatform: "windows", action: InputMappings.systemActionShowAllWindows)?.modifiers == ["win"] &&
                InputMappings.systemActionFallbackShortcut(forPlatform: "windows", action: InputMappings.systemActionShowAllWindows)?.key == "tab",
            "Windows fallback show_all_windows is Win+Tab"
        )
        expect(
            InputMappings.systemActionFallbackShortcut(forPlatform: "windows", action: InputMappings.systemActionShowDesktop)?.modifiers == ["win"] &&
                InputMappings.systemActionFallbackShortcut(forPlatform: "windows", action: InputMappings.systemActionShowDesktop)?.key == "d",
            "Windows fallback show_desktop is Win+D"
        )
        expect(
            InputMappings.systemActionFallbackShortcut(forPlatform: "darwin", action: InputMappings.systemActionShowAllWindows)?.modifiers == ["ctrl"] &&
                InputMappings.systemActionFallbackShortcut(forPlatform: "darwin", action: InputMappings.systemActionShowAllWindows)?.key == "up",
            "macOS fallback show_all_windows is Ctrl+Up"
        )
        expect(
            InputMappings.systemActionFallbackShortcut(forPlatform: "macos", action: InputMappings.systemActionShowDesktop)?.key == "f11",
            "macOS fallback show_desktop is F11"
        )
        expect(
            InputMappings.systemActionFallbackShortcut(forPlatform: "linux", action: InputMappings.systemActionShowAllWindows)?.key == "win" &&
                InputMappings.systemActionFallbackShortcut(forPlatform: "linux", action: InputMappings.systemActionShowDesktop)?.modifiers == ["win"] &&
                InputMappings.systemActionFallbackShortcut(forPlatform: "linux", action: InputMappings.systemActionShowDesktop)?.key == "d",
            "Linux fallback system actions"
        )
        expect(
            InputMappings.resolveSystemActionDispatch(
                supportedActions: [InputMappings.systemActionShowAllWindows, InputMappings.systemActionShowDesktop],
                controlReady: true,
                action: InputMappings.systemActionShowAllWindows
            ) == .controlChannel,
            "advertised system action dispatches on control channel"
        )
        expect(
            InputMappings.resolveSystemActionDispatch(
                supportedActions: [],
                controlReady: true,
                action: InputMappings.systemActionShowAllWindows
            ) == .keyboardFallback,
            "legacy agent falls back to keyboard shortcut"
        )
        let systemActionData = try Wire.encoder.encode(ControlMessage(type: "system.action", action: InputMappings.systemActionShowDesktop))
        let decodedSystemAction = try Wire.decoder.decode(ControlMessage.self, from: systemActionData)
        expect(decodedSystemAction.type == "system.action" && decodedSystemAction.action == InputMappings.systemActionShowDesktop, "ControlMessage roundtrips system.action")
        let permsWithActions = try Wire.decoder.decode(
            ControlMessage.self,
            from: Data(#"{"type":"permissions","permissions":{"screen":true,"mouse":true,"keyboard":true},"system_actions":["show_all_windows","show_desktop"]}"#.utf8)
        )
        expect(permsWithActions.systemActions == ["show_all_windows", "show_desktop"], "ControlMessage decodes system_actions")
        let legacyPermsMsg = try Wire.decoder.decode(
            ControlMessage.self,
            from: Data(#"{"type":"permissions","permissions":{"screen":true,"mouse":true,"keyboard":true}}"#.utf8)
        )
        expect(legacyPermsMsg.systemActions == nil, "ControlMessage decodes legacy permissions without system_actions")

        let urls = ["turn:turn.syngnat.top:3478?transport=udp", "turns:turn.syngnat.top:5349?transport=tcp"]
        expect(VideoCodecNegotiation.selectIceUrls(urls: urls, forceTurn: false) == ["stun:stun.syngnat.top:3478"], "STUN derivation")
        expect(VideoCodecNegotiation.selectIceUrls(urls: urls, forceTurn: true) == urls, "TURN URL selection")
        expect(!VideoCodecNegotiation.isIceCandidateAllowed("candidate:1 1 udp 2122 198.18.0.1 50000 typ host", forceTurn: false), "reject fake-ip")
        expect(VideoCodecNegotiation.isIceCandidateAllowed("candidate:1 1 udp 2122 203.0.113.10 50000 typ srflx", forceTurn: false), "allow srflx")

        // 5. URL validation
        expect((try ApiClient.validateAndNormalizeBaseURL("https://signal.syngnat.top:8443/")) == "https://signal.syngnat.top:8443", "HTTPS URL normalization")
        expect((try ApiClient.validateAndNormalizeBaseURL("https://43.139.148.5/")) == "https://43.139.148.5", "HTTPS IP URL normalization")
        expect((try ApiClient.validateAndNormalizeBaseURL("http://127.0.0.1:8080/")) == "http://127.0.0.1:8080", "local HTTP allowed")
        expect(ApiClient.isDefaultServerURL(""), "empty URL counts as default")
        expect(ApiClient.isDefaultServerURL("https://43.139.148.5/"), "default URL recognized")
        expect(ApiClient.editableServerURL("https://43.139.148.5/") == "", "default URL hidden from input")
        expect(ApiClient.editableServerURL("https://custom.example:8443/") == "https://custom.example:8443", "custom URL preserved")
        expect((try ApiClient.resolveBaseURL("")) == ApiClient.defaultServerURL, "empty URL resolves to default")
        for legacy in [
            "https://signal.syngnat.top:8443",
            "HTTPS://SIGNAL.SYNGNAT.TOP:8443/",
            "https://signal.syngnat.top",
            "https://signal-direct.syngnat.top:8443",
            "https://signal-direct.syngnat.top/",
        ] {
            expect(ApiClient.isLegacyDefaultServerURL(legacy), "legacy URL recognized: \(legacy)")
            expect(ApiClient.isDefaultServerURL(legacy), "legacy URL counts as default: \(legacy)")
            expect(ApiClient.editableServerURL(legacy) == "", "legacy URL hidden from input: \(legacy)")
            expect((try ApiClient.resolveBaseURL(legacy)) == ApiClient.defaultServerURL, "legacy URL resolves to default: \(legacy)")
        }
        expect(!ApiClient.isLegacyDefaultServerURL("https://custom.example:8443"), "custom URL not legacy")
        expect((try ApiClient.resolveBaseURL("https://custom.example:8443/")) == "https://custom.example:8443", "custom URL resolves unchanged")
        let migratedStore = InMemorySecureStore()
        migratedStore.setServerUrl("https://signal.syngnat.top:8443")
        _ = ApiClient(secureStore: migratedStore)
        expect(migratedStore.serverUrl(defaultURL: ApiClient.defaultServerURL) == ApiClient.defaultServerURL, "ApiClient init clears stored legacy URL")
        var insecureRejected = false
        do {
            _ = try ApiClient.validateAndNormalizeBaseURL("http://signal.syngnat.top:8443")
        } catch {
            insecureRejected = true
        }
        expect(insecureRejected, "non-local HTTP rejected")

        // 6. QR session ID extraction
        expect(ApiClient.extractQrSessionId("deskpeer://qr-approve?id=qr_1234567890") == "qr_1234567890", "extract qr-approve scheme")
        expect(ApiClient.extractQrSessionId("deskpeer://qr-auth?id=qr-session-42") == "qr-session-42", "extract qr-auth scheme")
        expect(ApiClient.extractQrSessionId("https://signal.syngnat.top:8443/qr?id=web.qr.99") == "web.qr.99", "extract https query param")
        expect(ApiClient.extractQrSessionId("raw_qr_id_01") == "raw_qr_id_01", "extract raw id")
        expect(ApiClient.extractQrSessionId("https://example.com/nope") == nil, "reject unrelated url")
        expect(ApiClient.extractQrSessionId("deskpeer://qr-approve?id=ab") == nil, "reject short id")

        // 9. FloatingDockMath & SecureStore extensions
        let snappedLeft = FloatingDockMath.snapToEdge(
            x: 80, y: 120, containerWidth: 800, containerHeight: 400, dockWidth: 50, dockHeight: 108,
            insetLeft: 20, insetTop: 10, insetRight: 20, insetBottom: 10, margin: 12
        )
        expect(!snappedLeft.onRightEdge && snappedLeft.yFraction > 0 && snappedLeft.yFraction < 1, "dock snaps left")
        let snappedRight = FloatingDockMath.snapToEdge(
            x: 700, y: 1000, containerWidth: 800, containerHeight: 400, dockWidth: 50, dockHeight: 108,
            insetLeft: 20, insetTop: 10, insetRight: 20, insetBottom: 10, margin: 12
        )
        expect(snappedRight.onRightEdge && abs(snappedRight.yFraction - 1.0) < 0.001, "dock snaps right & clamps bottom")
        let rightPos = FloatingDockMath.anchorToOffset(
            anchor: snappedRight, containerWidth: 800, containerHeight: 400, dockWidth: 50, dockHeight: 108,
            insetLeft: 20, insetTop: 10, insetRight: 20, insetBottom: 10, margin: 12
        )
        expect(abs(rightPos.x - 718.0) < 0.01 && abs(rightPos.y - 270.0) < 0.01, "dock anchorToOffset respects safe insets")

        let memStore = InMemorySecureStore()
        expect(memStore.themePreset(defaultPreset: "12t") == "12t" && memStore.trackpadSensitivity() == 1.0 && memStore.hapticFeedback(), "default 12T store values")
        memStore.setThemePreset("classic")
        memStore.setTrackpadSensitivity(5.0)
        memStore.setHapticFeedback(false)
        expect(memStore.themePreset(defaultPreset: "12t") == "classic" && memStore.trackpadSensitivity() == 2.5 && !memStore.hapticFeedback(), "store clamps sensitivity & persists preset/haptic")

        // 10. NatProbe STUN packet/parser & SessionRequestPayload NAT hints
        let txId: [UInt8] = [1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12]
        let (stunReq, gotTx) = NatProbe.buildBindingRequest(txId: txId)
        expect(stunReq.count == 20 && gotTx == txId, "NatProbe builds 20-byte RFC 5389 binding request")
        // Build mock XOR-MAPPED-ADDRESS response for 198.51.100.42:40001
        let xorPort = UInt16(40001 ^ 0x2112)
        let xorHeader: [UInt8] = [
            0x01, 0x01, 0x00, 0x0c,
            0x21, 0x12, 0xa4, 0x42,
        ]
        let xorAttr: [UInt8] = [
            0x00, 0x20, 0x00, 0x08,
            0x00, 0x01, UInt8(xorPort >> 8), UInt8(xorPort & 0xff),
            198 ^ 0x21, 51 ^ 0x12, 100 ^ 0xa4, 42 ^ 0x42,
        ]
        var xorResp: [UInt8] = xorHeader + txId + xorAttr
        let parsedXor = NatProbe.parseBindingResponse(xorResp, expectedTxId: txId)
        expect(parsedXor?.host == "198.51.100.42" && parsedXor?.port == 40001, "NatProbe decodes XOR-MAPPED-ADDRESS")
        xorResp[8] = 99
        expect(NatProbe.parseBindingResponse(xorResp, expectedTxId: txId) == nil, "NatProbe rejects mismatched transaction ID")
        let mappedHeader: [UInt8] = [
            0x01, 0x01, 0x00, 0x0c,
            0x21, 0x12, 0xa4, 0x42,
        ]
        let mappedAttr: [UInt8] = [
            0x00, 0x01, 0x00, 0x08,
            0x00, 0x01, 0x9c, 0x41, // 40001
            203, 0, 113, 9,
        ]
        let mappedResp: [UInt8] = mappedHeader + txId + mappedAttr
        let parsedMapped = NatProbe.parseBindingResponse(mappedResp, expectedTxId: txId)
        expect(parsedMapped?.host == "203.0.113.9" && parsedMapped?.port == 40001, "NatProbe decodes MAPPED-ADDRESS")
        let stunPair = NatProbe.resolveStunPair(iceUrls: ["turn:turn.syngnat.top:3478?transport=udp"])
        expect(stunPair?.primary == StunEndpoint(host: "stun.syngnat.top", port: 3478) && stunPair?.secondary == StunEndpoint(host: "stun.syngnat.top", port: 3479), "NatProbe resolves STUN pair from TURN URL")
        expect(NatProbe.resolveStunPair(iceUrls: []) == nil, "NatProbe returns nil on empty ICE URLs")
        expect(NatProbe.resolveStunPair(iceUrls: ["turn:stun.example.com:3478"])?.primary == StunEndpoint(host: "stun.example.com", port: 3478), "NatProbe avoids double stun.stun. prefix")
        expect(NatProbe.resolveStunPair(iceUrls: ["turn:turn.example.com?transport=udp"])?.primary == StunEndpoint(host: "stun.example.com", port: 3478), "NatProbe supports portless TURN URL")

        expect(VideoCodecNegotiation.selectIceUrls(urls: ["turn:turn.example.com?transport=udp"], forceTurn: false) == ["stun:stun.example.com:3478"], "selectIceUrls supports portless TURN")
        expect(VideoCodecNegotiation.selectIceUrls(urls: ["turn:stun.example.com:3478"], forceTurn: false) == ["stun:stun.example.com:3478"], "selectIceUrls avoids stun.stun.")
        expect(VideoCodecNegotiation.selectIceUrls(urls: ["stuns:stun.example.com:5349"], forceTurn: false) == ["stuns:stun.example.com:5349", "stun:stun.example.com:3478"], "selectIceUrls adds UDP stun:3478 alongside stuns")
        let fallbackOfferSdp = "v=0\r\nm=video 9 UDP/TLS/RTP/SAVPF 96 98\r\na=rtpmap:98 VP9/90000\r\na=rtpmap:96 VP8/90000\r\nm=video 9 UDP/TLS/RTP/SAVPF 98 96\r\na=rtpmap:96 VP8/90000\r\na=rtpmap:98 VP9/90000\r\n"
        expect(VideoCodecNegotiation.firstCodecsPerVideoSection(sdp: fallbackOfferSdp) == [.vp8, .vp9], "firstCodecsPerVideoSection extracts primary codec in m=video payload order")

        // Parallel fallback test using loopback mock STUN sockets
        let sockPrimary = Darwin.socket(AF_INET, SOCK_DGRAM, IPPROTO_UDP)
        let sockSilent = Darwin.socket(AF_INET, SOCK_DGRAM, IPPROTO_UDP)
        expect(sockPrimary >= 0 && sockSilent >= 0, "open loopback UDP sockets")
        var sa1 = sockaddr_in()
        sa1.sin_family = sa_family_t(AF_INET)
        sa1.sin_addr.s_addr = inet_addr("127.0.0.1")
        sa1.sin_port = 0
        var sa2 = sa1
        _ = withUnsafePointer(to: &sa1) { ptr in
            ptr.withMemoryRebound(to: sockaddr.self, capacity: 1) { Darwin.bind(sockPrimary, $0, socklen_t(MemoryLayout<sockaddr_in>.size)) }
        }
        _ = withUnsafePointer(to: &sa2) { ptr in
            ptr.withMemoryRebound(to: sockaddr.self, capacity: 1) { Darwin.bind(sockSilent, $0, socklen_t(MemoryLayout<sockaddr_in>.size)) }
        }
        var len1 = socklen_t(MemoryLayout<sockaddr_in>.size)
        _ = withUnsafeMutablePointer(to: &sa1) { ptr in
            ptr.withMemoryRebound(to: sockaddr.self, capacity: 1) { Darwin.getsockname(sockPrimary, $0, &len1) }
        }
        var len2 = socklen_t(MemoryLayout<sockaddr_in>.size)
        _ = withUnsafeMutablePointer(to: &sa2) { ptr in
            ptr.withMemoryRebound(to: sockaddr.self, capacity: 1) { Darwin.getsockname(sockSilent, $0, &len2) }
        }
        let silentPort = Int(UInt16(bigEndian: sa2.sin_port))
        let primaryPort = Int(UInt16(bigEndian: sa1.sin_port))
        Darwin.close(sockPrimary)
        Darwin.close(sockSilent)
        let quickTimeout = NatProbe.probeEndpoints(
            primary: StunEndpoint(host: "127.0.0.1", port: primaryPort),
            secondary: StunEndpoint(host: "127.0.0.1", port: silentPort),
            timeoutMs: 250
        )
        expect(quickTimeout.type == NatProbeResult.typeUnknown, "NatProbe unknown when primary has no listener")

        let natReq = SessionRequestPayload(
            mode: Wire.modeTrusted,
            capabilities: ["screen"],
            transport: "p2p",
            natType: NatProbeResult.typeSymmetricSequential,
            natPortStep: 2
        )
        let natReqData = try Wire.encoder.encode(natReq)
        let natReqJson = String(data: natReqData, encoding: .utf8) ?? ""
        expect(natReqJson.contains("\"nat_type\":\"symmetric-sequential\"") && natReqJson.contains("\"nat_port_step\":2"), "SessionRequestPayload encodes NAT hints")
        let noNatReqData = try Wire.encoder.encode(SessionRequestPayload(mode: Wire.modeTrusted, capabilities: ["screen"]))
        let noNatReqJson = String(data: noNatReqData, encoding: .utf8) ?? ""
        expect(!noNatReqJson.contains("nat_type") && !noNatReqJson.contains("nat_port_step"), "SessionRequestPayload omits nil NAT hints")

        expect(SessionOrientation.default == .portrait && !SessionOrientation.default.isLandscape, "SessionOrientation defaults to portrait")
        expect(SessionOrientation.portrait.toggled() == .landscape && SessionOrientation.landscape.isLandscape, "SessionOrientation toggles to landscape")
        expect(SessionOrientation.landscape.toggled() == .portrait, "SessionOrientation toggles back to portrait")

        expect(PointerControlMode.default == .directTouch && !PointerControlMode.default.isVirtualMouse, "PointerControlMode defaults to directTouch")
        expect(PointerControlMode.directTouch.toggled() == .virtualMouse && PointerControlMode.virtualMouse.isVirtualMouse, "PointerControlMode toggles to virtualMouse")
        let clampedPad = VirtualMouseMath.clampPadOffset(x: -50, y: 9999, containerWidth: 390, containerHeight: 844, padWidth: 216, padHeight: 120, margin: 12)
        expect(abs(clampedPad.x - 12) < 0.01 && abs(clampedPad.y - (844 - 12 - 120)) < 0.01, "VirtualMouseMath clamps pad offset within viewport")
        let projectedCursor = VirtualMouseMath.cursorScreenPosition(normalizedX: 0.5, normalizedY: 0.5, viewWidth: 1000, viewHeight: 500, remoteWidth: 1920, remoteHeight: 1080, zoomScale: 2.0, panX: 40, panY: -20)
        expect(projectedCursor != nil && abs(projectedCursor!.x - 540) < 0.5 && abs(projectedCursor!.y - 230) < 0.5, "VirtualMouseMath projects zoomed cursor accurately")

        // 7. AppUpdateChecker version comparison, markdown cleanup, and release selection
        expect(AppUpdateChecker.compareVersions("0.0.44", "0.0.43") == 1, "compareVersions 0.0.44 > 0.0.43")
        expect(AppUpdateChecker.compareVersions("0.0.43", "v0.0.43") == 0, "compareVersions strips v prefix")
        expect(AppUpdateChecker.compareVersions("0.0.10", "0.0.9") == 1, "compareVersions orders numeric components")
        expect(AppUpdateChecker.compareVersions("0.1.0", "0.0.99") == 1, "compareVersions orders minor > patch")
        let formattedNotes = AppUpdateChecker.formatReleaseNotes("## Header\n- **Bold** [Link](https://example.com)\n\n\nBody")
        expect(formattedNotes == "Header\n• Bold Link\n\nBody", "formatReleaseNotes cleans Markdown")
        expect(AppUpdateChecker.formatReleaseNotes(" \r\n ") == "", "formatReleaseNotes collapses blank notes")
        let bilingualBody = """
        ## Downloads

        Windows x64: [DeskPeer 0.0.48 installer](https://example.com/setup.exe)
        iOS (unsigned IPA): [DeskPeer 0.0.48 unsigned IPA](https://example.com/48.ipa)

        ### 中文

        - 修复双端在线状态。

        ### English

        - Fix asymmetric presence.
        """
        expect(AppUpdateChecker.formatReleaseNotes(bilingualBody, locale: "zh-Hans") == "• 修复双端在线状态。", "formatReleaseNotes selects Chinese section and strips Downloads")
        expect(AppUpdateChecker.formatReleaseNotes(bilingualBody, locale: "en-US") == "• Fix asymmetric presence.", "formatReleaseNotes selects English section and strips Downloads")
        expect(AppUpdateChecker.formatReleaseNotes("### 中文\n\n- 仅中文", locale: "en") == "• 仅中文", "formatReleaseNotes falls back to Chinese when English missing")
        expect(AppUpdateChecker.formatReleaseNotes("### English\n\n- English only", locale: "zh-Hans") == "• English only", "formatReleaseNotes falls back to English when Chinese missing")
        let mockSums = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef *deskpeer-ios-0.0.44-unsigned.ipa\n"
        expect(
            AppUpdateChecker.parseSha256Sums(mockSums, assetName: "deskpeer-ios-0.0.44-unsigned.ipa") == "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
            "parseSha256Sums extracts IPA checksum"
        )
        let releaseJSON = Data("""
        [
          {"tag_name":"v0.0.45","draft":true,"prerelease":false,"assets":[{"name":"deskpeer-ios-0.0.45-unsigned.ipa","browser_download_url":"https://example.com/45.ipa"}]},
          {"tag_name":"v0.0.44","draft":false,"prerelease":false,"body":"### 更新\\n- 优化更新弹窗","html_url":"https://github.com/Syngnat/deskpeer/releases/tag/v0.0.44","assets":[{"name":"deskpeer-ios-0.0.44-unsigned.ipa","browser_download_url":"https://example.com/44.ipa","size":1234,"digest":"sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}]}
        ]
        """.utf8)
        let pickedRelease = try AppUpdateChecker.selectLatestIosRelease(from: releaseJSON, currentVersion: "0.0.43")
        expect(
            pickedRelease?.version == "0.0.44" &&
            pickedRelease?.releaseNotes == "更新\n• 优化更新弹窗" &&
            pickedRelease?.size == 1234,
            "selectLatestIosRelease picks latest non-draft IPA with notes"
        )
        expect(try AppUpdateChecker.selectLatestIosRelease(from: releaseJSON, currentVersion: "0.0.44") == nil, "selectLatestIosRelease returns nil when up to date")
        let bilingualJSON = Data("""
        [
          {"tag_name":"v0.0.48","draft":false,"prerelease":false,"body":"## Downloads\\n\\nWindows x64: [Setup](https://example.com/setup.exe)\\n\\n### 中文\\n\\n- 中文条目\\n\\n### English\\n\\n- English item","assets":[{"name":"deskpeer-ios-0.0.48-unsigned.ipa","browser_download_url":"https://example.com/48.ipa","size":1234}]}
        ]
        """.utf8)
        expect(try AppUpdateChecker.selectLatestIosRelease(from: bilingualJSON, currentVersion: "0.0.47", locale: "zh-Hans")?.releaseNotes == "• 中文条目", "selectLatestIosRelease filters zh notes")
        expect(try AppUpdateChecker.selectLatestIosRelease(from: bilingualJSON, currentVersion: "0.0.47", locale: "en")?.releaseNotes == "• English item", "selectLatestIosRelease filters en notes")

        let bgMeta = BackgroundIpaDownloader.PendingDownloadMeta(
            version: "0.0.44",
            ipaName: "deskpeer-ios-0.0.44-unsigned.ipa",
            sha256: "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824",
            size: 5,
            ipaUrl: "https://example.com/44.ipa"
        )
        let bgMetaData = try BackgroundIpaDownloader.encodePendingMeta(bgMeta)
        expect(try BackgroundIpaDownloader.decodePendingMeta(bgMetaData) == bgMeta, "PendingDownloadMeta round-trips cleanly")
        let legacyMetaData = Data(#"{"version":"0.0.44","ipaName":"deskpeer-ios-0.0.44-unsigned.ipa","sha256":"2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824","size":5}"#.utf8)
        let decodedLegacyMeta = try BackgroundIpaDownloader.decodePendingMeta(legacyMetaData)
        let rel44 = AppReleaseInfo(
            version: "0.0.44",
            tag: "v0.0.44",
            ipaName: "deskpeer-ios-0.0.44-unsigned.ipa",
            ipaUrl: URL(string: "https://example.com/44.ipa")!,
            size: 5,
            sha256: "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"
        )
        expect(bgMeta.matches(rel44) && decodedLegacyMeta.matches(rel44), "PendingDownloadMeta matches equivalent release")
        let rel44WrongUrl = AppReleaseInfo(
            version: "0.0.44",
            tag: "v0.0.44",
            ipaName: "deskpeer-ios-0.0.44-unsigned.ipa",
            ipaUrl: URL(string: "https://example.com/44-alt.ipa")!,
            size: 5,
            sha256: "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"
        )
        expect(!bgMeta.matches(rel44WrongUrl), "PendingDownloadMeta rejects different ipaUrl")

        let bgDir = FileManager.default.temporaryDirectory.appendingPathComponent("deskpeer-bg-verify-\(UUID().uuidString)", isDirectory: true)
        defer { try? FileManager.default.removeItem(at: bgDir) }
        let bgDownloader = BackgroundIpaDownloader(sessionIdentifier: "top.syngnat.deskpeer.verify.\(UUID().uuidString)", updatesDirectoryURL: bgDir)
        try bgDownloader.saveResumeDataForTesting(Data("resume-plist-bytes".utf8), release: rel44)
        expect(bgDownloader.hasResumeData(for: rel44), "BackgroundIpaDownloader keeps matching resume data")
        expect(!bgDownloader.hasResumeData(for: rel44WrongUrl), "BackgroundIpaDownloader rejects mismatched release resume data")
        bgDownloader.cancelDownload()
        expect(!bgDownloader.hasResumeData(for: rel44), "cancelDownload clears persisted resume data")

        let resumableDir = FileManager.default.temporaryDirectory.appendingPathComponent("deskpeer-resumable-\(UUID().uuidString)", isDirectory: true)
        defer { try? FileManager.default.removeItem(at: resumableDir) }
        let sampleBytes = Data((0..<4096).map { UInt8(($0 * 17 + 5) & 0xff) })
        let sampleSha = SHA256.hash(data: sampleBytes).map { String(format: "%02x", $0) }.joined()
        let resumeSplit = (sampleBytes.count * 9) / 10
        final class ResumableStubURLProtocol: URLProtocol, @unchecked Sendable {
            nonisolated(unsafe) static var fullData = Data()
            nonisolated(unsafe) static var splitOffset = 0
            nonisolated(unsafe) static var callCount = 0
            nonisolated(unsafe) static var sawRangeHeader = ""

            override class func canInit(with request: URLRequest) -> Bool { true }
            override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }
            override func startLoading() {
                Self.callCount += 1
                let url = request.url!
                if Self.splitOffset == 0 {
                    let resp = HTTPURLResponse(
                        url: url,
                        statusCode: 200,
                        httpVersion: "HTTP/1.1",
                        headerFields: ["ETag": "\"ios-v1\"", "Content-Length": "\(Self.fullData.count)"]
                    )!
                    client?.urlProtocol(self, didReceive: resp, cacheStoragePolicy: .notAllowed)
                    client?.urlProtocol(self, didLoad: Self.fullData)
                    client?.urlProtocolDidFinishLoading(self)
                    return
                }
                if Self.callCount == 1 {
                    let resp = HTTPURLResponse(
                        url: url,
                        statusCode: 200,
                        httpVersion: "HTTP/1.1",
                        headerFields: ["ETag": "\"ios-v1\"", "Content-Length": "\(Self.fullData.count)"]
                    )!
                    client?.urlProtocol(self, didReceive: resp, cacheStoragePolicy: .notAllowed)
                    client?.urlProtocol(self, didLoad: Self.fullData.prefix(Self.splitOffset))
                    DispatchQueue.global().asyncAfter(deadline: .now() + 0.03) { [weak self] in
                        guard let self else { return }
                        self.client?.urlProtocol(self, didFailWithError: URLError(.networkConnectionLost))
                    }
                    return
                }
                Self.sawRangeHeader = request.value(forHTTPHeaderField: "Range") ?? ""
                let rest = Self.fullData.dropFirst(Self.splitOffset)
                let resp = HTTPURLResponse(
                    url: url,
                    statusCode: 206,
                    httpVersion: "HTTP/1.1",
                    headerFields: [
                        "ETag": "\"ios-v1\"",
                        "Content-Range": "bytes \(Self.splitOffset)-\(Self.fullData.count - 1)/\(Self.fullData.count)",
                        "Content-Length": "\(rest.count)"
                    ]
                )!
                client?.urlProtocol(self, didReceive: resp, cacheStoragePolicy: .notAllowed)
                client?.urlProtocol(self, didLoad: Data(rest))
                client?.urlProtocolDidFinishLoading(self)
            }
            override func stopLoading() {}
        }
        ResumableStubURLProtocol.fullData = sampleBytes
        ResumableStubURLProtocol.splitOffset = resumeSplit
        ResumableStubURLProtocol.callCount = 0
        ResumableStubURLProtocol.sawRangeHeader = ""

        let stubConfig = URLSessionConfiguration.ephemeral
        stubConfig.protocolClasses = [ResumableStubURLProtocol.self]
        let stubChecker = AppUpdateChecker(urlSession: URLSession(configuration: stubConfig))
        let resumeRelease = AppReleaseInfo(
            version: "0.0.51",
            tag: "v0.0.51",
            ipaName: "deskpeer-ios-0.0.51-unsigned.ipa",
            ipaUrl: URL(string: "https://example.com/51.ipa")!,
            size: Int64(sampleBytes.count),
            sha256: sampleSha
        )
        var firstFailed = false
        do {
            _ = try await stubChecker.downloadIpa(resumeRelease, updatesDirectory: resumableDir, maxAutoRetries: 0) { _ in }
        } catch {
            firstFailed = true
        }
        expect(firstFailed, "downloadIpa surfaces error on truncated first attempt when retries=0")
        let partFile = resumableDir.appendingPathComponent("deskpeer-ios-0.0.51-unsigned.ipa.part")
        let preservedSize = ((try? FileManager.default.attributesOfItem(atPath: partFile.path)[.size] as? NSNumber)?.intValue) ?? 0
        expect(preservedSize == resumeSplit, "downloadIpa preserves 90% partial file after network drop")

        let resumedFileURL = try await stubChecker.downloadIpa(resumeRelease, updatesDirectory: resumableDir, maxAutoRetries: 0) { _ in }
        expect(ResumableStubURLProtocol.sawRangeHeader == "bytes=\(resumeSplit)-", "downloadIpa sends exact Range header on retry")
        expect(try Data(contentsOf: resumedFileURL) == sampleBytes, "downloadIpa produces exact SHA-256 verified IPA after 90% resume")

        // Checksum mismatch removes corrupted .part/.meta files rather than preserving poisoned cache.
        ResumableStubURLProtocol.callCount = 99
        ResumableStubURLProtocol.splitOffset = 0
        let wrongShaRelease = AppReleaseInfo(
            version: "0.0.51",
            tag: "v0.0.51",
            ipaName: "deskpeer-ios-0.0.51-bad.ipa",
            ipaUrl: URL(string: "https://example.com/51-bad.ipa")!,
            size: Int64(sampleBytes.count),
            sha256: String(repeating: "0", count: 64)
        )
        var mismatchCaught = false
        do {
            _ = try await stubChecker.downloadIpa(wrongShaRelease, updatesDirectory: resumableDir, maxAutoRetries: 0) { _ in }
        } catch AppUpdateError.checksumMismatch {
            mismatchCaught = true
        }
        expect(mismatchCaught, "downloadIpa throws checksumMismatch when SHA-256 differs")
        expect(!FileManager.default.fileExists(atPath: resumableDir.appendingPathComponent("deskpeer-ios-0.0.51-bad.ipa.part").path), "downloadIpa cleans .part after checksumMismatch")

        let parsedRange = AppUpdateChecker.parseContentRange("bytes 900-999/1000")
        expect(parsedRange?.start == 900 && parsedRange?.end == 999 && parsedRange?.total == 1000, "parseContentRange handles valid 206 Content-Range")
        expect(AppUpdateChecker.parseContentRange("bytes 0-10/10") == nil, "parseContentRange rejects end >= total")
        expect(AppUpdateChecker.parseContentRange("bytes 0-0/0") == nil, "parseContentRange rejects total == 0")
        expect(AppUpdateChecker.parseContentRange("bytes 10-5/20") == nil, "parseContentRange rejects end < start")
        expect(AppUpdateChecker.parseContentRange("bytes 0-\(Int64.max)/*") == nil, "parseContentRange rejects Int64.max end")
        expect(!AppUpdateChecker.isStrongETag("W/\"weak\"") && !AppUpdateChecker.isStrongETag("w/\"weak\"") && !AppUpdateChecker.isStrongETag("") && AppUpdateChecker.isStrongETag("\"strong\""), "isStrongETag distinguishes strong and weak tags")

        // Safe update filename and default Application Support directory checks
        for unsafeName in ["", " ", ".", "..", "../evil.ipa", "sub/evil.ipa", "sub\\evil.ipa", "a..b.ipa", "bad\0.ipa"] {
            expect(!AppUpdateChecker.isSafeUpdateFileName(unsafeName), "isSafeUpdateFileName rejects \(unsafeName)")
            expect(AppUpdateChecker.resolveSafeUpdateFileURL(in: resumableDir, fileName: unsafeName) == nil, "resolveSafeUpdateFileURL rejects \(unsafeName)")
        }
        expect(AppUpdateChecker.resolveSafeUpdateFileURL(in: resumableDir, fileName: "deskpeer-ios-0.0.53-unsigned.ipa") != nil, "resolveSafeUpdateFileURL accepts safe ipa name")

        let defaultUpdatesDir = try AppUpdateChecker.defaultUpdatesDirectory()
        expect(defaultUpdatesDir.path.contains("Application Support") && defaultUpdatesDir.lastPathComponent == "deskpeer-updates", "defaultUpdatesDirectory uses Application Support/deskpeer-updates")
        let backupExcluded = (try? defaultUpdatesDir.resourceValues(forKeys: [.isExcludedFromBackupKey]).isExcludedFromBackup) ?? false
        expect(backupExcluded, "defaultUpdatesDirectory sets isExcludedFromBackup = true")

        // PendingDownloadMeta must NEVER treat nil == nil sha256 as a match
        let nilShaMeta = BackgroundIpaDownloader.PendingDownloadMeta(version: "0.0.53", ipaName: "a.ipa", sha256: nil, size: 10, ipaUrl: "https://example.com/a.ipa")
        let nilShaRelease = AppReleaseInfo(version: "0.0.53", tag: "v0.0.53", ipaName: "a.ipa", ipaUrl: URL(string: "https://example.com/a.ipa")!, size: 10, sha256: nil)
        expect(!nilShaMeta.matches(nilShaRelease), "PendingDownloadMeta never matches nil == nil sha256")

        // Hardening URLProtocol stub for checkForUpdate, downloadIpa, and BackgroundIpaDownloader
        final class HardeningStubURLProtocol: URLProtocol, @unchecked Sendable {
            nonisolated(unsafe) static var handler: (@Sendable (URLRequest, HardeningStubURLProtocol, URLProtocolClient) -> Void)?
            override class func canInit(with request: URLRequest) -> Bool { true }
            override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }
            override func startLoading() {
                guard let client, let h = Self.handler else { return }
                h(request, self, client)
            }
            override func stopLoading() {}
        }

        let hardConfig = URLSessionConfiguration.ephemeral
        hardConfig.protocolClasses = [HardeningStubURLProtocol.self]
        let hardSession = URLSession(configuration: hardConfig)
        let hardChecker = AppUpdateChecker(repo: "Syngnat/deskpeer", urlSession: hardSession)

        // 7a. checkForUpdate fails closed when release lacks both digest and SHA256SUMS
        HardeningStubURLProtocol.handler = { req, proto, client in
            let body = Data("""
            [{"tag_name":"v0.0.99","draft":false,"prerelease":false,"assets":[{"name":"deskpeer-ios-0.0.99-unsigned.ipa","browser_download_url":"https://example.com/99.ipa","size":100}]}]
            """.utf8)
            let resp = HTTPURLResponse(url: req.url!, statusCode: 200, httpVersion: "HTTP/1.1", headerFields: ["Content-Type": "application/json"])!
            client.urlProtocol(proto, didReceive: resp, cacheStoragePolicy: .notAllowed)
            client.urlProtocol(proto, didLoad: body)
            client.urlProtocolDidFinishLoading(proto)
        }
        var missingChecksumThrew = false
        do {
            _ = try await hardChecker.checkForUpdate(currentVersion: "0.0.50")
        } catch AppUpdateError.checksumMismatch {
            missingChecksumThrew = true
        }
        expect(missingChecksumThrew, "checkForUpdate fails closed with checksumMismatch when digest and SHA256SUMS are absent")

        // 7b. checkForUpdate does NOT swallow SHA256SUMS HTTP 500 error
        HardeningStubURLProtocol.handler = { req, proto, client in
            if req.url!.absoluteString.contains("SHA256SUMS") {
                let resp = HTTPURLResponse(url: req.url!, statusCode: 500, httpVersion: "HTTP/1.1", headerFields: nil)!
                client.urlProtocol(proto, didReceive: resp, cacheStoragePolicy: .notAllowed)
                client.urlProtocolDidFinishLoading(proto)
                return
            }
            let body = Data("""
            [{"tag_name":"v0.0.99","draft":false,"prerelease":false,"assets":[
              {"name":"deskpeer-ios-0.0.99-unsigned.ipa","browser_download_url":"https://example.com/99.ipa","size":100},
              {"name":"SHA256SUMS","browser_download_url":"https://example.com/SHA256SUMS","size":100}
            ]}]
            """.utf8)
            let resp = HTTPURLResponse(url: req.url!, statusCode: 200, httpVersion: "HTTP/1.1", headerFields: ["Content-Type": "application/json"])!
            client.urlProtocol(proto, didReceive: resp, cacheStoragePolicy: .notAllowed)
            client.urlProtocol(proto, didLoad: body)
            client.urlProtocolDidFinishLoading(proto)
        }
        var sumsHttp500Threw = false
        do {
            _ = try await hardChecker.checkForUpdate(currentVersion: "0.0.50")
        } catch AppUpdateError.network {
            sumsHttp500Threw = true
        }
        expect(sumsHttp500Threw, "checkForUpdate fails closed when SHA256SUMS fetch returns HTTP 500")

        // 7c. checkForUpdate resolves valid SHA256SUMS cleanly
        HardeningStubURLProtocol.handler = { req, proto, client in
            if req.url!.absoluteString.contains("SHA256SUMS") {
                let body = Data("\(sampleSha)  deskpeer-ios-0.0.99-unsigned.ipa\n".utf8)
                let resp = HTTPURLResponse(url: req.url!, statusCode: 200, httpVersion: "HTTP/1.1", headerFields: nil)!
                client.urlProtocol(proto, didReceive: resp, cacheStoragePolicy: .notAllowed)
                client.urlProtocol(proto, didLoad: body)
                client.urlProtocolDidFinishLoading(proto)
                return
            }
            let body = Data("""
            [{"tag_name":"v0.0.99","draft":false,"prerelease":false,"assets":[
              {"name":"deskpeer-ios-0.0.99-unsigned.ipa","browser_download_url":"https://example.com/99.ipa","size":100},
              {"name":"SHA256SUMS","browser_download_url":"https://example.com/SHA256SUMS","size":100}
            ]}]
            """.utf8)
            let resp = HTTPURLResponse(url: req.url!, statusCode: 200, httpVersion: "HTTP/1.1", headerFields: ["Content-Type": "application/json"])!
            client.urlProtocol(proto, didReceive: resp, cacheStoragePolicy: .notAllowed)
            client.urlProtocol(proto, didLoad: body)
            client.urlProtocolDidFinishLoading(proto)
        }
        let resolvedRel = try await hardChecker.checkForUpdate(currentVersion: "0.0.50")
        expect(resolvedRel?.sha256 == sampleSha, "checkForUpdate resolves SHA256SUMS cleanly")

        // 7d. downloadIpa fails closed when sha256 is nil or ipaName is unsafe
        var nilShaDownloadThrew = false
        do {
            _ = try await hardChecker.downloadIpa(nilShaRelease, updatesDirectory: resumableDir, maxAutoRetries: 0) { _ in }
        } catch AppUpdateError.checksumMismatch {
            nilShaDownloadThrew = true
        }
        expect(nilShaDownloadThrew, "downloadIpa fails closed when release.sha256 is nil")

        let unsafeNameRelease = AppReleaseInfo(version: "0.0.53", tag: "v0.0.53", ipaName: "../escape.ipa", ipaUrl: URL(string: "https://example.com/escape.ipa")!, size: Int64(sampleBytes.count), sha256: sampleSha)
        var unsafeNameThrew = false
        do {
            _ = try await hardChecker.downloadIpa(unsafeNameRelease, updatesDirectory: resumableDir, maxAutoRetries: 0) { _ in }
        } catch AppUpdateError.downloadFailed {
            unsafeNameThrew = true
        }
        expect(unsafeNameThrew, "downloadIpa rejects path traversal ipaName")

        // 7e. Weak ETag skipped in If-Range (falls back to Last-Modified) + Accept-Encoding: identity + bounded sub-range 206
        let chunkDir = FileManager.default.temporaryDirectory.appendingPathComponent("deskpeer-subrange-\(UUID().uuidString)", isDirectory: true)
        defer { try? FileManager.default.removeItem(at: chunkDir) }
        try FileManager.default.createDirectory(at: chunkDir, withIntermediateDirectories: true)
        let chunkRel = AppReleaseInfo(
            version: "0.0.53",
            tag: "v0.0.53",
            ipaName: "chunk.ipa",
            ipaUrl: URL(string: "https://example.com/chunk.ipa")!,
            size: Int64(sampleBytes.count),
            sha256: sampleSha
        )
        let chunkPart = chunkDir.appendingPathComponent("chunk.ipa.part")
        let chunkMeta = chunkDir.appendingPathComponent("chunk.ipa.part.meta")
        try sampleBytes.prefix(1024).write(to: chunkPart)
        let lastModHeader = "Wed, 02 Dec 2026 10:00:00 GMT"
        try JSONEncoder().encode(AppUpdateChecker.PartMeta(
            url: chunkRel.ipaUrl.absoluteString,
            sha256: sampleSha,
            totalSize: Int64(sampleBytes.count),
            etag: "W/\"weak-tag\"",
            lastModified: lastModHeader
        )).write(to: chunkMeta)

        final class HeaderBox: @unchecked Sendable {
            let lock = NSLock()
            var ifRanges: [String] = []
            var encodings: [String] = []
            var count = 0
        }
        let headerBox = HeaderBox()
        HardeningStubURLProtocol.handler = { req, proto, client in
            headerBox.lock.lock()
            headerBox.count += 1
            headerBox.ifRanges.append(req.value(forHTTPHeaderField: "If-Range") ?? "")
            headerBox.encodings.append(req.value(forHTTPHeaderField: "Accept-Encoding") ?? "")
            headerBox.lock.unlock()
            let rng = req.value(forHTTPHeaderField: "Range") ?? "bytes=0-"
            let start = Int(rng.replacingOccurrences(of: "bytes=", with: "").replacingOccurrences(of: "-", with: "")) ?? 0
            let end = min(start + 1023, sampleBytes.count - 1)
            let slice = sampleBytes[start...end]
            let resp = HTTPURLResponse(
                url: req.url!,
                statusCode: 206,
                httpVersion: "HTTP/1.1",
                headerFields: [
                    "ETag": "W/\"weak-tag\"",
                    "Last-Modified": lastModHeader,
                    "Content-Range": "bytes \(start)-\(end)/\(sampleBytes.count)",
                    "Content-Length": "\(slice.count)"
                ]
            )!
            client.urlProtocol(proto, didReceive: resp, cacheStoragePolicy: .notAllowed)
            client.urlProtocol(proto, didLoad: Data(slice))
            client.urlProtocolDidFinishLoading(proto)
        }
        let chunkedURL = try await hardChecker.downloadIpa(chunkRel, updatesDirectory: chunkDir, maxAutoRetries: 0, retryBackoffMs: []) { _ in }
        expect(try Data(contentsOf: chunkedURL) == sampleBytes, "downloadIpa completes across 3 bounded 206 sub-range chunks with 0 retries")
        expect(headerBox.count == 3, "expected 3 bounded 206 sub-range requests")
        expect(headerBox.ifRanges.first == lastModHeader, "weak ETag falls back to Last-Modified in If-Range")
        expect(headerBox.encodings.allSatisfy { $0 == "identity" }, "downloadIpa sends Accept-Encoding: identity")

        // 7f. Corrupt 100%-sized .part auto-recovers by clearing and downloading fresh once
        let corruptDir = FileManager.default.temporaryDirectory.appendingPathComponent("deskpeer-corrupt-\(UUID().uuidString)", isDirectory: true)
        defer { try? FileManager.default.removeItem(at: corruptDir) }
        try FileManager.default.createDirectory(at: corruptDir, withIntermediateDirectories: true)
        let corruptRel = AppReleaseInfo(
            version: "0.0.53",
            tag: "v0.0.53",
            ipaName: "recover.ipa",
            ipaUrl: URL(string: "https://example.com/recover.ipa")!,
            size: Int64(sampleBytes.count),
            sha256: sampleSha
        )
        try Data(repeating: 0xAB, count: sampleBytes.count).write(to: corruptDir.appendingPathComponent("recover.ipa.part"))
        try JSONEncoder().encode(AppUpdateChecker.PartMeta(
            url: corruptRel.ipaUrl.absoluteString,
            sha256: sampleSha,
            totalSize: Int64(sampleBytes.count)
        )).write(to: corruptDir.appendingPathComponent("recover.ipa.part.meta"))
        HardeningStubURLProtocol.handler = { req, proto, client in
            let resp = HTTPURLResponse(url: req.url!, statusCode: 200, httpVersion: "HTTP/1.1", headerFields: ["Content-Length": "\(sampleBytes.count)"])!
            client.urlProtocol(proto, didReceive: resp, cacheStoragePolicy: .notAllowed)
            client.urlProtocol(proto, didLoad: sampleBytes)
            client.urlProtocolDidFinishLoading(proto)
        }
        let recoveredURL = try await hardChecker.downloadIpa(corruptRel, updatesDirectory: corruptDir, maxAutoRetries: 0) { _ in }
        expect(try Data(contentsOf: recoveredURL) == sampleBytes, "downloadIpa auto-recovers corrupt 100%-sized .part by downloading fresh")

        // 7g. 206 strong ETag mismatch & 416 expectedSize mismatch discard .part and restart cleanly
        let mismatchDir = FileManager.default.temporaryDirectory.appendingPathComponent("deskpeer-mismatch-\(UUID().uuidString)", isDirectory: true)
        defer { try? FileManager.default.removeItem(at: mismatchDir) }
        try FileManager.default.createDirectory(at: mismatchDir, withIntermediateDirectories: true)
        let mismatchRel = AppReleaseInfo(
            version: "0.0.53",
            tag: "v0.0.53",
            ipaName: "etag-mismatch.ipa",
            ipaUrl: URL(string: "https://example.com/etag-mismatch.ipa")!,
            size: Int64(sampleBytes.count),
            sha256: sampleSha
        )
        try sampleBytes.prefix(1024).write(to: mismatchDir.appendingPathComponent("etag-mismatch.ipa.part"))
        try JSONEncoder().encode(AppUpdateChecker.PartMeta(
            url: mismatchRel.ipaUrl.absoluteString,
            sha256: sampleSha,
            totalSize: Int64(sampleBytes.count),
            etag: "\"old-strong\""
        )).write(to: mismatchDir.appendingPathComponent("etag-mismatch.ipa.part.meta"))
        let mismatchCounter = HeaderBox()
        HardeningStubURLProtocol.handler = { req, proto, client in
            mismatchCounter.lock.lock()
            mismatchCounter.count += 1
            let n = mismatchCounter.count
            mismatchCounter.lock.unlock()
            if n == 1 {
                let resp = HTTPURLResponse(
                    url: req.url!,
                    statusCode: 206,
                    httpVersion: "HTTP/1.1",
                    headerFields: [
                        "ETag": "\"new-strong\"",
                        "Content-Range": "bytes 1024-\(sampleBytes.count - 1)/\(sampleBytes.count)"
                    ]
                )!
                client.urlProtocol(proto, didReceive: resp, cacheStoragePolicy: .notAllowed)
                client.urlProtocol(proto, didLoad: Data(sampleBytes.dropFirst(1024)))
                client.urlProtocolDidFinishLoading(proto)
                return
            }
            let resp = HTTPURLResponse(url: req.url!, statusCode: 200, httpVersion: "HTTP/1.1", headerFields: ["ETag": "\"new-strong\"", "Content-Length": "\(sampleBytes.count)"])!
            client.urlProtocol(proto, didReceive: resp, cacheStoragePolicy: .notAllowed)
            client.urlProtocol(proto, didLoad: sampleBytes)
            client.urlProtocolDidFinishLoading(proto)
        }
        let etagRecovered = try await hardChecker.downloadIpa(mismatchRel, updatesDirectory: mismatchDir, maxAutoRetries: 0) { _ in }
        let etagRecoveredData = try Data(contentsOf: etagRecovered)
        expect(mismatchCounter.count == 2 && etagRecoveredData == sampleBytes, "downloadIpa discards stale .part on 206 strong ETag mismatch and restarts cleanly")

        // 7g-2. 416 with total mismatching release.size discards .part and downloads fresh cleanly
        let mismatch416Rel = AppReleaseInfo(
            version: "0.0.53",
            tag: "v0.0.53",
            ipaName: "range416-mismatch.ipa",
            ipaUrl: URL(string: "https://example.com/range416-mismatch.ipa")!,
            size: Int64(sampleBytes.count),
            sha256: sampleSha
        )
        let halfBytes = sampleBytes.prefix(2048)
        try halfBytes.write(to: mismatchDir.appendingPathComponent("range416-mismatch.ipa.part"))
        try JSONEncoder().encode(AppUpdateChecker.PartMeta(
            url: mismatch416Rel.ipaUrl.absoluteString,
            sha256: sampleSha,
            totalSize: Int64(sampleBytes.count)
        )).write(to: mismatchDir.appendingPathComponent("range416-mismatch.ipa.part.meta"))
        let counter416 = HeaderBox()
        HardeningStubURLProtocol.handler = { req, proto, client in
            counter416.lock.lock()
            counter416.count += 1
            let n = counter416.count
            counter416.lock.unlock()
            if n == 1 && req.value(forHTTPHeaderField: "Range") != nil {
                let resp = HTTPURLResponse(
                    url: req.url!,
                    statusCode: 416,
                    httpVersion: "HTTP/1.1",
                    headerFields: ["Content-Range": "bytes */\(halfBytes.count)"]
                )!
                client.urlProtocol(proto, didReceive: resp, cacheStoragePolicy: .notAllowed)
                client.urlProtocolDidFinishLoading(proto)
                return
            }
            let resp = HTTPURLResponse(url: req.url!, statusCode: 200, httpVersion: "HTTP/1.1", headerFields: ["Content-Length": "\(sampleBytes.count)"])!
            client.urlProtocol(proto, didReceive: resp, cacheStoragePolicy: .notAllowed)
            client.urlProtocol(proto, didLoad: sampleBytes)
            client.urlProtocolDidFinishLoading(proto)
        }
        let recovered416 = try await hardChecker.downloadIpa(mismatch416Rel, updatesDirectory: mismatchDir, maxAutoRetries: 0) { _ in }
        let recovered416Data = try Data(contentsOf: recovered416)
        expect(counter416.count == 2 && recovered416Data == sampleBytes, "downloadIpa rejects 416 when total mismatches expectedSize and downloads fresh")

        // 7h. Max bytes cap rejects oversized download and cleans .part
        var maxBytesThrew = false
        HardeningStubURLProtocol.handler = { req, proto, client in
            let resp = HTTPURLResponse(url: req.url!, statusCode: 200, httpVersion: "HTTP/1.1", headerFields: nil)!
            client.urlProtocol(proto, didReceive: resp, cacheStoragePolicy: .notAllowed)
            client.urlProtocol(proto, didLoad: sampleBytes)
            client.urlProtocolDidFinishLoading(proto)
        }
        let cappedRel = AppReleaseInfo(version: "0.0.53", tag: "v0.0.53", ipaName: "capped.ipa", ipaUrl: URL(string: "https://example.com/capped.ipa")!, size: 0, sha256: sampleSha)
        do {
            _ = try await hardChecker.downloadIpa(cappedRel, updatesDirectory: mismatchDir, maxAutoRetries: 0, maxBytes: 1024) { _ in }
        } catch AppUpdateError.downloadFailed {
            maxBytesThrew = true
        }
        expect(maxBytesThrew, "downloadIpa enforces maxBytes cap on streamed body")

        // 7i. Task cancellation cleans .part/.meta and throws CancellationError
        let cancelDir = FileManager.default.temporaryDirectory.appendingPathComponent("deskpeer-cancel-\(UUID().uuidString)", isDirectory: true)
        defer { try? FileManager.default.removeItem(at: cancelDir) }
        let cancelRel = AppReleaseInfo(version: "0.0.53", tag: "v0.0.53", ipaName: "cancel.ipa", ipaUrl: URL(string: "https://example.com/cancel.ipa")!, size: Int64(sampleBytes.count), sha256: sampleSha)
        HardeningStubURLProtocol.handler = { req, proto, client in
            let resp = HTTPURLResponse(url: req.url!, statusCode: 200, httpVersion: "HTTP/1.1", headerFields: ["Content-Length": "\(sampleBytes.count)"])!
            client.urlProtocol(proto, didReceive: resp, cacheStoragePolicy: .notAllowed)
            client.urlProtocol(proto, didLoad: sampleBytes.prefix(512))
            DispatchQueue.global().asyncAfter(deadline: .now() + 0.4) {
                client.urlProtocol(proto, didFailWithError: URLError(.cancelled))
            }
        }
        let cancelTask = Task {
            try await hardChecker.downloadIpa(cancelRel, updatesDirectory: cancelDir, maxAutoRetries: 2, retryBackoffMs: []) { _ in }
        }
        try await Task.sleep(nanoseconds: 50_000_000)
        cancelTask.cancel()
        var cancelledCleanly = false
        do {
            _ = try await cancelTask.value
        } catch is CancellationError {
            cancelledCleanly = true
        }
        expect(cancelledCleanly, "downloadIpa throws CancellationError on Task cancellation")
        expect(!FileManager.default.fileExists(atPath: cancelDir.appendingPathComponent("cancel.ipa.part").path), "downloadIpa cleans .part on cancellation")

        // 7j. BackgroundIpaDownloader fail-closed missing meta/sha256, 403 expired resume retry, and cancel+restart task ID isolation
        let bgHardDir = FileManager.default.temporaryDirectory.appendingPathComponent("deskpeer-bghard-\(UUID().uuidString)", isDirectory: true)
        defer { try? FileManager.default.removeItem(at: bgHardDir) }
        let bgSessionConfig = URLSessionConfiguration.ephemeral
        bgSessionConfig.protocolClasses = [HardeningStubURLProtocol.self]
        let bgHard = BackgroundIpaDownloader(
            sessionIdentifier: "top.syngnat.deskpeer.bghard.\(UUID().uuidString)",
            updatesDirectoryURL: bgHardDir,
            sessionConfiguration: bgSessionConfig
        )
        defer { bgHard.invalidate() }

        final class EventCollector: @unchecked Sendable {
            let lock = NSLock()
            var events: [BackgroundIpaDownloader.Event] = []
            var semaphore = DispatchSemaphore(value: 0)
            func push(_ e: BackgroundIpaDownloader.Event) {
                lock.lock()
                events.append(e)
                lock.unlock()
                semaphore.signal()
            }
            func reset() {
                lock.lock()
                events.removeAll()
                semaphore = DispatchSemaphore(value: 0)
                lock.unlock()
            }
            func waitUntil(timeout: TimeInterval = 5.0, predicate: ([BackgroundIpaDownloader.Event]) -> Bool) -> [BackgroundIpaDownloader.Event] {
                let deadline = Date().addingTimeInterval(timeout)
                while Date() < deadline {
                    lock.lock()
                    let snapshot = events
                    lock.unlock()
                    if predicate(snapshot) {
                        return snapshot
                    }
                    _ = semaphore.wait(timeout: .now() + 0.05)
                }
                lock.lock()
                defer { lock.unlock() }
                return events
            }
        }
        let collector = EventCollector()
        bgHard.setEventHandler { collector.push($0) }

        // Fail closed when release.sha256 is nil
        bgHard.startDownload(release: nilShaRelease)
        let nilEvents = collector.waitUntil { $0.contains { if case .failed = $0 { return true }; return false } }
        expect(nilEvents.contains { if case .failed = $0 { return true }; return false }, "BackgroundIpaDownloader fails closed when release.sha256 is nil")

        // Fail closed when pending-download.json is missing on didFinishDownloadingTo
        collector.reset()
        let orphanTmp = bgHardDir.appendingPathComponent("orphan.tmp")
        try FileManager.default.createDirectory(at: bgHardDir, withIntermediateDirectories: true)
        try sampleBytes.write(to: orphanTmp)
        let dummySession = URLSession(configuration: .ephemeral)
        let dummyTask = dummySession.downloadTask(with: URL(string: "https://example.com/orphan.ipa")!)
        bgHard.urlSession(dummySession, downloadTask: dummyTask, didFinishDownloadingTo: orphanTmp)
        let orphanEvents = collector.waitUntil { $0.contains { if case .failed = $0 { return true }; return false } }
        expect(orphanEvents.contains { if case .failed = $0 { return true }; return false }, "BackgroundIpaDownloader fails closed when pending metadata is missing")
        expect(!FileManager.default.fileExists(atPath: orphanTmp.path), "BackgroundIpaDownloader deletes file when pending metadata is missing")
        dummySession.invalidateAndCancel()

        // Cancel + immediate restart ignores superseded/cancelled task callbacks and completes new download cleanly
        collector.reset()
        let bgRel = AppReleaseInfo(
            version: "0.0.53",
            tag: "v0.0.53",
            ipaName: "deskpeer-ios-0.0.53-unsigned.ipa",
            ipaUrl: URL(string: "https://example.com/bg53.ipa")!,
            size: Int64(sampleBytes.count),
            sha256: sampleSha
        )
        let bgReqCounter = HeaderBox()
        let firstBgStartedBox = HeaderBox()
        HardeningStubURLProtocol.handler = { req, proto, client in
            bgReqCounter.lock.lock()
            bgReqCounter.count += 1
            let n = bgReqCounter.count
            bgReqCounter.lock.unlock()
            if n == 1 {
                let resp = HTTPURLResponse(url: req.url!, statusCode: 200, httpVersion: "HTTP/1.1", headerFields: ["Content-Length": "\(sampleBytes.count)"])!
                client.urlProtocol(proto, didReceive: resp, cacheStoragePolicy: .notAllowed)
                client.urlProtocol(proto, didLoad: sampleBytes.prefix(256))
                firstBgStartedBox.lock.lock()
                firstBgStartedBox.count = 1
                firstBgStartedBox.lock.unlock()
                DispatchQueue.global().asyncAfter(deadline: .now() + 0.15) {
                    client.urlProtocol(proto, didFailWithError: URLError(.cancelled))
                }
                return
            }
            let resp = HTTPURLResponse(url: req.url!, statusCode: 200, httpVersion: "HTTP/1.1", headerFields: ["Content-Length": "\(sampleBytes.count)"])!
            client.urlProtocol(proto, didReceive: resp, cacheStoragePolicy: .notAllowed)
            client.urlProtocol(proto, didLoad: sampleBytes)
            client.urlProtocolDidFinishLoading(proto)
        }
        bgHard.startDownload(release: bgRel)
        for _ in 0..<60 {
            let started = firstBgStartedBox.lock.withLock { firstBgStartedBox.count > 0 }
            if started { break }
            try await Task.sleep(nanoseconds: 20_000_000)
        }
        bgHard.cancelDownload()
        bgHard.startDownload(release: bgRel)
        let restartEvents = collector.waitUntil { evs in
            evs.contains { if case .completed = $0 { return true }; return false }
        }
        let completedURL: URL? = restartEvents.compactMap {
            if case .completed(let u, _) = $0 { return u }
            return nil
        }.first
        expect(completedURL != nil && (try? Data(contentsOf: completedURL!)) == sampleBytes, "BackgroundIpaDownloader cancel + immediate restart completes cleanly without old task interference")
        expect(!restartEvents.contains { if case .failed = $0 { return true }; return false }, "cancelled old task must not emit .failed after restart")

        // Expired resumeData returning HTTP 403 triggers single fresh retry and completes
        let bg403Dir = FileManager.default.temporaryDirectory.appendingPathComponent("deskpeer-bg403-\(UUID().uuidString)", isDirectory: true)
        defer { try? FileManager.default.removeItem(at: bg403Dir) }
        let bg403Config = URLSessionConfiguration.ephemeral
        bg403Config.protocolClasses = [HardeningStubURLProtocol.self]
        let bg403 = BackgroundIpaDownloader(
            sessionIdentifier: "top.syngnat.deskpeer.bg403.\(UUID().uuidString)",
            updatesDirectoryURL: bg403Dir,
            sessionConfiguration: bg403Config
        )
        defer { bg403.invalidate() }
        collector.reset()
        bg403.setEventHandler { collector.push($0) }

        let rel403 = AppReleaseInfo(
            version: "0.0.54",
            tag: "v0.0.54",
            ipaName: "deskpeer-ios-0.0.54-unsigned.ipa",
            ipaUrl: URL(string: "https://example.com/bg54-fresh.ipa")!,
            size: Int64(sampleBytes.count),
            sha256: sampleSha
        )
        // Create a real URLSession resumeData blob pointing to an expired URL, then return 403 on resume and 200 on fresh retry.
        let stageCounter = HeaderBox()
        HardeningStubURLProtocol.handler = { req, proto, client in
            stageCounter.lock.lock()
            stageCounter.count += 1
            let n = stageCounter.count
            stageCounter.lock.unlock()
            if n == 1 {
                let resp = HTTPURLResponse(
                    url: req.url!,
                    statusCode: 200,
                    httpVersion: "HTTP/1.1",
                    headerFields: [
                        "ETag": "\"s3-v1\"",
                        "Accept-Ranges": "bytes",
                        "Content-Length": "\(sampleBytes.count)"
                    ]
                )!
                client.urlProtocol(proto, didReceive: resp, cacheStoragePolicy: .notAllowed)
                client.urlProtocol(proto, didLoad: sampleBytes.prefix(1024))
                DispatchQueue.global().asyncAfter(deadline: .now() + 0.05) {
                    client.urlProtocol(proto, didFailWithError: URLError(.networkConnectionLost))
                }
                return
            }
            if n == 2 {
                let resp = HTTPURLResponse(url: req.url!, statusCode: 403, httpVersion: "HTTP/1.1", headerFields: ["Content-Type": "application/xml"])!
                client.urlProtocol(proto, didReceive: resp, cacheStoragePolicy: .notAllowed)
                client.urlProtocol(proto, didLoad: Data("<Error><Code>AccessDenied</Code></Error>".utf8))
                client.urlProtocolDidFinishLoading(proto)
                return
            }
            let resp = HTTPURLResponse(url: req.url!, statusCode: 200, httpVersion: "HTTP/1.1", headerFields: ["Content-Length": "\(sampleBytes.count)"])!
            client.urlProtocol(proto, didReceive: resp, cacheStoragePolicy: .notAllowed)
            client.urlProtocol(proto, didLoad: sampleBytes)
            client.urlProtocolDidFinishLoading(proto)
        }
        bg403.startDownload(release: rel403)
        let firstFailEvents = collector.waitUntil { evs in
            evs.contains { if case .failed = $0 { return true }; return false }
        }
        expect(firstFailEvents.contains { if case .failed = $0 { return true }; return false }, "first drop emits failed")
        if bg403.hasResumeData(for: rel403) {
            collector.reset()
            bg403.startDownload(release: rel403)
            let retry403Events = collector.waitUntil { evs in
                evs.contains { if case .completed = $0 { return true }; return false }
            }
            let file403: URL? = retry403Events.compactMap {
                if case .completed(let u, _) = $0 { return u }
                return nil
            }.first
            expect(file403 != nil && (try? Data(contentsOf: file403!)) == sampleBytes, "BackgroundIpaDownloader auto-retries fresh URL once when saved resumeData hits HTTP 403")
            expect(stageCounter.count == 3, "expected 3 requests (initial drop + 403 resume + fresh 200 retry)")
        } else {
            // Even if ephemeral URLProtocol did not produce OS resumeData, explicitly verify 403 fallback path via a valid synthetic plist.
            let fakeTemp = FileManager.default.temporaryDirectory.appendingPathComponent("deskpeer-fake-resume-\(UUID().uuidString).tmp")
            try sampleBytes.prefix(512).write(to: fakeTemp)
            defer { try? FileManager.default.removeItem(at: fakeTemp) }
            let plistDict: [String: Any] = [
                "NSURLSessionResumeInfoVersion": 2,
                "NSURLSessionDownloadURL": rel403.ipaUrl.absoluteString,
                "NSURLSessionResumeBytesReceived": 512,
                "NSURLSessionResumeInfoTempFileName": fakeTemp.lastPathComponent,
                "NSURLSessionResumeEntityTag": "\"s3-v1\""
            ]
            let syntheticResume = try PropertyListSerialization.data(fromPropertyList: plistDict, format: .binary, options: 0)
            try bg403.saveResumeDataForTesting(syntheticResume, release: rel403)
            collector.reset()
            bg403.startDownload(release: rel403)
            let retry403Events = collector.waitUntil { evs in
                evs.contains { if case .completed = $0 { return true }; return false }
            }
            let file403: URL? = retry403Events.compactMap {
                if case .completed(let u, _) = $0 { return u }
                return nil
            }.first
            expect(file403 != nil && (try? Data(contentsOf: file403!)) == sampleBytes, "BackgroundIpaDownloader auto-retries fresh URL once when resumeData hits HTTP 403")
            expect(stageCounter.count == 3, "expected 3 requests in synthetic 403 fallback path (drop + 403 resume + fresh 200 retry)")
        }

        // Verify empty string etag == "" still falls back to non-empty lastModified in If-Range
        let emptyEtagDir = FileManager.default.temporaryDirectory.appendingPathComponent("deskpeer-emptyetag-\(UUID().uuidString)", isDirectory: true)
        defer { try? FileManager.default.removeItem(at: emptyEtagDir) }
        try FileManager.default.createDirectory(at: emptyEtagDir, withIntermediateDirectories: true)
        let emptyEtagRel = AppReleaseInfo(
            version: "0.0.55",
            tag: "v0.0.55",
            ipaName: "empty-etag.ipa",
            ipaUrl: URL(string: "https://example.com/empty-etag.ipa")!,
            size: Int64(sampleBytes.count),
            sha256: sampleSha
        )
        try sampleBytes.prefix(1024).write(to: emptyEtagDir.appendingPathComponent("empty-etag.ipa.part"))
        try JSONEncoder().encode(AppUpdateChecker.PartMeta(
            url: emptyEtagRel.ipaUrl.absoluteString,
            sha256: sampleSha,
            totalSize: Int64(sampleBytes.count),
            etag: "",
            lastModified: lastModHeader
        )).write(to: emptyEtagDir.appendingPathComponent("empty-etag.ipa.part.meta"))
        let emptyEtagHeaders = HeaderBox()
        HardeningStubURLProtocol.handler = { req, proto, client in
            emptyEtagHeaders.lock.withLock {
                emptyEtagHeaders.ifRanges.append(req.value(forHTTPHeaderField: "If-Range") ?? "")
            }
            let rest = sampleBytes.dropFirst(1024)
            let resp = HTTPURLResponse(
                url: req.url!,
                statusCode: 206,
                httpVersion: "HTTP/1.1",
                headerFields: [
                    "Content-Range": "bytes 1024-\(sampleBytes.count - 1)/\(sampleBytes.count)",
                    "Content-Length": "\(rest.count)"
                ]
            )!
            client.urlProtocol(proto, didReceive: resp, cacheStoragePolicy: .notAllowed)
            client.urlProtocol(proto, didLoad: Data(rest))
            client.urlProtocolDidFinishLoading(proto)
        }
        let emptyEtagURL = try await hardChecker.downloadIpa(emptyEtagRel, updatesDirectory: emptyEtagDir, maxAutoRetries: 0) { _ in }
        let emptyEtagData = try Data(contentsOf: emptyEtagURL)
        expect(emptyEtagData == sampleBytes && emptyEtagHeaders.ifRanges.first == lastModHeader, "empty etag falls back to non-empty Last-Modified in If-Range")

        let shaFile = FileManager.default.temporaryDirectory.appendingPathComponent("deskpeer-verify-\(UUID().uuidString).bin")
        defer { try? FileManager.default.removeItem(at: shaFile) }
        try Data("hello".utf8).write(to: shaFile)
        expect(try BackgroundIpaDownloader.verifyFileSha256(at: shaFile, expected: "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"), "verifyFileSha256 accepts matching digest")
        expect(!(try BackgroundIpaDownloader.verifyFileSha256(at: shaFile, expected: "0000000000000000000000000000000000000000000000000000000000000000")), "verifyFileSha256 rejects wrong digest")

        expect(
            SignalErrorFormatter.format("target device is offline").contains("未连接到信令服务器"),
            "SignalErrorFormatter translates target device is offline"
        )
        expect(
            SignalErrorFormatter.format("identity is incomplete").contains("重启 DeskPeer 即可自动重建"),
            "SignalErrorFormatter translates identity is incomplete"
        )
        expect(
            SignalErrorFormatter.format("Session security verification failed (DTLS fingerprint mismatch).").contains("请重启本机和目标电脑上的 DeskPeer"),
            "SignalErrorFormatter translates DTLS fingerprint mismatch"
        )
        expect(
            SignalErrorFormatter.format("Remote device authentication expired. Sign in again on the target PC.").contains("请在目标电脑上重新登录"),
            "SignalErrorFormatter translates remote auth expired"
        )
        expect(
            SignalErrorFormatter.format("target device has no encryption key").contains("请重启对方电脑上的 DeskPeer"),
            "SignalErrorFormatter translates missing encryption key"
        )
        expect(SignalErrorFormatter.format(nil) == "信令服务返回错误", "SignalErrorFormatter handles nil")

        let validVerifyId = SecureMessageCrypto.generateIdentity()
        let otherVerifyId = SecureMessageCrypto.generateIdentity()
        expect(SecureMessageCrypto.isValidIdentity(validVerifyId), "isValidIdentity accepts generated identity")
        expect(!SecureMessageCrypto.isValidIdentity(GeneratedIdentity(ed25519Private: "", ed25519Public: "", x25519Private: "", x25519Public: "", createdAt: 0)), "isValidIdentity rejects zero identity")
        expect(!SecureMessageCrypto.isValidIdentity(GeneratedIdentity(ed25519Private: validVerifyId.ed25519Private, ed25519Public: otherVerifyId.ed25519Public, x25519Private: validVerifyId.x25519Private, x25519Public: validVerifyId.x25519Public, createdAt: 0)), "isValidIdentity rejects mismatched public key")
        let brokenVerifyStore = InMemorySecureStore(
            identity: GeneratedIdentity(ed25519Private: "", ed25519Public: "", x25519Private: "", x25519Public: "", createdAt: 0)
        )
        expect(SecureMessageCrypto.isValidIdentity(brokenVerifyStore.loadOrCreateIdentity()), "InMemorySecureStore recovers invalid identity")

        // 8. VideoCodecConfigParser, ResolutionPreset, and SessionMediaPolicy
        let vp9Key = Data([0x83, 0x49, 0x83, 0x42, 0x20, 0x77, 0xF0, 0x43, 0x70, 0x00])
        let parsedVP9 = VideoCodecConfigParser.parseVP9Keyframe(vp9Key)
        expect(parsedVP9?.width == 1920 && parsedVP9?.height == 1080 && parsedVP9?.configBox.count == 12 && parsedVP9?.configAtomName == "vpcC", "parseVP9Keyframe extracts 1920x1080 and vpcC box")
        let vp9Delta = Data([0x87, 0x49, 0x83, 0x42, 0x20, 0x77, 0xF0, 0x43, 0x70, 0x00])
        expect(VideoCodecConfigParser.parseVP9Keyframe(vp9Delta) == nil, "parseVP9Keyframe ignores inter frames")

        let av1Seq = Data([0x0A, 0x07, 0x0A, 0x2E, 0xE7, 0xFD, 0x67, 0xC0, 0x00])
        let parsedAV1 = VideoCodecConfigParser.parseAV1SequenceHeader(av1Seq)
        expect(parsedAV1?.width == 2560 && parsedAV1?.height == 1440 && parsedAV1?.configAtomName == "av1C" && parsedAV1?.configBox.first == 0x81, "parseAV1SequenceHeader extracts 2560x1440 and av1C box")
        let prefixedAV1 = Data([0xFF, 0xEE, 0xDD]) + av1Seq
        expect(VideoCodecConfigParser.parseAV1SequenceHeader(prefixedAV1.dropFirst(3)) == parsedAV1, "parseAV1SequenceHeader handles non-zero startIndex Data slices")
        let prefixedVP9 = Data([0xFF, 0xEE, 0xDD]) + vp9Key
        expect(VideoCodecConfigParser.parseVP9Keyframe(prefixedVP9.dropFirst(3)) == parsedVP9, "parseVP9Keyframe handles non-zero startIndex Data slices")
        let vp9FourK = Data([0x82, 0x49, 0x83, 0x42, 0x20, 0xEF, 0xF0, 0x86, 0xF0, 0x00])
        let parsedFourK = VideoCodecConfigParser.parseVP9Keyframe(vp9FourK)
        expect(parsedFourK?.width == 3840 && parsedFourK?.height == 2160 && parsedFourK?.configBox[5] == 51 && parsedFourK?.configBox[7] == 6 && parsedFourK?.configBox[8] == 6 && parsedFourK?.configBox[9] == 6, "parseVP9Keyframe maps 4K level 51 and BT.601 CICP")

        var prof2Bits = [Int]()
        func appendSeqBits(_ val: Int, _ count: Int) {
            for shift in stride(from: count - 1, through: 0, by: -1) {
                prof2Bits.append((val >> shift) & 1)
            }
        }
        appendSeqBits(2, 3)
        appendSeqBits(1, 1)
        appendSeqBits(1, 1)
        appendSeqBits(0, 5)
        appendSeqBits(7, 4)
        appendSeqBits(7, 4)
        appendSeqBits(127, 8)
        appendSeqBits(127, 8)
        appendSeqBits(0, 3)
        appendSeqBits(0, 3)
        appendSeqBits(1, 1)
        appendSeqBits(0, 1)
        appendSeqBits(0, 1)
        appendSeqBits(0, 1)
        appendSeqBits(0, 1)
        while prof2Bits.count % 8 != 0 { prof2Bits.append(0) }
        var prof2Payload = Data()
        for idx in stride(from: 0, to: prof2Bits.count, by: 8) {
            var b: UInt8 = 0
            for j in 0..<8 { b = (b << 1) | UInt8(prof2Bits[idx + j]) }
            prof2Payload.append(b)
        }
        let prof2OBU = Data([0x0A, UInt8(prof2Payload.count)]) + prof2Payload
        let parsedProf2 = VideoCodecConfigParser.parseAV1SequenceHeader(prof2OBU)
        expect(parsedProf2?.width == 128 && parsedProf2?.height == 128 && parsedProf2?.configBox[2] == 0x48, "parseAV1SequenceHeader handles Profile 2 10-bit defaults")

        let p720 = ResolutionPreset.p720.targetDimensions(monitorWidth: 2560, monitorHeight: 1440)
        expect(p720.width == 1280 && p720.height == 720, "ResolutionPreset.p720 scales 1440p cleanly")
        let p1080 = ResolutionPreset.p1080.targetDimensions(monitorWidth: 3840, monitorHeight: 2160)
        expect(p1080.width == 1920 && p1080.height == 1080, "ResolutionPreset.p1080 scales 4K cleanly")
        expect(!SessionMediaPolicy.shouldApplyPolicyFps(videoFrameSeen: true, currentFps: 19), "SessionMediaPolicy preserves measured FPS after first frame")
        expect(SessionMediaPolicy.shouldApplyPolicyFps(videoFrameSeen: false, currentFps: nil), "SessionMediaPolicy accepts initial policy FPS before first frame")

        expect(ApiClient.parseCloudflareRayPop("a64218703bd29afc-AMS") == "AMS", "parseCloudflareRayPop extracts AMS")
        expect(ApiClient.parseCloudflareRayPop(" a640c9507c4c66a2-hkg ") == "HKG", "parseCloudflareRayPop uppercases POP")
        expect(ApiClient.parseCloudflareRayPop("abc-123") == nil, "parseCloudflareRayPop rejects digits")
        let coldPing = HealthPingResult(rttMs: 900, edgePop: "AMS")
        let warmPing = ApiClient.selectWarmPingResult(
            first: coldPing,
            warmSamples: [HealthPingResult(rttMs: 310, edgePop: "AMS"), HealthPingResult(rttMs: 220, edgePop: "HKG")]
        )
        expect(warmPing == HealthPingResult(rttMs: 220, edgePop: "HKG"), "selectWarmPingResult picks min warm sample and POP")
        expect(ApiClient.formatRttBadge(rttMs: 220, edgePop: nil) == "220 ms", "formatRttBadge without POP")
        expect(ApiClient.formatRttBadge(rttMs: 220, edgePop: "HKG") == "220 ms · HKG", "formatRttBadge with POP")

        let dualStun = NatProbe.resolveStunPair(iceUrls: ["stun:43.139.148.5:3478", "stun:23.132.252.108:3478"])
        expect(dualStun?.primary.host == "43.139.148.5" && dualStun?.secondary.host == "23.132.252.108", "NatProbe dual-host resolveStunPair")
        let repairedUrls = NatProbe.repairFakeIceUrls(["stun:stun.syngnat.top:3478", "turn:turn.syngnat.top:3478?transport=udp"]) { host in
            host.lowercased() == "turn.syngnat.top" ? ["198.18.0.5"] : ["23.132.252.108"]
        }
        expect(repairedUrls[1] == "turn:23.132.252.108:3478?transport=udp", "NatProbe repairs Fake-IP TURN URL")
        let waves = PeerNatPunchPlanner.planSequentialSrflxCandidates(
            peerNatType: NatProbeResult.typeSymmetricSequential,
            peerNatPortStep: 2,
            candidateSdp: "candidate:2 1 udp 1686052607 203.0.113.10 40000 typ srflx raddr 192.168.1.5 rport 51000"
        )
        expect(waves.count == 2 && waves[0].count == 12, "PeerNatPunchPlanner sequential waves")
        expect(
            PeerNatPunchPlanner.formatP2PDiagnosticSuffix(localNat: "symmetric-random", peerNat: "cone", localSrflx: 1, remoteSrflx: 1)
                == " [NAT: local=symmetric-random, remote=cone; srflx: local=1, remote=1]",
            "PeerNatPunchPlanner diagnostic suffix"
        )
        let videoCfgMsg = ControlMessage(
            type: "video.settings",
            video: VideoSettings(fps: 60, width: 1920, height: 1080, codec: "vp9", maxBitrateKbps: 24_000)
        )
        let videoCfgData = try Wire.encoder.encode(videoCfgMsg)
        let videoCfgJson = String(data: videoCfgData, encoding: .utf8) ?? ""
        expect(videoCfgJson.contains("\"max_bitrate_kbps\":24000"), "VideoSettings encodes max_bitrate_kbps")
        let videoCfgDecoded = try Wire.decoder.decode(ControlMessage.self, from: videoCfgData)
        expect(videoCfgDecoded.video?.maxBitrateKbps == 24_000, "VideoSettings decodes max_bitrate_kbps")

        let globalV6Host = "candidate:10 1 udp 2122194687 240e:3b0:1234::1 50000 typ host"
        let ipv4Host = "candidate:12 1 udp 2122260223 192.168.1.142 50002 typ host"
        let globalV6Srflx = "candidate:13 1 udp 1685987071 2409:8a00:1::5 50003 typ srflx raddr :: rport 0"
        let ipv4Srflx = "candidate:14 1 udp 1686052607 14.216.58.66 12452 typ srflx raddr 192.168.1.142 rport 50002"
        let ipv4TcpHost = "candidate:15 1 tcp 2128609279 192.168.1.142 50004 typ host tcptype active"
        let ipv6TcpHost = "candidate:16 1 tcp 2128609279 240e:3b0:1234::1 50005 typ host tcptype active"
        let mdnsHost = "candidate:17 1 udp 2122260223 abcdef01-2345.local 50006 typ host"
        expect(VideoCodecNegotiation.isIceCandidateAllowed(globalV6Host, forceTurn: false), "allow global unicast IPv6 host")
        expect(VideoCodecNegotiation.isIceCandidateAllowed("candidate:18 1 udp 2122194687 240e:3b0::1%en0 50007 typ host", forceTurn: false), "allow zoned global IPv6")
        for bad in [
            "candidate:20 1 udp 2122 2001:0::1 50000 typ host",
            "candidate:21 1 udp 2122 fdfe:dcba::1 50000 typ host",
            "candidate:22 1 udp 2122 fe80::1%en0 50000 typ host",
            "candidate:23 1 udp 2122 fd00::1%utun0 50000 typ host",
            "candidate:24 1 udp 2122 ::1%lo0 50000 typ host",
            "candidate:25 1 udp 2122 2001:2::1 50000 typ host",
            "candidate:26 1 udp 2122 2001:10::1 50000 typ host",
            "candidate:27 1 udp 2122 2001:20::1 50000 typ host",
            "candidate:28 1 udp 2122 2001:db8::1 50000 typ host",
            "candidate:29 1 udp 2122 3fff::1 50000 typ host",
            "candidate:30 1 udp 2122 ::ffff:192.168.1.10 50000 typ host",
        ] {
            expect(!VideoCodecNegotiation.isIceCandidateAllowed(bad, forceTurn: false), "reject disallowed IPv6 \(bad)")
        }
        expect(!IceIpv6Policy.isIpv4Literal("abcdef01-2345.local"), "reject .local as IPv4 literal")
        expect(IceIpv6Policy.prioritizeIceCandidateSdp(mdnsHost) == mdnsHost, "preserve mDNS .local candidate")
        expect(IceIpv6Policy.prioritizeIceCandidateSdp(ipv6TcpHost) == ipv6TcpHost, "preserve TCP IPv6 host")
        func candPrio(_ cand: String) -> UInt32 {
            UInt32(cand.split(whereSeparator: { $0.isWhitespace })[3]) ?? 0
        }
        let v6HostPrio = candPrio(IceIpv6Policy.prioritizeIceCandidateSdp(globalV6Host))
        let v6SrflxPrio = candPrio(IceIpv6Policy.prioritizeIceCandidateSdp(globalV6Srflx))
        let v4HostPrio = candPrio(IceIpv6Policy.prioritizeIceCandidateSdp(ipv4Host))
        let v4SrflxPrio = candPrio(ipv4Srflx)
        let v4TcpPrio = candPrio(IceIpv6Policy.prioritizeIceCandidateSdp(ipv4TcpHost))
        let rfcPrflxPrio: UInt32 = (110 << 24) | (65535 << 8) | 255
        expect(v6HostPrio > v6SrflxPrio && v6SrflxPrio > v4HostPrio && v4HostPrio > rfcPrflxPrio && v4HostPrio > v4SrflxPrio && v4TcpPrio < v4SrflxPrio, "strict IPv6-first priority hierarchy")

        for eol in ["\r\n", "\n"] {
            let sampleSdp = [
                "v=0",
                "a=fingerprint:sha-256 AA:BB:CC",
                "a=\(ipv4Host)",
                "a=\(globalV6Host)",
                "a=candidate:31 1 udp 2122260223 fe80::1%en0 50010 typ host",
                "a=candidate:32 1 udp 2122260223 2001:db8::1 50011 typ host",
                "a=candidate:33 1 udp 41885439 23.132.252.108 50012 typ relay",
                "a=end-of-candidates",
            ].joined(separator: eol) + eol
            let filteredP2P = IceIpv6Policy.prioritizeAndFilterSdp(sdp: sampleSdp, forceRelay: false, p2pOnly: true)
            expect(filteredP2P.contains("a=fingerprint:sha-256 AA:BB:CC\(eol)"), "prioritizeAndFilterSdp preserves fingerprint and line ending")
            expect(!filteredP2P.contains("fe80::1%en0") && !filteredP2P.contains("2001:db8::1") && !filteredP2P.contains("typ relay"), "prioritizeAndFilterSdp drops disallowed embedded candidates")
            if eol == "\n" {
                expect(!filteredP2P.contains("\r\n"), "LF SDP stays LF")
            } else {
                expect(!filteredP2P.replacingOccurrences(of: "\r\n", with: "").contains("\n"), "CRLF SDP stays CRLF")
            }
            let filteredRelay = IceIpv6Policy.prioritizeAndFilterSdp(sdp: sampleSdp, forceRelay: true, p2pOnly: false)
            expect(filteredRelay.contains("typ relay") && !filteredRelay.contains("192.168.1.142"), "forceRelay keeps only relay embedded candidates")
        }

        // NatProbe Multi-IP CGNAT single-IP protection + :3479 fallback updating pAddr + gen safety
        let makeXorResp: @Sendable ([UInt8], [UInt8], Int) -> [UInt8] = { txId, ip4, port in
            let cookie: UInt32 = 0x2112_A442
            var pkt = [UInt8](repeating: 0, count: 32)
            pkt[0] = 0x01; pkt[1] = 0x01; pkt[3] = 0x0c
            pkt[4] = 0x21; pkt[5] = 0x12; pkt[6] = 0xa4; pkt[7] = 0x42
            for i in 0..<12 { pkt[8 + i] = txId[i] }
            pkt[21] = 0x20; pkt[23] = 0x08; pkt[25] = 0x01
            let xPort = UInt16(port) ^ UInt16((cookie >> 16) & 0xffff)
            pkt[26] = UInt8((xPort >> 8) & 0xff); pkt[27] = UInt8(xPort & 0xff)
            pkt[28] = ip4[0] ^ 0x21; pkt[29] = ip4[1] ^ 0x12; pkt[30] = ip4[2] ^ 0xa4; pkt[31] = ip4[3] ^ 0x42
            return pkt
        }
        let startLoopbackStun: @Sendable (Int, @escaping @Sendable (UInt16) -> ([UInt8], Int)) -> (fd: Int32, port: Int)? = { fixedPort, responder in
            let fd = Darwin.socket(AF_INET, SOCK_DGRAM, IPPROTO_UDP)
            guard fd >= 0 else { return nil }
            var sa = sockaddr_in()
            sa.sin_len = UInt8(MemoryLayout<sockaddr_in>.size)
            sa.sin_family = sa_family_t(AF_INET)
            sa.sin_addr.s_addr = inet_addr("127.0.0.1")
            sa.sin_port = UInt16(fixedPort).bigEndian
            let bound = withUnsafePointer(to: &sa) { ptr in
                ptr.withMemoryRebound(to: sockaddr.self, capacity: 1) {
                    Darwin.bind(fd, $0, socklen_t(MemoryLayout<sockaddr_in>.size))
                }
            }
            if bound != 0 {
                Darwin.close(fd)
                return nil
            }
            var len = socklen_t(MemoryLayout<sockaddr_in>.size)
            _ = withUnsafeMutablePointer(to: &sa) { ptr in
                ptr.withMemoryRebound(to: sockaddr.self, capacity: 1) {
                    Darwin.getsockname(fd, $0, &len)
                }
            }
            let actualPort = Int(UInt16(bigEndian: sa.sin_port))
            DispatchQueue.global(qos: .userInitiated).async {
                var buf = [UInt8](repeating: 0, count: 512)
                var src = sockaddr_in()
                while true {
                    var srcLen = socklen_t(MemoryLayout<sockaddr_in>.size)
                    let n = buf.withUnsafeMutableBytes { raw in
                        withUnsafeMutablePointer(to: &src) { sPtr in
                            sPtr.withMemoryRebound(to: sockaddr.self, capacity: 1) { saPtr in
                                Darwin.recvfrom(fd, raw.baseAddress, raw.count, 0, saPtr, &srcLen)
                            }
                        }
                    }
                    if n <= 0 { break }
                    guard n >= 20 else { continue }
                    let (ip4, mappedPort) = responder(UInt16(bigEndian: src.sin_port))
                    let resp = makeXorResp(Array(buf[8..<20]), ip4, mappedPort)
                    _ = resp.withUnsafeBytes { raw in
                        withUnsafePointer(to: &src) { sPtr in
                            sPtr.withMemoryRebound(to: sockaddr.self, capacity: 1) { saPtr in
                                Darwin.sendto(fd, raw.baseAddress, resp.count, 0, saPtr, srcLen)
                            }
                        }
                    }
                }
            }
            return (fd, actualPort)
        }

        if let m1 = startLoopbackStun(0, { _ in ([198, 51, 100, 10], 41000) }),
           let m2 = startLoopbackStun(0, { _ in ([203, 0, 113, 99], 52000) }),
           let mfb = startLoopbackStun(0, { _ in ([198, 51, 100, 10], 41000) }) {
            defer { Darwin.close(m1.fd); Darwin.close(m2.fd); Darwin.close(mfb.fd) }
            let multiRes = NatProbe.probeEndpoints(
                primary: StunEndpoint(host: "127.0.0.1", port: m1.port),
                secondary: StunEndpoint(host: "127.0.0.1", port: m2.port),
                timeoutMs: 1200,
                fallbackEndpoints: [StunEndpoint(host: "127.0.0.1", port: mfb.port)]
            )
            expect(multiRes.type == NatProbeResult.typeSymmetricRandom && multiRes.isMultiIp, "same-IP Multi-IP CGNAT not erased by fallback")
        } else {
            expect(false, "failed to start loopback mock STUN servers")
        }

        // Verify :3478 -> :3479 primary fallback updates pAddr so Symmetric NAT is not misclassified as Cone.
        var silentFd: Int32 = -1
        var silentP = 0
        var altServer: (fd: Int32, port: Int)?
        final class FirstPortBox: @unchecked Sendable {
            private let lock = NSLock()
            private var first: UInt16 = 0
            func recordAndCheck(_ p: UInt16) -> Bool {
                lock.withLock {
                    if first == 0 { first = p }
                    return first == p
                }
            }
        }
        let firstPortBox = FirstPortBox()
        for _ in 0..<64 {
            let fd = Darwin.socket(AF_INET, SOCK_DGRAM, IPPROTO_UDP)
            guard fd >= 0 else { continue }
            var sa = sockaddr_in()
            sa.sin_len = UInt8(MemoryLayout<sockaddr_in>.size)
            sa.sin_family = sa_family_t(AF_INET)
            sa.sin_addr.s_addr = inet_addr("127.0.0.1")
            sa.sin_port = 0
            let b = withUnsafePointer(to: &sa) { ptr in
                ptr.withMemoryRebound(to: sockaddr.self, capacity: 1) {
                    Darwin.bind(fd, $0, socklen_t(MemoryLayout<sockaddr_in>.size))
                }
            }
            if b != 0 { Darwin.close(fd); continue }
            var len = socklen_t(MemoryLayout<sockaddr_in>.size)
            _ = withUnsafeMutablePointer(to: &sa) { ptr in
                ptr.withMemoryRebound(to: sockaddr.self, capacity: 1) {
                    Darwin.getsockname(fd, $0, &len)
                }
            }
            let p = Int(UInt16(bigEndian: sa.sin_port))
            if p < 65535, let alt = startLoopbackStun(p + 1, { srcPort in
                if firstPortBox.recordAndCheck(srcPort) {
                    return ([198, 51, 100, 81], 45000)
                }
                return ([198, 51, 100, 81], 45004)
            }) {
                silentFd = fd
                silentP = p
                altServer = alt
                break
            }
            Darwin.close(fd)
        }
        if let alt = altServer, let fb2 = startLoopbackStun(0, { _ in ([198, 51, 100, 81], 45002) }) {
            defer { Darwin.close(silentFd); Darwin.close(alt.fd); Darwin.close(fb2.fd) }
            let altRes = NatProbe.probeEndpoints(
                primary: StunEndpoint(host: "127.0.0.1", port: silentP),
                secondary: StunEndpoint(host: "127.0.0.1", port: alt.port),
                timeoutMs: 2200,
                fallbackEndpoints: [StunEndpoint(host: "127.0.0.1", port: fb2.port)],
                primaryFallbackPort: silentP
            )
            expect(altRes.type == NatProbeResult.typeSymmetricSequential && altRes.portStep == 2, "primary alt-port fallback updates pAddr for Symmetric NAT")
        } else {
            if silentFd >= 0 { Darwin.close(silentFd) }
            expect(false, "failed to allocate consecutive loopback ports for iOS NatProbe test")
        }

        // Verify generation counter & deduplication in NatProbe.probeCached.
        final class CounterBox: @unchecked Sendable {
            private let lock = NSLock()
            private var n = 0
            func next() -> Int { lock.withLock { n += 1; return n } }
            func total() -> Int { lock.withLock { n } }
        }
        final class AsyncGate: @unchecked Sendable {
            private let lock = NSLock()
            private var fired = false
            private var waiters: [CheckedContinuation<Void, Never>] = []
            func open() {
                let pending: [CheckedContinuation<Void, Never>] = lock.withLock {
                    guard !fired else { return [] }
                    fired = true
                    let copy = waiters
                    waiters.removeAll()
                    return copy
                }
                for w in pending { w.resume() }
            }
            func wait() async {
                await withCheckedContinuation { cont in
                    let already: Bool = lock.withLock {
                        if fired { return true }
                        waiters.append(cont)
                        return false
                    }
                    if already { cont.resume() }
                }
            }
        }
        let genStarted = AsyncGate()
        let genRelease = DispatchSemaphore(value: 0)
        let counter = CounterBox()
        let testProber = NatProbe { _, _, _ in
            if counter.next() == 1 {
                genStarted.open()
                _ = genRelease.wait(timeout: .now() + .seconds(2))
                return NatProbeResult(type: NatProbeResult.typeSymmetricRandom, publicIp: "198.51.100.10")
            }
            return NatProbeResult(type: NatProbeResult.typeCone, publicIp: "198.51.100.20")
        }
        let t1 = Task.detached { await testProber.probeCached(iceUrls: ["stun:127.0.0.1:3478"], timeoutMs: 1500) }
        await genStarted.wait()
        let t2 = Task.detached { await testProber.probeCached(iceUrls: ["stun:127.0.0.1:3478"], timeoutMs: 1500) }
        try? await Task.sleep(nanoseconds: 30_000_000)
        expect(counter.total() == 1, "concurrent probeCached calls deduplicate into one inflight probe")
        testProber.invalidate()
        let freshRes = await testProber.probeCached(iceUrls: ["stun:127.0.0.1:3478"], timeoutMs: 1500)
        expect(freshRes.type == NatProbeResult.typeCone && freshRes.publicIp == "198.51.100.20", "post-invalidate probe refreshes cleanly")
        genRelease.signal()
        _ = await t1.value
        _ = await t2.value
        let cachedAfterStale = await testProber.probeCached(iceUrls: ["stun:127.0.0.1:3478"], timeoutMs: 1500)
        expect(cachedAfterStale.type == NatProbeResult.typeCone && cachedAfterStale.publicIp == "198.51.100.20", "stale inflight did not overwrite cache after invalidate")
        expect(counter.total() == 2, "stale completion did not trigger extra probe")
        expect(!NatProbe.localIPFingerprint().contains(":"), "localIPFingerprint excludes IPv6")

        print("DeskPeerCoreVerify: all checks passed")
    }
}
