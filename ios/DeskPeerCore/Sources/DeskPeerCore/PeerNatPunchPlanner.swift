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

public enum PeerNatPunchPlanner {
    public static func isSrflxCandidate(_ candidateSdp: String) -> Bool {
        let fields = candidateSdp.trimmingCharacters(in: .whitespacesAndNewlines).split(whereSeparator: { $0.isWhitespace })
        return fields.count >= 8 &&
            fields[6].lowercased() == "typ" &&
            fields[7].lowercased() == "srflx"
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
        let fields = candidateSdp.trimmingCharacters(in: .whitespacesAndNewlines).split(whereSeparator: { $0.isWhitespace })
        guard fields.count >= 8,
              fields[2].lowercased() == "udp",
              fields[6].lowercased() == "typ",
              fields[7].lowercased() == "srflx" else {
            return []
        }
        let ip = String(fields[4])
        guard isPublicUnicastIPv4(ip),
              let basePort = Int(fields[5]),
              (1024...65535).contains(basePort) else {
            return []
        }

        let mid = (sdpMid?.isEmpty == false) ? sdpMid! : "0"
        var seen: Set<Int> = [basePort]

        func buildWave(_ targets: [Int]) -> [SyntheticIceCandidate] {
            var out: [SyntheticIceCandidate] = []
            for port in targets {
                if out.count >= 12 { break }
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

        var wave1Ports = (1...10).map { basePort + $0 * peerNatPortStep }
        wave1Ports.append(basePort - 1)
        wave1Ports.append(basePort + 1)

        var wave2Ports = (11...18).map { basePort + $0 * peerNatPortStep }
        wave2Ports.append(contentsOf: [basePort - 2, basePort - 3, basePort + 2, basePort + 3])

        var waves: [[SyntheticIceCandidate]] = []
        let w1 = buildWave(wave1Ports)
        if !w1.isEmpty { waves.append(w1) }
        let w2 = buildWave(wave2Ports)
        if !w2.isEmpty { waves.append(w2) }
        return waves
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
