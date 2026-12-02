import XCTest
@testable import DeskPeerCore

final class DeskPeerCoreTests: XCTestCase {
    func testIdentityEncryptDecryptRoundTrip() throws {
        let targetId = SecureMessageCrypto.generateIdentity()
        let bundle = try SecureMessageCrypto.publicBundle(for: targetId)
        XCTAssertTrue(SecureMessageCrypto.hasEd25519PublicKey(publicBundle: bundle))

        let ctx = SecureMessageCrypto.sessionContext(sessionId: "sess-1", controllerId: "ctrl-1", targetId: "tgt-1")
        let secret = Data("482910".utf8)
        let sealed = try SecureMessageCrypto.encrypt(publicBundle: bundle, plaintext: secret, context: ctx)
        let opened = try SecureMessageCrypto.decrypt(identity: targetId, encoded: sealed, context: ctx)
        XCTAssertEqual(opened, secret)

        XCTAssertThrowsError(try SecureMessageCrypto.decrypt(identity: targetId, encoded: sealed, context: "wrong-context"))
    }

    func testSdpFingerprintSignAndVerify() throws {
        let id = SecureMessageCrypto.generateIdentity()
        let bundle = try SecureMessageCrypto.publicBundle(for: id)
        let sdp = """
        v=0
        o=- 123 2 IN IP4 127.0.0.1
        a=fingerprint:sha-256 AA:BB:CC:DD:11:22:33:44
        m=video 9 UDP/TLS/RTP/SAVPF 96
        """
        let sig = try SecureMessageCrypto.signSdpFingerprint(
            identity: id,
            sessionId: "s-1",
            fromDeviceId: "dev-a",
            toDeviceId: "dev-b",
            role: "offer",
            sdp: sdp
        )
        XCTAssertTrue(SecureMessageCrypto.verifySdpFingerprint(
            publicBundle: bundle,
            sessionId: "s-1",
            fromDeviceId: "dev-a",
            toDeviceId: "dev-b",
            role: "offer",
            sdp: sdp,
            signature: sig
        ))
        XCTAssertFalse(SecureMessageCrypto.verifySdpFingerprint(
            publicBundle: bundle,
            sessionId: "s-1",
            fromDeviceId: "dev-a",
            toDeviceId: "dev-b",
            role: "answer",
            sdp: sdp,
            signature: sig
        ))
    }

    func testDeviceFingerprintAndProtocolEnvelope() throws {
        let dev = Device(id: "dev-1", name: "Office-PC", platform: "windows", publicKey: "{\"ed25519\":\"abc\"}")
        XCTAssertNotEqual(dev.fingerprintShort(), "UNVERIFIED")
        XCTAssertEqual(dev.fingerprintShort().split(separator: "·").count, 4)

        let req = SessionRequestPayload(
            mode: Wire.modeTrusted,
            capabilities: ["screen", "input"],
            videoCodecs: ["vp9", "vp8"],
            transport: "p2p"
        )
        let env = try Envelope.make(
            type: Wire.typeSessionRequest,
            sessionId: "s-99",
            deviceId: "ctrl-1",
            targetDeviceId: "dev-1",
            payloadObject: req
        )
        let decoded = try env.decodePayload(SessionRequestPayload.self)
        XCTAssertEqual(decoded?.mode, Wire.modeTrusted)
        XCTAssertEqual(decoded?.videoCodecs, ["vp9", "vp8"])
    }

    func testRemoteCodeFormatterAndTouchMath() {
        XCTAssertEqual(RemoteCodeFormatter.normalize("482-910-374abc"), "482910374")
        XCTAssertEqual(RemoteCodeFormatter.format("482910374"), "482-910-374")
        XCTAssertEqual(RemoteCodeFormatter.formatSpaced("482910374"), "482 910 374")

        let wheel = TouchGestureMath.naturalWheelSteps(accumX: 5, accumY: -90, stepPx: 40, deltaPerStep: 60)
        XCTAssertEqual(wheel.deltaY, -120)
        XCTAssertEqual(wheel.deltaX, 0)

        let zp = TouchGestureMath.computeZoomPan(
            oldZoom: 1.0,
            oldPanX: 0,
            oldPanY: 0,
            scaleFactor: 2.0,
            centroidDeltaX: 0,
            centroidDeltaY: 0,
            focalX: 200,
            focalY: 150,
            viewWidth: 400,
            viewHeight: 300
        )
        XCTAssertEqual(zp.zoomScale, 2.0)
    }

    func testCodecNegotiationAndCandidateFiltering() {
        let all = VideoCodecNegotiation.negotiationOrder(local: [.vp8, .vp9, .av1], remote: [.vp8, .vp9, .av1])
        XCTAssertEqual(all, [.av1, .vp9, .vp8])
        XCTAssertEqual(VideoCodecNegotiation.automaticCodec(negotiated: all), .av1)
        XCTAssertEqual(VideoCodecNegotiation.nextFallback(active: .av1, negotiated: all), .vp9)
        XCTAssertEqual(VideoCodecNegotiation.nextFallback(active: .av1, negotiated: [.av1, .vp8]), .vp8)
        XCTAssertEqual(VideoCodecNegotiation.nextFallback(active: .vp9, negotiated: all), .vp8)
        XCTAssertNil(VideoCodecNegotiation.nextFallback(active: .vp8, negotiated: all))

        let order = VideoCodecNegotiation.negotiationOrder(local: [.vp8, .vp9, .av1], remote: [.vp8, .vp9])
        XCTAssertEqual(order, [.vp9, .vp8])
        XCTAssertEqual(VideoCodecNegotiation.automaticCodec(negotiated: order), .vp9)
        XCTAssertEqual(VideoCodecNegotiation.negotiationOrder(local: [.av1], remote: [.av1]), [.av1])

        let offer = [
            "v=0",
            "m=video 9 UDP/TLS/RTP/SAVPF 96 97 98 99 45 46",
            "a=rtpmap:96 VP8/90000",
            "a=rtpmap:97 rtx/90000",
            "a=fmtp:97 apt=96",
            "a=rtpmap:98 VP9/90000",
            "a=rtpmap:99 rtx/90000",
            "a=fmtp:99 apt=98",
            "a=rtpmap:45 AV1/90000",
            "a=rtpmap:46 rtx/90000",
            "a=fmtp:46 apt=45",
            "m=video 9 UDP/TLS/RTP/SAVPF 96 97 98 99",
            "a=rtpmap:96 VP8/90000",
            "a=rtpmap:97 rtx/90000",
            "a=fmtp:97 apt=96",
            "a=rtpmap:98 VP9/90000",
            "a=rtpmap:99 rtx/90000",
            "a=fmtp:99 apt=98",
        ].joined(separator: "\r\n") + "\r\n"
        let pinned = VideoCodecNegotiation.pinVideoOfferSdp(sdp: offer, codecs: [.av1, .vp9])
        XCTAssertTrue(pinned.contains("m=video 9 UDP/TLS/RTP/SAVPF 45 46\r\n"))
        XCTAssertTrue(pinned.contains("a=rtpmap:45 AV1/90000\r\n"))
        XCTAssertTrue(pinned.contains("a=fmtp:46 apt=45\r\n"))
        XCTAssertTrue(pinned.contains("m=video 9 UDP/TLS/RTP/SAVPF 98 99\r\n"))
        XCTAssertTrue(pinned.contains("a=rtpmap:98 VP9/90000\r\n"))
        XCTAssertFalse(pinned.contains("VP8/90000"))

        let urls = ["turn:turn.syngnat.top:3478?transport=udp", "turns:turn.syngnat.top:5349?transport=tcp"]
        XCTAssertEqual(VideoCodecNegotiation.selectIceUrls(urls: urls, forceTurn: false), ["stun:stun.syngnat.top:3478"])
        XCTAssertEqual(VideoCodecNegotiation.selectIceUrls(urls: urls, forceTurn: true), urls)

        XCTAssertFalse(VideoCodecNegotiation.isIceCandidateAllowed("candidate:1 1 udp 2122 198.18.0.1 50000 typ host", forceTurn: false))
        XCTAssertFalse(VideoCodecNegotiation.isIceCandidateAllowed("candidate:1 1 udp 2122 127.0.0.1 50000 typ host", forceTurn: false))
        XCTAssertTrue(VideoCodecNegotiation.isIceCandidateAllowed("candidate:1 1 udp 2122 203.0.113.10 50000 typ srflx", forceTurn: false))
        XCTAssertFalse(VideoCodecNegotiation.isIceCandidateAllowed("candidate:1 1 udp 1677 23.132.252.108 50000 typ relay", forceTurn: false))
        XCTAssertTrue(VideoCodecNegotiation.isIceCandidateAllowed("candidate:1 1 udp 1677 23.132.252.108 50000 typ relay", forceTurn: true))
    }

    func testApiBaseURLValidation() throws {
        XCTAssertEqual(try ApiClient.validateAndNormalizeBaseURL("https://signal.syngnat.top:8443/"), "https://signal.syngnat.top:8443")
        XCTAssertEqual(try ApiClient.validateAndNormalizeBaseURL("http://127.0.0.1:8080/"), "http://127.0.0.1:8080")
        XCTAssertThrowsError(try ApiClient.validateAndNormalizeBaseURL("http://signal.syngnat.top:8443"))
    }
}
