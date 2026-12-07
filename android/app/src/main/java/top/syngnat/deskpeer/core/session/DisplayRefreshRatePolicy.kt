package top.syngnat.deskpeer.core.session

import android.app.Activity
import android.os.Build
import android.view.Display
import android.view.WindowManager
import kotlin.math.abs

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

        // Prefer the lowest mode that still satisfies targetFps (e.g. 90Hz for 90fps, 120Hz for 120fps,
        // or 120Hz for 90fps on a 60/120Hz panel); otherwise pick the highest available refresh rate.
        val meetingTarget = sameResolution.filter { it.refreshRate >= target - 0.5f }
        val chosen = if (meetingTarget.isNotEmpty()) {
            meetingTarget.minWithOrNull(
                compareBy<DisplayModeSpec> { it.refreshRate }
                    .thenBy { abs(it.refreshRate - target) },
            )
        } else {
            sameResolution.maxByOrNull { it.refreshRate }
        } ?: return null

        return PreferredDisplayRefreshSelection(
            modeId = chosen.modeId,
            refreshRate = chosen.refreshRate,
        )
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
