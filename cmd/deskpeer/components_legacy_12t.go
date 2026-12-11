package main

import "github.com/egoist/mygo/ui"

// Legacy 12T leaf renderers kept as the N4/fallback path. New flat themes use
// the shared kit components above; these functions exist so the N4 branch and
// pixel-parity tests retain the pre-migration implementation.

func legacySessionToolButton(c *ui.Context, p palette, label string, active, danger, disabled bool, onClick func()) ui.Element {
	translated := tr(label)
	btn := ui.ButtonBase(c).Label(translated).Height(26).PaddingX(9).Radius(7).AlignItems(ui.Center).Shrink(0).Disabled(disabled)
	bg := p.FlatButtonBG
	border := p.Border
	fg := p.Text
	if active {
		bg = p.Accent
		border = p.AccentBorder
		fg = p.AccentText
	}
	if danger {
		bg = p.DangerSoft
		border = p.DangerBorder
		fg = p.Danger
	}
	if !disabled {
		if btn.Pressed() {
			bg = p.SurfacePressed
		} else if btn.Hovered() && !active && !danger {
			bg = p.FlatButtonHoverBG
		}
	}
	btn.Background(bg).Border(1, border)
	apply12TButtonMotion(c, btn, disabled)
	btn.Children(func() {
		ui.Text(c, translated).FontSize(11.5).FontWeight(500).TextColor(fg)
	})
	if btn.Clicked() && !disabled && onClick != nil {
		onClick()
	}
	return btn
}

func legacyDangerButton(c *ui.Context, p palette, label string, icon *ui.SVG, disabled bool, onClick func()) ui.Element {
	translated := tr(label)
	btn := ui.ButtonBase(c).
		Label(translated).
		Height(34).
		PaddingX(14).
		Radius(8).
		Gap(6).
		Center().
		Shrink(0).
		Disabled(disabled).
		Background(p.DangerSoft).
		Border(1, p.DangerBorder)
	apply12TButtonMotion(c, btn, disabled)
	btn.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(14, 14).TextColor(p.Danger)
		}
		ui.Text(c, translated).FontSize(12).FontWeight(600).TextColor(p.Danger).SingleLine()
	})
	if btn.Clicked() && !disabled && onClick != nil {
		onClick()
	}
	return btn
}

func legacyFilterChip(c *ui.Context, p palette, label string, active bool, onClick func()) ui.Element {
	translated := tr(label)
	bg := p.FlatButtonBG
	border := p.Border
	fg := p.TextMuted
	if active {
		bg = p.Accent
		border = p.AccentBorder
		fg = p.AccentText
	}
	btn := ui.ButtonBase(c).Label(translated).Height(25).Padding(0, 10).Radius(999).Center().Background(bg).Border(1, border).Shrink(0)
	if btn.Hovered() && !active {
		btn.Background(p.FlatButtonHoverBG)
	}
	apply12TButtonMotion(c, btn, false)
	btn.Children(func() {
		ui.Text(c, translated).FontSize(11).FontWeight(600).TextColor(fg).SingleLine()
	})
	if btn.Clicked() && onClick != nil {
		onClick()
	}
	return btn
}

func legacyErrorBanner(c *ui.Context, p palette, title, message string) {
	ui.Row(c).
		WidthPercent(100).
		Gap(8).
		AlignItems(ui.Start).
		Background(p.DangerSoft).
		Border(1, p.DangerBorder).
		Radius(8).
		Padding(10, 12).
		Children(func() {
			ui.Icon(c, alertSVG).Size(15, 15).TextColor(p.Danger)
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				if title != "" {
					tText(c, title).FontSize(12).FontWeight(600).TextColor(p.Danger)
				}
				tText(c, message).FontSize(11.5).LineHeight(1.4).TextColor(p.Danger)
			})
		})
}

func legacyFlatSegmented(c *ui.Context, p palette, selected *int, accessibleLabel string, fullWidth bool, labels ...string) bool {
	changed := false
	hc := c.Preferences().HighContrast
	itemHeight := float32(28)
	if fullWidth {
		itemHeight = 32
	}
	track := ui.Row(c).
		Background(p.FlatTrackBG).
		Radius(10).
		Padding(4).
		Gap(4)
	if fullWidth {
		track.WidthPercent(100)
	} else {
		track.Shrink(0)
	}
	if hc {
		track.Border(1, p.ControlBorder)
	}
	track.Children(func() {
		for idx, raw := range labels {
			idx := idx
			label := tr(raw)
			active := *selected == idx
			item := ui.ButtonBase(c).Label(accessibleLabel + " · " + label).Height(itemHeight).PaddingX(12).Radius(7).Center()
			if fullWidth {
				item.Grow(1).MinWidth(0)
			} else {
				item.Shrink(0)
			}
			textColor := p.TextMuted
			if active {
				textColor = p.Text
			} else if item.Pressed() {
				item.Background(p.SurfacePressed)
				textColor = p.Text
			} else if item.Hovered() {
				item.Background(p.FlatNavHoverBG)
				textColor = p.Text
			}
			apply12TMatchedItemZ(item, active)
			apply12TButtonMotion(c, item, false)
			item.Children(func() {
				if active {
					bdr := p.Border
					if hc {
						bdr = p.ControlBorder
					}
					render12TMatchedThumb(c, "12t-seg:"+accessibleLabel, 7, p.FlatThumbBG, bdr, true)
				}
				ui.Row(c).AlignItems(ui.Center).ZIndex(1).Children(func() {
					ui.Text(c, label).FontSize(12).FontWeight(600).TextColor(textColor).SingleLine()
				})
			})
			if item.Clicked() && *selected != idx {
				*selected = idx
				changed = true
			}
		}
	})
	return changed
}
