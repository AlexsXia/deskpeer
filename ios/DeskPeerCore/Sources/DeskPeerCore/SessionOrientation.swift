import Foundation

/// Explicit orientation state for remote-control sessions.
/// Sessions enter in portrait by default and switch to landscape only when requested.
public enum SessionOrientation: String, CaseIterable, Equatable, Sendable {
    case portrait
    case landscape

    public static let `default`: SessionOrientation = .portrait

    public var isLandscape: Bool {
        self == .landscape
    }

    public func toggled() -> SessionOrientation {
        switch self {
        case .portrait:
            return .landscape
        case .landscape:
            return .portrait
        }
    }
}
