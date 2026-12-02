import Darwin
import Foundation

public struct StunEndpoint: Equatable, Sendable {
    public let host: String
    public let port: Int

    public init(host: String, port: Int) {
        self.host = host
        self.port = port
    }
}

public struct NatProbeResult: Equatable, Sendable {
    public static let typeUnknown = "unknown"
    public static let typeCone = "cone"
    public static let typeSymmetricSequential = "symmetric-sequential"
    public static let typeSymmetricRandom = "symmetric-random"

    public let type: String
    public let portStep: Int
    public let publicIp: String
    public let primaryPort: Int
    public let secondaryPort: Int

    public init(
        type: String = NatProbeResult.typeUnknown,
        portStep: Int = 0,
        publicIp: String = "",
        primaryPort: Int = 0,
        secondaryPort: Int = 0
    ) {
        self.type = type
        self.portStep = portStep
        self.publicIp = publicIp
        self.primaryPort = primaryPort
        self.secondaryPort = secondaryPort
    }
}

public final class NatProbe: @unchecked Sendable {
    public static let shared = NatProbe()

    private static let defaultStunPort = 3478
    private static let stunHeaderSize = 20
    private static let stunBindingRequest: UInt16 = 0x0001
    private static let stunBindingSuccess: UInt16 = 0x0101
    private static let stunMagicCookie: UInt32 = 0x2112_A442
    private static let attrMappedAddress: UInt16 = 0x0001
    private static let attrXorMappedAddress: UInt16 = 0x0020
    private static let positiveTTL: TimeInterval = 5 * 60
    private static let negativeTTL: TimeInterval = 60
    private static let fallbackEndpoints: [StunEndpoint] = [
        StunEndpoint(host: "stun.cloudflare.com", port: defaultStunPort),
        StunEndpoint(host: "stun.miwifi.com", port: defaultStunPort),
    ]

    private let lock = NSLock()
    private var cachedKey: String?
    private var cachedAt: TimeInterval = 0
    private var cachedResult: NatProbeResult?

    public init() {}

    public func clearCacheForTest() {
        lock.withLock {
            cachedKey = nil
            cachedAt = 0
            cachedResult = nil
        }
    }

    public static func resolveStunPair(iceUrls: [String]) -> (primary: StunEndpoint, secondary: StunEndpoint)? {
        var primary: StunEndpoint?
        var fallbackHost: String?

        for raw in iceUrls {
            let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
            let lower = trimmed.lowercased()
            if lower.hasPrefix("stun:") {
                if let ep = parseIceEndpoint(String(trimmed.dropFirst(5)), fallbackPort: defaultStunPort) {
                    primary = ep
                    break
                }
            } else if lower.hasPrefix("stuns:") {
                if primary == nil, let ep = parseIceEndpoint(String(trimmed.dropFirst(6)), fallbackPort: defaultStunPort) {
                    let udpPort = ep.port == 5349 ? defaultStunPort : ep.port
                    primary = StunEndpoint(host: ep.host, port: udpPort)
                }
            } else if lower.hasPrefix("turn:") || lower.hasPrefix("turns:") {
                if fallbackHost == nil, let colonIdx = trimmed.firstIndex(of: ":") {
                    let rest = String(trimmed[trimmed.index(after: colonIdx)...])
                    if let ep = parseIceEndpoint(rest, fallbackPort: defaultStunPort) {
                        fallbackHost = deriveStunHost(ep.host)
                    }
                }
            }
        }

        guard let first = primary ?? fallbackHost.map({ StunEndpoint(host: $0, port: defaultStunPort) }) else {
            return nil
        }
        guard first.port > 0, first.port < 65535 else {
            return nil
        }
        return (first, StunEndpoint(host: first.host, port: first.port + 1))
    }

    public func probeCached(iceUrls: [String], timeoutMs: Int = 700) async -> NatProbeResult {
        guard let pair = Self.resolveStunPair(iceUrls: iceUrls) else {
            return NatProbeResult()
        }
        let key = "\(pair.primary.host):\(pair.primary.port)->\(pair.secondary.host):\(pair.secondary.port)"
        let now = Date().timeIntervalSinceReferenceDate
        let cached: NatProbeResult? = lock.withLock {
            if let prev = cachedResult, cachedKey == key {
                let ttl = prev.type == NatProbeResult.typeUnknown ? Self.negativeTTL : Self.positiveTTL
                if now - cachedAt < ttl {
                    return prev
                }
            }
            return nil
        }
        if let cached {
            return cached
        }

        let result: NatProbeResult = await Task.detached(priority: .userInitiated) {
            Self.probeEndpoints(primary: pair.primary, secondary: pair.secondary, timeoutMs: timeoutMs)
        }.value

        lock.withLock {
            cachedKey = key
            cachedAt = Date().timeIntervalSinceReferenceDate
            cachedResult = result
        }
        return result
    }

    public static func buildBindingRequest(txId: [UInt8]? = nil) -> (packet: [UInt8], txId: [UInt8]) {
        let resolvedTx: [UInt8]
        if let txId, txId.count == 12 {
            resolvedTx = txId
        } else {
            var bytes = [UInt8](repeating: 0, count: 12)
            for idx in 0..<12 {
                bytes[idx] = UInt8.random(in: 0...255)
            }
            resolvedTx = bytes
        }
        var pkt = [UInt8](repeating: 0, count: stunHeaderSize)
        pkt[0] = UInt8((stunBindingRequest >> 8) & 0xff)
        pkt[1] = UInt8(stunBindingRequest & 0xff)
        pkt[2] = 0
        pkt[3] = 0
        pkt[4] = UInt8((stunMagicCookie >> 24) & 0xff)
        pkt[5] = UInt8((stunMagicCookie >> 16) & 0xff)
        pkt[6] = UInt8((stunMagicCookie >> 8) & 0xff)
        pkt[7] = UInt8(stunMagicCookie & 0xff)
        for idx in 0..<12 {
            pkt[8 + idx] = resolvedTx[idx]
        }
        return (pkt, resolvedTx)
    }

    public static func parseBindingResponse(_ data: [UInt8], expectedTxId: [UInt8]) -> (host: String, port: Int)? {
        guard data.count >= stunHeaderSize, expectedTxId.count == 12 else { return nil }
        let msgType = (UInt16(data[0]) << 8) | UInt16(data[1])
        let msgLen = Int((UInt16(data[2]) << 8) | UInt16(data[3]))
        let cookie = (UInt32(data[4]) << 24) | (UInt32(data[5]) << 16) | (UInt32(data[6]) << 8) | UInt32(data[7])
        guard msgType == stunBindingSuccess, cookie == stunMagicCookie else { return nil }
        let end = stunHeaderSize + msgLen
        guard end <= data.count else { return nil }
        for idx in 0..<12 where data[8 + idx] != expectedTxId[idx] {
            return nil
        }

        var fallback: (host: String, port: Int)?
        var off = stunHeaderSize
        while off + 4 <= end {
            let attrType = (UInt16(data[off]) << 8) | UInt16(data[off + 1])
            let attrLen = Int((UInt16(data[off + 2]) << 8) | UInt16(data[off + 3]))
            let valStart = off + 4
            let valEnd = valStart + attrLen
            guard valEnd <= end else { break }

            if attrLen >= 8, data[valStart + 1] == 0x01 {
                if attrType == attrXorMappedAddress {
                    let xPort = (Int(data[valStart + 2]) << 8) | Int(data[valStart + 3])
                    let port = xPort ^ Int((stunMagicCookie >> 16) & 0xffff)
                    let b0 = data[valStart + 4] ^ 0x21
                    let b1 = data[valStart + 5] ^ 0x12
                    let b2 = data[valStart + 6] ^ 0xa4
                    let b3 = data[valStart + 7] ^ 0x42
                    if port >= 1 && port <= 65535 {
                        return ("\(b0).\(b1).\(b2).\(b3)", port)
                    }
                } else if attrType == attrMappedAddress {
                    let port = (Int(data[valStart + 2]) << 8) | Int(data[valStart + 3])
                    let b0 = data[valStart + 4]
                    let b1 = data[valStart + 5]
                    let b2 = data[valStart + 6]
                    let b3 = data[valStart + 7]
                    if port >= 1 && port <= 65535 {
                        fallback = ("\(b0).\(b1).\(b2).\(b3)", port)
                    }
                }
            }
            let padded = (attrLen + 3) & ~3
            off = valStart + padded
        }
        return fallback
    }

    public static func classifySymmetric(
        ip1: String,
        port1: Int,
        port2: Int,
        ip3: String?,
        port3: Int,
        hasThird: Bool
    ) -> (type: String, portStep: Int) {
        let d1 = port2 - port1
        if hasThird, let ip3, ip3 == ip1 {
            let d2 = port3 - port2
            let sameSign = (d1 > 0 && d2 > 0) || (d1 < 0 && d2 < 0)
            if sameSign && abs(d1) <= 16 && abs(d2) <= 16 {
                let chosen = abs(d1) <= abs(d2) ? d1 : d2
                return (NatProbeResult.typeSymmetricSequential, chosen)
            }
            if sameSign && abs(d1) <= 16 && abs(d2) <= 32 {
                return (NatProbeResult.typeSymmetricSequential, d1)
            }
            return (NatProbeResult.typeSymmetricRandom, 0)
        }
        if d1 != 0 && abs(d1) <= 16 {
            return (NatProbeResult.typeSymmetricSequential, d1)
        }
        return (NatProbeResult.typeSymmetricRandom, 0)
    }

    static func probeEndpoints(primary: StunEndpoint, secondary: StunEndpoint, timeoutMs: Int = 700) -> NatProbeResult {
        guard let pAddr = resolveUdp4(primary) else {
            return NatProbeResult()
        }
        let sAddr = resolveUdp4(secondary)
        let deadline = Date().timeIntervalSinceReferenceDate + Double(max(timeoutMs, 150)) / 1000.0

        let sock1 = Darwin.socket(AF_INET, SOCK_DGRAM, IPPROTO_UDP)
        guard sock1 >= 0 else { return NatProbeResult() }
        defer { Darwin.close(sock1) }

        guard let r1 = queryStun(socketFd: sock1, dst: pAddr, sliceMs: remainingSliceMs(deadline: deadline, maxSliceMs: 180)) else {
            return NatProbeResult()
        }

        var r2: (host: String, port: Int)?
        if let sAddr {
            r2 = queryStun(socketFd: sock1, dst: sAddr, sliceMs: remainingSliceMs(deadline: deadline, maxSliceMs: 180))
        }
        if r2 == nil {
            for cand in fallbackEndpoints {
                let leftMs = Int((deadline - Date().timeIntervalSinceReferenceDate) * 1000.0)
                if leftMs <= 60 { break }
                guard let candAddr = resolveUdp4(cand) else { continue }
                if candAddr.sin_addr.s_addr == pAddr.sin_addr.s_addr && candAddr.sin_port == pAddr.sin_port {
                    continue
                }
                let pHostOrder = UInt32(bigEndian: pAddr.sin_addr.s_addr)
                let candHostOrder = UInt32(bigEndian: candAddr.sin_addr.s_addr)
                if (pHostOrder >> 24) == 127 && (candHostOrder >> 24) != 127 {
                    continue
                }
                if let hit = queryStun(socketFd: sock1, dst: candAddr, sliceMs: remainingSliceMs(deadline: deadline, maxSliceMs: 220)) {
                    r2 = hit
                    break
                }
            }
        }
        guard let r2 else {
            return NatProbeResult(publicIp: r1.host, primaryPort: r1.port)
        }

        if r1.host == r2.host && r1.port == r2.port {
            return NatProbeResult(
                type: NatProbeResult.typeCone,
                portStep: 0,
                publicIp: r1.host,
                primaryPort: r1.port,
                secondaryPort: r2.port
            )
        }
        if r1.host != r2.host {
            return NatProbeResult(
                type: NatProbeResult.typeSymmetricRandom,
                portStep: 0,
                publicIp: r1.host,
                primaryPort: r1.port,
                secondaryPort: r2.port
            )
        }

        var r3: (host: String, port: Int)?
        let leftMs = Int((deadline - Date().timeIntervalSinceReferenceDate) * 1000.0)
        if leftMs >= 90 {
            let sock2 = Darwin.socket(AF_INET, SOCK_DGRAM, IPPROTO_UDP)
            if sock2 >= 0 {
                r3 = queryStun(socketFd: sock2, dst: pAddr, sliceMs: remainingSliceMs(deadline: deadline, maxSliceMs: 150))
                Darwin.close(sock2)
            }
        }
        let classified = classifySymmetric(
            ip1: r1.host,
            port1: r1.port,
            port2: r2.port,
            ip3: r3?.host,
            port3: r3?.port ?? 0,
            hasThird: r3 != nil
        )
        return NatProbeResult(
            type: classified.type,
            portStep: classified.portStep,
            publicIp: r1.host,
            primaryPort: r1.port,
            secondaryPort: r2.port
        )
    }

    private static func remainingSliceMs(deadline: TimeInterval, maxSliceMs: Int) -> Int {
        let left = Int((deadline - Date().timeIntervalSinceReferenceDate) * 1000.0)
        return max(0, min(left, maxSliceMs))
    }

    private static func queryStun(socketFd: Int32, dst: sockaddr_in, sliceMs: Int) -> (host: String, port: Int)? {
        guard sliceMs > 0 else { return nil }
        let (req, txId) = buildBindingRequest()
        var target = dst
        let sent: ssize_t = req.withUnsafeBytes { rawBuf in
            withUnsafePointer(to: &target) { ptr in
                ptr.withMemoryRebound(to: sockaddr.self, capacity: 1) { saPtr in
                    Darwin.sendto(socketFd, rawBuf.baseAddress, req.count, 0, saPtr, socklen_t(MemoryLayout<sockaddr_in>.size))
                }
            }
        }
        guard sent == req.count else { return nil }

        let deadline = Date().timeIntervalSinceReferenceDate + Double(sliceMs) / 1000.0
        var buf = [UInt8](repeating: 0, count: 512)
        while Date().timeIntervalSinceReferenceDate < deadline {
            let leftMs = max(1, Int((deadline - Date().timeIntervalSinceReferenceDate) * 1000.0))
            var tv = timeval(
                tv_sec: __darwin_time_t(leftMs / 1000),
                tv_usec: __darwin_suseconds_t((leftMs % 1000) * 1000)
            )
            _ = withUnsafePointer(to: &tv) { ptr in
                Darwin.setsockopt(socketFd, SOL_SOCKET, SO_RCVTIMEO, ptr, socklen_t(MemoryLayout<timeval>.size))
            }
            let received = buf.withUnsafeMutableBytes { rawBuf in
                Darwin.recvfrom(socketFd, rawBuf.baseAddress, rawBuf.count, 0, nil, nil)
            }
            if received <= 0 {
                break
            }
            if let parsed = parseBindingResponse(Array(buf.prefix(received)), expectedTxId: txId) {
                return parsed
            }
        }
        return nil
    }

    private static func resolveUdp4(_ ep: StunEndpoint) -> sockaddr_in? {
        var hints = addrinfo()
        hints.ai_family = AF_INET
        hints.ai_socktype = SOCK_DGRAM
        hints.ai_protocol = IPPROTO_UDP

        var resPtr: UnsafeMutablePointer<addrinfo>?
        let status = ep.host.withCString { hostCStr in
            String(ep.port).withCString { portCStr in
                Darwin.getaddrinfo(hostCStr, portCStr, &hints, &resPtr)
            }
        }
        guard status == 0, let first = resPtr else {
            return nil
        }
        defer { Darwin.freeaddrinfo(resPtr) }

        var cursor: UnsafeMutablePointer<addrinfo>? = first
        while let current = cursor {
            if current.pointee.ai_family == AF_INET,
               let addr = current.pointee.ai_addr,
               current.pointee.ai_addrlen >= socklen_t(MemoryLayout<sockaddr_in>.size) {
                var sin = sockaddr_in()
                memcpy(&sin, addr, MemoryLayout<sockaddr_in>.size)
                return sin
            }
            cursor = current.pointee.ai_next
        }
        return nil
    }

    private static func parseIceEndpoint(_ raw: String, fallbackPort: Int) -> StunEndpoint? {
        let hostPort = String(raw.prefix { $0 != "?" }).trimmingCharacters(in: .whitespacesAndNewlines)
        guard !hostPort.isEmpty else { return nil }
        if hostPort.hasPrefix("[") {
            guard let closeIdx = hostPort.firstIndex(of: "]"), closeIdx > hostPort.index(after: hostPort.startIndex) else {
                return nil
            }
            let host = String(hostPort[hostPort.index(after: hostPort.startIndex)..<closeIdx])
            let afterClose = hostPort.index(after: closeIdx)
            let rest = String(hostPort[afterClose...])
            let port: Int?
            if rest.hasPrefix(":") {
                port = Int(rest.dropFirst())
            } else {
                port = fallbackPort
            }
            guard let resolvedPort = port, (1...65535).contains(resolvedPort) else { return nil }
            return StunEndpoint(host: host, port: resolvedPort)
        }
        if let colonIdx = hostPort.firstIndex(of: ":") {
            let after = hostPort.index(after: colonIdx)
            if hostPort[after...].contains(":") {
                // Unbracketed IPv6 literal without port: skip for UDP4 STUN probing
                return nil
            }
            let host = String(hostPort[..<colonIdx]).trimmingCharacters(in: .whitespacesAndNewlines)
            guard !host.isEmpty, let port = Int(hostPort[after...]), (1...65535).contains(port) else {
                return nil
            }
            return StunEndpoint(host: host, port: port)
        }
        return StunEndpoint(host: hostPort, port: fallbackPort)
    }

    private static func deriveStunHost(_ host: String) -> String {
        if isIPv4OrIPv6Literal(host) {
            return host
        }
        let lower = host.lowercased()
        if lower.hasPrefix("turn.") {
            return "stun." + String(lower.dropFirst("turn.".count))
        }
        return host
    }

    private static func isIPv4OrIPv6Literal(_ host: String) -> Bool {
        var v4 = in_addr()
        if host.withCString({ inet_pton(AF_INET, $0, &v4) }) == 1 {
            return true
        }
        var v6 = in6_addr()
        if host.withCString({ inet_pton(AF_INET6, $0, &v6) }) == 1 {
            return true
        }
        return false
    }
}
