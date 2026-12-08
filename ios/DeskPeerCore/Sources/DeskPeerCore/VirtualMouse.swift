import Foundation

public enum PointerControlMode: String, CaseIterable, Equatable, Sendable {
    case directTouch
    case virtualMouse

    public static let `default`: PointerControlMode = .directTouch

    public var isVirtualMouse: Bool {
        self == .virtualMouse
    }

    public func toggled() -> PointerControlMode {
        switch self {
        case .directTouch:
            return .virtualMouse
        case .virtualMouse:
            return .directTouch
        }
    }
}

public struct VirtualMousePadOffset: Equatable, Sendable {
    public let x: Double
    public let y: Double

    public init(x: Double, y: Double) {
        self.x = x
        self.y = y
    }
}

public struct CursorScreenPoint: Equatable, Sendable {
    public let x: Double
    public let y: Double

    public init(x: Double, y: Double) {
        self.x = x
        self.y = y
    }
}

public struct NormalizedPointerDelta: Equatable, Sendable {
    public let dx: Double
    public let dy: Double

    public init(dx: Double, dy: Double) {
        self.dx = dx
        self.dy = dy
    }
}

/// Pure geometry helpers for virtual mouse cursor projection and draggable
/// virtual mouse button pad clamping across portrait and landscape viewports.
public enum VirtualMouseMath {
    public static func clampPadOffset(
        x: Double,
        y: Double,
        containerWidth: Double,
        containerHeight: Double,
        padWidth: Double,
        padHeight: Double,
        margin: Double
    ) -> VirtualMousePadOffset {
        let minX = margin
        let maxX = max(minX, containerWidth - margin - padWidth)
        let minY = margin
        let maxY = max(minY, containerHeight - margin - padHeight)
        return VirtualMousePadOffset(
            x: min(max(x, minX), maxX),
            y: min(max(y, minY), maxY)
        )
    }

    public static func defaultPadOffset(
        containerWidth: Double,
        containerHeight: Double,
        padWidth: Double,
        padHeight: Double,
        margin: Double,
        bottomClearance: Double = 0
    ) -> VirtualMousePadOffset {
        let desiredX = margin
        let desiredY = containerHeight - margin - bottomClearance - padHeight
        return clampPadOffset(
            x: desiredX,
            y: desiredY,
            containerWidth: containerWidth,
            containerHeight: containerHeight,
            padWidth: padWidth,
            padHeight: padHeight,
            margin: margin
        )
    }

    public static func cursorScreenPosition(
        normalizedX: Double,
        normalizedY: Double,
        viewWidth: Double,
        viewHeight: Double,
        remoteWidth: Int,
        remoteHeight: Int,
        zoomScale: Double,
        panX: Double,
        panY: Double
    ) -> CursorScreenPoint? {
        guard viewWidth > 0, viewHeight > 0 else { return nil }
        let rect = RemoteViewport.fitRect(
            viewWidth: viewWidth,
            viewHeight: viewHeight,
            remoteWidth: remoteWidth,
            remoteHeight: remoteHeight
        )
        guard rect.width > 0, rect.height > 0 else { return nil }
        let nx = min(max(normalizedX, 0), 1)
        let ny = min(max(normalizedY, 0), 1)
        let scale = max(1.0, zoomScale)
        let unzoomedX = rect.left + nx * rect.width
        let unzoomedY = rect.top + ny * rect.height
        let cx = viewWidth / 2.0
        let cy = viewHeight / 2.0
        return CursorScreenPoint(
            x: cx + panX + (unzoomedX - cx) * scale,
            y: cy + panY + (unzoomedY - cy) * scale
        )
    }

    public static func padTrackpadNormalizedDelta(
        dx: Double,
        dy: Double,
        padWidth: Double,
        padHeight: Double,
        sensitivity: Double = 1.0
    ) -> NormalizedPointerDelta {
        guard padWidth > 0, padHeight > 0 else {
            return NormalizedPointerDelta(dx: 0, dy: 0)
        }
        let sens = min(max(sensitivity, 0.4), 3.0)
        return NormalizedPointerDelta(
            dx: (dx / (padWidth * 1.15)) * sens,
            dy: (dy / (padHeight * 1.35)) * sens
        )
    }
}

/// Deduplicates pointer move events that quantize to the same remote desktop pixel
/// (`round(x * remoteW)`, `round(y * remoteH)`) so stationary touch jitter does not
/// flood the pointer DataChannel.
public struct PointerMoveDeduplicator: Equatable, Sendable {
    private var hasLast = false
    private var lastPx = 0
    private var lastPy = 0
    private var lastRemoteW = 0
    private var lastRemoteH = 0

    public init() {}

    public mutating func shouldSend(x: Double, y: Double, remoteWidth: Int, remoteHeight: Int) -> Bool {
        let w = max(remoteWidth, 1)
        let h = max(remoteHeight, 1)
        let px = Int((min(max(x, 0.0), 1.0) * Double(w)).rounded())
        let py = Int((min(max(y, 0.0), 1.0) * Double(h)).rounded())
        if hasLast && px == lastPx && py == lastPy && w == lastRemoteW && h == lastRemoteH {
            return false
        }
        hasLast = true
        lastPx = px
        lastPy = py
        lastRemoteW = w
        lastRemoteH = h
        return true
    }

    public mutating func recordSent(x: Double, y: Double, remoteWidth: Int, remoteHeight: Int) {
        let w = max(remoteWidth, 1)
        let h = max(remoteHeight, 1)
        hasLast = true
        lastPx = Int((min(max(x, 0.0), 1.0) * Double(w)).rounded())
        lastPy = Int((min(max(y, 0.0), 1.0) * Double(h)).rounded())
        lastRemoteW = w
        lastRemoteH = h
    }

    public mutating func reset() {
        hasLast = false
    }
}
