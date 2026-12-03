package top.syngnat.deskpeer.core.session

import android.content.pm.ActivityInfo

/**
 * Explicit orientation state for remote-control sessions.
 * Sessions always enter in portrait and rotate only when the user toggles it.
 */
enum class SessionOrientation {
    PORTRAIT,
    LANDSCAPE,
    ;

    val isLandscape: Boolean
        get() = this == LANDSCAPE

    fun toggled(): SessionOrientation = when (this) {
        PORTRAIT -> LANDSCAPE
        LANDSCAPE -> PORTRAIT
    }

    fun toAndroidRequestedOrientation(): Int = when (this) {
        PORTRAIT -> ActivityInfo.SCREEN_ORIENTATION_PORTRAIT
        LANDSCAPE -> ActivityInfo.SCREEN_ORIENTATION_SENSOR_LANDSCAPE
    }

    companion object {
        val DEFAULT: SessionOrientation = PORTRAIT
    }
}
