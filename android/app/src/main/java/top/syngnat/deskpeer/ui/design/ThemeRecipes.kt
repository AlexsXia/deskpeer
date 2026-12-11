package top.syngnat.deskpeer.ui.design

import androidx.compose.runtime.Immutable
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import top.syngnat.deskpeer.ui.design.components.ButtonLoadingMode
import top.syngnat.deskpeer.ui.design.components.ButtonVariant

/**
 * Defaults a theme feeds into the shared button. Null fields fall back to the
 * component's own geometry, so flat themes keep their existing look without
 * spelling every value out.
 */
@Immutable
data class ButtonRecipe(
    val height: Dp? = null,
    val minHeight: Dp? = null,
    val paddingHorizontal: Dp? = null,
    val paddingVertical: Dp? = null,
    val textStyle: TextStyleRole? = null,
    val iconSize: Dp? = null,
    val gap: Dp? = null,
    val loadingSize: Dp? = null,
    val loadingMode: ButtonLoadingMode? = null,
    val fullWidth: Boolean = false,
    val disabledAlpha: Float? = null,
    val focusRing: Boolean? = null,
    val pressScale: Float? = null,
    val pressDip: Dp? = null,
    val pressStiffness: Float? = null,
    val hapticOnClick: Boolean = false,
    val pressedShadows: List<ShadowStyle> = emptyList(),
    val hideShadowsWhenDisabled: Boolean = false,
)

/** Recipe for the shared section heading. */
@Immutable
data class SectionLabelRecipe(
    val textStyle: TextStyleRole? = null,
    val paddingStart: Dp = 4.dp,
    val paddingBottom: Dp? = null,
)

/** Recipe for the shared status pill; colors stay per call site. */
@Immutable
data class StatusPillRecipe(
    val horizontalPadding: Dp? = null,
    val verticalPadding: Dp? = null,
    val dotSpacing: Dp? = null,
    val dotSize: Dp? = null,
    val labelWeight: FontWeight? = null,
    val borderForegroundAlpha: Float? = null,
)

/** Recipe for the shared segmented control. */
@Immutable
data class SegmentedRecipe(
    val height: Dp? = null,
    val fullWidth: Boolean = true,
    val inactiveColor: Color? = null,
    val selectionStiffness: Float? = null,
    val hapticOnSelect: Boolean = false,
)

/** Recipe for the shared text field. */
@Immutable
data class FieldRecipe(
    val minHeight: Dp? = null,
    val labelGap: Dp? = null,
    val labelPaddingStart: Dp? = null,
    val contentPaddingVertical: Dp? = null,
    val errorBorderWidth: Dp? = null,
    val disabledTextColor: Color? = null,
    val focusedSurface: SurfaceStyle? = null,
    val placeholderFromLabel: Boolean = false,
    val blankLabelAsNull: Boolean = false,
)

/** Component-level recipes resolved by the active [ThemeStyle]. */
@Immutable
data class ThemeComponentRecipes(
    val buttonPrimary: ButtonRecipe = ButtonRecipe(),
    val buttonSecondary: ButtonRecipe = ButtonRecipe(),
    val buttonDanger: ButtonRecipe = ButtonRecipe(),
    val buttonDangerSolid: ButtonRecipe = ButtonRecipe(),
    val sectionLabel: SectionLabelRecipe = SectionLabelRecipe(),
    val statusPill: StatusPillRecipe = StatusPillRecipe(),
    val segmented: SegmentedRecipe = SegmentedRecipe(),
    val field: FieldRecipe = FieldRecipe(),
) {
    fun button(variant: ButtonVariant): ButtonRecipe = when (variant) {
        ButtonVariant.Primary -> buttonPrimary
        ButtonVariant.Secondary -> buttonSecondary
        ButtonVariant.Danger -> buttonDanger
        ButtonVariant.DangerSolid -> buttonDangerSolid
    }
}
