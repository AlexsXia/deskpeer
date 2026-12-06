import Foundation

public enum SessionTransportEvent: Equatable, Sendable {
    case connected
    case disconnected
    case failed
    case closed
}

public enum BackgroundTransportDecision: Equatable, Sendable {
    case deferUntilForeground
    case handleNormally
}

public enum ForegroundResumeAction: Equatable, Sendable {
    case none
    case resumeInPlace
    case reconnectSession
}

/// Tracks mobile background/foreground transitions against WebRTC transport
/// state so transient background suspension never kills an active session.
public struct SessionBackgroundPolicy: Sendable {
    public private(set) var isBackgrounded: Bool = false
    public private(set) var everConnected: Bool = false
    public private(set) var droppedWhileBackgrounded: Bool = false

    public init() {}

    public mutating func markConnected() {
        everConnected = true
        droppedWhileBackgrounded = false
    }

    public mutating func onEnterBackground() {
        isBackgrounded = true
    }

    public mutating func onTransportEvent(_ event: SessionTransportEvent) -> BackgroundTransportDecision {
        if event == .connected {
            everConnected = true
            droppedWhileBackgrounded = false
            return .handleNormally
        }
        if isBackgrounded && everConnected {
            droppedWhileBackgrounded = true
            return .deferUntilForeground
        }
        return .handleNormally
    }

    public mutating func onEnterForeground(isPeerConnected: Bool) -> ForegroundResumeAction {
        isBackgrounded = false
        guard everConnected else {
            return .none
        }
        if droppedWhileBackgrounded || !isPeerConnected {
            droppedWhileBackgrounded = false
            return .reconnectSession
        }
        return .resumeInPlace
    }

    /// Reconnect automatically only when no one-time manual approval prompt is needed.
    public static func shouldAutoReconnect(isGuest: Bool, hasPin: Bool) -> Bool {
        !isGuest || hasPin
    }

    /// Evaluates whether the peer transport plus required session DataChannel
    /// are healthy enough to resume in place after returning from background.
    public static func isPeerConnectedForForeground(
        peerConnected: Bool,
        iceConnected: Bool,
        agentMode: Bool,
        agentChannelPresent: Bool,
        agentChannelOpen: Bool,
        shellOrHeadlessMode: Bool,
        terminalChannelPresent: Bool,
        terminalChannelOpen: Bool,
        filesMode: Bool = false,
        fsChannelPresent: Bool = false,
        fsChannelOpen: Bool = false,
        filesChannelPresent: Bool = false,
        filesChannelOpen: Bool = false
    ) -> Bool {
        guard peerConnected && iceConnected else { return false }
        if agentMode && agentChannelPresent && !agentChannelOpen {
            return false
        }
        if !agentMode && filesMode {
            if fsChannelPresent && !fsChannelOpen {
                return false
            }
            if filesChannelPresent && !filesChannelOpen {
                return false
            }
            return true
        }
        if !agentMode && shellOrHeadlessMode && terminalChannelPresent && !terminalChannelOpen {
            return false
        }
        return true
    }
}
