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
    static func main() throws {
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

        // 2. Ed25519 SDP fingerprint sign & verify
        let sdp = "v=0\no=- 123 2 IN IP4 127.0.0.1\na=fingerprint:sha-256 AA:BB:CC:DD:11:22:33:44\n"
        let sig = try SecureMessageCrypto.signSdpFingerprint(
            identity: targetId,
            sessionId: "s-1",
            fromDeviceId: "dev-a",
            toDeviceId: "dev-b",
            role: "offer",
            sdp: sdp
        )
        expect(
            SecureMessageCrypto.verifySdpFingerprint(
                publicBundle: bundle,
                sessionId: "s-1",
                fromDeviceId: "dev-a",
                toDeviceId: "dev-b",
                role: "offer",
                sdp: sdp,
                signature: sig
            ),
            "valid SDP signature verifies"
        )
        expect(
            !SecureMessageCrypto.verifySdpFingerprint(
                publicBundle: bundle,
                sessionId: "s-1",
                fromDeviceId: "dev-a",
                toDeviceId: "dev-b",
                role: "answer",
                sdp: sdp,
                signature: sig
            ),
            "mismatched role fails verification"
        )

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

        let order = VideoCodecNegotiation.negotiationOrder(local: [.vp8, .vp9, .av1], remote: [.vp8, .vp9])
        expect(order == [.vp9, .vp8] && VideoCodecNegotiation.automaticCodec(negotiated: order) == .vp9, "VP9/VP8 fallback order")

        let sampleSdp = "v=0\r\nm=video 9 UDP/TLS/RTP/SAVPF 96 98 45 46\r\na=rtpmap:96 VP8/90000\r\na=rtpmap:98 VP9/90000\r\na=rtpmap:45 AV1/90000\r\na=rtpmap:46 rtx/90000\r\na=fmtp:46 apt=45\r\n"
        let pinnedSdp = VideoCodecNegotiation.pinVideoOfferSdp(sdp: sampleSdp, codecs: [.av1])
        expect(pinnedSdp.contains("m=video 9 UDP/TLS/RTP/SAVPF 45 46\r\n") && !pinnedSdp.contains("VP8/90000"), "SDP pinning keeps target codec and RTX")

        let urls = ["turn:turn.syngnat.top:3478?transport=udp", "turns:turn.syngnat.top:5349?transport=tcp"]
        expect(VideoCodecNegotiation.selectIceUrls(urls: urls, forceTurn: false) == ["stun:stun.syngnat.top:3478"], "STUN derivation")
        expect(VideoCodecNegotiation.selectIceUrls(urls: urls, forceTurn: true) == urls, "TURN URL selection")
        expect(!VideoCodecNegotiation.isIceCandidateAllowed("candidate:1 1 udp 2122 198.18.0.1 50000 typ host", forceTurn: false), "reject fake-ip")
        expect(VideoCodecNegotiation.isIceCandidateAllowed("candidate:1 1 udp 2122 203.0.113.10 50000 typ srflx", forceTurn: false), "allow srflx")

        // 5. URL validation
        expect((try ApiClient.validateAndNormalizeBaseURL("https://signal.syngnat.top:8443/")) == "https://signal.syngnat.top:8443", "HTTPS URL normalization")
        expect((try ApiClient.validateAndNormalizeBaseURL("http://127.0.0.1:8080/")) == "http://127.0.0.1:8080", "local HTTP allowed")
        var insecureRejected = false
        do {
            _ = try ApiClient.validateAndNormalizeBaseURL("http://signal.syngnat.top:8443")
        } catch {
            insecureRejected = true
        }
        expect(insecureRejected, "non-local HTTP rejected")

        print("DeskPeerCoreVerify: all checks passed")
    }
}
