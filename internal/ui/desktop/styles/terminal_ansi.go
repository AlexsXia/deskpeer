package styles

import "github.com/egoist/mygo/ui"

// TerminalFontFamily prioritizes Nerd Font families (for Starship, Oh My Posh,
// Powerlevel10k, and Powerline glyphs) before standard platform monospace fonts.
// MyGo's CoreText and DirectWrite shapers parse comma-separated families as a
// per-glyph fallback cascade.
const TerminalFontFamily = "JetBrainsMono Nerd Font Mono, JetBrainsMono NFM, JetBrainsMono Nerd Font, JetBrainsMono NF, MesloLGS NF, MesloLGM Nerd Font Mono, CaskaydiaCove Nerd Font Mono, CaskaydiaCove NF, CaskaydiaMono Nerd Font Mono, FiraCode Nerd Font Mono, Hack Nerd Font Mono, Symbols Nerd Font Mono, SF Mono, Menlo, Cascadia Mono, Consolas, monospace"

// TerminalColorKind values mirror terminal.ColorKind without importing business packages.
const (
	TerminalColorDefault uint8 = 0
	TerminalColorIndexed uint8 = 1
	TerminalColorRGB     uint8 = 2
)

var (
	ansi16Dark = [16]ui.Color{
		ui.RGB(40, 44, 52),    // 0: black
		ui.RGB(224, 108, 117), // 1: red
		ui.RGB(152, 195, 121), // 2: green
		ui.RGB(229, 192, 123), // 3: yellow
		ui.RGB(97, 175, 239),  // 4: blue
		ui.RGB(198, 120, 221), // 5: magenta
		ui.RGB(86, 182, 194),  // 6: cyan
		ui.RGB(203, 213, 225), // 7: white
		ui.RGB(107, 114, 128), // 8: bright black
		ui.RGB(248, 113, 113), // 9: bright red
		ui.RGB(134, 239, 172), // 10: bright green
		ui.RGB(253, 224, 71),  // 11: bright yellow
		ui.RGB(147, 197, 253), // 12: bright blue
		ui.RGB(216, 180, 254), // 13: bright magenta
		ui.RGB(103, 232, 249), // 14: bright cyan
		ui.RGB(248, 250, 252), // 15: bright white
	}

	ansi16Light = [16]ui.Color{
		ui.RGB(30, 41, 59),   // 0: black
		ui.RGB(197, 48, 48),  // 1: red
		ui.RGB(22, 130, 74),  // 2: green
		ui.RGB(161, 98, 7),   // 3: yellow
		ui.RGB(29, 78, 216),  // 4: blue
		ui.RGB(147, 51, 234), // 5: magenta
		ui.RGB(14, 116, 144), // 6: cyan
		ui.RGB(100, 116, 139),
		ui.RGB(71, 85, 105),
		ui.RGB(220, 38, 38),
		ui.RGB(21, 128, 61),
		ui.RGB(180, 83, 9),
		ui.RGB(37, 99, 235),
		ui.RGB(126, 34, 206),
		ui.RGB(8, 145, 178),
		ui.RGB(15, 23, 42),
	}

	xtermCubeLevels = [6]uint8{0, 95, 135, 175, 215, 255}
)

// ResolveTerminalColor converts a VT SGR color specification into a ui.Color.
func ResolveTerminalColor(kind, idx, r, g, b uint8, dark bool, fallback ui.Color) ui.Color {
	switch kind {
	case TerminalColorRGB:
		return ui.RGB(r, g, b)
	case TerminalColorIndexed:
		if idx < 16 {
			if dark {
				return ansi16Dark[idx]
			}
			return ansi16Light[idx]
		}
		if idx < 232 {
			c := idx - 16
			ri := c / 36
			gi := (c % 36) / 6
			bi := c % 6
			return ui.RGB(xtermCubeLevels[ri], xtermCubeLevels[gi], xtermCubeLevels[bi])
		}
		v := uint8(8 + int(idx-232)*10)
		return ui.RGB(v, v, v)
	default:
		return fallback
	}
}

// TerminalSelectionBG returns the translucent text selection highlight color
// for terminal canvases in dark or light mode.
func TerminalSelectionBG(dark bool) ui.Color {
	if dark {
		return ui.RGBA(59, 130, 246, 0.38)
	}
	return ui.RGBA(37, 99, 235, 0.24)
}

// TerminalDimColor attenuates a terminal foreground color for SGR dim (CSI 2m).
func TerminalDimColor(c ui.Color) ui.Color {
	return c.Alpha(0.62)
}
