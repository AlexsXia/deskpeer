import SwiftUI

// MARK: - Component recipes

enum DeskPeerForegroundRole: Sendable {
    case onPrimary
    case textPrimary
    case textSecondary
    case textMuted
    case danger
    case accent
    case accentSoft
    case accentBorder
    case surfaceAlt
    case border
}

struct DeskPeerPressSpring: Sendable {
    let stiffness: Double
    let damping: Double
}

struct DeskPeerButtonRecipe: Sendable {
    let surfaceRole: DeskPeerSurfaceRole
    let foreground: DeskPeerForegroundRole
    let height: CGFloat
    let paddingX: CGFloat
    let gap: CGFloat
    let radius: CGFloat
    let iconSize: CGFloat
    let textRole: DeskPeerTextRole
    let fontWeight: Int
    /// Interaction defaults so pages can call the shared button directly.
    var textMinimumScale: CGFloat = 0.85
    var loadingScale: CGFloat = 0.82
    var disabledHidesShadow: Bool = false
    var pressScale: CGFloat = 1
    var pressOffsetY: CGFloat = 0
    var pressRespectsReduceMotion: Bool = true
    var pressSpring: DeskPeerPressSpring? = nil
    var pressReducedTime: Double? = nil
    var hapticOnTap: Bool = false
    var disabledForeground: DeskPeerForegroundRole? = nil
    var disabledFillOpacity: Double = 1
    var loadingMode: DeskPeerButtonLoadingMode = .overlay
    var loadingBox: CGFloat? = nil
}

struct DeskPeerFieldRecipe: Sendable {
    let height: CGFloat
    let paddingX: CGFloat
    let gap: CGFloat
    let radius: CGFloat
    var labelGap: CGFloat? = nil
    var contentMinHeight: CGFloat? = nil
}

struct DeskPeerSegmentedRecipe: Sendable {
    enum Kind: Sendable {
        case thumb
        case chips
        case groove
    }

    let kind: Kind
    let trackHeight: CGFloat
    let itemHeight: CGFloat
    let trackPadding: CGFloat
    let gap: CGFloat
    let radius: CGFloat
    let itemRadius: CGFloat
    let itemPaddingX: CGFloat
    let textRole: DeskPeerTextRole
    let fontWeight: Int
    /// Interaction defaults so pages can call the shared segmented control directly.
    var disabledOpacity: Double = 0.42
    var highlightOnHover: Bool = true
    var selectionSpring: DeskPeerPressSpring? = nil
    var selectionReducedTime: Double? = nil
    var hapticOnSelect: Bool = false
}

struct DeskPeerPillRecipe: Sendable {
    let paddingX: CGFloat
    let paddingY: CGFloat
    let dotSize: CGFloat
    let textRole: DeskPeerTextRole
    let fontWeight: Int
    /// Border/spacing defaults for themed wrappers migrating to direct calls.
    var borderForegroundOpacity: Double? = nil
    var spacing: CGFloat? = nil
    var fixedSize: Bool = true
}

struct DeskPeerSectionLabelRecipe: Sendable {
    let textRole: DeskPeerTextRole
    let fontWeight: Int
    let foreground: DeskPeerForegroundRole
    let leadingPadding: CGFloat
    let bottomPadding: CGFloat
}

/// Theme-specific track and knob paint for a non-standard toggle, e.g. the
/// session stage overlay where the standard groove/primary roles do not apply.
/// Standalone selectable chip. Colors are semantic roles so each theme can
/// keep its own selected/unselected treatment without page-level paint.
struct DeskPeerChipRecipe: Sendable {
    let height: CGFloat
    let paddingX: CGFloat
    let radius: CGFloat
    let textRole: DeskPeerTextRole
    let fontWeight: Int
    var textMinimumScale: CGFloat = 0.86
    var selectedForeground: DeskPeerForegroundRole = .accent
    var selectedFill: DeskPeerForegroundRole = .accentSoft
    var selectedBorder: DeskPeerForegroundRole = .accentBorder
    var unselectedForeground: DeskPeerForegroundRole = .textSecondary
    var unselectedFill: DeskPeerForegroundRole = .surfaceAlt
    var unselectedBorder: DeskPeerForegroundRole = .border
}

struct DeskPeerToggleRecipe: Sendable {
    let width: CGFloat
    let height: CGFloat
    let knobSize: CGFloat
    let onSurface: DeskPeerSurfaceStyle
    let offSurface: DeskPeerSurfaceStyle
    let knobOnColor: Color
    let knobOffColor: Color
    let knobBorderOnColor: Color
    let knobBorderOffColor: Color
    let knobShadow: DeskPeerShadow?
}

struct DeskPeerRowRecipe: Sendable {
    let paddingV: CGFloat
    let paddingH: CGFloat
    let gap: CGFloat
    let radius: CGFloat
    let iconSize: CGFloat
    let iconBox: CGFloat
}

struct DeskPeerBarRecipe: Sendable {
    enum Kind: Sendable {
        case flat
        case floating
    }

    let kind: Kind
    let height: CGFloat
    let paddingX: CGFloat
    let paddingY: CGFloat
    let itemSpacing: CGFloat
    let itemHeight: CGFloat
    let itemPaddingV: CGFloat
    let iconSize: CGFloat
    let radius: CGFloat
    let selectedForeground: DeskPeerForegroundRole
    let showsIndicator: Bool
    let textSize: CGFloat
    let selectedTextWeight: Int
    let unselectedTextWeight: Int
    let selectedIconWeight: Int
    let unselectedIconWeight: Int
    let pressScale: CGFloat
    let pressOffsetY: CGFloat
    let pressOpacity: Double
}

struct DeskPeerModalRecipe: Sendable {
    let maxWidth: CGFloat
    let padding: CGFloat
    let radius: CGFloat
}

struct DeskPeerComponentRecipes: Sendable {
    let primaryButton: DeskPeerButtonRecipe
    let secondaryButton: DeskPeerButtonRecipe
    let dangerButton: DeskPeerButtonRecipe
    let dangerSolidButton: DeskPeerButtonRecipe
    let field: DeskPeerFieldRecipe
    let segmented: DeskPeerSegmentedRecipe
    let pill: DeskPeerPillRecipe
    let sectionLabel: DeskPeerSectionLabelRecipe
    let row: DeskPeerRowRecipe
    let bar: DeskPeerBarRecipe
    let modal: DeskPeerModalRecipe
    let cardBasePadding: CGFloat
    let cardHeroPadding: CGFloat
    let cardInsetPadding: CGFloat
    let toastPaddingX: CGFloat
    let toastPaddingY: CGFloat
    let toastDotSize: CGFloat
    let toggleWidth: CGFloat
    let toggleHeight: CGFloat
    let toggleKnob: CGFloat
    let disabledOpacity: Double
    /// Default control motion and feedback so pages need no local animation or
    /// haptic plumbing when calling shared toggles/sliders directly.
    var controlSpring: DeskPeerPressSpring? = nil
    var controlReducedTime: Double? = nil
    var hapticOnToggle: Bool = false
    /// Explicit track/knob paint for themes whose standard toggle is not the
    /// generic primary/groove pair.
    var toggle: DeskPeerToggleRecipe? = nil
    /// Alternate paints for the session stage overlay.
    var stageToggle: DeskPeerToggleRecipe? = nil
    var slider: DeskPeerSliderStyle? = nil
    var stageSlider: DeskPeerSliderStyle? = nil
    var chip: DeskPeerChipRecipe? = nil
    var iconButton: DeskPeerButtonRecipe? = nil
}
