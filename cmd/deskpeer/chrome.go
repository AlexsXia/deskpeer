package main

import "github.com/egoist/mygo/ui"

// windowTitleBar renders a single integrated 46px Mica top bar with navigation
// tabs on the left, a draggable middle span, and right-side actions kept clear
// of platform window controls.
func windowTitleBar(c *ui.Context, a *app, p palette, centerNav func(), right func()) {
	bar := c.TitleBar()
	h := max(bar.Height, float32(46))
	padLeft := bar.Left + 14
	padRight := bar.Right + 12

	ui.Row(c).Height(h).WidthPercent(100).Shrink(0).Padding(0, padRight, 0, padLeft).Gap(8).AlignItems(ui.Center).Background(p.TopBarBG).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0).DragWindow().Children(func() {
			deskpeerMark(c, p, 22)
			tText(c, "DeskPeer").FontSize(13.5).FontWeight(700).TextColor(p.Text)
			ui.Text(c, "v"+currentVersion()).FontSize(11).FontWeight(500).TextColor(p.TextMuted)
		})

		if centerNav != nil {
			ui.Box(c).Width(12).HeightPercent(100).DragWindow()
			ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(centerNav)
		}

		ui.Box(c).Grow(1).HeightPercent(100).DragWindow()

		if right != nil {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(right)
		}
	})
}
