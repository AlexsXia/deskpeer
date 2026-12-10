package main

import "github.com/egoist/mygo/ui"

func minimalMenuRow(c *ui.Context, p palette, icon *ui.SVG, label string, danger bool, onClick func()) ui.Element {
	return minimalMenuRowEnabled(c, p, icon, label, danger, true, onClick)
}

// minimalMenuRowEnabled renders one menu action and dims it when unavailable.
func minimalMenuRowEnabled(c *ui.Context, p palette, icon *ui.SVG, label string, danger, enabled bool, onClick func()) ui.Element {
	btn := ui.ButtonBase(c).
		Label(tr(label)).
		WidthPercent(100).
		Height(34).
		Padding(0, 10).
		Gap(9).
		Radius(8).
		AlignItems(ui.Center)
	fg := p.Text
	if !enabled {
		fg = p.TextMuted
	} else if danger {
		fg = p.Danger
	}
	if enabled && btn.Hovered() {
		btn.Background(p.FlatNavHoverBG)
	}
	btn.Children(func() {
		ui.Icon(c, icon).Size(15, 15).TextColor(fg).Shrink(0)
		ui.Text(c, tr(label)).FontSize(12).FontWeight(500).TextColor(fg).SingleLine().Grow(1)
	})
	if enabled && btn.Clicked() && onClick != nil {
		onClick()
	}
	return btn
}
