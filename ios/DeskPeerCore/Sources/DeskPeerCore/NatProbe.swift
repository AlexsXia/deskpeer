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
    public let secondaryPublicIp: String
    public let primaryPort: Int
    public let secondaryPort: Int

    public var isMultiIp: Bool {
        !publicIp.isEmpty && !secondaryPublicIp.isEmpty && publicIp != secondaryPublicIp
    }

    public init(
        type: String = NatProbeResult.typeUnknown,
        portStep: Int = 0,
        publicIp: String = "",
        secondaryPublicIp: String = "",
        primaryPort: Int = 0,
        secondaryPort: Int = 0
    ) {
        self.type = type
        self.portStep = portStep
        self.publicIp = publicIp
        self.secondaryPublicIp = secondaryPublicIp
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
    public static let defaultFallbackEndpoints: [StunEndpoint] = [
        StunEndpoint(host: "stun.chat.bilibili.com", port: defaultStunPort),
        StunEndpoint(host: "stun.cloudflare.com", port: defaultStunPort),
    ]

    private struct InflightProbe {
        let id: UInt64
        let key: String
        let gen: UInt64
        let task: Task<NatProbeResult, Never>
    }

    private let lock = NSLock()
    private let probeHandler: (@Sendable (StunEndpoint, StunEndpoint, Int) -> NatProbeResult)?
    private var gen: UInt64 = 0
    private var nextInflightId: UInt64 = 0
    private var inflight: InflightProbe?
    private var cachedKey: String?
    private var cachedAt: TimeInterval = 0
    private var cachedResult: NatProbeResult?
    private var lastGoodKey: String?
    private var lastGoodAt: TimeInterval = 0
    private var lastGoodResult: NatProbeResult?

    public init(probeHandler: (@Sendable (StunEndpoint, StunEndpoint, Int) -> NatProbeResult)? = nil) {
        self.probeHandler = probeHandler
    }

    public func invalidate() {
        lock.withLock {
            gen &+= 1
            inflight = nil
            cachedKey = nil
            cachedAt = 0
            cachedResult = nil
            lastGoodKey = nil
            lastGoodAt = 0
            lastGoodResult = nil
        }
    }

    public func clearCacheForTest() {
        invalidate()
    }

    public static func resolveStunPair(iceUrls: [String]) -> (primary: StunEndpoint, secondary: StunEndpoint)? {
        var stunCands: [StunEndpoint] = []
        var stunsCands: [StunEndpoint] = []
        var fallbackHost: String?

        for raw in iceUrls {
            let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
            let lower = trimmed.lowercased()
            if lower.hasPrefix("stun:") {
                if let ep = parseIceEndpoint(String(trimmed.dropFirst(5)), fallbackPort: defaultStunPort) {
                    stunCands.append(ep)
                }
            } else if lower.hasPrefix("stuns:") {
                if let ep = parseIceEndpoint(String(trimmed.dropFirst(6)), fallbackPort: defaultStunPort) {
                    let udpPort = ep.port == 5349 ? defaultStunPort : ep.port
                    stunsCands.append(StunEndpoint(host: ep.host, port: udpPort))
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

        let allCands = stunCands + stunsCands
        guard let first = allCands.first ?? fallbackHost.map({ StunEndpoint(host: $0, port: defaultStunPort) }) else {
            return nil
        }
        if let diffHost = allCands.dropFirst().first(where: { $0.host.lowercased() != first.host.lowercased() }) {
            return (first, diffHost)
        }
        guard first.port > 0, first.port < 65535 else {
            return nil
        }
        return (first, StunEndpoint(host: first.host, port: first.port + 1))
    }

    public func probeCached(iceUrls: [String], timeoutMs: Int = 2200, forceRefresh: Bool = false) async -> NatProbeResult {
        guard let pair = Self.resolveStunPair(iceUrls: iceUrls) else {
            return NatProbeResult()
        }
        let key = "\(pair.primary.host):\(pair.primary.port)->\(pair.secondary.host):\(pair.secondary.port)|\(Self.localIPFingerprint())"
        let now = Date().timeIntervalSinceReferenceDate
        var staleFallback: NatProbeResult?
        var existingTask: Task<NatProbeResult, Never>?
        var createdTask: Task<NatProbeResult, Never>?

        let immediateResult: NatProbeResult? = lock.withLock {
            let curGen = gen
            if !forceRefresh {
                if let good = lastGoodResult,
                   lastGoodKey == key,
                   good.type != NatProbeResult.typeUnknown,
                   now - lastGoodAt < Self.positiveTTL * 6 {
                    staleFallback = good
                }
                if let prev = cachedResult, cachedKey == key {
                    let ttl = prev.type == NatProbeResult.typeUnknown ? Self.negativeTTL : Self.positiveTTL
                    if now - cachedAt < ttl {
                        if prev.type != NatProbeResult.typeUnknown {
                            return prev
                        }
                        if let staleFallback {
                            return staleFallback
                        }
                        return prev
                    }
                }
                if let active = inflight, active.gen == curGen, active.key == key {
                    existingTask = active.task
                    return nil
                }
            }

            nextInflightId &+= 1
            let taskId = nextInflightId
            let handler = probeHandler
            let task = Task.detached(priority: .userInitiated) { [weak self] () -> NatProbeResult in
                let probed: NatProbeResult
                if let handler {
                    probed = handler(pair.primary, pair.secondary, timeoutMs)
                } else {
                    probed = Self.probeEndpoints(primary: pair.primary, secondary: pair.secondary, timeoutMs: timeoutMs)
                }
                if let self {
                    let updatedAt = Date().timeIntervalSinceReferenceDate
                    self.lock.withLock {
                        if self.inflight?.id == taskId {
                            self.inflight = nil
                        }
                        if self.gen == curGen {
                            self.cachedKey = key
                            self.cachedAt = updatedAt
                            self.cachedResult = probed
                            if probed.type != NatProbeResult.typeUnknown {
                                self.lastGoodKey = key
                                self.lastGoodAt = updatedAt
                                self.lastGoodResult = probed
                            }
                        }
                    }
                }
                return probed
            }
            inflight = InflightProbe(id: taskId, key: key, gen: curGen, task: task)
            createdTask = task
            return nil
        }

        if let immediateResult {
            return immediateResult
        }

        let taskToAwait = existingTask ?? createdTask!
        let result = await taskToAwait.value
        if result.type == NatProbeResult.typeUnknown, let staleFallback {
            return staleFallback
        }
        return result
    }

    private struct UdpAddress: @unchecked Sendable {
        var storage: sockaddr_storage
        var length: socklen_t
        var family: sa_family_t { storage.ss_family }

        var port: Int {
            var copy = storage
            if family == sa_family_t(AF_INET) {
                return withUnsafePointer(to: &copy) { ptr in
                    ptr.withMemoryRebound(to: sockaddr_in.self, capacity: 1) { sinPtr in
                        Int(UInt16(bigEndian: sinPtr.pointee.sin_port))
                    }
                }
            }
            if family == sa_family_t(AF_INET6) {
                return withUnsafePointer(to: &copy) { ptr in
                    ptr.withMemoryRebound(to: sockaddr_in6.self, capacity: 1) { sin6Ptr in
                        Int(UInt16(bigEndian: sin6Ptr.pointee.sin6_port))
                    }
                }
            }
            return 0
        }

        var isLoopback: Bool {
            var copy = storage
            if family == sa_family_t(AF_INET) {
                return withUnsafePointer(to: &copy) { ptr in
                    ptr.withMemoryRebound(to: sockaddr_in.self, capacity: 1) { sinPtr in
                        (UInt32(bigEndian: sinPtr.pointee.sin_addr.s_addr) >> 24) == 127
                    }
                }
            }
            if family == sa_family_t(AF_INET6) {
                return withUnsafePointer(to: &copy) { ptr in
                    ptr.withMemoryRebound(to: sockaddr_in6.self, capacity: 1) { sin6Ptr in
                        withUnsafeBytes(of: sin6Ptr.pointee.sin6_addr) { bytes in
                            bytes.prefix(15).allSatisfy { $0 == 0 } && bytes[15] == 1
                        }
                    }
                }
            }
            return false
        }

        func withUpdatedPort(_ port: Int) -> UdpAddress {
            var copy = self
            let netPort = UInt16(port).bigEndian
            if family == sa_family_t(AF_INET) {
                withUnsafeMutablePointer(to: &copy.storage) { ptr in
                    ptr.withMemoryRebound(to: sockaddr_in.self, capacity: 1) { sinPtr in
                        sinPtr.pointee.sin_port = netPort
                    }
                }
            } else if family == sa_family_t(AF_INET6) {
                withUnsafeMutablePointer(to: &copy.storage) { ptr in
                    ptr.withMemoryRebound(to: sockaddr_in6.self, capacity: 1) { sin6Ptr in
                        sin6Ptr.pointee.sin6_port = netPort
                    }
                }
            }
            return copy
        }

        func equals(_ other: UdpAddress) -> Bool {
            guard length == other.length, family == other.family else { return false }
            var a = storage
            var b = other.storage
            return memcmp(&a, &b, Int(length)) == 0
        }

        func ipEquals(_ other: UdpAddress) -> Bool {
            guard family == other.family else { return false }
            var a = storage
            var b = other.storage
            if family == sa_family_t(AF_INET) {
                return withUnsafePointer(to: &a) { aPtr in
                    withUnsafePointer(to: &b) { bPtr in
                        aPtr.withMemoryRebound(to: sockaddr_in.self, capacity: 1) { sa in
                            bPtr.withMemoryRebound(to: sockaddr_in.self, capacity: 1) { sb in
                                sa.pointee.sin_addr.s_addr == sb.pointee.sin_addr.s_addr
                            }
                        }
                    }
                }
            }
            if family == sa_family_t(AF_INET6) {
                return withUnsafePointer(to: &a) { aPtr in
                    withUnsafePointer(to: &b) { bPtr in
                        aPtr.withMemoryRebound(to: sockaddr_in6.self, capacity: 1) { sa in
                            bPtr.withMemoryRebound(to: sockaddr_in6.self, capacity: 1) { sb in
                                withUnsafeBytes(of: sa.pointee.sin6_addr) { aBytes in
                                    withUnsafeBytes(of: sb.pointee.sin6_addr) { bBytes in
                                        aBytes.elementsEqual(bBytes)
                                    }
                                }
                            }
                        }
                    }
                }
            }
            return false
        }
    }

    public static func localIPFingerprint() -> String {
        var ifaddrsPtr: UnsafeMutablePointer<ifaddrs>?
        guard Darwin.getifaddrs(&ifaddrsPtr) == 0, let first = ifaddrsPtr else { return "" }
        defer { Darwin.freeifaddrs(first) }
        var addrs: [String] = []
        var cursor: UnsafeMutablePointer<ifaddrs>? = first
        while let current = cursor {
            defer { cursor = current.pointee.ifa_next }
            let flags = Int32(current.pointee.ifa_flags)
            guard (flags & IFF_UP) != 0,
                  (flags & IFF_LOOPBACK) == 0,
                  let sa = current.pointee.ifa_addr,
                  sa.pointee.sa_family == UInt8(AF_INET) else {
                continue
            }
            var sin = sockaddr_in()
            memcpy(&sin, sa, MemoryLayout<sockaddr_in>.size)
            let addrHost = UInt32(bigEndian: sin.sin_addr.s_addr)
            let b0 = (addrHost >> 24) & 0xff
            let b1 = (addrHost >> 16) & 0xff
            if b0 == 0 || b0 == 127 || (b0 == 169 && b1 == 254) || (b0 == 198 && (b1 == 18 || b1 == 19)) {
                continue
            }
            addrs.append("\((addrHost >> 24) & 0xff).\((addrHost >> 16) & 0xff).\((addrHost >> 8) & 0xff).\(addrHost & 0xff)")
        }
        return addrs.sorted().joined(separator: ",")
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
            } else if attrLen >= 20, data[valStart + 1] == 0x02 {
                let cookieBytes: [UInt8] = [0x21, 0x12, 0xa4, 0x42]
                if attrType == attrXorMappedAddress {
                    let xPort = (Int(data[valStart + 2]) << 8) | Int(data[valStart + 3])
                    let port = xPort ^ Int((stunMagicCookie >> 16) & 0xffff)
                    var addrBytes = [UInt8](repeating: 0, count: 16)
                    for i in 0..<4 { addrBytes[i] = data[valStart + 4 + i] ^ cookieBytes[i] }
                    for i in 0..<12 { addrBytes[4 + i] = data[valStart + 8 + i] ^ expectedTxId[i] }
                    var in6 = in6_addr()
                    withUnsafeMutableBytes(of: &in6) { $0.copyBytes(from: addrBytes) }
                    var strBuf = [CChar](repeating: 0, count: Int(INET6_ADDRSTRLEN))
                    if port >= 1 && port <= 65535, Darwin.inet_ntop(AF_INET6, &in6, &strBuf, socklen_t(INET6_ADDRSTRLEN)) != nil {
                        return (String(cString: strBuf), port)
                    }
                } else if attrType == attrMappedAddress {
                    let port = (Int(data[valStart + 2]) << 8) | Int(data[valStart + 3])
                    let addrBytes = Array(data[(valStart + 4)..<(valStart + 20)])
                    var in6 = in6_addr()
                    withUnsafeMutableBytes(of: &in6) { $0.copyBytes(from: addrBytes) }
                    var strBuf = [CChar](repeating: 0, count: Int(INET6_ADDRSTRLEN))
                    if port >= 1 && port <= 65535, Darwin.inet_ntop(AF_INET6, &in6, &strBuf, socklen_t(INET6_ADDRSTRLEN)) != nil {
                        fallback = (String(cString: strBuf), port)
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

    public static func probeEndpoints(
        primary: StunEndpoint,
        secondary: StunEndpoint,
        timeoutMs: Int = 2200,
        fallbackEndpoints: [StunEndpoint] = NatProbe.defaultFallbackEndpoints,
        primaryFallbackPort: Int = 3478
    ) -> NatProbeResult {
        let deadline = Date().timeIntervalSinceReferenceDate + Double(max(timeoutMs, 150)) / 1000.0
        guard var pAddr = resolveUdp(primary, deadline: deadline) else {
            return NatProbeResult()
        }
        let sAddr: UdpAddress?
        if secondary.host.lowercased() == primary.host.lowercased() {
            sAddr = pAddr.withUpdatedPort(secondary.port)
        } else {
            sAddr = resolveUdp(secondary, preferredFamily: pAddr.family, deadline: deadline)
        }
        var sameHostAlt: UdpAddress?
        let initialPrimaryPort = pAddr.port
        if (sAddr == nil || !(sAddr!.ipEquals(pAddr))) && initialPrimaryPort > 0 && initialPrimaryPort < 65535 {
            sameHostAlt = pAddr.withUpdatedPort(initialPrimaryPort + 1)
        }

        let sock1 = Darwin.socket(Int32(pAddr.family), SOCK_DGRAM, IPPROTO_UDP)
        guard sock1 >= 0 else { return NatProbeResult() }
        defer { Darwin.close(sock1) }

        var r1 = queryStun(socketFd: sock1, dst: pAddr, sliceMs: remainingSliceMs(deadline: deadline, maxSliceMs: 650))
        if r1 == nil && pAddr.port == primaryFallbackPort && pAddr.port < 65535 {
            let altPrimary = pAddr.withUpdatedPort(pAddr.port + 1)
            if let altHit = queryStun(socketFd: sock1, dst: altPrimary, sliceMs: remainingSliceMs(deadline: deadline, maxSliceMs: 420)) {
                r1 = altHit
                pAddr = altPrimary
                if let alt = sameHostAlt, alt.equals(altPrimary) {
                    sameHostAlt = nil
                }
            }
        }
        guard let r1 else {
            return NatProbeResult()
        }

        var r2: (host: String, port: Int)?
        if let sAddr, !sAddr.equals(pAddr) {
            r2 = queryStun(socketFd: sock1, dst: sAddr, sliceMs: remainingSliceMs(deadline: deadline, maxSliceMs: 420))
        }
        var usedFallback = false
        func queryFallback() -> (host: String, port: Int)? {
            var mismatch: (host: String, port: Int)?
            for endpoint in fallbackEndpoints {
                let leftMs = Int((deadline - Date().timeIntervalSinceReferenceDate) * 1000.0)
                if leftMs <= 60 { break }
                if pAddr.isLoopback && !isLoopbackHost(endpoint.host) {
                    continue
                }
                guard let candAddr = resolveUdp(endpoint, preferredFamily: pAddr.family, deadline: deadline) else { continue }
                if candAddr.family != pAddr.family || candAddr.equals(pAddr) {
                    continue
                }
                if pAddr.isLoopback && !candAddr.isLoopback {
                    continue
                }
                if let sAddr, candAddr.equals(sAddr) {
                    continue
                }
                if let hit = queryStun(socketFd: sock1, dst: candAddr, sliceMs: remainingSliceMs(deadline: deadline, maxSliceMs: 400)) {
                    if hit.host == r1.host {
                        return hit
                    }
                    if mismatch == nil {
                        mismatch = hit
                    }
                }
            }
            return mismatch
        }
        if r2 == nil {
            usedFallback = true
            r2 = queryFallback()
        }
        if r2 == nil, let alt = sameHostAlt {
            if let altHit = queryStun(socketFd: sock1, dst: alt, sliceMs: remainingSliceMs(deadline: deadline, maxSliceMs: 400)),
               altHit.host == r1.host && altHit.port != r1.port {
                r2 = altHit
            }
        }
        if let currentR2 = r2, currentR2.host != r1.host, let sAddr, !sAddr.ipEquals(pAddr), !usedFallback {
            if let cand = queryFallback(), cand.host == r1.host {
                r2 = cand
            }
        }
        if let currentR2 = r2, currentR2.host != r1.host, let alt = sameHostAlt {
            if let altHit = queryStun(socketFd: sock1, dst: alt, sliceMs: remainingSliceMs(deadline: deadline, maxSliceMs: 400)),
               altHit.host == r1.host && altHit.port != r1.port {
                r2 = altHit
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
                secondaryPublicIp: r2.host,
                primaryPort: r1.port,
                secondaryPort: r2.port
            )
        }
        if r1.host != r2.host {
            return NatProbeResult(
                type: NatProbeResult.typeSymmetricRandom,
                portStep: 0,
                publicIp: r1.host,
                secondaryPublicIp: r2.host,
                primaryPort: r1.port,
                secondaryPort: r2.port
            )
        }

        var r3: (host: String, port: Int)?
        let leftMs = Int((deadline - Date().timeIntervalSinceReferenceDate) * 1000.0)
        if leftMs >= 150 {
            let sock2 = Darwin.socket(Int32(pAddr.family), SOCK_DGRAM, IPPROTO_UDP)
            if sock2 >= 0 {
                r3 = queryStun(socketFd: sock2, dst: pAddr, sliceMs: remainingSliceMs(deadline: deadline, maxSliceMs: 800))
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
            secondaryPublicIp: r2.host,
            primaryPort: r1.port,
            secondaryPort: r2.port
        )
    }

    private static func remainingSliceMs(deadline: TimeInterval, maxSliceMs: Int) -> Int {
        let left = Int((deadline - Date().timeIntervalSinceReferenceDate) * 1000.0)
        return max(0, min(left, maxSliceMs))
    }

    private static func isLoopbackHost(_ host: String) -> Bool {
        let trimmed = host.trimmingCharacters(in: CharacterSet(charactersIn: "[] \t\r\n"))
        if trimmed.lowercased() == "localhost" || trimmed == "::1" {
            return true
        }
        return trimmed.hasPrefix("127.")
    }

    private static func queryStun(socketFd: Int32, dst: UdpAddress, sliceMs: Int) -> (host: String, port: Int)? {
        guard sliceMs > 0 else { return nil }
        let (req, txId) = buildBindingRequest()
        let totalDeadline = Date().timeIntervalSinceReferenceDate + Double(sliceMs) / 1000.0
        let firstAttemptSec = Double(min(420, max(150, sliceMs / 2))) / 1000.0
        var buf = [UInt8](repeating: 0, count: 512)
        for attempt in 0...1 {
            let now = Date().timeIntervalSinceReferenceDate
            if now >= totalDeadline { break }
            let attemptDeadline = (attempt == 0 && sliceMs > 180) ? min(totalDeadline, now + firstAttemptSec) : totalDeadline
            var target = dst.storage
            let sent: ssize_t = req.withUnsafeBytes { rawBuf in
                withUnsafePointer(to: &target) { ptr in
                    ptr.withMemoryRebound(to: sockaddr.self, capacity: 1) { saPtr in
                        Darwin.sendto(socketFd, rawBuf.baseAddress, req.count, 0, saPtr, dst.length)
                    }
                }
            }
            guard sent == req.count else { return nil }

            while Date().timeIntervalSinceReferenceDate < attemptDeadline {
                let leftMs = max(1, Int((attemptDeadline - Date().timeIntervalSinceReferenceDate) * 1000.0))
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
        }
        return nil
    }

    private final class ResolveBox: @unchecked Sendable {
        private let lock = NSLock()
        private var value: UdpAddress?

        func set(_ addr: UdpAddress?) {
            lock.withLock { value = addr }
        }

        func get() -> UdpAddress? {
            lock.withLock { value }
        }
    }

    private static func resolveUdpLiteral(_ ep: StunEndpoint, preferredFamily: sa_family_t?) -> UdpAddress? {
        guard (1...65535).contains(ep.port) else { return nil }
        let host = ep.host.trimmingCharacters(in: CharacterSet(charactersIn: "[] \t\r\n"))
        var v4 = in_addr()
        if host.withCString({ Darwin.inet_pton(AF_INET, $0, &v4) }) == 1 {
            if let preferredFamily, preferredFamily != sa_family_t(AF_INET) {
                return nil
            }
            var sin = sockaddr_in()
            sin.sin_len = UInt8(MemoryLayout<sockaddr_in>.size)
            sin.sin_family = sa_family_t(AF_INET)
            sin.sin_port = UInt16(ep.port).bigEndian
            sin.sin_addr = v4
            var storage = sockaddr_storage()
            memcpy(&storage, &sin, MemoryLayout<sockaddr_in>.size)
            return UdpAddress(storage: storage, length: socklen_t(MemoryLayout<sockaddr_in>.size))
        }
        var v6 = in6_addr()
        if host.withCString({ Darwin.inet_pton(AF_INET6, $0, &v6) }) == 1 {
            if let preferredFamily, preferredFamily != sa_family_t(AF_INET6) {
                return nil
            }
            var sin6 = sockaddr_in6()
            sin6.sin6_len = UInt8(MemoryLayout<sockaddr_in6>.size)
            sin6.sin6_family = sa_family_t(AF_INET6)
            sin6.sin6_port = UInt16(ep.port).bigEndian
            sin6.sin6_addr = v6
            var storage = sockaddr_storage()
            memcpy(&storage, &sin6, MemoryLayout<sockaddr_in6>.size)
            return UdpAddress(storage: storage, length: socklen_t(MemoryLayout<sockaddr_in6>.size))
        }
        return nil
    }

    private static func resolveUdp(_ ep: StunEndpoint, preferredFamily: sa_family_t? = nil, deadline: TimeInterval) -> UdpAddress? {
        if let literal = resolveUdpLiteral(ep, preferredFamily: preferredFamily) {
            return literal
        }
        let leftMs = remainingSliceMs(deadline: deadline, maxSliceMs: 600)
        guard leftMs > 0 else { return nil }
        let semaphore = DispatchSemaphore(value: 0)
        let box = ResolveBox()
        DispatchQueue.global(qos: .userInitiated).async {
            box.set(resolveUdpBlocking(ep, preferredFamily: preferredFamily))
            semaphore.signal()
        }
        if semaphore.wait(timeout: .now() + .milliseconds(leftMs)) == .timedOut {
            return nil
        }
        return box.get()
    }

    private static func resolveUdpBlocking(_ ep: StunEndpoint, preferredFamily: sa_family_t? = nil) -> UdpAddress? {
        var hints = addrinfo()
        hints.ai_family = AF_UNSPEC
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

        var firstV4: UdpAddress?
        var firstV6: UdpAddress?
        var cursor: UnsafeMutablePointer<addrinfo>? = first
        while let current = cursor {
            if let addr = current.pointee.ai_addr {
                let len = current.pointee.ai_addrlen
                if current.pointee.ai_family == AF_INET && len >= socklen_t(MemoryLayout<sockaddr_in>.size) && firstV4 == nil {
                    var storage = sockaddr_storage()
                    memcpy(&storage, addr, MemoryLayout<sockaddr_in>.size)
                    firstV4 = UdpAddress(storage: storage, length: socklen_t(MemoryLayout<sockaddr_in>.size))
                } else if current.pointee.ai_family == AF_INET6 && len >= socklen_t(MemoryLayout<sockaddr_in6>.size) && firstV6 == nil {
                    var storage = sockaddr_storage()
                    memcpy(&storage, addr, MemoryLayout<sockaddr_in6>.size)
                    firstV6 = UdpAddress(storage: storage, length: socklen_t(MemoryLayout<sockaddr_in6>.size))
                }
            }
            cursor = current.pointee.ai_next
        }
        if let preferredFamily {
            if preferredFamily == sa_family_t(AF_INET6), let firstV6 { return firstV6 }
            if preferredFamily == sa_family_t(AF_INET), let firstV4 { return firstV4 }
        }
        return firstV4 ?? firstV6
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
        if lower.hasPrefix("stun.") {
            return host
        }
        let stripped = lower.hasPrefix("turn.") ? String(host.dropFirst("turn.".count)) : host
        return "stun.\(stripped)"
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

    public static func repairFakeIceCredentials(_ creds: IceCredentials) -> IceCredentials {
        return repairFakeIceCredentials(creds, lookup: resolveIPv4Strings)
    }

    public static func repairFakeIceCredentials(_ creds: IceCredentials, lookup: (String) -> [String]) -> IceCredentials {
        let nodeUrls = creds.turnNodes?.flatMap(\.urls) ?? []
        let replacements = fakeIceHostReplacements(urls: creds.urls + nodeUrls, lookup: lookup)
        guard !replacements.isEmpty else { return creds }
        let repairedUrls = creds.urls.map { rewritePlainIceUrl($0, replacements: replacements) }
        let repairedNodes: [TurnNodeInfo]? = creds.turnNodes?.map { node in
            let normHost = TurnNodeSelector.normalizeHost(node.host)
            let newHost = replacements[node.host] ?? replacements[normHost] ?? node.host
            let newUrls = node.urls.map { rewritePlainIceUrl($0, replacements: replacements) }
            return TurnNodeInfo(
                host: newHost,
                label: node.label,
                urls: newUrls,
                maxKbps: node.maxKbps,
                username: node.username,
                credential: node.credential,
                custom: node.custom
            )
        }
        return IceCredentials(
            urls: repairedUrls,
            username: creds.username,
            credential: creds.credential,
            expiresAt: creds.expiresAt,
            turnNodes: repairedNodes
        )
    }

    public static func repairFakeIceUrls(_ urls: [String]) -> [String] {
        return repairFakeIceUrls(urls, lookup: resolveIPv4Strings)
    }

    public static func repairFakeIceUrls(_ urls: [String], lookup: (String) -> [String]) -> [String] {
        let replacements = fakeIceHostReplacements(urls: urls, lookup: lookup)
        guard !replacements.isEmpty else { return urls }
        return urls.map { rewritePlainIceUrl($0, replacements: replacements) }
    }

    private static func fakeIceHostReplacements(urls: [String], lookup: (String) -> [String]) -> [String: String] {
        var replacements: [String: String] = [:]
        var checked: Set<String> = []
        for raw in urls {
            guard let parsed = parsePlainIceUrl(raw) else { continue }
            let host = parsed.host
            if parseIPv4Int(host) != nil || host.contains(":") || !checked.insert(host).inserted {
                continue
            }
            let addresses = lookup(host)
            if !addresses.contains(where: isFakeIPv4) {
                continue
            }
            if let real = resolveSiblingRealIPv4(host: host, lookup: lookup) {
                replacements[host] = real
                replacements[host.lowercased()] = real
            }
        }
        return replacements
    }

    private static func rewritePlainIceUrl(_ raw: String, replacements: [String: String]) -> String {
        guard let parsed = parsePlainIceUrl(raw),
              let replacement = replacements[parsed.host] ?? replacements[parsed.host.lowercased()] else {
            return raw
        }
        return "\(parsed.scheme)\(replacement):\(parsed.port)\(parsed.query)"
    }

    private struct PlainIceUrl {
        let scheme: String
        let host: String
        let port: String
        let query: String
    }

    private static func parsePlainIceUrl(_ raw: String) -> PlainIceUrl? {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        let lower = trimmed.lowercased()
        let scheme: String
        let rest: String
        if lower.hasPrefix("turn:") && !lower.hasPrefix("turns:") {
            scheme = "turn:"
            rest = String(trimmed.dropFirst(5))
        } else if lower.hasPrefix("stun:") && !lower.hasPrefix("stuns:") {
            scheme = "stun:"
            rest = String(trimmed.dropFirst(5))
        } else {
            return nil
        }
        let hostPort: String
        let query: String
        if let qIdx = rest.firstIndex(of: "?") {
            hostPort = String(rest[..<qIdx]).trimmingCharacters(in: .whitespacesAndNewlines)
            query = String(rest[qIdx...])
        } else {
            hostPort = rest.trimmingCharacters(in: .whitespacesAndNewlines)
            query = ""
        }
        guard !hostPort.isEmpty, !hostPort.hasPrefix("[") else { return nil }
        let host: String
        let port: String
        if let colonIdx = hostPort.firstIndex(of: ":") {
            let after = hostPort.index(after: colonIdx)
            if hostPort[after...].contains(":") { return nil }
            host = String(hostPort[..<colonIdx]).trimmingCharacters(in: .whitespacesAndNewlines)
            port = String(hostPort[after...]).trimmingCharacters(in: .whitespacesAndNewlines)
        } else {
            if hostPort.contains("/") { return nil }
            host = hostPort
            port = String(defaultStunPort)
        }
        guard !host.isEmpty, !port.isEmpty else { return nil }
        return PlainIceUrl(scheme: scheme, host: host, port: port, query: query)
    }

    private static func resolveSiblingRealIPv4(host: String, lookup: (String) -> [String]) -> String? {
        var domain = host.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        for prefix in ["turn.", "stun.", "signal."] where domain.hasPrefix(prefix) {
            domain = String(domain.dropFirst(prefix.count))
            break
        }
        guard !domain.isEmpty else { return nil }
        for sibling in ["stun.\(domain)", "turn.\(domain)"] where sibling.lowercased() != host.lowercased() {
            let cands = lookup(sibling)
            if let real = cands.first(where: { parseIPv4Int($0) != nil && !isFakeIPv4($0) && !isCloudflareProxyIPv4($0) }) {
                return real
            }
        }
        return nil
    }

    private static func resolveIPv4Strings(_ host: String) -> [String] {
        var hints = addrinfo()
        hints.ai_family = AF_INET
        hints.ai_socktype = SOCK_DGRAM
        var resPtr: UnsafeMutablePointer<addrinfo>?
        guard host.withCString({ Darwin.getaddrinfo($0, nil, &hints, &resPtr) }) == 0, let first = resPtr else {
            return []
        }
        defer { Darwin.freeaddrinfo(first) }
        var out: [String] = []
        var cursor: UnsafeMutablePointer<addrinfo>? = first
        while let current = cursor {
            if let addr = current.pointee.ai_addr,
               current.pointee.ai_family == AF_INET,
               current.pointee.ai_addrlen >= socklen_t(MemoryLayout<sockaddr_in>.size) {
                var sin = sockaddr_in()
                memcpy(&sin, addr, MemoryLayout<sockaddr_in>.size)
                var buf = [CChar](repeating: 0, count: Int(INET_ADDRSTRLEN))
                if Darwin.inet_ntop(AF_INET, &sin.sin_addr, &buf, socklen_t(INET_ADDRSTRLEN)) != nil {
                    out.append(String(cString: buf))
                }
            }
            cursor = current.pointee.ai_next
        }
        return out
    }

    private static func isFakeIPv4(_ ip: String) -> Bool {
        guard let v = parseIPv4Int(ip) else { return false }
        let b0 = (v >> 24) & 0xff
        let b1 = (v >> 16) & 0xff
        return b0 == 198 && (b1 == 18 || b1 == 19)
    }

    private static func isCloudflareProxyIPv4(_ ip: String) -> Bool {
        guard let v = parseIPv4Int(ip) else { return false }
        for (net, mask) in cloudflareIPv4Cidrs {
            if (v & mask) == net { return true }
        }
        return false
    }

    private static func parseIPv4Int(_ ip: String) -> UInt32? {
        let parts = ip.trimmingCharacters(in: .whitespacesAndNewlines).split(separator: ".", omittingEmptySubsequences: false)
        guard parts.count == 4 else { return nil }
        var acc: UInt32 = 0
        for part in parts {
            guard !part.isEmpty, part.allSatisfy({ $0 >= "0" && $0 <= "9" }), let octet = UInt32(part), octet <= 255 else {
                return nil
            }
            acc = (acc << 8) | octet
        }
        return acc
    }

    private static func cidr(_ a: UInt32, _ b: UInt32, _ c: UInt32, _ d: UInt32, _ prefixLen: Int) -> (UInt32, UInt32) {
        let net = (a << 24) | (b << 16) | (c << 8) | d
        let mask: UInt32 = prefixLen == 0 ? 0 : (UInt32.max << UInt32(32 - prefixLen))
        return (net & mask, mask)
    }

    private static let cloudflareIPv4Cidrs: [(UInt32, UInt32)] = [
        cidr(104, 16, 0, 0, 12),
        cidr(172, 64, 0, 0, 13),
        cidr(162, 158, 0, 0, 15),
        cidr(108, 162, 192, 0, 18),
        cidr(188, 114, 96, 0, 20),
        cidr(190, 93, 240, 0, 20),
        cidr(197, 234, 240, 0, 22),
        cidr(198, 41, 128, 0, 17),
        cidr(141, 101, 64, 0, 18),
        cidr(173, 245, 48, 0, 20),
        cidr(103, 21, 244, 0, 22),
        cidr(103, 22, 200, 0, 22),
        cidr(103, 31, 4, 0, 22),
        cidr(131, 0, 72, 0, 22),
    ]
}
