package top.syngnat.deskpeer.ui.n4.motion

import android.provider.Settings
import androidx.compose.animation.core.FiniteAnimationSpec
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.snap
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.platform.LocalContext

object N4Motion {
    fun <T> snappySpring(reduced: Boolean = false): FiniteAnimationSpec<T> =
        if (reduced) snap() else spring(
            dampingRatio = Spring.DampingRatioNoBouncy,
            stiffness = N4MotionTokensGen.SNAPPY_STIFFNESS,
        )

    fun <T> softSpring(reduced: Boolean = false): FiniteAnimationSpec<T> =
        if (reduced) snap() else spring(
            dampingRatio = Spring.DampingRatioNoBouncy,
            stiffness = N4MotionTokensGen.SOFT_STIFFNESS,
        )

    fun <T> dockSnapSpring(reduced: Boolean = false): FiniteAnimationSpec<T> =
        if (reduced) snap() else spring(
            dampingRatio = Spring.DampingRatioNoBouncy,
            stiffness = N4MotionTokensGen.DOCK_SNAP_STIFFNESS,
        )

    fun <T> sideSheetSpring(reduced: Boolean = false): FiniteAnimationSpec<T> =
        if (reduced) snap() else spring(
            dampingRatio = Spring.DampingRatioNoBouncy,
            stiffness = N4MotionTokensGen.SIDE_SHEET_STIFFNESS,
        )

    fun <T> feedbackTween(reduced: Boolean = false): FiniteAnimationSpec<T> =
        tween(if (reduced) N4MotionTokensGen.REDUCED_FADE_MS else N4MotionTokensGen.FEEDBACK_MS)

    fun <T> hudSlideTween(reduced: Boolean = false): FiniteAnimationSpec<T> =
        tween(if (reduced) N4MotionTokensGen.REDUCED_FADE_MS else N4MotionTokensGen.TOP_HUD_SLIDE_MS)
}

@Composable
fun rememberN4ReducedMotion(): Boolean {
    val context = LocalContext.current
    return remember(context) {
        runCatching {
            Settings.Global.getFloat(context.contentResolver, Settings.Global.ANIMATOR_DURATION_SCALE, 1f) == 0f
        }.getOrDefault(false)
    }
}
