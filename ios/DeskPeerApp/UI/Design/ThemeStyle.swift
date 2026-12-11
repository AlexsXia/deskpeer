import SwiftUI

// MARK: - Material and semantic roles

enum DeskPeerMaterialKind: String, Sendable {
    case flat
    case ceramic
}

enum DeskPeerSurfaceRole: String, CaseIterable, Sendable {
    case primary
    case keycap
    case danger
    case dangerSolid
    case card
    case hero
    case listRow
    case groove
    case thumb
    case stage
    case modal
}

enum DeskPeerTone: String, CaseIterable, Sendable {
    case neutral
    case success
    case warning
    case danger
    case accent
}

enum DeskPeerTextRole: String, CaseIterable, Sendable {
    case title
    case body
    case label
    case caption
    case mono
}

// MARK: - Semantic values

struct DeskPeerTextStyle: Sendable {
    let size: CGFloat
    let weight: Int

    var fontWeight: Font.Weight {
        switch weight {
        case ..<200: return .thin
        case ..<350: return .light
        case ..<450: return .regular
        case ..<550: return .medium
        case ..<650: return .semibold
        case ..<750: return .bold
        case ..<850: return .heavy
        default: return .black
        }
    }

    func weighted(_ weight: Int) -> DeskPeerTextStyle {
        DeskPeerTextStyle(size: size, weight: weight)
    }
}

struct DeskPeerTextStyles: Sendable {
    let title: DeskPeerTextStyle
    let body: DeskPeerTextStyle
    let label: DeskPeerTextStyle
    let caption: DeskPeerTextStyle
    let mono: DeskPeerTextStyle

    subscript(role: DeskPeerTextRole) -> DeskPeerTextStyle {
        switch role {
        case .title: return title
        case .body: return body
        case .label: return label
        case .caption: return caption
        case .mono: return mono
        }
    }
}

struct DeskPeerThemeColors: Sendable {
    let canvas: Color
    let surface: Color
    let surfaceAlt: Color
    let surfaceHover: Color
    let border: Color
    let controlBorder: Color
    let textPrimary: Color
    let textSecondary: Color
    let textMuted: Color
    let textOnPrimary: Color
    let accent: Color
    let accentSoft: Color
    let accentBorder: Color
    let accentText: Color
    let danger: Color
    let dangerSoft: Color
    let success: Color
    let successSoft: Color
    let warning: Color
    let warningSoft: Color
    let focusRing: Color
    let divider: Color
    let stageBg: Color
    let stageSurface: Color
    let stageBorder: Color
    let stageText: Color
    let stageMuted: Color
    let stageAccent: Color
    let stageAccentText: Color
    let videoCanvas: Color
    let keycap: Color
    let primaryFill: Color
    let switchKnob: Color
}

struct DeskPeerSpacing: Sendable {
    let xs: CGFloat
    let sm: CGFloat
    let md: CGFloat
    let lg: CGFloat
    let xl: CGFloat
}

struct DeskPeerRadii: Sendable {
    let xs: CGFloat
    let sm: CGFloat
    let md: CGFloat
    let lg: CGFloat
    let xl: CGFloat
    let pill: CGFloat
}

struct DeskPeerShadow: Sendable {
    let color: Color
    let radius: CGFloat
    let x: CGFloat
    let y: CGFloat
}

struct DeskPeerInsetTop: Sendable {
    let color: Color
    let height: CGFloat
}

enum DeskPeerSurfaceHighlight: Sendable {
    case solid(color: Color, margin: CGFloat)
    case fade(color: Color, margin: CGFloat)
}

/// One semantic surface. Flat themes use `fill` + `border`; ceramic themes add a
/// gradient, a chamfered border gradient, specular highlight and drop shadows.
/// The shared surface renderer switches on this data, never on a preset id.
struct DeskPeerSurfaceStyle: Sendable {
    var fill: Color = .clear
    var gradient: [Color] = []
    var border: Color = .clear
    var borderGradient: [Color] = []
    var borderWidth: CGFloat = 0
    var content: Color
    var hoverFill: Color?
    var hoverBorder: Color?
    var shadow: DeskPeerShadow?
    var farShadow: DeskPeerShadow?
    var insetTop: DeskPeerInsetTop?
    var highlight: DeskPeerSurfaceHighlight?

    init(
        fill: Color = .clear,
        gradient: [Color] = [],
        border: Color = .clear,
        borderGradient: [Color] = [],
        borderWidth: CGFloat = 0,
        content: Color,
        hoverFill: Color? = nil,
        hoverBorder: Color? = nil,
        shadow: DeskPeerShadow? = nil,
        farShadow: DeskPeerShadow? = nil,
        insetTop: DeskPeerInsetTop? = nil,
        highlight: DeskPeerSurfaceHighlight? = nil
    ) {
        self.fill = fill
        self.gradient = gradient
        self.border = border
        self.borderGradient = borderGradient
        self.borderWidth = borderWidth
        self.content = content
        self.hoverFill = hoverFill
        self.hoverBorder = hoverBorder
        self.shadow = shadow
        self.farShadow = farShadow
        self.insetTop = insetTop
        self.highlight = highlight
    }
}

struct DeskPeerTonePalette: Sendable {
    let foreground: Color
    let background: Color
    let border: Color
    let dot: Color
}

// MARK: - Component recipes

enum DeskPeerForegroundRole: Sendable {
    case onPrimary
    case textPrimary
    case danger
    case accent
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
}

struct DeskPeerFieldRecipe: Sendable {
    let height: CGFloat
    let paddingX: CGFloat
    let gap: CGFloat
    let radius: CGFloat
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
}

struct DeskPeerPillRecipe: Sendable {
    let paddingX: CGFloat
    let paddingY: CGFloat
    let dotSize: CGFloat
    let textRole: DeskPeerTextRole
    let fontWeight: Int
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
}

// MARK: - Theme style

/// Boundary between shared SwiftUI components and a visual theme. Components
/// read semantic roles only; themes are resolved once by the root view.
struct DeskPeerThemeStyle: Sendable {
    let id: String
    let dark: Bool
    let material: DeskPeerMaterialKind
    let colors: DeskPeerThemeColors
    let text: DeskPeerTextStyles
    let spacing: DeskPeerSpacing
    let radii: DeskPeerRadii
    let surfaces: [DeskPeerSurfaceRole: DeskPeerSurfaceStyle]
    let selectedRowSurface: DeskPeerSurfaceStyle
    let tones: [DeskPeerTone: DeskPeerTonePalette]
    let recipes: DeskPeerComponentRecipes

    func surface(_ role: DeskPeerSurfaceRole) -> DeskPeerSurfaceStyle {
        surfaces[role] ?? surfaces[.card] ?? selectedRowSurface
    }

    func tone(_ tone: DeskPeerTone) -> DeskPeerTonePalette {
        tones[tone] ?? DeskPeerTonePalette(
            foreground: colors.textSecondary,
            background: colors.surfaceAlt,
            border: colors.border,
            dot: colors.textMuted
        )
    }

    func foreground(_ role: DeskPeerForegroundRole) -> Color {
        switch role {
        case .onPrimary: return colors.textOnPrimary
        case .textPrimary: return colors.textPrimary
        case .danger: return colors.danger
        case .accent: return colors.accent
        }
    }

    var backdrop: Color {
        colors.stageBg.opacity(dark ? 0.68 : 0.42)
    }
}

private struct DeskPeerThemeStyleKey: EnvironmentKey {
    static let defaultValue: DeskPeerThemeStyle = .twelveT(dark: false, highContrast: false)
}

extension EnvironmentValues {
    var deskPeerThemeStyle: DeskPeerThemeStyle {
        get { self[DeskPeerThemeStyleKey.self] }
        set { self[DeskPeerThemeStyleKey.self] = newValue }
    }
}
