import DeskPeerCore
import Foundation
import Network

/// Observes system network path transitions (Wi-Fi <-> cellular, VPN toggle, link loss)
/// and invalidates cached NAT probe results so subsequent P2P negotiations re-probe.
final class NetworkPathObserver: @unchecked Sendable {
    private let monitor = NWPathMonitor()
    private let queue = DispatchQueue(label: "top.syngnat.deskpeer.network-path-observer")
    private var lastSignature: String?

    func start(onPathChanged: (@Sendable () -> Void)? = nil) {
        monitor.pathUpdateHandler = { [weak self] path in
            guard let self else { return }
            let signature = Self.pathSignature(path)
            if let prev = self.lastSignature {
                if prev != signature {
                    self.lastSignature = signature
                    NatProbe.shared.invalidate()
                    onPathChanged?()
                }
            } else {
                self.lastSignature = signature
            }
        }
        monitor.start(queue: queue)
    }

    func stop() {
        monitor.cancel()
    }

    private static func pathSignature(_ path: NWPath) -> String {
        let ifaces = path.availableInterfaces
            .map { "\($0.name):\($0.type)" }
            .sorted()
            .joined(separator: ",")
        return "\(path.status)|exp=\(path.isExpensive)|con=\(path.isConstrained)|\(ifaces)"
    }
}
