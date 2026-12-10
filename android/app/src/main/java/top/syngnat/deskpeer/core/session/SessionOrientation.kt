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

    /**
     * Auto rotation is temporarily suspended by the user's lock button while the
     * device keeps the orientation it had at the moment of locking. Distinct from
     * PORTRAIT/LANDSCAPE so the lock button can be a toggle that restores sensor
     * rotation instead of forcing the opposite axis.
     */
    LOCKED,
    ;

    val isAuto: Boolean
        get() = this == AUTO

    val isLandscape: Boolean
        get() = this == LANDSCAPE

    fun isEffectivelyLandscape(viewportIsLandscape: Boolean): Boolean = when (this) {
        AUTO, LOCKED -> viewportIsLandscape
        PORTRAIT -> false
        LANDSCAPE -> true
    }

    fun toggled(currentlyLandscape: Boolean = isLandscape): SessionOrientation = when (this) {
        AUTO -> if (currentlyLandscape) PORTRAIT else LANDSCAPE
        PORTRAIT -> LANDSCAPE
        LANDSCAPE -> PORTRAIT
        // A locked session still lets the rotate button flip the axis.
        LOCKED -> if (currentlyLandscape) PORTRAIT else LANDSCAPE
    }

    /**
     * The lock button: AUTO -> LOCKED (hold current rotation), LOCKED -> AUTO
     * (resume sensor rotation), and any manual axis lock resumes auto rotation
     * so the button never traps the user in a fixed axis.
     */
    fun withRotationLock(locked: Boolean): SessionOrientation =
        if (locked) LOCKED else AUTO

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
        // LOCKED keeps whatever orientation the activity currently has, so the
        // screen stops following the sensor without a visible jump.
        LOCKED -> ActivityInfo.SCREEN_ORIENTATION_LOCKED
        PORTRAIT -> ActivityInfo.SCREEN_ORIENTATION_PORTRAIT
        LANDSCAPE -> ActivityInfo.SCREEN_ORIENTATION_SENSOR_LANDSCAPE
    }

    companion object {
        val DEFAULT: SessionOrientation = AUTO
    }
}
