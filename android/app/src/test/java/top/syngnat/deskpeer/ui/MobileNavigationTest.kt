package top.syngnat.deskpeer.ui

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class MobileNavigationTest {
    @Test
    fun loggedOutTabsRouteToWelcomeGuestAndSettings() {
        assertEquals(ROUTE_WELCOME, routeForTab(MobileTab.PRIMARY, loggedIn = false))
        assertEquals(ROUTE_GUEST, routeForTab(MobileTab.GUEST, loggedIn = false))
        assertEquals(ROUTE_HOST, routeForTab(MobileTab.HOST, loggedIn = false))
        assertEquals(ROUTE_SETTINGS, routeForTab(MobileTab.SETTINGS, loggedIn = false))
    }

    @Test
    fun loggedInTabsRouteToHomeGuestAndSettings() {
        assertEquals(ROUTE_HOME, routeForTab(MobileTab.PRIMARY, loggedIn = true))
        assertEquals(ROUTE_GUEST, routeForTab(MobileTab.GUEST, loggedIn = true))
        assertEquals(ROUTE_HOST, routeForTab(MobileTab.HOST, loggedIn = true))
        assertEquals(ROUTE_SETTINGS, routeForTab(MobileTab.SETTINGS, loggedIn = true))
    }

    @Test
    fun tabForRouteMapsAllTopLevelRoutes() {
        assertEquals(MobileTab.PRIMARY, tabForRoute(ROUTE_WELCOME))
        assertEquals(MobileTab.PRIMARY, tabForRoute(ROUTE_HOME))
        assertEquals(MobileTab.PRIMARY, tabForRoute(null))
        assertEquals(MobileTab.GUEST, tabForRoute(ROUTE_GUEST))
        assertEquals(MobileTab.HOST, tabForRoute(ROUTE_HOST))
        assertEquals(MobileTab.SETTINGS, tabForRoute(ROUTE_SETTINGS))
    }

    @Test
    fun bottomBarVisibilityHidesOnlyDuringActiveSession() {
        assertTrue(shouldShowBottomBar(ROUTE_WELCOME))
        assertTrue(shouldShowBottomBar(ROUTE_HOME))
        assertTrue(shouldShowBottomBar(ROUTE_GUEST))
        assertTrue(shouldShowBottomBar(ROUTE_HOST))
        assertTrue(shouldShowBottomBar(ROUTE_SETTINGS))
        assertFalse(shouldShowBottomBar(ROUTE_SESSION))
    }

    @Test
    fun postSessionDestinationReturnsGuestToRemoteCodeAndAccountToHome() {
        assertEquals(ROUTE_GUEST, postSessionDestination(loggedIn = false, wasGuestSession = true))
        assertEquals(ROUTE_GUEST, postSessionDestination(loggedIn = true, wasGuestSession = true))
        assertEquals(ROUTE_HOME, postSessionDestination(loggedIn = true, wasGuestSession = false))
        assertEquals(ROUTE_GUEST, postSessionDestination(loggedIn = false, wasGuestSession = false))
    }
}
