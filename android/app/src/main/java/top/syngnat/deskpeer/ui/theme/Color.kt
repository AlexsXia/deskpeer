package top.syngnat.deskpeer.ui.theme

import androidx.compose.ui.graphics.Color

data class DeskPeerPalette(
    val id: String,
    val dark: Boolean,
    val bg: Color,
    val surface: Color,
    val surfaceAlt: Color,
    val surfaceHover: Color,
    val border: Color,
    val controlBorder: Color,
    val textPrimary: Color,
    val textSecondary: Color,
    val textMuted: Color,
    val accent: Color,
    val accentSoft: Color,
    val accentBorder: Color,
    val accentText: Color,
    val amethyst: Color,
    val amethystSoft: Color,
    val success: Color,
    val successSoft: Color,
    val warning: Color,
    val warningSoft: Color,
    val danger: Color,
    val dangerSoft: Color,
    val stageBlack: Color,
    val stageSurface: Color,
    val stageRaised: Color,
    val stageBorder: Color,
    val stageText: Color,
    val stageMuted: Color,
    val stageAccent: Color,
    val stageDanger: Color,
)

val DeskPeer12TDarkPalette = DeskPeerPalette(
    id = "12t",
    dark = true,
    bg = Color(0xFF141117),
    surface = Color(0xFF1D1821),
    surfaceAlt = Color(0xFF241E29),
    surfaceHover = Color(0xFF2C2533),
    border = Color(0xFF322938),
    controlBorder = Color(0xFF7E6F8E),
    textPrimary = Color(0xFFF6EFFA),
    textSecondary = Color(0xFFA498B0),
    textMuted = Color(0xFF8C7FA0),
    accent = Color(0xFFF0A66D),
    accentSoft = Color(0xFF2F211B),
    accentBorder = Color(0xFF6B4429),
    accentText = Color(0xFF141117),
    amethyst = Color(0xFFC06CFF),
    amethystSoft = Color(0xFF2B1B3B),
    success = Color(0xFF34D399),
    successSoft = Color(0xFF142E27),
    warning = Color(0xFFFBBF24),
    warningSoft = Color(0xFF352814),
    danger = Color(0xFFFB7185),
    dangerSoft = Color(0xFF381922),
    stageBlack = Color(0xFF0D0B10),
    stageSurface = Color(0xFF1D1821),
    stageRaised = Color(0xFF241E29),
    stageBorder = Color(0xFF322938),
    stageText = Color(0xFFF6EFFA),
    stageMuted = Color(0xFFA498B0),
    stageAccent = Color(0xFFF0A66D),
    stageDanger = Color(0xFFFB7185),
)

val DeskPeer12TLightPalette = DeskPeerPalette(
    id = "12t",
    dark = false,
    bg = Color(0xFFF6F2F9),
    surface = Color(0xFFFFFFFF),
    surfaceAlt = Color(0xFFEDE6F3),
    surfaceHover = Color(0xFFE5DCF0),
    border = Color(0xFFDFD6E8),
    controlBorder = Color(0xFF7A6C88),
    textPrimary = Color(0xFF141117),
    textSecondary = Color(0xFF5A4E66),
    textMuted = Color(0xFF6E627C),
    accent = Color(0xFFAD5116),
    accentSoft = Color(0xFFFCEEE4),
    accentBorder = Color(0xFFE8C4AD),
    accentText = Color(0xFFFFFFFF),
    amethyst = Color(0xFF7C3AED),
    amethystSoft = Color(0xFFF1E9FE),
    success = Color(0xFF047857),
    successSoft = Color(0xFFE1F5EE),
    warning = Color(0xFF8A5600),
    warningSoft = Color(0xFFF5E9D3),
    danger = Color(0xFFB4233C),
    dangerSoft = Color(0xFFFCE8EC),
    stageBlack = Color(0xFF0D0B10),
    stageSurface = Color(0xFF1D1821),
    stageRaised = Color(0xFF241E29),
    stageBorder = Color(0xFF322938),
    stageText = Color(0xFFF6EFFA),
    stageMuted = Color(0xFFA498B0),
    stageAccent = Color(0xFFF0A66D),
    stageDanger = Color(0xFFFB7185),
)

object ThemePresetRegistry {
    const val PRESET_12T = "12t"

    fun normalizePresetId(id: String?): String = when (id?.trim()?.lowercase()) {
        PRESET_12T -> PRESET_12T
        else -> PRESET_12T
    }

    fun resolve(presetId: String?, darkTheme: Boolean): DeskPeerPalette {
        normalizePresetId(presetId)
        return if (darkTheme) DeskPeer12TDarkPalette else DeskPeer12TLightPalette
    }
}

// 12T Stage defaults for video overlay rendering
val StageBlack = DeskPeer12TDarkPalette.stageBlack
val StageSurface = DeskPeer12TDarkPalette.stageSurface
val StageRaised = DeskPeer12TDarkPalette.stageRaised
val StageBorder = DeskPeer12TDarkPalette.stageBorder
val StageText = DeskPeer12TDarkPalette.stageText
val StageMuted = DeskPeer12TDarkPalette.stageMuted
val StageAccent = DeskPeer12TDarkPalette.stageAccent
val StageDanger = DeskPeer12TDarkPalette.stageDanger
