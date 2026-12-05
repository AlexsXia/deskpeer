import CryptoKit
import Foundation

public struct GeneratedIdentity: Codable, Equatable, Sendable {
    public var ed25519Private: String
    public var ed25519Public: String
    public var x25519Private: String
    public var x25519Public: String
    public var createdAt: Int64

    public init(
        ed25519Private: String,
        ed25519Public: String,
        x25519Private: String,
        x25519Public: String,
        createdAt: Int64
    ) {
        self.ed25519Private = ed25519Private
        self.ed25519Public = ed25519Public
        self.x25519Private = x25519Private
        self.x25519Public = x25519Public
        self.createdAt = createdAt
    }
}

public enum CryptoError: Error, LocalizedError, Equatable {
    case invalidBase64
    case invalidKeyLength
    case malformedSdpFingerprint(String)
    case missingSdpFingerprint
    case invalidSessionIdentifiers
    case unsupportedRole(String)

    public var errorDescription: String? {
        switch self {
        case .invalidBase64:
            return CoreL10n.t("密钥或签名 Base64 编码无效。")
        case .invalidKeyLength:
            return CoreL10n.t("设备加密密钥长度无效。")
        case .malformedSdpFingerprint(let detail):
            return CoreL10n.f("WebRTC SDP DTLS 指纹格式无效：%@", detail)
        case .missingSdpFingerprint:
            return CoreL10n.t("WebRTC SDP 缺少 DTLS 安全指纹（a=fingerprint）。")
        case .invalidSessionIdentifiers:
            return CoreL10n.t("会话或设备标识无效，无法校验 SDP 签名。")
        case .unsupportedRole(let role):
            return CoreL10n.f("不支持的 SDP 角色：%@", role)
        }
    }
}

public enum SecureMessageCrypto {
    public static func generateIdentity() -> GeneratedIdentity {
        let edPrivate = Curve25519.Signing.PrivateKey()
        let xPrivate = Curve25519.KeyAgreement.PrivateKey()
        return GeneratedIdentity(
            ed25519Private: encodeRaw(edPrivate.rawRepresentation),
            ed25519Public: encodeRaw(edPrivate.publicKey.rawRepresentation),
            x25519Private: encodeRaw(xPrivate.rawRepresentation),
            x25519Public: encodeRaw(xPrivate.publicKey.rawRepresentation),
            createdAt: Int64(Date().timeIntervalSince1970 * 1000.0)
        )
    }

    public static func publicBundle(for identity: GeneratedIdentity) throws -> String {
        let bundle = PublicKeyBundle(ed25519: identity.ed25519Public, x25519: identity.x25519Public)
        let data = try Wire.encoder.encode(bundle)
        return String(decoding: data, as: UTF8.self)
    }

    public static func isValidIdentity(_ identity: GeneratedIdentity) -> Bool {
        guard !identity.ed25519Private.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
              !identity.ed25519Public.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
              !identity.x25519Private.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
              !identity.x25519Public.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
              let edSeed = try? decodeRawFlexible(identity.ed25519Private),
              let edPub = try? decodeRawFlexible(identity.ed25519Public),
              let xPrivRaw = try? decodeRawFlexible(identity.x25519Private),
              let xPub = try? decodeRawFlexible(identity.x25519Public),
              edSeed.count == 32, edPub.count == 32, xPrivRaw.count == 32, xPub.count == 32,
              let edPriv = try? Curve25519.Signing.PrivateKey(rawRepresentation: edSeed),
              let xPriv = try? Curve25519.KeyAgreement.PrivateKey(rawRepresentation: xPrivRaw) else {
            return false
        }
        return edPriv.publicKey.rawRepresentation == edPub && xPriv.publicKey.rawRepresentation == xPub
    }

    public static func encrypt(publicBundle: String, plaintext: Data, context: String) throws -> String {
        let bundle = try Wire.decoder.decode(PublicKeyBundle.self, from: Data(publicBundle.utf8))
        let remoteRaw = try decodeRawFlexible(bundle.x25519)
        let remote = try Curve25519.KeyAgreement.PublicKey(rawRepresentation: remoteRaw)
        let ephemeral = Curve25519.KeyAgreement.PrivateKey()
        let shared = try ephemeral.sharedSecretFromKeyAgreement(with: remote)
        let info = Data(("deskpeer-unattended-v1\u{0000}" + context).utf8)
        let symmetricKey = shared.hkdfDerivedSymmetricKey(
            using: SHA256.self,
            salt: Data(),
            sharedInfo: info,
            outputByteCount: 32
        )
        let nonce = AES.GCM.Nonce()
        let sealed = try AES.GCM.seal(plaintext, using: symmetricKey, nonce: nonce, authenticating: Data(context.utf8))
        let combined = sealed.ciphertext + sealed.tag
        let envelope = EncryptedMessage(
            ephemeral: encodeRaw(ephemeral.publicKey.rawRepresentation),
            nonce: encodeRaw(Data(nonce)),
            ciphertext: encodeRaw(combined)
        )
        let envelopeData = try Wire.encoder.encode(envelope)
        return encodeRaw(envelopeData)
    }

    public static func decrypt(identity: GeneratedIdentity, encoded: String, context: String) throws -> Data {
        let rawEnvelope = try decodeRawFlexible(encoded)
        let envelope = try Wire.decoder.decode(EncryptedMessage.self, from: rawEnvelope)
        let local = try Curve25519.KeyAgreement.PrivateKey(rawRepresentation: decodeRawFlexible(identity.x25519Private))
        let remote = try Curve25519.KeyAgreement.PublicKey(rawRepresentation: decodeRawFlexible(envelope.ephemeral))
        let shared = try local.sharedSecretFromKeyAgreement(with: remote)
        let info = Data(("deskpeer-unattended-v1\u{0000}" + context).utf8)
        let symmetricKey = shared.hkdfDerivedSymmetricKey(
            using: SHA256.self,
            salt: Data(),
            sharedInfo: info,
            outputByteCount: 32
        )
        let nonceData = try decodeRawFlexible(envelope.nonce)
        let combined = try decodeRawFlexible(envelope.ciphertext)
        guard combined.count >= 16 else { throw CryptoError.invalidKeyLength }
        let ciphertext = combined.dropLast(16)
        let tag = combined.suffix(16)
        let box = try AES.GCM.SealedBox(
            nonce: try AES.GCM.Nonce(data: nonceData),
            ciphertext: ciphertext,
            tag: tag
        )
        return try AES.GCM.open(box, using: symmetricKey, authenticating: Data(context.utf8))
    }

    public static func sessionContext(sessionId: String, controllerId: String, targetId: String) -> String {
        "\(sessionId):\(controllerId):\(targetId)"
    }

    public static func extractSdpFingerprints(sdp: String) throws -> [String] {
        let prefix = "a=fingerprint:"
        var canonical = Set<String>()
        // Normalize CRLF/CR to LF because Swift treats "\r\n" as a single grapheme cluster for Character splitting.
        let normalized = sdp
            .replacingOccurrences(of: "\r\n", with: "\n")
            .replacingOccurrences(of: "\r", with: "\n")
        for rawLine in normalized.split(separator: "\n", omittingEmptySubsequences: false) {
            let line = rawLine.trimmingCharacters(in: .whitespaces)
            guard line.count >= prefix.count,
                  line.lowercased().hasPrefix(prefix) else {
                continue
            }
            let rest = String(line.dropFirst(prefix.count)).trimmingCharacters(in: .whitespaces)
            let fields = rest.split(whereSeparator: { $0.isWhitespace }).map(String.init)
            guard fields.count == 2, !fields[0].isEmpty, !fields[1].isEmpty else {
                throw CryptoError.malformedSdpFingerprint("malformed SDP fingerprint attribute")
            }
            canonical.insert("\(prefix)\(fields[0].lowercased()) \(fields[1].uppercased())")
        }
        guard !canonical.isEmpty else {
            throw CryptoError.missingSdpFingerprint
        }
        return canonical.sorted()
    }

    public static func hasEd25519PublicKey(publicBundle: String) -> Bool {
        guard let data = publicBundle.trimmingCharacters(in: .whitespacesAndNewlines).data(using: .utf8),
              !data.isEmpty,
              let bundle = try? Wire.decoder.decode(PublicKeyBundle.self, from: data),
              let raw = try? decodeRawFlexible(bundle.ed25519) else {
            return false
        }
        return raw.count == 32
    }

    public static func signSdpFingerprint(
        identity: GeneratedIdentity,
        sessionId: String,
        fromDeviceId: String,
        toDeviceId: String,
        role: String,
        sdp: String
    ) throws -> String {
        let seed = try decodeRawFlexible(identity.ed25519Private)
        guard seed.count == 32 else { throw CryptoError.invalidKeyLength }
        let privateKey = try Curve25519.Signing.PrivateKey(rawRepresentation: seed)
        let input = try sdpFingerprintSigningInput(
            sessionId: sessionId,
            fromDeviceId: fromDeviceId,
            toDeviceId: toDeviceId,
            role: role,
            sdp: sdp
        )
        let signature = try privateKey.signature(for: input)
        return encodeRaw(signature)
    }

    public static func verifySdpFingerprint(
        publicBundle: String,
        sessionId: String,
        fromDeviceId: String,
        toDeviceId: String,
        role: String,
        sdp: String,
        signature: String
    ) -> Bool {
        let trimmedSig = signature.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmedSig.isEmpty,
              let rawSig = try? decodeRawFlexible(trimmedSig),
              rawSig.count == 64,
              let bundleData = publicBundle.trimmingCharacters(in: .whitespacesAndNewlines).data(using: .utf8),
              let bundle = try? Wire.decoder.decode(PublicKeyBundle.self, from: bundleData),
              let rawPub = try? decodeRawFlexible(bundle.ed25519),
              rawPub.count == 32,
              let publicKey = try? Curve25519.Signing.PublicKey(rawRepresentation: rawPub),
              let input = try? sdpFingerprintSigningInput(
                sessionId: sessionId,
                fromDeviceId: fromDeviceId,
                toDeviceId: toDeviceId,
                role: role,
                sdp: sdp
              ) else {
            return false
        }
        return publicKey.isValidSignature(rawSig, for: input)
    }

    private static func sdpFingerprintSigningInput(
        sessionId: String,
        fromDeviceId: String,
        toDeviceId: String,
        role: String,
        sdp: String
    ) throws -> Data {
        let sid = sessionId.trimmingCharacters(in: .whitespacesAndNewlines)
        let from = fromDeviceId.trimmingCharacters(in: .whitespacesAndNewlines)
        let to = toDeviceId.trimmingCharacters(in: .whitespacesAndNewlines)
        let normalizedRole = role.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        guard !sid.isEmpty, !from.isEmpty, !to.isEmpty else {
            throw CryptoError.invalidSessionIdentifiers
        }
        guard normalizedRole == "offer" || normalizedRole == "answer" else {
            throw CryptoError.unsupportedRole(role)
        }
        let fingerprints = try extractSdpFingerprints(sdp: sdp)
        let parts = ["deskpeer.sdp.fingerprint.v1", sid, from, to, normalizedRole] + fingerprints
        return Data(parts.joined(separator: "\n").utf8)
    }

    public static func encodeRaw(_ data: Data) -> String {
        data.base64EncodedString().replacingOccurrences(of: "=", with: "")
    }

    public static func decodeRawFlexible(_ value: String) throws -> Data {
        let clean = value.trimmingCharacters(in: .whitespacesAndNewlines).replacingOccurrences(of: "=", with: "")
        let rem = clean.count % 4
        let padded = rem == 0 ? clean : clean + String(repeating: "=", count: 4 - rem)
        guard let data = Data(base64Encoded: padded) else {
            throw CryptoError.invalidBase64
        }
        return data
    }
}
