import Foundation

public struct SyntheticIceCandidate: Equatable, Sendable {
    public let sdpMid: String
    public let sdpMLineIndex: Int32
    public let candidateSdp: String

    public init(sdpMid: String, sdpMLineIndex: Int32, candidateSdp: String) {
        self.sdpMid = sdpMid
        self.sdpMLineIndex = sdpMLineIndex
        self.candidateSdp = candidateSdp
    }
}

public struct PeerPunchWave: Equatable, Sendable {
    public let delaySeconds: TimeInterval
    public let candidates: [SyntheticIceCandidate]

    public init(delaySeconds: TimeInterval, candidates: [SyntheticIceCandidate]) {
        self.delaySeconds = delaySeconds
        self.candidates = candidates
    }
}

public enum PeerNatPunchPlanner {
    public static let maxPunchPeerIps = 2

    public static func isSrflxCandidate(_ candidateSdp: String) -> Bool {
        let stripped = stripCandidateAttrPrefix(candidateSdp)
        let fields = stripped.split(whereSeparator: { $0.isWhitespace })
        return fields.count >= 8 &&
            fields[6].lowercased() == "typ" &&
            fields[7].lowercased() == "srflx"
    }

    public static func extractPublicIPv4FromSrflx(_ candidateSdp: String) -> String? {
        parsePublicUdpSrflx(candidateSdp)?.ip
    }

    public static func planSequentialSrflxCandidates(
        peerNatType: String?,
        peerNatPortStep: Int,
        candidateSdp: String,
        sdpMid: String? = nil,
        sdpMLineIndex: Int32 = 0
    ) -> [[SyntheticIceCandidate]] {
        let normalized = peerNatType?.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() ?? ""
        guard normalized == NatProbeResult.typeSymmetricSequential, peerNatPortStep != 0 else {
            return []
        }
        guard let parsed = parsePublicUdpSrflx(candidateSdp) else {
            return []
        }

        let mid = (sdpMid?.isEmpty == false) ? sdpMid! : "0"
        var seen: Set<Int> = [parsed.port]

        var wave1Ports = (1...10).map { parsed.port + $0 * peerNatPortStep }
        wave1Ports.append(parsed.port - 1)
        wave1Ports.append(parsed.port + 1)

        var wave2Ports = (11...18).map { parsed.port + $0 * peerNatPortStep }
        wave2Ports.append(contentsOf: [parsed.port - 2, parsed.port - 3, parsed.port + 2, parsed.port + 3])

        var waves: [[SyntheticIceCandidate]] = []
        let w1 = buildCandidateWave(ip: parsed.ip, mid: mid, sdpMLineIndex: sdpMLineIndex, targets: wave1Ports, limit: 12, seen: &seen)
        if !w1.isEmpty { waves.append(w1) }
        let w2 = buildCandidateWave(ip: parsed.ip, mid: mid, sdpMLineIndex: sdpMLineIndex, targets: wave2Ports, limit: 12, seen: &seen)
        if !w2.isEmpty { waves.append(w2) }
        return waves
    }

    public static func planPeerPunchWaves(
        localNatType: String?,
        peerNatType: String?,
        peerNatPortStep: Int,
        candidateSdp: String,
        sdpMid: String? = nil,
        sdpMLineIndex: Int32 = 0,
        targetIpIndex: Int = 0
    ) -> [PeerPunchWave] {
        var rng = SystemRandomNumberGenerator()
        return planPeerPunchWaves(
            localNatType: localNatType,
            peerNatType: peerNatType,
            peerNatPortStep: peerNatPortStep,
            candidateSdp: candidateSdp,
            sdpMid: sdpMid,
            sdpMLineIndex: sdpMLineIndex,
            targetIpIndex: targetIpIndex,
            using: &rng
        )
    }

    public static func planPeerPunchWaves<G: RandomNumberGenerator>(
        localNatType: String?,
        peerNatType: String?,
        peerNatPortStep: Int,
        candidateSdp: String,
        sdpMid: String? = nil,
        sdpMLineIndex: Int32 = 0,
        targetIpIndex: Int = 0,
        using generator: inout G
    ) -> [PeerPunchWave] {
        guard let parsed = parsePublicUdpSrflx(candidateSdp) else {
            return []
        }
        let localType = localNatType?.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() ?? ""
        let remoteType = peerNatType?.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() ?? ""
        let mid = (sdpMid?.isEmpty == false) ? sdpMid! : "0"
        let localIsSymmetric = localType == NatProbeResult.typeSymmetricRandom ||
            localType == NatProbeResult.typeSymmetricSequential
        let secondaryTarget = targetIpIndex >= 1

        if remoteType == NatProbeResult.typeCone {
            return []
        }

        if remoteType == NatProbeResult.typeSymmetricSequential, peerNatPortStep != 0 {
            var seen: Set<Int> = [parsed.port]
            var wave1Ports = (1...10).map { parsed.port + $0 * peerNatPortStep }
            wave1Ports.append(parsed.port - 1)
            wave1Ports.append(parsed.port + 1)

            var wave2Ports = (11...18).map { parsed.port + $0 * peerNatPortStep }
            wave2Ports.append(contentsOf: [parsed.port - 2, parsed.port - 3, parsed.port + 2, parsed.port + 3])

            var waves: [PeerPunchWave] = []
            let w1 = buildCandidateWave(ip: parsed.ip, mid: mid, sdpMLineIndex: sdpMLineIndex, targets: wave1Ports, limit: 12, seen: &seen)
            if !w1.isEmpty { waves.append(PeerPunchWave(delaySeconds: secondaryTarget ? 0.4 : 0.25, candidates: w1)) }
            let w2 = buildCandidateWave(ip: parsed.ip, mid: mid, sdpMLineIndex: sdpMLineIndex, targets: wave2Ports, limit: 12, seen: &seen)
            if !w2.isEmpty { waves.append(PeerPunchWave(delaySeconds: secondaryTarget ? 1.5 : 1.2, candidates: w2)) }
            if !localIsSymmetric {
                var wave3Ports = (19...34).map { parsed.port + $0 * peerNatPortStep }
                for d in 4...7 {
                    wave3Ports.append(parsed.port + d)
                    wave3Ports.append(parsed.port - d)
                }
                let w3 = buildCandidateWave(ip: parsed.ip, mid: mid, sdpMLineIndex: sdpMLineIndex, targets: wave3Ports, limit: secondaryTarget ? 16 : 24, seen: &seen)
                if !w3.isEmpty { waves.append(PeerPunchWave(delaySeconds: secondaryTarget ? 3.2 : 2.8, candidates: w3)) }
            }
            return waves
        }

        if localIsSymmetric {
            return []
        }

        var seen: Set<Int> = [parsed.port]
        if remoteType == NatProbeResult.typeSymmetricRandom {
            let waveSize = secondaryTarget ? 32 : 64
            let neighborSpan = secondaryTarget ? 4 : 8
            let delays: [TimeInterval] = secondaryTarget
                ? [0.4, 2.2, 4.2, 6.6, 9.4]
                : [0.2, 1.8, 3.8, 6.2, 9.0]
            var waves: [PeerPunchWave] = []
            for (idx, delay) in delays.enumerated() {
                var seedPorts: [Int] = []
                if idx == 0 {
                    for d in 1...neighborSpan {
                        seedPorts.append(parsed.port + d)
                        seedPorts.append(parsed.port - d)
                    }
                }
                let cands = buildRandomAugmentedWave(
                    ip: parsed.ip,
                    mid: mid,
                    sdpMLineIndex: sdpMLineIndex,
                    seedPorts: seedPorts,
                    limit: waveSize,
                    seen: &seen,
                    using: &generator
                )
                if !cands.isEmpty {
                    waves.append(PeerPunchWave(delaySeconds: delay, candidates: cands))
                }
            }
            return waves
        }

        let specRandomSize = secondaryTarget ? 32 : 64
        var w1Ports: [Int] = []
        for d in 1...16 { w1Ports.append(parsed.port + d) }
        for d in 1...8 { w1Ports.append(parsed.port - d) }
        var waves: [PeerPunchWave] = []
        let w1 = buildCandidateWave(ip: parsed.ip, mid: mid, sdpMLineIndex: sdpMLineIndex, targets: w1Ports, limit: secondaryTarget ? 16 : 24, seen: &seen)
        if !w1.isEmpty { waves.append(PeerPunchWave(delaySeconds: secondaryTarget ? 1.8 : 1.5, candidates: w1)) }
        let w2 = buildRandomAugmentedWave(ip: parsed.ip, mid: mid, sdpMLineIndex: sdpMLineIndex, seedPorts: [], limit: specRandomSize, seen: &seen, using: &generator)
        if !w2.isEmpty { waves.append(PeerPunchWave(delaySeconds: secondaryTarget ? 4.2 : 3.8, candidates: w2)) }
        let w3 = buildRandomAugmentedWave(ip: parsed.ip, mid: mid, sdpMLineIndex: sdpMLineIndex, seedPorts: [], limit: specRandomSize, seen: &seen, using: &generator)
        if !w3.isEmpty { waves.append(PeerPunchWave(delaySeconds: secondaryTarget ? 7.4 : 7.0, candidates: w3)) }
        return waves
    }

    private static func stripCandidateAttrPrefix(_ raw: String) -> String {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        if trimmed.hasPrefix("a=") {
            return String(trimmed.dropFirst(2))
        }
        return trimmed
    }

    private static func parsePublicUdpSrflx(_ candidateSdp: String) -> (ip: String, port: Int)? {
        let stripped = stripCandidateAttrPrefix(candidateSdp)
        let fields = stripped.split(whereSeparator: { $0.isWhitespace })
        guard fields.count >= 8,
              fields[2].lowercased() == "udp",
              fields[6].lowercased() == "typ",
              fields[7].lowercased() == "srflx" else {
            return nil
        }
        let ip = String(fields[4])
        guard isPublicUnicastIPv4(ip),
              let basePort = Int(fields[5]),
              (1024...65535).contains(basePort) else {
            return nil
        }
        return (ip, basePort)
    }

    private static func buildCandidateWave(
        ip: String,
        mid: String,
        sdpMLineIndex: Int32,
        targets: [Int],
        limit: Int,
        seen: inout Set<Int>
    ) -> [SyntheticIceCandidate] {
        var out: [SyntheticIceCandidate] = []
        out.reserveCapacity(limit)
        for port in targets {
            if out.count >= limit { break }
            if (1024...65535).contains(port), seen.insert(port).inserted {
                out.append(
                    SyntheticIceCandidate(
                        sdpMid: mid,
                        sdpMLineIndex: sdpMLineIndex,
                        candidateSdp: "candidate:punch\(port) 1 udp 1686052608 \(ip) \(port) typ srflx raddr 0.0.0.0 rport 0"
                    )
                )
            }
        }
        return out
    }

    private static func buildRandomAugmentedWave<G: RandomNumberGenerator>(
        ip: String,
        mid: String,
        sdpMLineIndex: Int32,
        seedPorts: [Int],
        limit: Int,
        seen: inout Set<Int>,
        using generator: inout G
    ) -> [SyntheticIceCandidate] {
        var out = buildCandidateWave(ip: ip, mid: mid, sdpMLineIndex: sdpMLineIndex, targets: seedPorts, limit: limit, seen: &seen)
        var attempts = (limit - out.count) * 4
        while out.count < limit && attempts > 0 {
            attempts -= 1
            let port = Int.random(in: 1024...65535, using: &generator)
            if seen.insert(port).inserted {
                out.append(
                    SyntheticIceCandidate(
                        sdpMid: mid,
                        sdpMLineIndex: sdpMLineIndex,
                        candidateSdp: "candidate:punch\(port) 1 udp 1686052608 \(ip) \(port) typ srflx raddr 0.0.0.0 rport 0"
                    )
                )
            }
        }
        return out
    }

    public static func remainingP2PPunchGraceMs(
        forceTurn: Bool,
        everConnected: Bool,
        remoteAnswerAtUptime: TimeInterval,
        nowUptime: TimeInterval,
        graceSeconds: TimeInterval = 18.0
    ) -> Int {
        if forceTurn || everConnected || remoteAnswerAtUptime <= 0 {
            return 0
        }
        let remainingSec = max(0.0, graceSeconds - (nowUptime - remoteAnswerAtUptime))
        return Int((remainingSec * 1000.0).rounded(.down))
    }

    public static func formatP2PDiagnosticSuffix(
        localNat: String?,
        peerNat: String?,
        localSrflx: Int,
        remoteSrflx: Int,
        multiIp: Bool = false
    ) -> String {
        let local = localNat?.trimmingCharacters(in: .whitespacesAndNewlines).nilIfEmpty ?? NatProbeResult.typeUnknown
        let remote = peerNat?.trimmingCharacters(in: .whitespacesAndNewlines).nilIfEmpty ?? NatProbeResult.typeUnknown
        let multi = multiIp ? ", multi-ip" : ""
        return " [NAT: local=\(local), remote=\(remote); srflx: local=\(localSrflx), remote=\(remoteSrflx)\(multi)]"
    }

    static func isPublicUnicastIPv4(_ host: String) -> Bool {
        let parts = host.trimmingCharacters(in: .whitespacesAndNewlines).split(separator: ".", omittingEmptySubsequences: false)
        guard parts.count == 4 else { return false }
        var octets: [Int] = []
        for p in parts {
            guard !p.isEmpty, p.allSatisfy({ $0 >= "0" && $0 <= "9" }), let v = Int(p), (0...255).contains(v) else {
                return false
            }
            octets.append(v)
        }
        let b0 = octets[0]
        let b1 = octets[1]
        if b0 == 0 || b0 == 10 || b0 == 127 || b0 >= 224 { return false }
        if b0 == 100 && (64...127).contains(b1) { return false }
        if b0 == 169 && b1 == 254 { return false }
        if b0 == 172 && (16...31).contains(b1) { return false }
        if b0 == 192 && b1 == 168 { return false }
        if b0 == 198 && (b1 == 18 || b1 == 19) { return false }
        return true
    }
}

private extension String {
    var nilIfEmpty: String? {
        isEmpty ? nil : self
    }
}
