import Foundation

/// Orientation state for remote-control sessions.
/// Sessions default to `.auto` (following the device orientation sensor between
/// portrait and landscape), and users can manually rotate or lock anytime.
public enum SessionOrientation: String, CaseIterable, Equatable, Sendable {
    case auto
    case portrait
    case landscape
    /// Auto rotation suspended by the user's lock button; the device keeps the
    /// orientation it had when locking instead of following the sensor.
    case locked

    public static let `default`: SessionOrientation = .auto

    public var isAuto: Bool {
        self == .auto
    }

    public var isLocked: Bool {
        self == .locked
    }

    public var isLandscape: Bool {
        self == .landscape
    }

    public func isEffectivelyLandscape(viewportIsLandscape: Bool) -> Bool {
        switch self {
        case .auto, .locked:
            return viewportIsLandscape
        case .portrait:
            return false
        case .landscape:
            return true
        }
    }

    public func toggled(currentlyLandscape: Bool? = nil) -> SessionOrientation {
        switch self {
        case .auto:
            return (currentlyLandscape ?? false) ? .portrait : .landscape
        case .portrait:
            return .landscape
        case .landscape:
            return .portrait
        case .locked:
            return (currentlyLandscape ?? false) ? .portrait : .landscape
        }
    }

    /// The lock button: locks sensor rotation, or releases it back to `.auto`.
    public func withRotationLock(_ locked: Bool) -> SessionOrientation {
        locked ? .locked : .auto
    }

    public func withAutoRotate(_ enabled: Bool, currentlyLandscape: Bool) -> SessionOrientation {
        if enabled {
            return .auto
        }
        return currentlyLandscape ? .landscape : .portrait
    }
}
