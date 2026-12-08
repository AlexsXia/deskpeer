package top.syngnat.deskpeer.core.session

import android.content.pm.ActivityInfo

/**
 * Orientation state for remote-control sessions.
 * Sessions default to AUTO (sensor-driven rotation between portrait and
 * landscape), and users can manually flip or lock portrait/landscape anytime.
 */
enum class SessionOrientation {
    AUTO,
    PORTRAIT,
    LANDSCAPE,
    ;

    val isAuto: Boolean
        get() = this == AUTO

    val isLandscape: Boolean
        get() = this == LANDSCAPE

    fun isEffectivelyLandscape(viewportIsLandscape: Boolean): Boolean = when (this) {
        AUTO -> viewportIsLandscape
        PORTRAIT -> false
        LANDSCAPE -> true
    }

    fun toggled(currentlyLandscape: Boolean = isLandscape): SessionOrientation = when (this) {
        AUTO -> if (currentlyLandscape) PORTRAIT else LANDSCAPE
        PORTRAIT -> LANDSCAPE
        LANDSCAPE -> PORTRAIT
    }

    fun withAutoRotate(enabled: Boolean, currentlyLandscape: Boolean): SessionOrientation =
        if (enabled) {
            AUTO
        } else if (currentlyLandscape) {
            LANDSCAPE
        } else {
            PORTRAIT
        }

    fun toAndroidRequestedOrientation(): Int = when (this) {
        AUTO -> ActivityInfo.SCREEN_ORIENTATION_SENSOR
        PORTRAIT -> ActivityInfo.SCREEN_ORIENTATION_PORTRAIT
        LANDSCAPE -> ActivityInfo.SCREEN_ORIENTATION_SENSOR_LANDSCAPE
    }

    companion object {
        val DEFAULT: SessionOrientation = AUTO
    }
}
