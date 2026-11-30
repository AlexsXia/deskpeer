package main

import "github.com/egoist/mygo/ui"

// windowTitleBar renders the compact native window chrome shared by every view.
func windowTitleBar(c *ui.Context, a *app, p palette, contextLabel string, right func()) {
	bar := c.TitleBar()
	h := max(bar.Height, float32(46))
	padLeft := bar.Left + 14
	padRight := bar.Right + 12

	ui.Row(c).Height(h).WidthPercent(100).Shrink(0).Padding(0, padRight, 0, padLeft).Gap(8).AlignItems(ui.Center).Background(p.TopBarBG).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0).DragWindow().Children(func() {
			deskpeerMark(c, p, 22)
			tText(c, "DeskPeer").FontSize(13).FontWeight(650).TextColor(p.Text)
			ui.Text(c, "v"+currentVersion()).FontSize(11).FontWeight(500).TextColor(p.TextMuted)
		})

		if contextLabel != "" {
			ui.Box(c).Width(12).HeightPercent(100).DragWindow()
			ui.Box(c).Width(1).Height(15).Background(p.Border)
			tText(c, contextLabel).FontSize(12).FontWeight(500).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
		}

		ui.Box(c).Grow(1).HeightPercent(100).DragWindow()

		if right != nil {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(right)
		}
	})
}
