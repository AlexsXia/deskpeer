package top.syngnat.deskpeer.core.session

enum class SessionTransportEvent {
    CONNECTED,
    DISCONNECTED,
    FAILED,
    CLOSED,
}

enum class BackgroundTransportDecision {
    DEFER_UNTIL_FOREGROUND,
    HANDLE_NORMALLY,
}

enum class ForegroundResumeAction {
    NONE,
    RESUME_IN_PLACE,
    RECONNECT_SESSION,
}

/**
 * Coordinates mobile background/foreground transitions with WebRTC transport
 * callbacks so temporary background suspension (Doze, app switch) does not
 * tear down an active remote session before the user returns.
 */
class SessionBackgroundPolicy {
    var isBackgrounded: Boolean = false
        private set
    var everConnected: Boolean = false
        private set
    var droppedWhileBackgrounded: Boolean = false
        private set

    fun markConnected() {
        everConnected = true
        droppedWhileBackgrounded = false
    }

    fun onEnterBackground() {
        isBackgrounded = true
    }

    fun onTransportEvent(event: SessionTransportEvent): BackgroundTransportDecision {
        if (event == SessionTransportEvent.CONNECTED) {
            everConnected = true
            droppedWhileBackgrounded = false
            return BackgroundTransportDecision.HANDLE_NORMALLY
        }
        if (isBackgrounded && everConnected) {
            droppedWhileBackgrounded = true
            return BackgroundTransportDecision.DEFER_UNTIL_FOREGROUND
        }
        return BackgroundTransportDecision.HANDLE_NORMALLY
    }

    fun onEnterForeground(isPeerConnected: Boolean): ForegroundResumeAction {
        isBackgrounded = false
        if (!everConnected) {
            return ForegroundResumeAction.NONE
        }
        if (droppedWhileBackgrounded || !isPeerConnected) {
            droppedWhileBackgrounded = false
            return ForegroundResumeAction.RECONNECT_SESSION
        }
        return ForegroundResumeAction.RESUME_IN_PLACE
    }

    companion object {
        /** Reconnect automatically only when no one-time manual approval prompt is needed. */
        fun shouldAutoReconnect(isGuest: Boolean, hasPin: Boolean): Boolean = !isGuest || hasPin
    }
}
