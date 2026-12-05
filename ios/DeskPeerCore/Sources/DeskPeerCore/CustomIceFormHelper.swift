import Foundation

public struct CustomIceValidationError: Error, LocalizedError, Equatable, Sendable {
    public let message: String

    public init(_ message: String) {
        self.message = message
    }

    public var errorDescription: String? {
        message
    }
}

public struct CustomTurnNodeDraft: Identifiable, Equatable, Sendable {
    public let id: UUID
    public var addressInput: String
    public var displayHost: String
    public var savedHost: String
    public var label: String
    public var authType: String
    public var authSecret: String
    public var hasSavedSecret: Bool
    public var username: String
    public var savedUsername: String
    public var password: String
    public var hasSavedPassword: Bool
    public var maxKbps: Int

    public init(
        id: UUID = UUID(),
        addressInput: String,
        displayHost: String,
        savedHost: String = "",
        label: String = "",
        authType: String = CustomIceRequest.authTypeSecret,
        authSecret: String = "",
        hasSavedSecret: Bool = false,
        username: String = "",
        savedUsername: String = "",
        password: String = "",
        hasSavedPassword: Bool = false,
        maxKbps: Int = 0
    ) {
        self.id = id
        self.addressInput = addressInput
        self.displayHost = displayHost
        self.savedHost = savedHost
        self.label = label
        self.authType = authType
        self.authSecret = authSecret
        self.hasSavedSecret = hasSavedSecret
        self.username = username
        self.savedUsername = savedUsername
        self.password = password
        self.hasSavedPassword = hasSavedPassword
        self.maxKbps = maxKbps
    }

    public var displayTitle: String {
        let trimmedLabel = label.trimmingCharacters(in: .whitespacesAndNewlines)
        return trimmedLabel.isEmpty ? displayHost : trimmedLabel
    }

    public var authSummary: String {
        if authType == CustomIceRequest.authTypeStatic {
            let trimmedUser = username.trimmingCharacters(in: .whitespacesAndNewlines)
            return trimmedUser.isEmpty ? CoreL10n.t("用户名/密码") : CoreL10n.f("静态凭证 · %@", trimmedUser)
        }
        return "Shared Secret"
    }

    public func toInput() -> CustomTurnNodeInput {
        let entries = CustomIceFormHelper.splitEndpoints(addressInput)
        let host: String
        let urls: [String]
        if entries.count == 1 {
            let lower = entries[0].lowercased()
            if lower.hasPrefix("turn:") || lower.hasPrefix("turns:") {
                host = ""
                urls = entries
            } else {
                host = entries[0]
                urls = []
            }
        } else {
            host = ""
            urls = entries
        }

        let cleanAuth = authType == CustomIceRequest.authTypeStatic
            ? CustomIceRequest.authTypeStatic
            : CustomIceRequest.authTypeSecret
        return CustomTurnNodeInput(
            host: host,
            label: label.trimmingCharacters(in: .whitespacesAndNewlines),
            urls: urls,
            maxKbps: maxKbps,
            authType: cleanAuth,
            authSecret: cleanAuth == CustomIceRequest.authTypeSecret ? authSecret.trimmingCharacters(in: .whitespacesAndNewlines) : "",
            username: cleanAuth == CustomIceRequest.authTypeStatic ? username.trimmingCharacters(in: .whitespacesAndNewlines) : "",
            password: cleanAuth == CustomIceRequest.authTypeStatic ? password.trimmingCharacters(in: .whitespacesAndNewlines) : ""
        )
    }
}

public enum CustomIceFormHelper {
    public static let maxStunUrls = 4
    public static let maxTurnNodes = 8
    public static let minSecretLength = 8
    public static let maxAuthFieldLength = 256
    public static let minMaxKbps = 1_000
    public static let maxMaxKbps = 1_000_000

    public static func splitEndpoints(_ raw: String) -> [String] {
        let separators = CharacterSet(charactersIn: ",，;\r\n")
        return raw
            .components(separatedBy: separators)
            .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
            .filter { !$0.isEmpty }
    }

    public static func extractDisplayHost(fromAddress raw: String) -> String {
        guard let first = splitEndpoints(raw).first else { return "" }
        var rest = first
        let lower = rest.lowercased()
        if lower.hasPrefix("turns:") {
            rest = String(rest.dropFirst("turns:".count))
        } else if lower.hasPrefix("turn:") {
            rest = String(rest.dropFirst("turn:".count))
        }
        if let qIdx = rest.firstIndex(of: "?") {
            rest = String(rest[..<qIdx])
        }
        rest = rest.trimmingCharacters(in: .whitespacesAndNewlines)
        if rest.hasPrefix("["), let end = rest.firstIndex(of: "]") {
            return String(rest[rest.index(after: rest.startIndex)..<end]).lowercased()
        }
        if let colon = rest.firstIndex(of: ":") {
            let after = rest.index(after: colon)
            if !rest[after...].contains(":") {
                return String(rest[..<colon]).trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
            }
        }
        return rest.lowercased()
    }

    public static func parseMaxKbps(fromMbpsText raw: String) -> Result<Int, CustomIceValidationError> {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        if trimmed.isEmpty {
            return .success(0)
        }
        guard let mbps = Double(trimmed), mbps.isFinite, mbps >= 0 else {
            return .failure(CustomIceValidationError(CoreL10n.t("带宽上限请输入 1–1000 之间的数字（Mbps），留空不限。")))
        }
        if mbps == 0 {
            return .success(0)
        }
        let kbps = Int((mbps * 1000.0).rounded())
        guard (minMaxKbps...maxMaxKbps).contains(kbps) else {
            return .failure(CustomIceValidationError(CoreL10n.t("带宽上限范围需在 1–1000 Mbps（1000–1000000 kbps）之间。")))
        }
        return .success(kbps)
    }

    public static func formatMbpsInput(maxKbps: Int) -> String {
        guard maxKbps > 0 else { return "" }
        if maxKbps % 1000 == 0 {
            return "\(maxKbps / 1000)"
        }
        return String(format: "%.1f", Double(maxKbps) / 1000.0)
    }

    public static func formatBandwidthSummary(maxKbps: Int) -> String? {
        guard maxKbps > 0 else { return nil }
        return "\(formatMbpsInput(maxKbps: maxKbps)) Mbps"
    }

    public static func drafts(from views: [CustomTurnNodeView]) -> [CustomTurnNodeDraft] {
        views.map { view in
            let addr = view.urls.isEmpty ? view.host : view.urls.joined(separator: ", ")
            let host = view.host.isEmpty ? extractDisplayHost(fromAddress: addr) : view.host
            let auth = view.authType == CustomIceRequest.authTypeStatic
                ? CustomIceRequest.authTypeStatic
                : CustomIceRequest.authTypeSecret
            return CustomTurnNodeDraft(
                addressInput: addr,
                displayHost: host,
                savedHost: host,
                label: view.label,
                authType: auth,
                authSecret: "",
                hasSavedSecret: auth == CustomIceRequest.authTypeSecret && view.hasSecret,
                username: view.username,
                savedUsername: view.username,
                password: "",
                hasSavedPassword: auth == CustomIceRequest.authTypeStatic && view.hasPassword,
                maxKbps: view.maxKbps
            )
        }
    }

    public static func validateAndMakeDraft(
        id: UUID = UUID(),
        addressInput: String,
        savedHost: String = "",
        label: String,
        authType: String,
        authSecret: String,
        hasSavedSecret: Bool,
        username: String,
        savedUsername: String,
        password: String,
        hasSavedPassword: Bool,
        maxMbpsInput: String
    ) -> Result<CustomTurnNodeDraft, CustomIceValidationError> {
        let entries = splitEndpoints(addressInput)
        guard !entries.isEmpty else {
            return .failure(CustomIceValidationError(CoreL10n.t("请输入 TURN 服务器地址（如 host:3478 或 turn: URL）。")))
        }
        let host = extractDisplayHost(fromAddress: addressInput)
        guard !host.isEmpty else {
            return .failure(CustomIceValidationError(CoreL10n.t("无法解析 TURN 服务器主机名，请检查地址格式。")))
        }

        let maxKbps: Int
        switch parseMaxKbps(fromMbpsText: maxMbpsInput) {
        case .success(let value):
            maxKbps = value
        case .failure(let err):
            return .failure(err)
        }

        let cleanAuth = authType == CustomIceRequest.authTypeStatic
            ? CustomIceRequest.authTypeStatic
            : CustomIceRequest.authTypeSecret
        let cleanLabel = label.trimmingCharacters(in: .whitespacesAndNewlines)
        let cleanSecret = authSecret.trimmingCharacters(in: .whitespacesAndNewlines)
        let cleanUser = username.trimmingCharacters(in: .whitespacesAndNewlines)
        let cleanPass = password.trimmingCharacters(in: .whitespacesAndNewlines)
        let sameSavedHost = !savedHost.isEmpty && host == savedHost.lowercased()

        if cleanAuth == CustomIceRequest.authTypeSecret {
            if cleanSecret.isEmpty {
                guard hasSavedSecret && sameSavedHost else {
                    return .failure(CustomIceValidationError(CoreL10n.t("Shared Secret 至少需要 8 个字符。")))
                }
            } else if cleanSecret.count < minSecretLength || cleanSecret.count > maxAuthFieldLength {
                return .failure(CustomIceValidationError(CoreL10n.t("Shared Secret 长度需在 8–256 个字符之间。")))
            }
        } else {
            guard !cleanUser.isEmpty && cleanUser.count <= maxAuthFieldLength else {
                return .failure(CustomIceValidationError(CoreL10n.t("请输入静态凭证用户名。")))
            }
            let canReuseSavedPassword = hasSavedPassword && sameSavedHost && cleanUser == savedUsername
            if cleanPass.isEmpty {
                guard canReuseSavedPassword else {
                    return .failure(CustomIceValidationError(CoreL10n.t("请输入静态凭证密码。")))
                }
            } else if cleanPass.count > maxAuthFieldLength {
                return .failure(CustomIceValidationError(CoreL10n.t("静态凭证密码长度不能超过 256 个字符。")))
            }
        }

        return .success(CustomTurnNodeDraft(
            id: id,
            addressInput: entries.joined(separator: ", "),
            displayHost: host,
            savedHost: sameSavedHost ? savedHost : "",
            label: cleanLabel,
            authType: cleanAuth,
            authSecret: cleanAuth == CustomIceRequest.authTypeSecret ? cleanSecret : "",
            hasSavedSecret: cleanAuth == CustomIceRequest.authTypeSecret && hasSavedSecret && sameSavedHost,
            username: cleanAuth == CustomIceRequest.authTypeStatic ? cleanUser : "",
            savedUsername: sameSavedHost ? savedUsername : "",
            password: cleanAuth == CustomIceRequest.authTypeStatic ? cleanPass : "",
            hasSavedPassword: cleanAuth == CustomIceRequest.authTypeStatic && hasSavedPassword && sameSavedHost && cleanUser == savedUsername,
            maxKbps: maxKbps
        ))
    }

    public static func buildRequest(
        mode: String,
        stunInput: String,
        nodes: [CustomTurnNodeDraft]
    ) -> Result<CustomIceRequest, CustomIceValidationError> {
        let normalizedMode: String
        switch mode.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() {
        case CustomIceRequest.modeCustomOnly:
            normalizedMode = CustomIceRequest.modeCustomOnly
        case CustomIceRequest.modeMerge:
            normalizedMode = CustomIceRequest.modeMerge
        default:
            normalizedMode = CustomIceRequest.modeOff
        }

        let stunUrls = splitEndpoints(stunInput)
        if stunUrls.count > maxStunUrls {
            return .failure(CustomIceValidationError(CoreL10n.f("最多支持配置 %ld 个自定义 STUN 地址。", maxStunUrls)))
        }
        if nodes.count > maxTurnNodes {
            return .failure(CustomIceValidationError(CoreL10n.f("最多支持配置 %ld 个自建 TURN 节点。", maxTurnNodes)))
        }
        if normalizedMode != CustomIceRequest.modeOff && nodes.isEmpty && stunUrls.isEmpty {
            return .failure(CustomIceValidationError(CoreL10n.t("启用自建模式时请至少配置一个自建 TURN 节点或 STUN 地址。")))
        }

        return .success(CustomIceRequest(
            mode: normalizedMode,
            stunUrls: stunUrls,
            turnNodes: nodes.map { $0.toInput() }
        ))
    }
}

public struct CustomIceEditorState: Equatable, Sendable {
    public var editingNodeId: UUID? = nil
    public var savedHost: String = ""
    public var address: String = ""
    public var label: String = ""
    public var authType: String = CustomIceRequest.authTypeSecret
    public var secret: String = ""
    public var hasSavedSecret: Bool = false
    public var username: String = ""
    public var savedUsername: String = ""
    public var password: String = ""
    public var hasSavedPassword: Bool = false
    public var maxMbps: String = ""

    public init() {}

    public var isEditing: Bool { editingNodeId != nil }
    public var hasAddressInput: Bool { !address.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }

    public var canPreserveSecret: Bool {
        let host = CustomIceFormHelper.extractDisplayHost(fromAddress: address)
        return hasSavedSecret && !savedHost.isEmpty && host == savedHost.lowercased()
    }

    public var canPreservePassword: Bool {
        let host = CustomIceFormHelper.extractDisplayHost(fromAddress: address)
        let user = username.trimmingCharacters(in: .whitespacesAndNewlines)
        return hasSavedPassword && !savedHost.isEmpty && host == savedHost.lowercased() && user == savedUsername
    }

    public mutating func load(from node: CustomTurnNodeDraft) {
        editingNodeId = node.id
        savedHost = node.savedHost
        address = node.addressInput
        label = node.label
        authType = node.authType
        secret = node.authSecret
        hasSavedSecret = node.hasSavedSecret
        username = node.username
        savedUsername = node.savedUsername
        password = node.password
        hasSavedPassword = node.hasSavedPassword
        maxMbps = CustomIceFormHelper.formatMbpsInput(maxKbps: node.maxKbps)
    }

    public mutating func reset() {
        self = CustomIceEditorState()
    }

    public mutating func commit(into nodes: inout [CustomTurnNodeDraft]) -> Result<Void, CustomIceValidationError> {
        let targetId = editingNodeId ?? UUID()
        let result = CustomIceFormHelper.validateAndMakeDraft(
            id: targetId,
            addressInput: address,
            savedHost: savedHost,
            label: label,
            authType: authType,
            authSecret: secret,
            hasSavedSecret: hasSavedSecret,
            username: username,
            savedUsername: savedUsername,
            password: password,
            hasSavedPassword: hasSavedPassword,
            maxMbpsInput: maxMbps
        )
        switch result {
        case .failure(let err):
            return .failure(err)
        case .success(let draft):
            if nodes.contains(where: { $0.id != targetId && $0.displayHost == draft.displayHost }) {
                return .failure(CustomIceValidationError(CoreL10n.f("列表中已存在主机 %@，请直接编辑该节点。", draft.displayHost)))
            }
            if let idx = nodes.firstIndex(where: { $0.id == targetId }) {
                nodes[idx] = draft
            } else {
                guard nodes.count < CustomIceFormHelper.maxTurnNodes else {
                    return .failure(CustomIceValidationError(CoreL10n.f("最多支持配置 %ld 个自建 TURN 节点。", CustomIceFormHelper.maxTurnNodes)))
                }
                nodes.append(draft)
            }
            reset()
            return .success(())
        }
    }
}
