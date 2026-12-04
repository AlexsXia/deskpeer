package top.syngnat.deskpeer.ui

internal const val ROUTE_WELCOME = "welcome"
internal const val ROUTE_HOME = "home"
internal const val ROUTE_GUEST = "guest"
internal const val ROUTE_SETTINGS = "settings"
internal const val ROUTE_SESSION = "session"

enum class MobileTab {
    PRIMARY,
    GUEST,
    SETTINGS,
}

internal fun tabForRoute(route: String?): MobileTab = when (route) {
    ROUTE_GUEST -> MobileTab.GUEST
    ROUTE_SETTINGS -> MobileTab.SETTINGS
    else -> MobileTab.PRIMARY
}

internal fun routeForTab(tab: MobileTab, loggedIn: Boolean): String = when (tab) {
    MobileTab.PRIMARY -> if (loggedIn) ROUTE_HOME else ROUTE_WELCOME
    MobileTab.GUEST -> ROUTE_GUEST
    MobileTab.SETTINGS -> ROUTE_SETTINGS
}

internal fun shouldShowBottomBar(route: String?): Boolean = route != ROUTE_SESSION

internal fun postSessionDestination(loggedIn: Boolean, wasGuestSession: Boolean): String = when {
    wasGuestSession -> ROUTE_GUEST
    loggedIn -> ROUTE_HOME
    else -> ROUTE_GUEST
}
