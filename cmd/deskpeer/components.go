package main

import (
	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/ui/desktop/kit/theme"
	"syngnat.top/deskpeer/internal/ui/desktop/motion"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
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
	iconSize := size * 0.78
	mark := ui.Column(c).
		Width(size).
		Height(size).
		Radius(size*0.26).
		Background(p.BrandSurface).
		Border(1, p.BrandBorder).
		Center().
		Shrink(0).
		Children(func() {
			ui.Image(c, deskpeerBrandSVG).Size(iconSize, iconSize).Fit(ui.Contain)
		})
	mark.InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.55))
}

func elevatedCard(c *ui.Context, p palette, padV, padH, gap float32, build func()) ui.Element {
	return theme.Card(c, p.themeStyle(p.PresetID), theme.CardBase, theme.CardOpts{
		PadV:   padV,
		PadH:   padH,
		Gap:    gap,
		Radius: 10,
	}, build)
}

func iconWell(c *ui.Context, p palette, icon *ui.SVG, size float32, accent bool) {
	bg := p.SurfaceSubtle
	fg := p.TextMuted
	if accent {
		bg = p.AccentSoft
		fg = p.AccentOnSurface
	}
	iconSz := size * 0.48
	well := ui.Column(c).
		Width(size).
		Height(size).
		Radius(8).
		Background(bg).
		Center().
		Shrink(0)
	if c.Preferences().HighContrast {
		border := p.Border
		if accent {
			border = p.AccentSoftBorder
		}
		well.Border(1, border)
	}
	well.Children(func() {
		ui.Icon(c, icon).Size(iconSz, iconSz).TextColor(fg)
	})
}

func primaryButton(c *ui.Context, p palette, label string, icon *ui.SVG, disabled bool, onClick func()) ui.Element {
	return theme.Button(c, p.themeStyle(p.PresetID), tr(label), theme.ButtonPrimary, theme.ButtonOpts{
		Height:            36,
		PadX:              16,
		Radius:            8,
		FontSize:          12.5,
		IconSVG:           icon,
		IconSize:          15,
		Disabled:          disabled,
		NoHoverPose:       true,
		NoDisabledOpacity: true,
	}, onClick)
}

func secondaryButton(c *ui.Context, p palette, label string, icon *ui.SVG, disabled bool, onClick func()) ui.Element {
	return theme.Button(c, p.themeStyle(p.PresetID), tr(label), theme.ButtonSecondary, theme.ButtonOpts{
		Height:            34,
		PadX:              13,
		Radius:            8,
		FontSize:          12.5,
		IconSVG:           icon,
		IconSize:          15,
		Disabled:          disabled,
		NoHoverPose:       true,
		NoDisabledOpacity: true,
	}, onClick)
}

func toolbarButton(c *ui.Context, p palette, label string, onClick func()) ui.Element {
	return theme.Button(c, p.themeStyle(p.PresetID), tr(label), theme.ButtonGhost, theme.ButtonOpts{
		Height:          28,
		PadX:            10,
		Radius:          8,
		FontSize:        12,
		Foreground:      p.TextMuted,
		HoverForeground: p.Text,
		NoHoverPose:     true,
	}, onClick)
}

func toolbarIconButton(c *ui.Context, p palette, icon *ui.SVG, label string, onClick func()) ui.Element {
	return theme.Button(c, p.themeStyle(p.PresetID), tr(label), theme.ButtonGhost, theme.ButtonOpts{
		Height:          28,
		PadX:            10,
		Radius:          8,
		FontSize:        12,
		IconSVG:         icon,
		IconSize:        15,
		Foreground:      p.TextMuted,
		HoverForeground: p.Text,
		NoHoverPose:     true,
	}, onClick)
}

func updateBadgeButton(c *ui.Context, p palette, label string, highlight bool, onClick func()) ui.Element {
	hasUpdate := highlight
	btn := ui.ButtonBase(c).
		Label(label).
		Height(26).
		Padding(0, 10).
		Radius(999).
		Gap(6).
		AlignItems(ui.Center).
		Shrink(0)

	if hasUpdate {
		btn.Tooltip(label)
		bg := p.WarningSoft
		if btn.Hovered() || btn.Pressed() {
			bg = p.WarningHover
		}
		btn.Background(bg)
		if c.Preferences().HighContrast {
			btn.Border(1, p.WarningBorder)
		}
		halo := ui.RGBA(180, 83, 9, 0.20)
		if p.Dark {
			halo = ui.RGBA(251, 191, 36, 0.24)
		}
		btn.Children(func() {
			ui.Column(c).Width(10).Height(10).Radius(5).Background(halo).Center().Shrink(0).Children(func() {
				ui.Box(c).Width(5).Height(5).Radius(3).Background(p.Warning)
			})
			ui.Text(c, label).FontSize(11.5).FontWeight(600).TextColor(p.Warning)
		})
	} else {
		bg := p.FlatTrackBG
		fg := p.TextMuted
		if btn.Pressed() {
			bg = p.SurfacePressed
			fg = p.Text
		} else if btn.Hovered() {
			bg = p.FlatButtonHoverBG
			fg = p.Text
		}
		btn.Background(bg)
		if c.Preferences().HighContrast {
			btn.Border(1, p.ControlBorder)
		}
		btn.Children(func() {
			ui.Icon(c, refreshSVG).Size(13.5, 13.5).TextColor(fg)
			ui.Text(c, label).FontSize(11.5).FontWeight(500).TextColor(fg)
		})
	}
	apply12TButtonMotion(c, btn, false)
	if btn.Clicked() && onClick != nil {
		onClick()
	}
	return btn
}

func sessionToolButton(c *ui.Context, p palette, label string, active, danger, disabled bool, onClick func()) ui.Element {
	if p.PresetID == PresetIDN4 {
		return legacySessionToolButton(c, p, label, active, danger, disabled, onClick)
	}
	fg := p.Text
	border := p.Border
	if active {
		fg = p.AccentText
		border = p.AccentBorder
	}
	if danger {
		fg = p.Danger
		border = p.DangerBorder
	}
	return theme.Button(c, p.themeStyle(p.PresetID), tr(label), theme.ButtonTool, theme.ButtonOpts{
		Height:            26,
		PadX:              9,
		Radius:            7,
		FontSize:          11.5,
		Foreground:        fg,
		PressedBackground: p.SurfacePressed,
		BorderColor:       border,
		BorderWidth:       1,
		Active:            active,
		Danger:            danger,
		Disabled:          disabled,
		NoHoverPose:       true,
		NoHoverSurface:    active || danger,
		NoDisabledOpacity: true,
	}, onClick)
}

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

func badgeColors(p palette, tone badgeTone) (bg, fg, border ui.Color) {
	bg = p.NeutralBadgeBG
	border = p.NeutralBadgeBorder
	fg = p.TextMuted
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
	return bg, fg, border
}

func pillBadge(c *ui.Context, p palette, text string, tone badgeTone) {
	bg, fg, border := badgeColors(p, tone)
	badge := ui.Row(c).
		Gap(5).
		AlignItems(ui.Center).
		Background(bg).
		Radius(999).
		Padding(3, 9).
		Shrink(0)
	if c.Preferences().HighContrast {
		badge.Border(1, border)
	}
	apply12TSurfaceMotion(c, badge)
	badge.Children(func() {
		tText(c, text).FontSize(11).FontWeight(600).TextColor(fg)
	})
}

func rawPillBadge(c *ui.Context, p palette, text string, tone badgeTone) {
	bg, fg, border := badgeColors(p, tone)
	badge := ui.Row(c).
		Gap(5).
		AlignItems(ui.Center).
		Background(bg).
		Radius(999).
		Padding(3, 9).
		Shrink(0)
	if c.Preferences().HighContrast {
		badge.Border(1, border)
	}
	apply12TSurfaceMotion(c, badge)
	badge.Children(func() {
		ui.Text(c, text).FontSize(11).FontWeight(600).TextColor(fg).SingleLine().TruncateMiddle().MaxWidth(120)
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
	badge := ui.Row(c).
		Gap(6).
		AlignItems(ui.Center).
		Background(bg).
		Radius(999).
		Padding(3, 10, 3, 7).
		Shrink(0)
	if c.Preferences().HighContrast {
		badge.Border(1, border)
	}
	apply12TSurfaceMotion(c, badge)
	badge.Children(func() {
		ui.Column(c).Width(10).Height(10).Radius(5).Background(halo).Center().Shrink(0).Children(func() {
			ui.Box(c).Width(5).Height(5).Radius(3).Background(dot)
		})
		tText(c, text).FontSize(11).FontWeight(600).TextColor(fg)
	})
}

func topNavTab(c *ui.Context, p palette, icon *ui.SVG, label, badgeText string, active bool, onClick func()) ui.Element {
	translated := tr(label)
	rm := reduceMotion12T(c)
	tab := ui.ButtonBase(c).Label(translated).Height(32).Padding(0, 11).Radius(8).Gap(6).AlignItems(ui.Center).Shrink(0)
	iconColor := p.TextMuted
	textColor := p.TextMuted
	if active {
		iconColor = p.AccentOnSurface
		textColor = p.Text
	} else if tab.Pressed() {
		tab.Background(p.SurfacePressed)
		textColor = p.Text
	} else if tab.Hovered() {
		tab.Background(p.FlatNavHoverBG)
		textColor = p.Text
	}
	apply12TMatchedItemZ(tab, active)
	apply12TButtonMotion(c, tab, false)

	tab.Children(func() {
		if active {
			render12TMatchedThumb(c, "12t-top-nav", 8, p.FlatNavActiveBG, p.ControlBorder, c.Preferences().HighContrast)
		}
		ui.Row(c).Gap(6).AlignItems(ui.Center).ZIndex(1).Children(func() {
			if icon != nil {
				ui.Icon(c, icon).Size(15, 15).TextColor(iconColor)
			}
			ui.Text(c, translated).FontSize(12.5).FontWeight(600).TextColor(textColor)
			if badgeText != "" {
				pillBG, pillFG := p.FlatTrackBG, p.TextMuted
				if active {
					pillBG, pillFG = p.AccentSoft, p.AccentOnSurface
				}
				badge := ui.Box(c).Padding(1, 6).Radius(999).Background(pillBG)
				motion.ApplySurfaceTransition(badge, rm)
				badge.Children(func() {
					motion.ApplyNumericTransition(ui.Text(c, badgeText).FontSize(10.5).FontWeight(600).TextColor(pillFG), rm)
				})
			}
		})
	})
	if tab.Clicked() && onClick != nil {
		onClick()
	}
	return tab
}

func craftedSegmented(c *ui.Context, p palette, selected *int, accessibleLabel string, labels ...string) bool {
	return flatSegmented(c, p, selected, accessibleLabel, false, labels...)
}

func craftedSegmentedFull(c *ui.Context, p palette, selected *int, accessibleLabel string, labels ...string) bool {
	return flatSegmented(c, p, selected, accessibleLabel, true, labels...)
}

func flatSegmented(c *ui.Context, p palette, selected *int, accessibleLabel string, fullWidth bool, labels ...string) bool {
	if p.PresetID == PresetIDN4 {
		return legacyFlatSegmented(c, p, selected, accessibleLabel, fullWidth, labels...)
	}
	changed := false
	hc := c.Preferences().HighContrast
	items := make([]theme.SegmentItem, len(labels))
	for i, raw := range labels {
		label := tr(raw)
		items[i] = theme.SegmentItem{
			Label:     label,
			A11yLabel: accessibleLabel + " · " + label,
		}
	}
	opts := theme.SegmentedOpts{
		FullWidth:         fullWidth,
		AutoHeight:        true,
		PadV:              4,
		PadH:              4,
		Gap:               4,
		ItemHeight:        28,
		ItemPadX:          12,
		ItemRadius:        7,
		TrackRadius:       10,
		FontSize:          12,
		FontWeight:        600,
		InactiveColor:     p.TextMuted,
		TrackBackground:   p.FlatTrackBG,
		HoverBackground:   p.FlatNavHoverBG,
		PressedBackground: p.SurfacePressed,
		ThumbBorderColor:  p.Border,
		NoTrackBorder:     !hc,
		ReduceMotion:      reduceMotion12T(c),
	}
	if fullWidth {
		opts.ItemHeight = 32
	}
	if hc {
		opts.TrackBorderColor = p.ControlBorder
		opts.ThumbBorderColor = p.ControlBorder
	}
	opts.OnSelect = func(i int) {
		if *selected != i {
			*selected = i
			changed = true
		}
	}
	theme.Segmented(c, p.themeStyle(p.PresetID), items, *selected, opts)
	return changed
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
		Background(p.InputBG)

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
	apply12TSurfaceMotion(c, box)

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
		Background(p.InputBG)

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
	apply12TSurfaceMotion(c, box)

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
			toggleBtn.Background(p.FlatNavHoverBG)
		}
		apply12TCompactButtonMotion(c, toggleBtn, false)
		toggleBtn.Children(func() {
			ui.Icon(c, toggleIcon).Size(15, 15).TextColor(p.TextMuted)
		})
		if toggleBtn.Clicked() && opts.Show != nil {
			*opts.Show = !*opts.Show
		}
	})
	return box
}

func craftedSearchField(c *ui.Context, p palette, query *string, label, placeholder string) ui.Element {
	return craftedSearchFieldFocus(c, p, query, label, placeholder, false)
}

func craftedSearchFieldFocus(c *ui.Context, p palette, query *string, label, placeholder string, autoFocus bool) ui.Element {
	box := ui.Row(c).
		WidthPercent(100).
		Height(34).
		Padding(0, 6, 0, 10).
		Gap(7).
		Radius(8).
		AlignItems(ui.Center).
		Background(p.InputBG)

	focused := box.FocusWithin()
	border := p.ControlBorder
	if focused {
		border = p.AccentOnSurface
		box.Shadow(0, 0, 0, 3, p.AccentGlow)
	}
	box.Border(1, border)
	apply12TSurfaceMotion(c, box)

	box.Children(func() {
		iconColor := p.TextMuted
		if focused {
			iconColor = p.AccentOnSurface
		}
		ui.Icon(c, searchSVG).Size(15, 15).TextColor(iconColor)

		in := ui.TextInputBase(c, query).
			Label(tr(label)).
			Placeholder(tr(placeholder)).
			Grow(1).
			HeightPercent(100).
			FocusRing(false).
			PlaceholderColor(p.TextMuted)
		if autoFocus {
			in.Focus()
		}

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
				clearBtn.Background(p.FlatNavHoverBG)
			}
			apply12TCompactButtonMotion(c, clearBtn, false)
			clearBtn.Children(func() {
				ui.Icon(c, closeSVG).Size(13, 13).TextColor(p.TextMuted)
			})
			if clearBtn.Clicked() {
				*query = ""
			}
		}
	})
	return box
}

func errorBanner(c *ui.Context, p palette, title, message string) {
	if p.PresetID == PresetIDN4 {
		legacyErrorBanner(c, p, title, message)
		return
	}
	st := p.themeStyle(p.PresetID)
	fg := st.Color(styles.ColorDanger)
	theme.Card(c, st, theme.CardDanger, theme.CardOpts{
		Row:        true,
		PadV:       10,
		PadH:       12,
		Gap:        8,
		Radius:     8,
		AlignStart: true,
	}, func() {
		ui.Icon(c, alertSVG).Size(15, 15).TextColor(fg)
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			if title != "" {
				tText(c, title).FontSize(12).FontWeight(600).TextColor(fg)
			}
			tText(c, message).FontSize(11.5).LineHeight(1.4).TextColor(fg)
		})
	})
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

func dangerButton(c *ui.Context, p palette, label string, icon *ui.SVG, disabled bool, onClick func()) ui.Element {
	if p.PresetID == PresetIDN4 {
		return legacyDangerButton(c, p, label, icon, disabled, onClick)
	}
	return theme.Button(c, p.themeStyle(p.PresetID), tr(label), theme.ButtonDanger, theme.ButtonOpts{
		Height:            34,
		PadX:              14,
		Radius:            8,
		FontSize:          12,
		IconSVG:           icon,
		IconSize:          14,
		Disabled:          disabled,
		NoHoverPose:       true,
		NoDisabledOpacity: true,
	}, onClick)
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

func filterChip(c *ui.Context, p palette, label string, active bool, onClick func()) ui.Element {
	if p.PresetID == PresetIDN4 {
		return legacyFilterChip(c, p, label, active, onClick)
	}
	fg := p.TextMuted
	border := p.Border
	if active {
		fg = p.AccentText
		border = p.AccentBorder
	}
	return theme.Button(c, p.themeStyle(p.PresetID), tr(label), theme.ButtonChip, theme.ButtonOpts{
		Height:            25,
		PadX:              10,
		Radius:            999,
		FontSize:          11,
		Foreground:        fg,
		HoverForeground:   p.Text,
		BorderColor:       border,
		BorderWidth:       1,
		Active:            active,
		NoHoverPose:       true,
		NoHoverSurface:    active,
		NoPressedSurface:  true,
		NoDisabledOpacity: true,
	}, onClick)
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

func compactToggleRow(c *ui.Context, p palette, title, subtitle string, on *bool, onToggle func(bool)) {
	compactToggleRowDisabled(c, p, title, subtitle, on, false, onToggle)
}

func (a *app) toastOverlay(c *ui.Context, p palette) {
	if a.toastText == "" {
		return
	}
	bg := p.CardBG
	border := p.AccentBorder
	fg := p.AccentOnSurface
	switch a.toastTone {
	case badgeSuccess:
		bg = p.SuccessSoft
		border = p.SuccessBorder
		fg = p.Success
	case badgeDanger:
		bg = p.DangerSoft
		border = p.DangerBorder
		fg = p.Danger
	}
	topOffset := max(c.TitleBar().Height, float32(42)) + 10
	ui.Row(c).
		Absolute().
		Left(0).
		Right(0).
		Top(topOffset).
		Justify(ui.Center).
		ZIndex(40).
		PassThrough().
		Children(func() {
			pill := ui.Row(c).
				MaxWidth(420).
				Background(bg).
				Border(1, border).
				Radius(10).
				Padding(8, 14).
				Gap(8).
				AlignItems(ui.Center).
				Shadow(0, 6, 18, 0, p.CardShadow).
				PassThrough()
			motion.ApplyToastTransition(pill, "12t-toast:"+a.toastText, reduceMotion12T(c)).Children(func() {
				ui.Box(c).Width(7).Height(7).Radius(4).Background(fg).Shrink(0)
				ui.Text(c, a.toastText).FontSize(12).FontWeight(600).TextColor(p.Text).SingleLine()
			})
		})
}
