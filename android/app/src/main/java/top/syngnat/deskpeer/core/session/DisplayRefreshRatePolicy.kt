package top.syngnat.deskpeer.core.session

import android.app.Activity
import android.os.Build
import android.view.Display
import android.view.WindowManager
import kotlin.math.abs
import kotlin.math.roundToInt

data class DisplayModeSpec(
    val modeId: Int,
    val physicalWidth: Int,
    val physicalHeight: Int,
    val refreshRate: Float,
)

data class PreferredDisplayRefreshSelection(
    val modeId: Int,
    val refreshRate: Float,
)

data class SavedWindowRefreshRate(
    val preferredDisplayModeId: Int,
    val preferredRefreshRate: Float,
)

/**
 * Selects and applies the best high-refresh-rate [Display.Mode] for an active
 * remote desktop video session (keeping the current physical resolution intact)
 * and restores the window's original attributes when leaving the session.
 */
object DisplayRefreshRatePolicy {
    fun selectBestMode(
        modes: List<DisplayModeSpec>,
        currentMode: DisplayModeSpec?,
        targetFps: Int,
    ): PreferredDisplayRefreshSelection? {
        if (modes.isEmpty()) return null
        val target = targetFps.coerceAtLeast(30).toFloat()
        val sameResolution = if (currentMode != null) {
            modes.filter {
                it.physicalWidth == currentMode.physicalWidth &&
                    it.physicalHeight == currentMode.physicalHeight
            }.ifEmpty { modes }
        } else {
            modes
        }

        // Prefer the highest same-resolution mode whose refresh rate is a near-integer
        // multiple of targetFps (e.g., 120Hz for 30/60/120fps, 90Hz for 90fps) so 120Hz
        // displays stay at 120Hz for smooth touch/cursor presentation without 3:2 judder.
        // Fall back to the highest mode >= targetFps when no integer multiple exists, or
        // the highest available mode when the panel cannot reach targetFps.
        val meetingTarget = sameResolution.filter { it.refreshRate >= target - 0.5f }
        val chosen = if (meetingTarget.isNotEmpty()) {
            val integerMultiples = meetingTarget.filter { isNearIntegerMultiple(it.refreshRate, target) }
            val pool = integerMultiples.ifEmpty { meetingTarget }
            pool.maxWithOrNull(
                compareBy<DisplayModeSpec> { it.refreshRate }
                    .thenByDescending { abs(it.refreshRate - target) },
            )
        } else {
            sameResolution.maxByOrNull { it.refreshRate }
        } ?: return null

        return PreferredDisplayRefreshSelection(
            modeId = chosen.modeId,
            refreshRate = chosen.refreshRate,
        )
    }

    private fun isNearIntegerMultiple(refreshRate: Float, targetFps: Float): Boolean {
        if (refreshRate < targetFps - 0.5f || targetFps <= 0f) return false
        val nearestMultiple = (refreshRate / targetFps).roundToInt().coerceAtLeast(1)
        return abs(refreshRate - nearestMultiple * targetFps) <= 1.0f
    }

    fun captureWindowState(activity: Activity): SavedWindowRefreshRate {
        val attrs = activity.window.attributes
        return SavedWindowRefreshRate(
            preferredDisplayModeId = attrs.preferredDisplayModeId,
            preferredRefreshRate = attrs.preferredRefreshRate,
        )
    }

    fun applyForVideoSession(activity: Activity, targetFps: Int) {
        val display = resolveDisplay(activity) ?: return
        val supported = display.supportedModes?.map { it.toSpec() }.orEmpty()
        val current = display.mode?.toSpec()
        val selection = selectBestMode(supported, current, targetFps)
        val window = activity.window
        val attrs = WindowManager.LayoutParams().apply { copyFrom(window.attributes) }
        if (selection != null) {
            attrs.preferredDisplayModeId = selection.modeId
            attrs.preferredRefreshRate = selection.refreshRate
        } else {
            attrs.preferredRefreshRate = targetFps.coerceAtLeast(30).toFloat()
        }
        window.attributes = attrs
    }

    fun restoreWindowState(activity: Activity, saved: SavedWindowRefreshRate) {
        val window = activity.window
        val attrs = WindowManager.LayoutParams().apply { copyFrom(window.attributes) }
        attrs.preferredDisplayModeId = saved.preferredDisplayModeId
        attrs.preferredRefreshRate = saved.preferredRefreshRate
        window.attributes = attrs
    }

    private fun resolveDisplay(activity: Activity): Display? {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            activity.display?.let { return it }
        }
        @Suppress("DEPRECATION")
        return activity.windowManager.defaultDisplay
    }

    private fun Display.Mode.toSpec(): DisplayModeSpec = DisplayModeSpec(
        modeId = modeId,
        physicalWidth = physicalWidth,
        physicalHeight = physicalHeight,
        refreshRate = refreshRate,
    )
}
