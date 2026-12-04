package top.syngnat.deskpeer.core.session

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class SessionBackgroundPolicyTest {
    @Test fun defersDisconnectFailedClosedWhileBackgroundedAfterConnect() {
        val policy = SessionBackgroundPolicy()
        policy.markConnected()
        policy.onEnterBackground()

        assertEquals(
            BackgroundTransportDecision.DEFER_UNTIL_FOREGROUND,
            policy.onTransportEvent(SessionTransportEvent.DISCONNECTED),
        )
        assertEquals(
            BackgroundTransportDecision.DEFER_UNTIL_FOREGROUND,
            policy.onTransportEvent(SessionTransportEvent.FAILED),
        )
        assertEquals(
            BackgroundTransportDecision.DEFER_UNTIL_FOREGROUND,
            policy.onTransportEvent(SessionTransportEvent.CLOSED),
        )
        assertTrue(policy.droppedWhileBackgrounded)
    }

    @Test fun doesNotDeferWhenNeverConnectedOrForegrounded() {
        val neverConnected = SessionBackgroundPolicy()
        neverConnected.onEnterBackground()
        assertEquals(
            BackgroundTransportDecision.HANDLE_NORMALLY,
            neverConnected.onTransportEvent(SessionTransportEvent.FAILED),
        )
        assertEquals(
            ForegroundResumeAction.NONE,
            neverConnected.onEnterForeground(isPeerConnected = false),
        )

        val foregrounded = SessionBackgroundPolicy()
        foregrounded.markConnected()
        assertEquals(
            BackgroundTransportDecision.HANDLE_NORMALLY,
            foregrounded.onTransportEvent(SessionTransportEvent.DISCONNECTED),
        )
    }

    @Test fun foregroundReturnsResumeInPlaceOrReconnectAppropriately() {
        val healthy = SessionBackgroundPolicy()
        healthy.markConnected()
        healthy.onEnterBackground()
        assertEquals(
            ForegroundResumeAction.RESUME_IN_PLACE,
            healthy.onEnterForeground(isPeerConnected = true),
        )

        val recoveredInBackground = SessionBackgroundPolicy()
        recoveredInBackground.markConnected()
        recoveredInBackground.onEnterBackground()
        assertEquals(
            BackgroundTransportDecision.DEFER_UNTIL_FOREGROUND,
            recoveredInBackground.onTransportEvent(SessionTransportEvent.DISCONNECTED),
        )
        assertEquals(
            BackgroundTransportDecision.HANDLE_NORMALLY,
            recoveredInBackground.onTransportEvent(SessionTransportEvent.CONNECTED),
        )
        assertEquals(
            ForegroundResumeAction.RESUME_IN_PLACE,
            recoveredInBackground.onEnterForeground(isPeerConnected = true),
        )

        val dropped = SessionBackgroundPolicy()
        dropped.markConnected()
        dropped.onEnterBackground()
        dropped.onTransportEvent(SessionTransportEvent.FAILED)
        assertEquals(
            ForegroundResumeAction.RECONNECT_SESSION,
            dropped.onEnterForeground(isPeerConnected = false),
        )
        assertFalse(dropped.isBackgrounded)
        assertFalse(dropped.droppedWhileBackgrounded)
    }

    @Test fun shouldAutoReconnectMatrix() {
        assertTrue(SessionBackgroundPolicy.shouldAutoReconnect(isGuest = false, hasPin = false))
        assertTrue(SessionBackgroundPolicy.shouldAutoReconnect(isGuest = false, hasPin = true))
        assertTrue(SessionBackgroundPolicy.shouldAutoReconnect(isGuest = true, hasPin = true))
        assertFalse(SessionBackgroundPolicy.shouldAutoReconnect(isGuest = true, hasPin = false))
    }
}
