package top.syngnat.deskpeer.ui.design.components

import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsFocusedAsState
import androidx.compose.foundation.interaction.collectIsHoveredAsState
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.getValue

@Immutable
internal data class InteractionUiState(
    val hovered: Boolean,
    val pressed: Boolean,
    val focused: Boolean,
)

@Composable
internal fun rememberInteractionUiState(source: MutableInteractionSource): InteractionUiState {
    val hovered by source.collectIsHoveredAsState()
    val pressed by source.collectIsPressedAsState()
    val focused by source.collectIsFocusedAsState()
    return InteractionUiState(hovered = hovered, pressed = pressed, focused = focused)
}

/** Default opacity for disabled controls (matches the N4 kit's disabled pose). */
internal const val DISABLED_ALPHA = 0.5f
