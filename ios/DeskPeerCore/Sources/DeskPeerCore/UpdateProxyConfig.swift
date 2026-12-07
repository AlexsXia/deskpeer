import Foundation

/// Per-device proxy configuration used exclusively for update checks and IPA downloads.
/// Signaling WebSockets and WebRTC/TURN media sessions are never routed through this proxy.
public struct UpdateProxyConfig: Codable, Equatable, Sendable {
    public static let modeSystem = "system"
    public static let modeDirect = "direct"
    public static let modeManual = "manual"

    public static let schemeHTTP = "http"
    public static let schemeSOCKS5 = "socks5"

    public static let `default` = UpdateProxyConfig()

    public var mode: String
    public var scheme: String
    public var address: String
    public var username: String
    public var password: String

    public init(
        mode: String = UpdateProxyConfig.modeSystem,
        scheme: String = UpdateProxyConfig.schemeHTTP,
        address: String = "",
        username: String = "",
        password: String = ""
    ) {
        self.mode = mode
        self.scheme = scheme
        self.address = address
        self.username = username
        self.password = password
    }

    public static func normalizeScheme(_ raw: String) -> String {
        switch raw.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() {
        case "http", "https":
            return schemeHTTP
        case "socks5", "socks5h", "socks":
            return schemeSOCKS5
        default:
            return ""
        }
    }

    public func normalized() -> UpdateProxyConfig {
        let rawMode = mode.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let normMode: String
        switch rawMode {
        case Self.modeDirect, Self.modeManual, Self.modeSystem:
            normMode = rawMode
        default:
            normMode = Self.modeSystem
        }

        var normScheme = Self.normalizeScheme(scheme)
        var normAddr = address.trimmingCharacters(in: .whitespacesAndNewlines)
        var normUser = username.trimmingCharacters(in: .whitespacesAndNewlines)
        var normPass = password

        if normAddr.contains("://"), let comps = URLComponents(string: normAddr) {
            if let s = comps.scheme.map(Self.normalizeScheme), !s.isEmpty {
                normScheme = s
            }
            if let host = comps.host, !host.isEmpty, let port = comps.port, (1...65535).contains(port) {
                normAddr = host.contains(":") && !host.hasPrefix("[") ? "[\(host)]:\(port)" : "\(host):\(port)"
            }
            if normUser.isEmpty, let u = comps.user, !u.isEmpty {
                normUser = u
            }
            if normPass.isEmpty, let p = comps.password, !p.isEmpty {
                normPass = p
            }
        }
        while normAddr.hasSuffix("/") {
            normAddr.removeLast()
        }
        if normScheme.isEmpty {
            normScheme = Self.schemeHTTP
        }

        return UpdateProxyConfig(
            mode: normMode,
            scheme: normScheme,
            address: normAddr,
            username: normUser,
            password: normPass
        )
    }

    public func parseHostPort() -> (host: String, port: Int)? {
        let norm = normalized()
        let raw = norm.address
        guard !raw.isEmpty else { return nil }
        for ch in raw {
            if ch.isWhitespace || ch == "/" || ch == "\\" || ch == "@" {
                return nil
            }
        }
        let host: String
        let portStr: String
        if raw.hasPrefix("[") {
            guard let closeIdx = raw.firstIndex(of: "]") else { return nil }
            let afterClose = raw.index(after: closeIdx)
            guard afterClose < raw.endIndex, raw[afterClose] == ":" else { return nil }
            host = String(raw[raw.index(after: raw.startIndex)..<closeIdx]).trimmingCharacters(in: .whitespaces)
            portStr = String(raw[raw.index(after: afterClose)...]).trimmingCharacters(in: .whitespaces)
        } else {
            guard let colon = raw.lastIndex(of: ":") else { return nil }
            host = String(raw[..<colon]).trimmingCharacters(in: .whitespaces)
            portStr = String(raw[raw.index(after: colon)...]).trimmingCharacters(in: .whitespaces)
            if host.contains(":") { return nil }
        }
        guard !host.isEmpty, let port = Int(portStr), (1...65535).contains(port) else {
            return nil
        }
        return (host, port)
    }

    public func validationError() -> String? {
        let norm = normalized()
        guard norm.mode == Self.modeManual else { return nil }
        if norm.address.isEmpty {
            return CoreL10n.t("请输入代理地址（例如 127.0.0.1:7890）")
        }
        if parseHostPort() == nil {
            return CoreL10n.t("代理地址格式必须为 主机:端口（端口 1–65535）")
        }
        if norm.scheme != Self.schemeHTTP && norm.scheme != Self.schemeSOCKS5 {
            return CoreL10n.t("不支持的代理协议")
        }
        return nil
    }

    public func displaySummary() -> String {
        let norm = normalized()
        if norm.mode != Self.modeManual || norm.address.isEmpty {
            return norm.mode
        }
        return "\(norm.scheme)://\(norm.address)"
    }

    public var proxyCredential: URLCredential? {
        let norm = normalized()
        guard norm.mode == Self.modeManual, (!norm.username.isEmpty || !norm.password.isEmpty) else {
            return nil
        }
        return URLCredential(user: norm.username, password: norm.password, persistence: .forSession)
    }

    /// Returns a `connectionProxyDictionary` compatible with both iOS and macOS CFNetwork
    /// (avoiding macOS-only `kCFNetworkProxiesHTTPSEnable` symbol availability mismatches).
    /// Returns `nil` for `.system` (leaving system proxy unchanged) and `[:]` for `.direct`.
    public func connectionProxyDictionary() -> [AnyHashable: Any]? {
        let norm = normalized()
        switch norm.mode {
        case Self.modeDirect:
            return [:]
        case Self.modeManual:
            guard let ep = parseHostPort() else { return nil }
            if norm.scheme == Self.schemeSOCKS5 {
                var dict: [AnyHashable: Any] = [
                    "SOCKSEnable": 1,
                    "SOCKSProxy": ep.host,
                    "SOCKSPort": ep.port,
                ]
                if !norm.username.isEmpty {
                    dict["SOCKSUser"] = norm.username
                }
                if !norm.password.isEmpty {
                    dict["SOCKSPassword"] = norm.password
                }
                return dict
            }
            return [
                "HTTPEnable": 1,
                "HTTPProxy": ep.host,
                "HTTPPort": ep.port,
                "HTTPSEnable": 1,
                "HTTPSProxy": ep.host,
                "HTTPSPort": ep.port,
            ]
        default:
            return nil
        }
    }

    public func makeURLSession(
        timeoutForRequest: TimeInterval = 20,
        timeoutForResource: TimeInterval = 60
    ) -> URLSession {
        let cfg = URLSessionConfiguration.ephemeral
        cfg.waitsForConnectivity = false
        cfg.timeoutIntervalForRequest = timeoutForRequest
        cfg.timeoutIntervalForResource = timeoutForResource
        if let dict = connectionProxyDictionary() {
            cfg.connectionProxyDictionary = dict
        }
        if let cred = proxyCredential {
            return URLSession(
                configuration: cfg,
                delegate: UpdateProxyAuthDelegate(credential: cred),
                delegateQueue: nil
            )
        }
        return URLSession(configuration: cfg)
    }

    public func redactMessage(_ raw: String) -> String {
        guard !password.isEmpty else { return raw }
        return raw.replacingOccurrences(of: password, with: "***")
    }
}

final class UpdateProxyAuthDelegate: NSObject, URLSessionTaskDelegate, @unchecked Sendable {
    private let credential: URLCredential

    init(credential: URLCredential) {
        self.credential = credential
    }

    func urlSession(
        _ session: URLSession,
        didReceive challenge: URLAuthenticationChallenge,
        completionHandler: @escaping (URLSession.AuthChallengeDisposition, URLCredential?) -> Void
    ) {
        if challenge.protectionSpace.isProxy() && challenge.previousFailureCount == 0 {
            completionHandler(.useCredential, credential)
            return
        }
        completionHandler(.performDefaultHandling, nil)
    }

    func urlSession(
        _ session: URLSession,
        task: URLSessionTask,
        didReceive challenge: URLAuthenticationChallenge,
        completionHandler: @escaping (URLSession.AuthChallengeDisposition, URLCredential?) -> Void
    ) {
        if challenge.protectionSpace.isProxy() && challenge.previousFailureCount == 0 {
            completionHandler(.useCredential, credential)
            return
        }
        completionHandler(.performDefaultHandling, nil)
    }
}
