package kit

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/ui/desktop/icons"
	"syngnat.top/deskpeer/internal/ui/desktop/motion"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

// TopBarConfig defines the symmetric 3-zone N4 desktop window bar where the 3-Tab groove
// stays mathematically dead-center regardless of Windows right-caption or macOS left-traffic-light insets.
type TopBarConfig struct {
	Version      string
	Subtitle     string
	SignalLabel  string
	SignalOnline bool
	SignalRTTMs  int
	Tabs         []SegmentItem
	ActiveTab    int
	ReduceMotion bool
	RightSlot    func()
	OnSelectTab  func(int)
}

// TopBar renders the full-bleed N4 ceramic titlebar with symmetric left/right wings and dead-center 3-Tab groove.
func TopBar(c *ui.Context, tok styles.Tokens, cfg TopBarConfig) {
	bar := c.TitleBar()
	h := max(bar.Height+14, float32(58))
	padLeft := max(bar.Left+16, float32(20))
	padRight := max(bar.Right+16, float32(20))

	ui.Row(c).WidthPercent(100).Height(h).Shrink(0).AlignItems(ui.Center).Children(func() {
		ui.Row(c).Grow(1).MinWidth(0).HeightPercent(100).Padding(0, 8, 0, padLeft).Gap(10).AlignItems(ui.Center).DragWindow().Children(func() {
			mark := ui.Column(c).Width(32).Height(32).Radius(styles.RadiusSM).Center().Shrink(0)
			styles.ApplySurface(mark, tok, styles.SurfacePrimary, false, false).Children(func() {
				ui.Image(c, icons.BrandGinkgoSVG(tok.Dark)).Size(22, 22).Fit(ui.Contain)
			})
			ui.Column(c).Gap(1).Shrink(0).Children(func() {
				ui.Text(c, "DeskPeer").FontSize(styles.TextBase).FontWeight(600).TextColor(tok.ColorTextPrimary).SingleLine()
				sub := "v" + cfg.Version
				if cfg.Subtitle != "" {
					sub = fmt.Sprintf("v%s · %s", cfg.Version, cfg.Subtitle)
				}
				ui.Text(c, sub).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted).SingleLine()
			})

			sigTone := styles.ToneNeutral
			sigText := cfg.SignalLabel
			if cfg.SignalOnline {
				sigTone = styles.ToneSuccess
				if cfg.SignalRTTMs > 0 {
					sigText = fmt.Sprintf("%s · %dms", cfg.SignalLabel, cfg.SignalRTTMs)
				}
			}
			if sigText != "" {
				StatusPill(c, tok, sigText, sigTone, true)
			}
		})

		if len(cfg.Tabs) > 0 {
			SegmentedGroove(c, tok, cfg.Tabs, cfg.ActiveTab, false, true, cfg.ReduceMotion, cfg.OnSelectTab)
		}

		ui.Row(c).Grow(1).MinWidth(0).HeightPercent(100).Padding(0, padRight, 0, 8).Gap(8).
			Justify(ui.End).AlignItems(ui.Center).DragWindow().Children(func() {
			if cfg.RightSlot != nil {
				cfg.RightSlot()
			}
		})
	})
}

// UserAvatarKeycap renders the compact obsidian circular avatar badge with spring press feedback.
func UserAvatarKeycap(c *ui.Context, tok styles.Tokens, email string, reduceMotion bool, onClick func()) ui.Element {
	initial := "U"
	trimmed := strings.TrimSpace(email)
	if trimmed != "" {
		initial = strings.ToUpper(trimmed[:1])
	}
	btn := ui.ButtonBase(c).
		Label(email).
		Width(32).Height(32).Radius(styles.RadiusPill).Center().Shrink(0)
	motion.ApplyCompactPressPose(btn, btn.Pressed(), reduceMotion)
	motion.ApplySurfaceTransition(btn, reduceMotion)
	styles.ApplySurface(btn, tok, styles.SurfacePrimary, btn.Hovered(), btn.Focused()).Children(func() {
		ui.Text(c, initial).FontSize(styles.TextSM).FontWeight(600).TextColor(tok.ColorTextOnPrimary).SingleLine()
	})
	if btn.Clicked() && onClick != nil {
		onClick()
	}
	return btn
}

// BottomDock renders the floating bottom utility dock used on D01/D02 (1160px max width).
func BottomDock(c *ui.Context, tok styles.Tokens, maxWidth float32, fn func()) {
	if maxWidth <= 0 {
		maxWidth = 1160
	}
	ui.Row(c).WidthPercent(100).Justify(ui.Center).Padding(0, 20, 14, 20).Shrink(0).Children(func() {
		dock := ui.Row(c).
			WidthPercent(100).
			MaxWidth(maxWidth).
			Height(54).
			Padding(0, 14).
			Gap(12).
			Radius(styles.RadiusLG).
			AlignItems(ui.Center)
		styles.ApplySurface(dock, tok, styles.SurfaceRaised, false, false).Children(fn)
	})
}

// SidebarNavItem renders one category row inside the D04/D05 settings sidebar with a sliding matched-geometry thumb.
func SidebarNavItem(
	c *ui.Context,
	tok styles.Tokens,
	ic icons.Name,
	label string,
	badge string,
	badgeTone styles.Tone,
	active bool,
	reduceMotion bool,
	onClick func(),
) {
	btn := ui.ButtonBase(c).
		Key(label).
		Label(label).
		WidthPercent(100).
		Height(36).
		Padding(0, 10).
		Radius(styles.RadiusSM).
		AlignItems(ui.Center)
	if active {
		btn.ZIndex(1)
	} else {
		btn.ZIndex(2)
	}
	motion.ApplyTactilePose(btn, false, btn.Pressed(), reduceMotion)
	fg := tok.ColorTextSecondary
	const weight = 500
	if active {
		fg = tok.ColorTextPrimary
	} else if btn.Hovered() {
		fg = tok.ColorTextPrimary
		styles.ApplySurface(btn, tok, styles.SurfaceListRow, true, false)
	}
	if btn.Focused() {
		btn.Border(2, tok.ColorFocusRingSolid)
	}
	btn.Children(func() {
		if active {
			thumb := ui.Box(c).
				Key("sidebar-active-thumb").
				Absolute().Left(0).Top(0).Right(0).Bottom(0).
				Radius(styles.RadiusSM).
				PassThrough()
			styles.ApplySurface(thumb, tok, styles.SurfaceThumb, btn.Hovered(), false)
			motion.ApplyMatchedThumb(thumb, "settings-sidebar-nav", reduceMotion)
		}
		ui.Row(c).WidthPercent(100).Gap(8).AlignItems(ui.Center).ZIndex(1).Children(func() {
			ui.Icon(c, icons.SVG(ic)).Size(float32(icons.SizeSM), float32(icons.SizeSM)).TextColor(fg)
			ui.Text(c, label).FontSize(styles.TextSM).FontWeight(weight).TextColor(fg).Grow(1).SingleLine().TruncateMiddle()
			if badge != "" {
				StatusPill(c, tok, badge, badgeTone, false)
			}
		})
	})
	if btn.Clicked() && onClick != nil {
		onClick()
	}
}
