package main

import (
	"github.com/egoist/mygo/ui"
)

type badgeTone int

const (
	badgeNeutral badgeTone = iota
	badgeSuccess
	badgeAccent
	badgeDanger
)

type textInputOptions struct {
	Label       string
	Placeholder string
	Icon        *ui.SVG
	Height      float32
	MaxLength   int
	Format      func(value string, caret int) (string, int)
	Selection   *textInputSelection
	Autofill    ui.AutofillKind
	AutoFocus   bool
	Disabled    bool
	HasError    bool
	OnSubmit    func()
	OnChange    func()
}

type textInputSelection struct {
	Caret   int
	Pending bool
}

type passwordInputOptions struct {
	Label       string
	Placeholder string
	ShowLabel   string
	HideLabel   string
	Show        *bool
	Height      float32
	MaxLength   int
	Autofill    ui.AutofillKind
	HasError    bool
	OnSubmit    func()
	OnChange    func()
}

func deskpeerMark(c *ui.Context, p palette, size float32) {
	iconSize := size * 0.58
	ui.Column(c).
		Width(size).
		Height(size).
		Radius(size*0.26).
		LinearGradient(ui.LinearGradient{From: p.BrandTop, To: p.BrandBottom, Angle: 180, Oklab: true}).
		Border(1, p.BrandBorder).
		InsetShadow(0, 1, 0, 0, p.InsetBevel).
		Shadow(0, 2, 6, 0, p.BrandGlow).
		Center().
		Shrink(0).
		Children(func() {
			ui.Icon(c, deskpeerLogoSVG).Size(iconSize, iconSize).TextColor(p.BrandText)
		})
}

func elevatedCard(c *ui.Context, p palette, padV, padH, gap float32, build func()) ui.Element {
	card := ui.Column(c).
		WidthPercent(100).
		Background(p.CardBG).
		Border(1, p.Border).
		Radius(12).
		Padding(padV, padH).
		Gap(gap).
		Shadow(0, 2, 8, 0, p.CardShadow)
	if p.Dark {
		card.InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.05))
	} else {
		card.InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.35))
	}
	return card.Children(build)
}

func iconWell(c *ui.Context, p palette, icon *ui.SVG, size float32, accent bool) {
	bg := p.SurfaceSubtle
	border := p.Border
	fg := p.TextMuted
	if accent {
		bg = p.AccentSoft
		border = p.AccentSoftBorder
		fg = p.AccentOnSurface
	}
	iconSz := size * 0.48
	ui.Column(c).
		Width(size).
		Height(size).
		Radius(8).
		Background(bg).
		Border(1, border).
		InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.14)).
		Center().
		Shrink(0).
		Children(func() {
			ui.Icon(c, icon).Size(iconSz, iconSz).TextColor(fg)
		})
}

func primaryButton(c *ui.Context, p palette, label string, icon *ui.SVG, disabled bool, onClick func()) ui.Element {
	translated := tr(label)
	btn := ui.ButtonBase(c).
		Label(translated).
		Height(36).
		PaddingX(16).
		Radius(7).
		Gap(7).
		Center().
		Disabled(disabled)

	from := p.AccentTop
	to := p.AccentBottom
	border := p.AccentBorder
	shadowBlur := float32(8)
	if !disabled {
		if btn.Pressed() {
			from = p.AccentPressed
			to = p.AccentPressed
			shadowBlur = 3
			if !c.Preferences().ReduceMotion {
				btn.Scale(0.985, 0.985)
			}
		} else if btn.Hovered() {
			from = p.AccentHover
			to = p.Accent
			shadowBlur = 12
		}
	}

	btn.LinearGradient(ui.LinearGradient{From: from, To: to, Angle: 180, Oklab: true}).
		Border(1, border).
		InsetShadow(0, 1, 0, 0, p.InsetBevel).
		Shadow(0, 2, shadowBlur, 0, p.AccentGlow).
		Children(func() {
			if icon != nil {
				ui.Icon(c, icon).Size(14, 14).TextColor(p.AccentText)
			}
			ui.Text(c, translated).FontSize(12.5).FontWeight(600).TextColor(p.AccentText)
		})

	if btn.Clicked() && !disabled && onClick != nil {
		onClick()
	}
	return btn
}

func secondaryButton(c *ui.Context, p palette, label string, icon *ui.SVG, disabled bool, onClick func()) ui.Element {
	translated := tr(label)
	btn := ui.ButtonBase(c).
		Label(translated).
		Height(34).
		PaddingX(13).
		Radius(7).
		Gap(6).
		Center().
		Disabled(disabled)

	top := ui.Hex("#FFFFFF")
	bottom := ui.Hex("#F6F6F8")
	if p.Dark {
		top = p.Surface
		bottom = ui.Hex("#28282C")
	}
	border := p.BorderStrong
	if !disabled {
		if btn.Pressed() {
			top = p.SurfacePressed
			bottom = p.SurfacePressed
			if !c.Preferences().ReduceMotion {
				btn.Scale(0.985, 0.985)
			}
		} else if btn.Hovered() {
			top = p.SurfaceHover
			bottom = p.Surface
		}
	}

	btn.LinearGradient(ui.LinearGradient{From: top, To: bottom, Angle: 180, Oklab: true}).
		Border(1, border).
		InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.14)).
		Shadow(0, 1, 3, 0, p.ButtonShadow).
		Children(func() {
			if icon != nil {
				ui.Icon(c, icon).Size(13.5, 13.5).TextColor(p.TextMuted)
			}
			ui.Text(c, translated).FontSize(12.5).FontWeight(500).TextColor(p.Text)
		})

	if btn.Clicked() && !disabled && onClick != nil {
		onClick()
	}
	return btn
}

func toolbarButton(c *ui.Context, p palette, label string, onClick func()) ui.Element {
	translated := tr(label)
	btn := ui.ButtonBase(c).Label(translated).Height(26).PaddingX(9).Radius(6).AlignItems(ui.Center).Gap(5).Shrink(0)
	if btn.Pressed() {
		btn.Background(p.SurfacePressed)
	} else if btn.Hovered() {
		btn.Background(p.SurfaceHover).Border(1, p.Border)
	}
	btn.Children(func() {
		ui.Text(c, translated).FontSize(11.5).FontWeight(500).TextColor(p.Text)
	})
	if btn.Clicked() && onClick != nil {
		onClick()
	}
	return btn
}

func toolbarIconButton(c *ui.Context, p palette, icon *ui.SVG, label string, onClick func()) ui.Element {
	translated := tr(label)
	btn := ui.ButtonBase(c).Label(translated).Height(26).PaddingX(9).Radius(6).AlignItems(ui.Center).Gap(5).Shrink(0)
	if btn.Pressed() {
		btn.Background(p.SurfacePressed)
	} else if btn.Hovered() {
		btn.Background(p.SurfaceHover).Border(1, p.Border)
	}
	btn.Children(func() {
		ui.Icon(c, icon).Size(13, 13).TextColor(p.TextMuted)
		ui.Text(c, translated).FontSize(11.5).FontWeight(500).TextColor(p.Text)
	})
	if btn.Clicked() && onClick != nil {
		onClick()
	}
	return btn
}

func sessionToolButton(c *ui.Context, p palette, label string, active bool, danger bool, disabled bool, onClick func()) ui.Element {
	translated := tr(label)
	btn := ui.ButtonBase(c).Label(translated).Height(26).PaddingX(9).Radius(6).AlignItems(ui.Center).Disabled(disabled)
	bg := p.Surface
	border := p.BorderStrong
	fg := p.Text
	if active {
		bg = p.AccentSoft
		border = p.AccentSoftBorder
		fg = p.AccentOnSurface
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
			bg = p.SurfaceHover
		}
	}
	btn.Background(bg).Border(1, border).InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.08)).Children(func() {
		ui.Text(c, translated).FontSize(11.5).FontWeight(500).TextColor(fg)
	})
	if btn.Clicked() && !disabled && onClick != nil {
		onClick()
	}
	return btn
}

func pillBadge(c *ui.Context, p palette, text string, tone badgeTone) {
	bg := p.NeutralBadgeBG
	border := p.NeutralBadgeBorder
	fg := p.TextMuted
	switch tone {
	case badgeSuccess:
		bg = p.SuccessSoft
		border = p.SuccessBorder
		fg = p.Success
	case badgeAccent:
		bg = p.AccentSoft
		border = p.AccentSoftBorder
		fg = p.AccentOnSurface
	case badgeDanger:
		bg = p.DangerSoft
		border = p.DangerBorder
		fg = p.Danger
	}
	ui.Row(c).
		Gap(5).
		AlignItems(ui.Center).
		Background(bg).
		Border(1, border).
		InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.14)).
		Radius(999).
		Padding(3, 9).
		Shrink(0).
		Children(func() {
			tText(c, text).FontSize(11).FontWeight(600).TextColor(fg)
		})
}

func ringStatusBadge(c *ui.Context, p palette, text string, positive bool) {
	bg := p.NeutralBadgeBG
	border := p.NeutralBadgeBorder
	fg := p.TextMuted
	halo := ui.RGBA(120, 130, 148, 0.20)
	dot := p.TextMuted
	if positive {
		bg = p.SuccessSoft
		border = p.SuccessBorder
		fg = p.Success
		halo = ui.RGBA(21, 128, 61, 0.22)
		if p.Dark {
			halo = ui.RGBA(74, 222, 128, 0.24)
		}
		dot = p.Success
	}
	ui.Row(c).
		Gap(6).
		AlignItems(ui.Center).
		Background(bg).
		Border(1, border).
		InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.14)).
		Radius(999).
		Padding(3, 10, 3, 7).
		Shrink(0).
		Children(func() {
			ui.Column(c).Width(10).Height(10).Radius(5).Background(halo).Center().Shrink(0).Children(func() {
				ui.Box(c).Width(5).Height(5).Radius(3).Background(dot)
			})
			tText(c, text).FontSize(11).FontWeight(600).TextColor(fg)
		})
}

func topNavTab(c *ui.Context, p palette, icon *ui.SVG, label, badgeText string, active bool, onClick func()) ui.Element {
	translated := tr(label)
	tab := ui.ButtonBase(c).Label(translated).Height(32).Padding(0, 11).Radius(7).Center().Shrink(0)
	if active {
		tab.Background(p.NavPillBG).
			Border(1, p.NavPillBorder).
			InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.14)).
			Shadow(0, 1, 3, 0, p.ButtonShadow)
	} else if tab.Pressed() {
		tab.Background(p.SurfacePressed)
	} else if tab.Hovered() {
		tab.Background(p.SurfaceHover)
	}

	tab.Children(func() {
		iconColor := p.TextMuted
		weight := 500
		if active {
			iconColor = p.AccentOnSurface
			weight = 600
		}
		ui.Column(c).HeightPercent(100).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Height(2)
			ui.Row(c).Grow(1).AlignItems(ui.Center).Gap(6).Children(func() {
				if icon != nil {
					ui.Icon(c, icon).Size(14, 14).TextColor(iconColor)
				}
				ui.Text(c, translated).FontSize(12.5).FontWeight(weight).TextColor(p.Text)
				if badgeText != "" {
					pillBG := p.NeutralBadgeBG
					pillBorder := p.NeutralBadgeBorder
					pillFG := p.TextMuted
					if active {
						pillBG = p.AccentSoft
						pillBorder = p.AccentSoftBorder
						pillFG = p.AccentOnSurface
					}
					ui.Box(c).Padding(1, 6).Radius(999).Background(pillBG).Border(1, pillBorder).Children(func() {
						ui.Text(c, badgeText).FontSize(10.5).FontWeight(600).TextColor(pillFG)
					})
				}
			})
			if active {
				ui.Box(c).Width(16).Height(2.5).Radius(2).Background(p.AccentOnSurface)
			} else {
				ui.Box(c).Height(2.5)
			}
		})
	})
	if tab.Clicked() && onClick != nil {
		onClick()
	}
	return tab
}

func craftedSegmented(c *ui.Context, p palette, selected *int, accessibleLabel string, labels ...string) bool {
	changed := false
	track := ui.Row(c).
		Background(p.TrackBG).
		Border(1, p.Border).
		Radius(8).
		Padding(3).
		Gap(2).
		InsetShadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.06))
	track.Children(func() {
		for idx, raw := range labels {
			idx := idx
			label := tr(raw)
			active := *selected == idx
			item := ui.ButtonBase(c).Label(accessibleLabel + " · " + label).Height(28).PaddingX(11).Radius(6).Center()
			if active {
				thumbBG := ui.Hex("#FFFFFF")
				if p.Dark {
					thumbBG = ui.Hex("#343439")
				}
				item.Background(thumbBG).
					Border(1, p.BorderStrong).
					InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.14)).
					Shadow(0, 1, 3, 0, p.ButtonShadow)
			} else if item.Pressed() {
				item.Background(p.SurfacePressed)
			} else if item.Hovered() {
				item.Background(p.SurfaceHover)
			}
			textColor := p.TextMuted
			weight := 500
			if active {
				textColor = p.Text
				weight = 600
			}
			item.Children(func() {
				ui.Text(c, label).FontSize(12).FontWeight(weight).TextColor(textColor)
			})
			if item.Clicked() && *selected != idx {
				*selected = idx
				changed = true
			}
		}
	})
	return changed
}

func textInputField(c *ui.Context, p palette, value *string, opts textInputOptions) ui.Element {
	h := opts.Height
	if h <= 0 {
		h = 40
	}
	box := ui.Row(c).
		WidthPercent(100).
		Height(h).
		Padding(0, 10).
		Gap(8).
		Radius(8).
		AlignItems(ui.Center).
		Background(p.InputBG).
		InsetShadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.05))

	focused := box.FocusWithin()
	border := p.ControlBorder
	if opts.HasError {
		border = p.Danger
		if focused {
			box.Shadow(0, 0, 0, 3, ui.RGBA(185, 28, 28, 0.18))
		}
	} else if focused {
		border = p.AccentOnSurface
		box.Shadow(0, 0, 0, 3, p.AccentGlow)
	}
	box.Border(1, border)

	box.Children(func() {
		if opts.Icon != nil {
			iconColor := p.TextMuted
			if focused {
				iconColor = p.AccentOnSurface
			}
			ui.Icon(c, opts.Icon).Size(15, 15).TextColor(iconColor)
		}
		in := ui.TextInputBase(c, value).
			Grow(1).
			HeightPercent(100).
			FocusRing(false).
			PlaceholderColor(p.TextMuted).
			Disabled(opts.Disabled)
		if opts.Label != "" {
			in.Label(tr(opts.Label))
		}
		if opts.Placeholder != "" {
			in.Placeholder(tr(opts.Placeholder))
		}
		if opts.Autofill != 0 {
			in.Autofill(opts.Autofill)
		}
		if opts.MaxLength > 0 {
			in.MaxLength(opts.MaxLength)
		}
		if opts.AutoFocus {
			in.AutoFocus()
		}
		if opts.Selection != nil && opts.Selection.Pending {
			in.SetTextSelection(opts.Selection.Caret, opts.Selection.Caret)
			opts.Selection.Pending = false
		}
		if in.Changed() {
			if opts.Format != nil {
				formatTextInputValue(in, value, opts.Format, opts.Selection)
			}
			if opts.OnChange != nil {
				opts.OnChange()
			}
		}
		if in.Submitted() && opts.OnSubmit != nil {
			opts.OnSubmit()
		}
	})
	return box
}

func formatTextInputValue(in ui.Element, value *string, format func(string, int) (string, int), selection *textInputSelection) {
	_, caret := in.TextSelection()
	formatted, nextCaret := format(*value, caret)
	if formatted == *value {
		return
	}
	*value = formatted
	if selection != nil {
		selection.Caret = nextCaret
		selection.Pending = true
	}
}

func passwordInputField(c *ui.Context, p palette, value *string, opts passwordInputOptions) ui.Element {
	h := opts.Height
	if h <= 0 {
		h = 40
	}
	box := ui.Row(c).
		WidthPercent(100).
		Height(h).
		Padding(0, 6, 0, 10).
		Gap(8).
		Radius(8).
		AlignItems(ui.Center).
		Background(p.InputBG).
		InsetShadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.05))

	focused := box.FocusWithin()
	border := p.ControlBorder
	if opts.HasError {
		border = p.Danger
		if focused {
			box.Shadow(0, 0, 0, 3, ui.RGBA(185, 28, 28, 0.18))
		}
	} else if focused {
		border = p.AccentOnSurface
		box.Shadow(0, 0, 0, 3, p.AccentGlow)
	}
	box.Border(1, border)

	box.Children(func() {
		iconColor := p.TextMuted
		if focused {
			iconColor = p.AccentOnSurface
		}
		ui.Icon(c, lockSVG).Size(15, 15).TextColor(iconColor)

		in := ui.TextInputBase(c, value).
			Grow(1).
			HeightPercent(100).
			FocusRing(false).
			PlaceholderColor(p.TextMuted)
		if opts.Label != "" {
			in.Label(tr(opts.Label))
		}
		if opts.Placeholder != "" {
			in.Placeholder(tr(opts.Placeholder))
		}
		if opts.Autofill != 0 {
			in.Autofill(opts.Autofill)
		}
		if opts.MaxLength > 0 {
			in.MaxLength(opts.MaxLength)
		}
		if opts.Show != nil && !*opts.Show {
			in.Password()
		}
		if in.Changed() && opts.OnChange != nil {
			opts.OnChange()
		}
		if in.Submitted() && opts.OnSubmit != nil {
			opts.OnSubmit()
		}

		showLabel := opts.ShowLabel
		if showLabel == "" {
			showLabel = "Show password"
		}
		hideLabel := opts.HideLabel
		if hideLabel == "" {
			hideLabel = "Hide password"
		}
		toggleLabel := showLabel
		toggleIcon := eyeSVG
		if opts.Show != nil && *opts.Show {
			toggleLabel = hideLabel
			toggleIcon = eyeOffSVG
		}
		toggleBtn := ui.ButtonBase(c).
			Label(tr(toggleLabel)).
			Tooltip(tr(toggleLabel)).
			Width(28).
			Height(28).
			Radius(6).
			Center().
			Shrink(0)
		if toggleBtn.Pressed() {
			toggleBtn.Background(p.SurfacePressed)
		} else if toggleBtn.Hovered() {
			toggleBtn.Background(p.SurfaceHover)
		}
		toggleBtn.Children(func() {
			ui.Icon(c, toggleIcon).Size(14.5, 14.5).TextColor(p.TextMuted)
		})
		if toggleBtn.Clicked() && opts.Show != nil {
			*opts.Show = !*opts.Show
		}
	})
	return box
}

func craftedSearchField(c *ui.Context, p palette, query *string, label, placeholder string) ui.Element {
	box := ui.Row(c).
		WidthPercent(100).
		Height(34).
		Padding(0, 6, 0, 10).
		Gap(7).
		Radius(8).
		AlignItems(ui.Center).
		Background(p.InputBG).
		InsetShadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.05))

	focused := box.FocusWithin()
	border := p.ControlBorder
	if focused {
		border = p.AccentOnSurface
		box.Shadow(0, 0, 0, 3, p.AccentGlow)
	}
	box.Border(1, border)

	box.Children(func() {
		iconColor := p.TextMuted
		if focused {
			iconColor = p.AccentOnSurface
		}
		ui.Icon(c, searchSVG).Size(14, 14).TextColor(iconColor)

		ui.TextInputBase(c, query).
			Label(tr(label)).
			Placeholder(tr(placeholder)).
			Grow(1).
			HeightPercent(100).
			FocusRing(false).
			PlaceholderColor(p.TextMuted)

		if *query != "" {
			clearBtn := ui.ButtonBase(c).
				Label(tr("Clear search")).
				Tooltip(tr("Clear search")).
				Width(22).
				Height(22).
				Radius(5).
				Center().
				Shrink(0)
			if clearBtn.Pressed() {
				clearBtn.Background(p.SurfacePressed)
			} else if clearBtn.Hovered() {
				clearBtn.Background(p.SurfaceHover)
			}
			clearBtn.Children(func() {
				ui.Icon(c, closeSVG).Size(12, 12).TextColor(p.TextMuted)
			})
			if clearBtn.Clicked() {
				*query = ""
			}
		}
	})
	return box
}

func errorBanner(c *ui.Context, p palette, title, message string) {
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
