import Foundation

public struct TurnNodeProbeResult: Equatable, Sendable {
    public let host: String
    public let label: String?
    public let reachable: Bool
    public let rttMs: Int?
    public let transport: String?

    public init(
        host: String,
        label: String? = nil,
        reachable: Bool,
        rttMs: Int? = nil,
        transport: String? = nil
    ) {
        self.host = host
        self.label = label
        self.reachable = reachable
        self.rttMs = rttMs
        self.transport = transport
    }
}

public struct IceServerSpec: Equatable, Sendable {
    public let urls: [String]
    public let username: String?
    public let credential: String?

    public init(urls: [String], username: String? = nil, credential: String? = nil) {
        self.urls = urls
        self.username = username
        self.credential = credential
    }
}

public enum TurnNodeSelector {
    /// Trims, strips enclosing IPv6 brackets, lowercases, and validates an optional TURN host.
    public static func normalizeHost(_ raw: String?) -> String {
        guard let raw else { return "" }
        var host = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        while host.hasPrefix("[") {
            host.removeFirst()
        }
        while host.hasSuffix("]") {
            host.removeLast()
        }
        host = host.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        guard !host.isEmpty, host.count <= 253 else {
            return ""
        }
        for scalar in host.unicodeScalars {
            let v = scalar.value
            if v <= 0x20 || v == 0x7f || scalar == "/" || scalar == "?" || scalar == "#" || scalar == "@" {
                return ""
            }
        }
        return host
    }

    /// Extracts TURN relay nodes from ICE credentials.
    /// Uses structured `turnNodes` when non-empty; otherwise groups `turn:` / `turns:` URLs
    /// from `urls` by lowercase host in insertion order for older servers.
    public static func extractNodes(from creds: IceCredentials) -> [TurnNodeInfo] {
        if let structured = creds.turnNodes, !structured.isEmpty {
            var out: [TurnNodeInfo] = []
            var seen: [String: Int] = [:]
            for node in structured {
                let host = normalizeHost(node.host)
                guard !host.isEmpty else { continue }
                let urls = node.urls
                    .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
                    .filter { !$0.isEmpty }
                guard !urls.isEmpty else { continue }
                let cleanLabel = node.label?.trimmingCharacters(in: .whitespacesAndNewlines)
                let nonEmptyLabel = (cleanLabel?.isEmpty == false) ? cleanLabel : nil
                let nodeUser = (node.username?.isEmpty == false) ? node.username : nil
                let nodeCred = nodeUser != nil ? node.credential : ((node.credential?.isEmpty == false) ? node.credential : nil)
                if let idx = seen[host] {
                    let existing = out[idx]
                    let mergedLabel = (existing.label?.isEmpty == false) ? existing.label : nonEmptyLabel
                    let mergedMaxKbps = existing.maxKbps > 0 ? existing.maxKbps : node.maxKbps
                    let hasExistingUser = !(existing.username ?? "").isEmpty
                    let mergedUser = hasExistingUser ? existing.username : nodeUser
                    let mergedCred = hasExistingUser ? existing.credential : (nodeUser != nil ? node.credential : existing.credential)
                    let mergedCustom = existing.custom || node.custom
                    out[idx] = TurnNodeInfo(
                        host: existing.host,
                        label: mergedLabel,
                        urls: existing.urls + urls,
                        maxKbps: mergedMaxKbps,
                        username: mergedUser,
                        credential: mergedCred,
                        custom: mergedCustom
                    )
                    continue
                }
                seen[host] = out.count
                out.append(TurnNodeInfo(
                    host: host,
                    label: nonEmptyLabel,
                    urls: urls,
                    maxKbps: node.maxKbps,
                    username: nodeUser,
                    credential: nodeCred,
                    custom: node.custom
                ))
            }
            if !out.isEmpty {
                return out
            }
        }

        var out: [TurnNodeInfo] = []
        var seen: [String: Int] = [:]
        for raw in creds.urls {
            let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
            guard let parsed = parseTurnURL(trimmed) else { continue }
            if let idx = seen[parsed.host] {
                let existing = out[idx]
                out[idx] = TurnNodeInfo(host: existing.host, label: existing.label, urls: existing.urls + [trimmed])
                continue
            }
            seen[parsed.host] = out.count
            out.append(TurnNodeInfo(host: parsed.host, label: nil, urls: [trimmed]))
        }
        return out
    }

    /// Resolves UDP (STUN Binding Request) and TCP (handshake fallback) probe endpoints for a node.
    public static func probeEndpoints(for node: TurnNodeInfo) -> (udp: (String, UInt16)?, tcp: (String, UInt16)?) {
        var udp: (String, UInt16)?
        var tcp: (String, UInt16)?
        for raw in node.urls {
            guard let parsed = parseTurnURL(raw) else { continue }
            if parsed.transport == "udp" {
                if udp == nil {
                    udp = (parsed.host, parsed.port)
                }
            } else if parsed.transport == "tcp" {
                if tcp == nil {
                    tcp = (parsed.host, parsed.port)
                }
            }
        }
        if tcp == nil, let udp {
            tcp = udp
        }
        return (udp: udp, tcp: tcp)
    }

    /// Narrows ICE credentials to a single TURN node for relay mode.
    ///
    /// - Manual mode: when `preferredHost` matches an offered node, pins that node.
    /// - Auto mode (or stale manual host): selects the lowest-RTT reachable node from `probes`
    ///   (preferring UDP over TCP on equal RTT, then configured node order).
    /// - Fallback: when no reachable probe matches, returns `(creds, "")` unchanged.
    public static func selectCredentials(
        _ creds: IceCredentials,
        preferredHost: String,
        probes: [TurnNodeProbeResult]
    ) -> (IceCredentials, String) {
        let nodes = extractNodes(from: creds)
        guard !nodes.isEmpty else {
            return (creds, "")
        }
        var nodeOrder: [String: Int] = [:]
        for (idx, node) in nodes.enumerated() {
            nodeOrder[node.host] = idx
        }

        var targetHost = ""
        let pref = normalizeHost(preferredHost)
        if !pref.isEmpty, nodeOrder[pref] != nil {
            targetHost = pref
        }

        if targetHost.isEmpty {
            var bestHost = ""
            var bestRtt = Int.max
            var bestOrder = nodes.count + 1
            var bestIsUDP = false
            for probe in probes {
                guard probe.reachable, let rtt = probe.rttMs, rtt > 0 else { continue }
                let host = normalizeHost(probe.host)
                guard let order = nodeOrder[host] else { continue }
                let isUDP = probe.transport?.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() == "udp"
                let better = bestHost.isEmpty ||
                    rtt < bestRtt ||
                    (rtt == bestRtt && isUDP && !bestIsUDP) ||
                    (rtt == bestRtt && isUDP == bestIsUDP && order < bestOrder)
                if better {
                    bestHost = host
                    bestRtt = rtt
                    bestOrder = order
                    bestIsUDP = isUDP
                }
            }
            targetHost = bestHost
        }

        guard !targetHost.isEmpty else {
            return (creds, "")
        }

        var filteredURLs: [String] = []
        var matchedTurn = 0
        for raw in creds.urls {
            guard let parsed = parseTurnURL(raw) else {
                filteredURLs.append(raw)
                continue
            }
            if parsed.host == targetHost {
                filteredURLs.append(raw)
                matchedTurn += 1
            }
        }
        guard matchedTurn > 0 else {
            return (creds, "")
        }

        var filteredNodes: [TurnNodeInfo]? = creds.turnNodes
        var resolvedUsername = creds.username
        var resolvedCredential = creds.credential
        if let existingNodes = creds.turnNodes, !existingNodes.isEmpty {
            if let matchedNode = existingNodes.first(where: { normalizeHost($0.host) == targetHost }) {
                filteredNodes = [matchedNode]
                if let nodeUser = matchedNode.username, !nodeUser.isEmpty {
                    resolvedUsername = nodeUser
                    resolvedCredential = matchedNode.credential ?? ""
                }
            }
        }

        let selected = IceCredentials(
            urls: filteredURLs,
            username: resolvedUsername,
            credential: resolvedCredential,
            expiresAt: creds.expiresAt,
            turnNodes: filteredNodes
        )
        return (selected, targetHost)
    }

    /// Converts ICE credentials into one or more WebRTC ICE server specifications.
    ///
    /// - When `forceTurn` is `false`, returns credential-less STUN server entries selected for P2P.
    /// - When `forceTurn` is `true`, emits one TURN server entry per node whenever any `turnNodes`
    ///   entry carries per-node credentials (e.g. `merge` mode with custom + official relays using
    ///   distinct secrets), falling back to top-level `creds.username`/`creds.credential` for nodes
    ///   without node-specific credentials or any uncovered TURN URLs.
    public static func buildIceServerSpecs(creds: IceCredentials, forceTurn: Bool) -> [IceServerSpec] {
        let selectedUrls = VideoCodecNegotiation.selectIceUrls(urls: creds.urls, forceTurn: forceTurn)
        var stunUrls: [String] = []
        var turnUrls: [String] = []
        var turnUrlSet = Set<String>()

        for raw in selectedUrls {
            let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
            guard !trimmed.isEmpty else { continue }
            let lower = trimmed.lowercased()
            if lower.hasPrefix("turn:") || lower.hasPrefix("turns:") {
                if turnUrlSet.insert(trimmed).inserted {
                    turnUrls.append(trimmed)
                }
            } else if lower.hasPrefix("stun:") || lower.hasPrefix("stuns:") {
                stunUrls.append(trimmed)
            }
        }

        var specs: [IceServerSpec] = []
        if !stunUrls.isEmpty {
            specs.append(IceServerSpec(urls: stunUrls, username: nil, credential: nil))
        }
        guard !turnUrls.isEmpty else {
            return specs
        }

        let topUser: String? = creds.username.isEmpty ? nil : creds.username
        let topCred: String? = topUser != nil ? creds.credential : nil

        let structuredNodes = creds.turnNodes ?? []
        let hasPerNodeCreds = structuredNodes.contains { node in
            !(node.username ?? "").isEmpty || !(node.credential ?? "").isEmpty
        }
        guard hasPerNodeCreds else {
            specs.append(IceServerSpec(urls: turnUrls, username: topUser, credential: topCred))
            return specs
        }

        var covered = Set<String>()
        for node in structuredNodes {
            var nodeUrls: [String] = []
            for raw in node.urls {
                let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
                guard turnUrlSet.contains(trimmed), covered.insert(trimmed).inserted else {
                    continue
                }
                nodeUrls.append(trimmed)
            }
            guard !nodeUrls.isEmpty else { continue }
            let nodeUser = node.username ?? ""
            let nodeCred = node.credential ?? ""
            let effectiveUser: String?
            let effectiveCred: String?
            if nodeUser.isEmpty && nodeCred.isEmpty {
                effectiveUser = topUser
                effectiveCred = topCred
            } else if nodeUser.isEmpty {
                effectiveUser = nil
                effectiveCred = nil
            } else {
                effectiveUser = nodeUser
                effectiveCred = nodeCred
            }
            specs.append(IceServerSpec(urls: nodeUrls, username: effectiveUser, credential: effectiveCred))
        }

        let remaining = turnUrls.filter { !covered.contains($0) }
        if !remaining.isEmpty {
            specs.append(IceServerSpec(urls: remaining, username: topUser, credential: topCred))
        }
        return specs
    }

    /// Default effective bitrate cap (100 Mbps) for user-owned custom TURN nodes configured
    /// without an explicit bandwidth cap (`maxKbps == 0`), matching Go `client.DefaultUncappedCustomTURNMaxKbps`.
    public static let defaultUncappedCustomTURNMaxKbps = 100_000

    private static func effectiveNodeMaxKbps(_ node: TurnNodeInfo) -> Int {
        if (1_000...1_000_000).contains(node.maxKbps) {
            return node.maxKbps
        }
        if node.custom && node.maxKbps == 0 {
            return defaultUncappedCustomTURNMaxKbps
        }
        return 0
    }

    /// Returns the effective relay video bitrate cap (in kbps) for `host`, or `0` if unset on a non-custom node.
    /// Accepts explicit caps in `1_000...1_000_000` kbps; custom TURN nodes with `maxKbps == 0` ("unlimited")
    /// resolve to `defaultUncappedCustomTURNMaxKbps` (100 Mbps).
    /// - When `host` is non-empty, looks up the matching node in `creds.turnNodes` directly (even if `urls` is empty).
    /// - When `host` is empty and every non-empty-host node carries an effective cap, returns the conservative minimum.
    public static func nodeMaxKbps(in creds: IceCredentials, host: String) -> Int {
        guard let turnNodes = creds.turnNodes, !turnNodes.isEmpty else {
            return 0
        }
        let norm = normalizeHost(host)
        if !norm.isEmpty {
            for node in turnNodes where normalizeHost(node.host) == norm {
                return effectiveNodeMaxKbps(node)
            }
            return 0
        }
        var minCap = 0
        for node in turnNodes {
            if normalizeHost(node.host).isEmpty {
                continue
            }
            let cap = effectiveNodeMaxKbps(node)
            guard cap > 0 else {
                return 0
            }
            if minCap == 0 || cap < minCap {
                minCap = cap
            }
        }
        return minCap
    }

    private struct ParsedTurnURL {
        let host: String
        let port: UInt16
        let transport: String
    }

    private static func parseTurnURL(_ raw: String) -> ParsedTurnURL? {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        let lower = trimmed.lowercased()
        let rest: String
        let defaultPort: UInt16
        let defaultTransport: String
        if lower.hasPrefix("turns:") {
            rest = String(trimmed.dropFirst(6))
            defaultPort = 5349
            defaultTransport = "tcp"
        } else if lower.hasPrefix("turn:") {
            rest = String(trimmed.dropFirst(5))
            defaultPort = 3478
            defaultTransport = "udp"
        } else {
            return nil
        }

        let hostPort: String
        let rawQuery: String
        if let qIdx = rest.firstIndex(of: "?") {
            hostPort = String(rest[..<qIdx]).trimmingCharacters(in: .whitespacesAndNewlines)
            rawQuery = String(rest[rest.index(after: qIdx)...])
        } else {
            hostPort = rest.trimmingCharacters(in: .whitespacesAndNewlines)
            rawQuery = ""
        }
        guard !hostPort.isEmpty else { return nil }

        let host: String
        let port: UInt16
        if hostPort.hasPrefix("[") {
            guard let closeIdx = hostPort.firstIndex(of: "]"),
                  closeIdx > hostPort.index(after: hostPort.startIndex) else {
                return nil
            }
            let inner = String(hostPort[hostPort.index(after: hostPort.startIndex)..<closeIdx])
            host = normalizeHost(inner)
            let afterClose = String(hostPort[hostPort.index(after: closeIdx)...])
            if afterClose.isEmpty {
                port = defaultPort
            } else if afterClose.hasPrefix(":") {
                let portStr = String(afterClose.dropFirst()).trimmingCharacters(in: .whitespacesAndNewlines)
                if portStr.isEmpty {
                    port = defaultPort
                } else if let parsedPort = UInt16(portStr), parsedPort > 0 {
                    port = parsedPort
                } else {
                    return nil
                }
            } else {
                return nil
            }
        } else if let firstColon = hostPort.firstIndex(of: ":") {
            let afterFirst = hostPort.index(after: firstColon)
            if hostPort[afterFirst...].contains(":") {
                // Unbracketed IPv6 literal without explicit port.
                host = normalizeHost(hostPort)
                port = defaultPort
            } else {
                host = normalizeHost(String(hostPort[..<firstColon]))
                let portStr = String(hostPort[afterFirst...]).trimmingCharacters(in: .whitespacesAndNewlines)
                if portStr.isEmpty {
                    port = defaultPort
                } else if let parsedPort = UInt16(portStr), parsedPort > 0 {
                    port = parsedPort
                } else {
                    return nil
                }
            }
        } else {
            host = normalizeHost(hostPort)
            port = defaultPort
        }

        guard !host.isEmpty else { return nil }

        var transport = defaultTransport
        if !rawQuery.isEmpty {
            for pair in rawQuery.split(separator: "&") {
                guard let eqIdx = pair.firstIndex(of: "=") else { continue }
                let key = pair[..<eqIdx].trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
                guard key == "transport" else { continue }
                let val = pair[pair.index(after: eqIdx)...].trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
                if val == "tcp" || val == "udp" {
                    transport = val
                }
            }
        }

        return ParsedTurnURL(host: host, port: port, transport: transport)
    }
}
