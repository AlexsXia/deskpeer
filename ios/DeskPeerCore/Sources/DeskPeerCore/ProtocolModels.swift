import CryptoKit
import Foundation

public enum Wire {
    public static let version = 1
    public static let subprotocol = "deskpeer.v1"

    public static let typeClientHello = "client.hello"
    public static let typeSessionRequest = "session.request"
    public static let typeSessionAccept = "session.accept"
    public static let typeSessionReject = "session.reject"
    public static let typeSignalOffer = "signal.offer"
    public static let typeSignalAnswer = "signal.answer"
    public static let typeSignalIce = "signal.ice"
    public static let typeSessionEnd = "session.end"
    public static let typePresenceUpdate = "presence.update"
    public static let typePreferencesUpdate = "preferences.update"
    public static let typePing = "ping"
    public static let typePong = "pong"
    public static let typeError = "error"

    public static let modeAttended = "attended"
    public static let modeUnattended = "unattended"
    public static let modeTrusted = "trusted"

    public static let channelControl = "control"
    public static let channelInput = "input"
    public static let channelPointer = "pointer"
    public static let channelClipboard = "clipboard"
    public static let channelFiles = "files"
    public static let channelAudioSystem = "audio-system"
    public static let channelAudioMic = "audio-mic"
    public static let channelTerminal = "terminal"

    public static let controlTerminalMode = "terminal.mode"

    public static func newId() -> String {
        var bytes = [UInt8](repeating: 0, count: 16)
        _ = SecRandomCopyBytes(kSecRandomDefault, bytes.count, &bytes)
        return bytes.map { String(format: "%02x", $0) }.joined()
    }

    public static func nowSeconds() -> Int64 {
        Int64(Date().timeIntervalSince1970)
    }

    public static let encoder: JSONEncoder = {
        let enc = JSONEncoder()
        return enc
    }()

    public static let decoder: JSONDecoder = {
        let dec = JSONDecoder()
        return dec
    }()
}

public enum DataChannelLabels {
    public static let control = Wire.channelControl
    public static let input = Wire.channelInput
    public static let pointer = Wire.channelPointer
    public static let clipboard = Wire.channelClipboard
    public static let files = Wire.channelFiles
    public static let audioSystem = Wire.channelAudioSystem
    public static let audioMic = Wire.channelAudioMic
    public static let terminal = Wire.channelTerminal
}

public struct Envelope: Codable, Sendable {
    public var v: Int
    public var id: String
    public var type: String
    public var ts: Int64
    public var sessionId: String?
    public var deviceId: String?
    public var targetDeviceId: String?
    public var payload: JSONValue?

    enum CodingKeys: String, CodingKey {
        case v, id, type, ts, payload
        case sessionId = "session_id"
        case deviceId = "device_id"
        case targetDeviceId = "target_device_id"
    }

    public init(
        v: Int = Wire.version,
        id: String = Wire.newId(),
        type: String,
        ts: Int64 = Wire.nowSeconds(),
        sessionId: String? = nil,
        deviceId: String? = nil,
        targetDeviceId: String? = nil,
        payload: JSONValue? = nil
    ) {
        self.v = v
        self.id = id
        self.type = type
        self.ts = ts
        self.sessionId = sessionId
        self.deviceId = deviceId
        self.targetDeviceId = targetDeviceId
        self.payload = payload
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        v = try c.decodeIfPresent(Int.self, forKey: .v) ?? Wire.version
        id = try c.decodeIfPresent(String.self, forKey: .id) ?? ""
        type = try c.decodeIfPresent(String.self, forKey: .type) ?? ""
        ts = try c.decodeIfPresent(Int64.self, forKey: .ts) ?? 0
        sessionId = try c.decodeIfPresent(String.self, forKey: .sessionId)
        deviceId = try c.decodeIfPresent(String.self, forKey: .deviceId)
        targetDeviceId = try c.decodeIfPresent(String.self, forKey: .targetDeviceId)
        payload = try c.decodeIfPresent(JSONValue.self, forKey: .payload)
    }

    public func decodePayload<T: Decodable>(_ asType: T.Type) throws -> T? {
        guard let payload else { return nil }
        let data = try Wire.encoder.encode(payload)
        return try Wire.decoder.decode(T.self, from: data)
    }

    public static func make<T: Encodable>(
        type: String,
        sessionId: String? = nil,
        deviceId: String? = nil,
        targetDeviceId: String? = nil,
        payloadObject: T
    ) throws -> Envelope {
        let data = try Wire.encoder.encode(payloadObject)
        let jsonValue = try Wire.decoder.decode(JSONValue.self, from: data)
        return Envelope(
            type: type,
            sessionId: sessionId,
            deviceId: deviceId,
            targetDeviceId: targetDeviceId,
            payload: jsonValue
        )
    }
}

public enum JSONValue: Codable, Equatable, Sendable {
    case null
    case bool(Bool)
    case number(Double)
    case string(String)
    case array([JSONValue])
    case object([String: JSONValue])

    public init(from decoder: Decoder) throws {
        let container = try decoder.singleValueContainer()
        if container.decodeNil() {
            self = .null
        } else if let b = try? container.decode(Bool.self) {
            self = .bool(b)
        } else if let n = try? container.decode(Double.self) {
            self = .number(n)
        } else if let s = try? container.decode(String.self) {
            self = .string(s)
        } else if let arr = try? container.decode([JSONValue].self) {
            self = .array(arr)
        } else if let obj = try? container.decode([String: JSONValue].self) {
            self = .object(obj)
        } else {
            throw DecodingError.dataCorruptedError(in: container, debugDescription: "Unsupported JSON value")
        }
    }

    public func encode(to encoder: Encoder) throws {
        var container = encoder.singleValueContainer()
        switch self {
        case .null:
            try container.encodeNil()
        case .bool(let b):
            try container.encode(b)
        case .number(let n):
            try container.encode(n)
        case .string(let s):
            try container.encode(s)
        case .array(let arr):
            try container.encode(arr)
        case .object(let obj):
            try container.encode(obj)
        }
    }
}

public struct User: Codable, Equatable, Sendable {
    public var id: String
    public var email: String
    public var role: String
    public var createdAt: String?

    enum CodingKeys: String, CodingKey {
        case id, email, role
        case createdAt = "created_at"
    }

    public init(id: String, email: String, role: String = "user", createdAt: String? = nil) {
        self.id = id
        self.email = email
        self.role = role
        self.createdAt = createdAt
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decodeIfPresent(String.self, forKey: .id) ?? ""
        email = try c.decodeIfPresent(String.self, forKey: .email) ?? ""
        role = try c.decodeIfPresent(String.self, forKey: .role) ?? "user"
        createdAt = try c.decodeIfPresent(String.self, forKey: .createdAt)
    }
}

public struct Device: Codable, Identifiable, Equatable, Sendable {
    public var id: String
    public var name: String
    public var platform: String
    public var publicKey: String?
    public var role: String
    public var createdAt: String?
    public var lastSeenAt: String?
    public var online: Bool
    public var groupName: String
    public var favorite: Bool
    public var authPolicy: String
    public var macAddress: String
    public var lastIp: String
    public var preferredCodec: String
    public var tags: String
    public var deviceCode: String

    enum CodingKeys: String, CodingKey {
        case id, name, platform, role, online, favorite, tags
        case publicKey = "public_key"
        case createdAt = "created_at"
        case lastSeenAt = "last_seen_at"
        case groupName = "group_name"
        case authPolicy = "auth_policy"
        case macAddress = "mac_address"
        case lastIp = "last_ip"
        case preferredCodec = "preferred_codec"
        case deviceCode = "device_code"
    }

    public init(
        id: String,
        name: String,
        platform: String = "unknown",
        publicKey: String? = nil,
        role: String = "target",
        createdAt: String? = nil,
        lastSeenAt: String? = nil,
        online: Bool = false,
        groupName: String = "",
        favorite: Bool = false,
        authPolicy: String = "trusted",
        macAddress: String = "",
        lastIp: String = "",
        preferredCodec: String = "auto",
        tags: String = "",
        deviceCode: String = ""
    ) {
        self.id = id
        self.name = name
        self.platform = platform
        self.publicKey = publicKey
        self.role = role
        self.createdAt = createdAt
        self.lastSeenAt = lastSeenAt
        self.online = online
        self.groupName = groupName
        self.favorite = favorite
        self.authPolicy = authPolicy
        self.macAddress = macAddress
        self.lastIp = lastIp
        self.preferredCodec = preferredCodec
        self.tags = tags
        self.deviceCode = deviceCode
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decode(String.self, forKey: .id)
        name = try c.decode(String.self, forKey: .name)
        platform = try c.decodeIfPresent(String.self, forKey: .platform) ?? "unknown"
        publicKey = try c.decodeIfPresent(String.self, forKey: .publicKey)
        role = try c.decodeIfPresent(String.self, forKey: .role) ?? "target"
        createdAt = try c.decodeIfPresent(String.self, forKey: .createdAt)
        lastSeenAt = try c.decodeIfPresent(String.self, forKey: .lastSeenAt)
        online = try c.decodeIfPresent(Bool.self, forKey: .online) ?? false
        groupName = try c.decodeIfPresent(String.self, forKey: .groupName) ?? ""
        favorite = try c.decodeIfPresent(Bool.self, forKey: .favorite) ?? false
        authPolicy = try c.decodeIfPresent(String.self, forKey: .authPolicy) ?? "trusted"
        macAddress = try c.decodeIfPresent(String.self, forKey: .macAddress) ?? ""
        lastIp = try c.decodeIfPresent(String.self, forKey: .lastIp) ?? ""
        preferredCodec = try c.decodeIfPresent(String.self, forKey: .preferredCodec) ?? "auto"
        tags = try c.decodeIfPresent(String.self, forKey: .tags) ?? ""
        deviceCode = try c.decodeIfPresent(String.self, forKey: .deviceCode) ?? ""
    }

    public func fingerprintShort() -> String {
        let raw = (publicKey ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        guard !raw.isEmpty else { return "UNVERIFIED" }
        let digest = SHA256.hash(data: Data(raw.utf8))
        let hex = digest.prefix(8).map { String(format: "%02X", $0) }.joined()
        return "\(hex.prefix(4))·\(hex.dropFirst(4).prefix(4))·\(hex.dropFirst(8).prefix(4))·\(hex.dropFirst(12).prefix(4))"
    }

    public var isMobilePlatform: Bool {
        let normalized = platform.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        return normalized == "android" || normalized == "ios"
    }

    public var isRemoteControllable: Bool {
        role.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() != "controller" && !isMobilePlatform
    }
}

public struct AccountPreferences: Codable, Equatable, Sendable {
    public var themePreset: String
    public var colorMode: String
    public var language: String
    public var defaultCodec: String
    public var bitrateCapMbps: Int
    public var defaultTurn: Bool
    public var autoLockOnDisconnect: Bool
    public var defaultAllowClipboard: Bool
    public var defaultAllowFiles: Bool
    public var updatedAt: String

    enum CodingKeys: String, CodingKey {
        case themePreset = "theme_preset"
        case colorMode = "color_mode"
        case language
        case defaultCodec = "default_codec"
        case bitrateCapMbps = "bitrate_cap_mbps"
        case defaultTurn = "default_turn"
        case autoLockOnDisconnect = "auto_lock_on_disconnect"
        case defaultAllowClipboard = "default_allow_clipboard"
        case defaultAllowFiles = "default_allow_files"
        case updatedAt = "updated_at"
    }

    public init(
        themePreset: String = "12t",
        colorMode: String = "dark",
        language: String = "system",
        defaultCodec: String = "auto",
        bitrateCapMbps: Int = 0,
        defaultTurn: Bool = false,
        autoLockOnDisconnect: Bool = false,
        defaultAllowClipboard: Bool = true,
        defaultAllowFiles: Bool = true,
        updatedAt: String = ""
    ) {
        self.themePreset = themePreset
        self.colorMode = colorMode
        self.language = language
        self.defaultCodec = defaultCodec
        self.bitrateCapMbps = bitrateCapMbps
        self.defaultTurn = defaultTurn
        self.autoLockOnDisconnect = autoLockOnDisconnect
        self.defaultAllowClipboard = defaultAllowClipboard
        self.defaultAllowFiles = defaultAllowFiles
        self.updatedAt = updatedAt
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        themePreset = try c.decodeIfPresent(String.self, forKey: .themePreset) ?? "12t"
        colorMode = try c.decodeIfPresent(String.self, forKey: .colorMode) ?? "dark"
        language = try c.decodeIfPresent(String.self, forKey: .language) ?? "system"
        defaultCodec = try c.decodeIfPresent(String.self, forKey: .defaultCodec) ?? "auto"
        bitrateCapMbps = try c.decodeIfPresent(Int.self, forKey: .bitrateCapMbps) ?? 0
        defaultTurn = try c.decodeIfPresent(Bool.self, forKey: .defaultTurn) ?? false
        autoLockOnDisconnect = try c.decodeIfPresent(Bool.self, forKey: .autoLockOnDisconnect) ?? false
        defaultAllowClipboard = try c.decodeIfPresent(Bool.self, forKey: .defaultAllowClipboard) ?? true
        defaultAllowFiles = try c.decodeIfPresent(Bool.self, forKey: .defaultAllowFiles) ?? true
        updatedAt = try c.decodeIfPresent(String.self, forKey: .updatedAt) ?? ""
    }
}

public struct ThemePresetDescriptor: Codable, Equatable, Sendable {
    public var id: String
    public var name: String
    public var layout: String?
    public var `default`: Bool?
}

public struct PreferencesResponse: Codable, Sendable {
    public var preferences: AccountPreferences
    public var availablePresets: [ThemePresetDescriptor]?

    enum CodingKeys: String, CodingKey {
        case preferences
        case availablePresets = "available_presets"
    }
}

public struct DevicePatch: Codable, Sendable {
    public var name: String?
    public var groupName: String?
    public var favorite: Bool?
    public var authPolicy: String?
    public var macAddress: String?
    public var lastIp: String?
    public var preferredCodec: String?
    public var tags: String?

    enum CodingKeys: String, CodingKey {
        case name, favorite, tags
        case groupName = "group_name"
        case authPolicy = "auth_policy"
        case macAddress = "mac_address"
        case lastIp = "last_ip"
        case preferredCodec = "preferred_codec"
    }

    public init(
        name: String? = nil,
        groupName: String? = nil,
        favorite: Bool? = nil,
        authPolicy: String? = nil,
        macAddress: String? = nil,
        lastIp: String? = nil,
        preferredCodec: String? = nil,
        tags: String? = nil
    ) {
        self.name = name
        self.groupName = groupName
        self.favorite = favorite
        self.authPolicy = authPolicy
        self.macAddress = macAddress
        self.lastIp = lastIp
        self.preferredCodec = preferredCodec
        self.tags = tags
    }
}

public struct PresencePayload: Codable, Sendable {
    public var deviceId: String
    public var online: Bool

    enum CodingKeys: String, CodingKey {
        case deviceId = "device_id"
        case online
    }

    public init(deviceId: String, online: Bool) {
        self.deviceId = deviceId
        self.online = online
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        deviceId = try c.decodeIfPresent(String.self, forKey: .deviceId) ?? ""
        online = try c.decodeIfPresent(Bool.self, forKey: .online) ?? false
    }
}

public struct QrApproveResponse: Codable, Sendable {
    public var approved: Bool
    public var qrId: String
    public var status: String

    enum CodingKeys: String, CodingKey {
        case approved, status
        case qrId = "qr_id"
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        approved = try c.decodeIfPresent(Bool.self, forKey: .approved) ?? false
        qrId = try c.decodeIfPresent(String.self, forKey: .qrId) ?? ""
        status = try c.decodeIfPresent(String.self, forKey: .status) ?? ""
    }
}

public struct AuthResponse: Codable, Sendable {
    public var accessToken: String
    public var refreshToken: String
    public var tokenType: String?
    public var expiresIn: Int64
    public var user: User

    enum CodingKeys: String, CodingKey {
        case user
        case accessToken = "access_token"
        case refreshToken = "refresh_token"
        case tokenType = "token_type"
        case expiresIn = "expires_in"
    }
}

public struct DeviceListResponse: Codable, Sendable {
    public var devices: [Device]

    public init(devices: [Device] = []) {
        self.devices = devices
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        devices = try c.decodeIfPresent([Device].self, forKey: .devices) ?? []
    }
}

public struct TurnNodeInfo: Codable, Equatable, Sendable {
    public let host: String
    public let label: String?
    public let urls: [String]
    public let maxKbps: Int
    public let username: String?
    public let credential: String?
    public let custom: Bool

    enum CodingKeys: String, CodingKey {
        case host, label, urls, username, credential, custom
        case maxKbps = "max_kbps"
    }

    public init(
        host: String,
        label: String? = nil,
        urls: [String],
        maxKbps: Int = 0,
        username: String? = nil,
        credential: String? = nil,
        custom: Bool = false
    ) {
        self.host = host
        self.label = label
        self.urls = urls
        self.maxKbps = maxKbps
        self.username = username
        self.credential = credential
        self.custom = custom
    }

    public var displayName: String {
        let trimmedLabel = label?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        return trimmedLabel.isEmpty ? host : trimmedLabel
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        host = try c.decodeIfPresent(String.self, forKey: .host) ?? ""
        label = try c.decodeIfPresent(String.self, forKey: .label)
        urls = try c.decodeIfPresent([String].self, forKey: .urls) ?? []
        maxKbps = try c.decodeIfPresent(Int.self, forKey: .maxKbps) ?? 0
        username = try c.decodeIfPresent(String.self, forKey: .username)
        credential = try c.decodeIfPresent(String.self, forKey: .credential)
        custom = try c.decodeIfPresent(Bool.self, forKey: .custom) ?? false
    }
}

public struct IceCredentials: Codable, Equatable, Sendable {
    public var urls: [String]
    public var username: String
    public var credential: String
    public var expiresAt: Int64
    public let turnNodes: [TurnNodeInfo]?

    enum CodingKeys: String, CodingKey {
        case urls, username, credential
        case expiresAt = "expires_at"
        case turnNodes = "turn_nodes"
    }

    public init(
        urls: [String],
        username: String = "",
        credential: String = "",
        expiresAt: Int64 = 0,
        turnNodes: [TurnNodeInfo]? = nil
    ) {
        self.urls = urls
        self.username = username
        self.credential = credential
        self.expiresAt = expiresAt
        self.turnNodes = turnNodes
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        urls = try c.decodeIfPresent([String].self, forKey: .urls) ?? []
        username = try c.decodeIfPresent(String.self, forKey: .username) ?? ""
        credential = try c.decodeIfPresent(String.self, forKey: .credential) ?? ""
        expiresAt = try c.decodeIfPresent(Int64.self, forKey: .expiresAt) ?? 0
        turnNodes = try c.decodeIfPresent([TurnNodeInfo].self, forKey: .turnNodes)
    }
}

public struct CustomTurnNodeInput: Codable, Equatable, Sendable {
    public var host: String
    public var label: String
    public var urls: [String]
    public var maxKbps: Int
    public var authType: String
    public var authSecret: String
    public var username: String
    public var password: String

    enum CodingKeys: String, CodingKey {
        case host, label, urls, username, password
        case maxKbps = "max_kbps"
        case authType = "auth_type"
        case authSecret = "auth_secret"
    }

    public init(
        host: String = "",
        label: String = "",
        urls: [String] = [],
        maxKbps: Int = 0,
        authType: String = CustomIceRequest.authTypeSecret,
        authSecret: String = "",
        username: String = "",
        password: String = ""
    ) {
        self.host = host
        self.label = label
        self.urls = urls
        self.maxKbps = maxKbps
        self.authType = authType
        self.authSecret = authSecret
        self.username = username
        self.password = password
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        host = try c.decodeIfPresent(String.self, forKey: .host) ?? ""
        label = try c.decodeIfPresent(String.self, forKey: .label) ?? ""
        urls = try c.decodeIfPresent([String].self, forKey: .urls) ?? []
        maxKbps = try c.decodeIfPresent(Int.self, forKey: .maxKbps) ?? 0
        authType = try c.decodeIfPresent(String.self, forKey: .authType) ?? CustomIceRequest.authTypeSecret
        authSecret = try c.decodeIfPresent(String.self, forKey: .authSecret) ?? ""
        username = try c.decodeIfPresent(String.self, forKey: .username) ?? ""
        password = try c.decodeIfPresent(String.self, forKey: .password) ?? ""
    }
}

public struct CustomIceRequest: Codable, Equatable, Sendable {
    public static let modeOff = "off"
    public static let modeCustomOnly = "custom_only"
    public static let modeMerge = "merge"

    public static let authTypeSecret = "secret"
    public static let authTypeStatic = "static"

    public var mode: String
    public var stunUrls: [String]
    public var turnNodes: [CustomTurnNodeInput]

    enum CodingKeys: String, CodingKey {
        case mode
        case stunUrls = "stun_urls"
        case turnNodes = "turn_nodes"
    }

    public init(
        mode: String = CustomIceRequest.modeOff,
        stunUrls: [String] = [],
        turnNodes: [CustomTurnNodeInput] = []
    ) {
        self.mode = mode
        self.stunUrls = stunUrls
        self.turnNodes = turnNodes
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        mode = try c.decodeIfPresent(String.self, forKey: .mode) ?? CustomIceRequest.modeOff
        stunUrls = try c.decodeIfPresent([String].self, forKey: .stunUrls) ?? []
        turnNodes = try c.decodeIfPresent([CustomTurnNodeInput].self, forKey: .turnNodes) ?? []
    }
}

public struct CustomTurnNodeView: Codable, Equatable, Sendable {
    public var host: String
    public var label: String
    public var urls: [String]
    public var maxKbps: Int
    public var authType: String
    public var hasSecret: Bool
    public var username: String
    public var hasPassword: Bool

    enum CodingKeys: String, CodingKey {
        case host, label, urls, username
        case maxKbps = "max_kbps"
        case authType = "auth_type"
        case hasSecret = "has_secret"
        case hasPassword = "has_password"
    }

    public init(
        host: String = "",
        label: String = "",
        urls: [String] = [],
        maxKbps: Int = 0,
        authType: String = CustomIceRequest.authTypeSecret,
        hasSecret: Bool = false,
        username: String = "",
        hasPassword: Bool = false
    ) {
        self.host = host
        self.label = label
        self.urls = urls
        self.maxKbps = maxKbps
        self.authType = authType
        self.hasSecret = hasSecret
        self.username = username
        self.hasPassword = hasPassword
    }

    public var displayName: String {
        let trimmed = label.trimmingCharacters(in: .whitespacesAndNewlines)
        return trimmed.isEmpty ? host : trimmed
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        host = try c.decodeIfPresent(String.self, forKey: .host) ?? ""
        label = try c.decodeIfPresent(String.self, forKey: .label) ?? ""
        urls = try c.decodeIfPresent([String].self, forKey: .urls) ?? []
        maxKbps = try c.decodeIfPresent(Int.self, forKey: .maxKbps) ?? 0
        authType = try c.decodeIfPresent(String.self, forKey: .authType) ?? CustomIceRequest.authTypeSecret
        hasSecret = try c.decodeIfPresent(Bool.self, forKey: .hasSecret) ?? false
        username = try c.decodeIfPresent(String.self, forKey: .username) ?? ""
        hasPassword = try c.decodeIfPresent(Bool.self, forKey: .hasPassword) ?? false
    }
}

public struct CustomIceResponse: Codable, Equatable, Sendable {
    public var mode: String
    public var stunUrls: [String]
    public var turnNodes: [CustomTurnNodeView]
    public var updatedAt: String

    enum CodingKeys: String, CodingKey {
        case mode
        case stunUrls = "stun_urls"
        case turnNodes = "turn_nodes"
        case updatedAt = "updated_at"
    }

    public init(
        mode: String = CustomIceRequest.modeOff,
        stunUrls: [String] = [],
        turnNodes: [CustomTurnNodeView] = [],
        updatedAt: String = ""
    ) {
        self.mode = mode
        self.stunUrls = stunUrls
        self.turnNodes = turnNodes
        self.updatedAt = updatedAt
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        mode = try c.decodeIfPresent(String.self, forKey: .mode) ?? CustomIceRequest.modeOff
        stunUrls = try c.decodeIfPresent([String].self, forKey: .stunUrls) ?? []
        turnNodes = try c.decodeIfPresent([CustomTurnNodeView].self, forKey: .turnNodes) ?? []
        updatedAt = try c.decodeIfPresent(String.self, forKey: .updatedAt) ?? ""
    }
}

public struct GuestJoinResponse: Codable, Sendable {
    public var deviceId: String
    public var token: String
    public var expiresAt: Int64
    public var target: Device
    public var allowUnattended: Bool

    enum CodingKeys: String, CodingKey {
        case token, target
        case deviceId = "device_id"
        case expiresAt = "expires_at"
        case allowUnattended = "allow_unattended"
    }

    public init(
        deviceId: String,
        token: String,
        expiresAt: Int64 = 0,
        target: Device,
        allowUnattended: Bool = false
    ) {
        self.deviceId = deviceId
        self.token = token
        self.expiresAt = expiresAt
        self.target = target
        self.allowUnattended = allowUnattended
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        deviceId = try c.decodeIfPresent(String.self, forKey: .deviceId) ?? ""
        token = try c.decodeIfPresent(String.self, forKey: .token) ?? ""
        expiresAt = try c.decodeIfPresent(Int64.self, forKey: .expiresAt) ?? 0
        target = try c.decode(Device.self, forKey: .target)
        allowUnattended = try c.decodeIfPresent(Bool.self, forKey: .allowUnattended) ?? false
    }
}

public struct CreateDeviceRequest: Codable, Sendable {
    public var name: String
    public var platform: String
    public var publicKey: String
    public var role: String

    enum CodingKeys: String, CodingKey {
        case name, platform, role
        case publicKey = "public_key"
    }

    public init(name: String, platform: String, publicKey: String, role: String) {
        self.name = name
        self.platform = platform
        self.publicKey = publicKey
        self.role = role
    }
}

public struct ClientHelloPayload: Codable, Sendable {
    public var platform: String
    public var deviceName: String
    public var capabilities: [String]

    enum CodingKeys: String, CodingKey {
        case platform, capabilities
        case deviceName = "device_name"
    }

    public init(platform: String, deviceName: String, capabilities: [String]) {
        self.platform = platform
        self.deviceName = deviceName
        self.capabilities = capabilities
    }
}

public struct Permissions: Codable, Equatable, Sendable {
    public var screen: Bool
    public var mouse: Bool
    public var keyboard: Bool
    public var clipboard: Bool
    public var clipboardFiles: Bool
    public var files: Bool
    public var audioSystem: Bool
    public var audioMic: Bool
    public let terminal: Bool

    enum CodingKeys: String, CodingKey {
        case screen, mouse, keyboard, clipboard, files, terminal
        case clipboardFiles = "clipboard_files"
        case audioSystem = "audio_system"
        case audioMic = "audio_mic"
    }

    public init(
        screen: Bool = true,
        mouse: Bool = true,
        keyboard: Bool = true,
        clipboard: Bool = false,
        clipboardFiles: Bool = false,
        files: Bool = false,
        audioSystem: Bool = false,
        audioMic: Bool = false,
        terminal: Bool = false
    ) {
        self.screen = screen
        self.mouse = mouse
        self.keyboard = keyboard
        self.clipboard = clipboard
        self.clipboardFiles = clipboardFiles
        self.files = files
        self.audioSystem = audioSystem
        self.audioMic = audioMic
        self.terminal = terminal
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        screen = try c.decodeIfPresent(Bool.self, forKey: .screen) ?? false
        mouse = try c.decodeIfPresent(Bool.self, forKey: .mouse) ?? false
        keyboard = try c.decodeIfPresent(Bool.self, forKey: .keyboard) ?? false
        clipboard = try c.decodeIfPresent(Bool.self, forKey: .clipboard) ?? false
        clipboardFiles = try c.decodeIfPresent(Bool.self, forKey: .clipboardFiles) ?? false
        files = try c.decodeIfPresent(Bool.self, forKey: .files) ?? false
        audioSystem = try c.decodeIfPresent(Bool.self, forKey: .audioSystem) ?? false
        audioMic = try c.decodeIfPresent(Bool.self, forKey: .audioMic) ?? false
        terminal = try c.decodeIfPresent(Bool.self, forKey: .terminal) ?? false
    }
}

public struct SessionRequestPayload: Codable, Sendable {
    public var mode: String
    public var unattended: String?
    public var capabilities: [String]
    public var videoCodecs: [String]?
    public var videoCodec: String?
    public var transport: String?
    public let turnHost: String?
    public var natType: String?
    public var natPortStep: Int?
    public var requestedPermissions: Permissions?
    public var controllerName: String?
    public var controllerOS: String?
    public var controllerEmail: String?

    enum CodingKeys: String, CodingKey {
        case mode, unattended, capabilities, transport
        case turnHost = "turn_host"
        case videoCodecs = "video_codecs"
        case videoCodec = "video_codec"
        case natType = "nat_type"
        case natPortStep = "nat_port_step"
        case requestedPermissions = "requested_permissions"
        case controllerName = "controller_name"
        case controllerOS = "controller_os"
        case controllerEmail = "controller_email"
    }

    public init(
        mode: String,
        unattended: String? = nil,
        capabilities: [String],
        videoCodecs: [String]? = nil,
        videoCodec: String? = nil,
        transport: String? = nil,
        turnHost: String? = nil,
        natType: String? = nil,
        natPortStep: Int? = nil,
        requestedPermissions: Permissions? = nil,
        controllerName: String? = nil,
        controllerOS: String? = nil,
        controllerEmail: String? = nil
    ) {
        self.mode = mode
        self.unattended = unattended
        self.capabilities = capabilities
        self.videoCodecs = videoCodecs
        self.videoCodec = videoCodec
        self.transport = transport
        self.turnHost = turnHost
        self.natType = natType
        self.natPortStep = natPortStep
        self.requestedPermissions = requestedPermissions
        self.controllerName = controllerName
        self.controllerOS = controllerOS
        self.controllerEmail = controllerEmail
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        mode = try c.decodeIfPresent(String.self, forKey: .mode) ?? ""
        unattended = try c.decodeIfPresent(String.self, forKey: .unattended)
        capabilities = try c.decodeIfPresent([String].self, forKey: .capabilities) ?? []
        videoCodecs = try c.decodeIfPresent([String].self, forKey: .videoCodecs)
        videoCodec = try c.decodeIfPresent(String.self, forKey: .videoCodec)
        transport = try c.decodeIfPresent(String.self, forKey: .transport)
        turnHost = try c.decodeIfPresent(String.self, forKey: .turnHost)
        natType = try c.decodeIfPresent(String.self, forKey: .natType)
        natPortStep = try c.decodeIfPresent(Int.self, forKey: .natPortStep)
        requestedPermissions = try c.decodeIfPresent(Permissions.self, forKey: .requestedPermissions)
        controllerName = try c.decodeIfPresent(String.self, forKey: .controllerName)
        controllerOS = try c.decodeIfPresent(String.self, forKey: .controllerOS)
        controllerEmail = try c.decodeIfPresent(String.self, forKey: .controllerEmail)
    }
}

public struct SessionAcceptPayload: Codable, Sendable {
    public var accepted: Bool
    public var reason: String?
    public var videoCodecs: [String]?
    public var videoCodec: String?
    public var natType: String?
    public var natPortStep: Int?
    public let headless: Bool

    enum CodingKeys: String, CodingKey {
        case accepted, reason, headless
        case videoCodecs = "video_codecs"
        case videoCodec = "video_codec"
        case natType = "nat_type"
        case natPortStep = "nat_port_step"
    }

    public init(
        accepted: Bool,
        reason: String? = nil,
        videoCodecs: [String]? = nil,
        videoCodec: String? = nil,
        natType: String? = nil,
        natPortStep: Int? = nil,
        headless: Bool = false
    ) {
        self.accepted = accepted
        self.reason = reason
        self.videoCodecs = videoCodecs
        self.videoCodec = videoCodec
        self.natType = natType
        self.natPortStep = natPortStep
        self.headless = headless
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        accepted = try c.decodeIfPresent(Bool.self, forKey: .accepted) ?? false
        reason = try c.decodeIfPresent(String.self, forKey: .reason)
        videoCodecs = try c.decodeIfPresent([String].self, forKey: .videoCodecs)
        videoCodec = try c.decodeIfPresent(String.self, forKey: .videoCodec)
        natType = try c.decodeIfPresent(String.self, forKey: .natType)
        natPortStep = try c.decodeIfPresent(Int.self, forKey: .natPortStep)
        headless = try c.decodeIfPresent(Bool.self, forKey: .headless) ?? false
    }
}

public struct SignalPayload: Codable, Sendable {
    public var type: String
    public var sdp: String
    public var fingerprintSignature: String?

    enum CodingKeys: String, CodingKey {
        case type, sdp
        case fingerprintSignature = "fingerprint_signature"
    }

    public init(type: String, sdp: String, fingerprintSignature: String? = nil) {
        self.type = type
        self.sdp = sdp
        self.fingerprintSignature = fingerprintSignature
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        type = try c.decodeIfPresent(String.self, forKey: .type) ?? ""
        sdp = try c.decodeIfPresent(String.self, forKey: .sdp) ?? ""
        fingerprintSignature = try c.decodeIfPresent(String.self, forKey: .fingerprintSignature)
    }
}

public struct IcePayload: Codable, Sendable {
    public var candidate: String
    public var sdpMid: String?
    public var sdpMLineIndex: Int32

    enum CodingKeys: String, CodingKey {
        case candidate
        case sdpMid = "sdp_mid"
        case sdpMLineIndex = "sdp_mline_index"
    }

    public init(candidate: String, sdpMid: String? = nil, sdpMLineIndex: Int32 = 0) {
        self.candidate = candidate
        self.sdpMid = sdpMid
        self.sdpMLineIndex = sdpMLineIndex
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        candidate = try c.decodeIfPresent(String.self, forKey: .candidate) ?? ""
        sdpMid = try c.decodeIfPresent(String.self, forKey: .sdpMid)
        sdpMLineIndex = try c.decodeIfPresent(Int32.self, forKey: .sdpMLineIndex) ?? 0
    }
}

public struct SessionEndPayload: Codable, Sendable {
    public var reason: String?

    public init(reason: String? = nil) {
        self.reason = reason
    }
}

public struct ErrorPayload: Codable, Sendable {
    public var code: String?
    public var message: String

    enum CodingKeys: String, CodingKey {
        case code, message
    }

    public init(code: String? = nil, message: String) {
        self.code = code
        self.message = message
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        code = try c.decodeIfPresent(String.self, forKey: .code)
        message = try c.decodeIfPresent(String.self, forKey: .message) ?? ""
    }
}

public struct PublicKeyBundle: Codable, Equatable, Sendable {
    public var ed25519: String
    public var x25519: String

    public init(ed25519: String, x25519: String) {
        self.ed25519 = ed25519
        self.x25519 = x25519
    }
}

public struct EncryptedMessage: Codable, Equatable, Sendable {
    public var version: Int
    public var ephemeral: String
    public var nonce: String
    public var ciphertext: String

    public init(version: Int = 1, ephemeral: String, nonce: String, ciphertext: String) {
        self.version = version
        self.ephemeral = ephemeral
        self.nonce = nonce
        self.ciphertext = ciphertext
    }
}

public struct MonitorInfo: Codable, Identifiable, Equatable, Sendable {
    public var id: Int
    public var name: String
    public var width: Int
    public var height: Int
    public var refreshRate: Int?
    public var primary: Bool?

    enum CodingKeys: String, CodingKey {
        case id, name, width, height, primary
        case refreshRate = "refresh_rate"
    }

    public init(id: Int, name: String, width: Int, height: Int, refreshRate: Int? = nil, primary: Bool? = nil) {
        self.id = id
        self.name = name
        self.width = width
        self.height = height
        self.refreshRate = refreshRate
        self.primary = primary
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decodeIfPresent(Int.self, forKey: .id) ?? 0
        name = try c.decodeIfPresent(String.self, forKey: .name) ?? ""
        width = try c.decodeIfPresent(Int.self, forKey: .width) ?? 0
        height = try c.decodeIfPresent(Int.self, forKey: .height) ?? 0
        refreshRate = try c.decodeIfPresent(Int.self, forKey: .refreshRate)
        primary = try c.decodeIfPresent(Bool.self, forKey: .primary)
    }
}

public struct VideoSettings: Codable, Sendable {
    public var fps: Int
    public var width: Int
    public var height: Int
    public var codec: String?
    public var maxBitrateKbps: Int?
    public var encoderSpeed: String?
    public var encoderSpeedActive: String?

    enum CodingKeys: String, CodingKey {
        case fps, width, height, codec
        case maxBitrateKbps = "max_bitrate_kbps"
        case encoderSpeed = "encoder_speed"
        case encoderSpeedActive = "encoder_speed_active"
    }

    public init(
        fps: Int,
        width: Int,
        height: Int,
        codec: String? = nil,
        maxBitrateKbps: Int? = nil,
        encoderSpeed: String? = nil,
        encoderSpeedActive: String? = nil
    ) {
        self.fps = fps
        self.width = width
        self.height = height
        self.codec = codec
        self.maxBitrateKbps = maxBitrateKbps
        self.encoderSpeed = encoderSpeed
        self.encoderSpeedActive = encoderSpeedActive
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        fps = try c.decodeIfPresent(Int.self, forKey: .fps) ?? 0
        width = try c.decodeIfPresent(Int.self, forKey: .width) ?? 0
        height = try c.decodeIfPresent(Int.self, forKey: .height) ?? 0
        codec = try c.decodeIfPresent(String.self, forKey: .codec)
        maxBitrateKbps = try c.decodeIfPresent(Int.self, forKey: .maxBitrateKbps)
        encoderSpeed = try c.decodeIfPresent(String.self, forKey: .encoderSpeed)
        encoderSpeedActive = try c.decodeIfPresent(String.self, forKey: .encoderSpeedActive)
    }
}

public struct ControlMessage: Codable, Sendable {
    public var type: String
    public var monitors: [MonitorInfo]?
    public var monitorId: Int?
    public var enabled: Bool?
    public var video: VideoSettings?
    public var transport: String?
    public var relay: Bool?
    public var codec: String?
    public var codecs: [String]?
    public var message: String?
    public var code: String?
    public var permissions: Permissions?
    public var action: String?
    public var systemActions: [String]?

    enum CodingKeys: String, CodingKey {
        case type, monitors, enabled, video, transport, relay, codec, codecs, message, code, permissions, action
        case monitorId = "monitor_id"
        case systemActions = "system_actions"
    }

    public init(
        type: String,
        monitors: [MonitorInfo]? = nil,
        monitorId: Int? = nil,
        enabled: Bool? = nil,
        video: VideoSettings? = nil,
        transport: String? = nil,
        relay: Bool? = nil,
        codec: String? = nil,
        codecs: [String]? = nil,
        message: String? = nil,
        code: String? = nil,
        permissions: Permissions? = nil,
        action: String? = nil,
        systemActions: [String]? = nil
    ) {
        self.type = type
        self.monitors = monitors
        self.monitorId = monitorId
        self.enabled = enabled
        self.video = video
        self.transport = transport
        self.relay = relay
        self.codec = codec
        self.codecs = codecs
        self.message = message
        self.code = code
        self.permissions = permissions
        self.action = action
        self.systemActions = systemActions
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        type = try c.decodeIfPresent(String.self, forKey: .type) ?? ""
        monitors = try c.decodeIfPresent([MonitorInfo].self, forKey: .monitors)
        monitorId = try c.decodeIfPresent(Int.self, forKey: .monitorId)
        enabled = try c.decodeIfPresent(Bool.self, forKey: .enabled)
        video = try c.decodeIfPresent(VideoSettings.self, forKey: .video)
        transport = try c.decodeIfPresent(String.self, forKey: .transport)
        relay = try c.decodeIfPresent(Bool.self, forKey: .relay)
        codec = try c.decodeIfPresent(String.self, forKey: .codec)
        codecs = try c.decodeIfPresent([String].self, forKey: .codecs)
        message = try c.decodeIfPresent(String.self, forKey: .message)
        code = try c.decodeIfPresent(String.self, forKey: .code)
        permissions = try c.decodeIfPresent(Permissions.self, forKey: .permissions)
        action = try c.decodeIfPresent(String.self, forKey: .action)
        systemActions = try c.decodeIfPresent([String].self, forKey: .systemActions)
    }
}

public struct InputEvent: Codable, Sendable {
    public var type: String
    public var action: String?
    public var x: Double?
    public var y: Double?
    public var button: String?
    public var key: String?
    public var code: Int64?
    public var text: String?
    public var delta: Int?
    public var deltaX: Int?
    public var seq: Int64?

    enum CodingKeys: String, CodingKey {
        case type, action, x, y, button, key, code, text, delta, seq
        case deltaX = "delta_x"
    }

    public init(
        type: String,
        action: String? = nil,
        x: Double? = nil,
        y: Double? = nil,
        button: String? = nil,
        key: String? = nil,
        code: Int64? = nil,
        text: String? = nil,
        delta: Int? = nil,
        deltaX: Int? = nil,
        seq: Int64? = nil
    ) {
        self.type = type
        self.action = action
        self.x = x
        self.y = y
        self.button = button
        self.key = key
        self.code = code
        self.text = text
        self.delta = delta
        self.deltaX = deltaX
        self.seq = seq
    }
}

public struct TerminalMessage: Codable, Equatable, Sendable {
    public static let typeOpen = "open"
    public static let typeReady = "ready"
    public static let typeInput = "input"
    public static let typeOutput = "output"
    public static let typeResize = "resize"
    public static let typeClose = "close"
    public static let typeExit = "exit"
    public static let typeError = "error"

    public let type: String
    public let data: String?
    public let cols: Int?
    public let rows: Int?
    public let code: Int?
    public let shell: String?
    public let error: String?

    enum CodingKeys: String, CodingKey {
        case type, data, cols, rows, code, shell, error
    }

    public init(
        type: String,
        data: String? = nil,
        cols: Int? = nil,
        rows: Int? = nil,
        code: Int? = nil,
        shell: String? = nil,
        error: String? = nil
    ) {
        self.type = type
        self.data = data
        self.cols = cols
        self.rows = rows
        self.code = code
        self.shell = shell
        self.error = error
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        type = try c.decodeIfPresent(String.self, forKey: .type) ?? ""
        data = try c.decodeIfPresent(String.self, forKey: .data)
        cols = try c.decodeIfPresent(Int.self, forKey: .cols)
        rows = try c.decodeIfPresent(Int.self, forKey: .rows)
        code = try c.decodeIfPresent(Int.self, forKey: .code)
        shell = try c.decodeIfPresent(String.self, forKey: .shell)
        error = try c.decodeIfPresent(String.self, forKey: .error)
    }
}

public enum TerminalError: Error, Equatable, Sendable {
    case invalidBase64
    case payloadTooLarge(maxBytes: Int)
}

public enum TerminalPolicy {
    public static let defaultCols = 100
    public static let defaultRows = 30
    public static let minCols = 20
    public static let maxCols = 300
    public static let minRows = 5
    public static let maxRows = 120
    public static let maxChunkBytes = 64 * 1024

    public static func clampSize(cols: Int, rows: Int) -> (cols: Int, rows: Int) {
        let clampedCols: Int
        if cols <= 0 {
            clampedCols = defaultCols
        } else if cols < minCols {
            clampedCols = minCols
        } else if cols > maxCols {
            clampedCols = maxCols
        } else {
            clampedCols = cols
        }
        let clampedRows: Int
        if rows <= 0 {
            clampedRows = defaultRows
        } else if rows < minRows {
            clampedRows = minRows
        } else if rows > maxRows {
            clampedRows = maxRows
        } else {
            clampedRows = rows
        }
        return (clampedCols, clampedRows)
    }

    public static func encodeData(_ raw: Data) -> String {
        if raw.isEmpty {
            return ""
        }
        return raw.base64EncodedString()
    }

    public static func decodeData(_ encoded: String) throws -> Data {
        if encoded.isEmpty {
            return Data()
        }
        let estimatedDecoded = (encoded.utf8.count / 4) * 3
        if estimatedDecoded > maxChunkBytes + 4 {
            throw TerminalError.payloadTooLarge(maxBytes: maxChunkBytes)
        }
        guard let raw = Data(base64Encoded: encoded) else {
            throw TerminalError.invalidBase64
        }
        if raw.count > maxChunkBytes {
            throw TerminalError.payloadTooLarge(maxBytes: maxChunkBytes)
        }
        return raw
    }
}
