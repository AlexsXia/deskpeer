package main

import (
	"os"
	"runtime"

	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/ui"
)

const (
	navWorkspace    = 0
	navLocalHost    = 1
	navSettings     = 2
	navQuickConnect = 3
)

func (a *app) guestView(c *ui.Context, p palette) {
	ui.Column(c).Fill().Background(p.WindowBG).Children(func() {
		windowTitleBar(c, a, p, func() {
			topNavTab(c, p, linkSVG, "Sign in", "", a.activeNav == navWorkspace, func() {
				a.selectNav(navWorkspace)
			})
			topNavTab(c, p, monitorSVG, "Remote code", "", a.activeNav == navQuickConnect, func() {
				a.selectNav(navQuickConnect)
			})
			topNavTab(c, p, laptopSVG, "Local PC", "", a.activeNav == navLocalHost, func() {
				a.selectNav(navLocalHost)
			})
			topNavTab(c, p, settingsSVG, "Settings", "", a.activeNav == navSettings, func() {
				a.selectNav(navSettings)
			})
		}, func() {
			updateBadgeButton(c, p, a.availableUpdateVersion, func() { updater.CheckForUpdates() })
		})
		ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)
		a.hostSessionBanner(c, p)

		switch a.activeNav {
		case navQuickConnect:
			a.quickConnectView(c, p)
		case navLocalHost:
			a.localHostView(c, p)
		case navSettings:
			a.settingsView(c, p)
		default:
			a.signInWorkspace(c, p)
		}
	})
}

func (a *app) localHostView(c *ui.Context, p palette) {
	hostname, _ := os.Hostname()
	if hostname == "" {
		hostname = "This PC"
	}

	ui.Scroll(c).Grow(1).WidthPercent(100).Background(p.WindowBG).Children(func() {
		ui.Column(c).WidthPercent(100).AlignItems(ui.Center).Padding(24, 28, 32, 28).Children(func() {
			ui.Column(c).WidthPercent(100).MaxWidth(640).Gap(16).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
					iconWell(c, p, laptopSVG, 40, true)
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						tText(c, "Local host").FontSize(20).FontWeight(700).TextColor(p.Text)
						tText(c, "This computer").FontSize(12.5).TextColor(p.TextMuted)
					})
					if a.user.ID == "" {
						ringStatusBadge(c, p, "Guest mode", false)
					} else {
						ringStatusBadge(c, p, "Signed in", true)
					}
				})

				elevatedCard(c, p, 16, 18, 14, func() {
					ui.Row(c).Gap(24).Children(func() {
						detailMeta(c, p, "Device name", hostname)
						detailMeta(c, p, "Client version", "v"+currentVersion())
					})
					ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)
					ui.Row(c).Gap(24).Children(func() {
						detailMeta(c, p, "Operating system", runtime.GOOS)
						detailMeta(c, p, "Architecture", runtime.GOARCH)
					})
				})

				elevatedCard(c, p, 18, 20, 12, func() {
					ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
						iconWell(c, p, keySVG, 34, a.localUnattendedEnabled)
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							tText(c, "This PC readiness").FontSize(14).FontWeight(600).TextColor(p.Text)
							tText(c, a.settingsStatus).FontSize(12).TextColor(p.TextMuted)
						})
						if a.localUnattendedEnabled {
							ringStatusBadge(c, p, "Enabled", true)
						} else {
							ringStatusBadge(c, p, "Disabled", false)
						}
					})
					tText(c, "Unattended PIN allows trusted controllers to connect without local popup approval.").FontSize(12).LineHeight(1.45).TextColor(p.TextMuted)
					ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						secondaryButton(c, p, "Configure unattended access", keySVG, false, func() {
							a.selectNav(navSettings)
						})
						ui.Box(c).Grow(1)
						if a.user.ID == "" {
							primaryButton(c, p, "Sign in to manage this PC", arrowRightSVG, false, func() {
								a.selectNav(navWorkspace)
							})
						} else {
							secondaryButton(c, p, "Back to devices", monitorSVG, false, func() {
								a.selectNav(navWorkspace)
							})
						}
					})
				})

				a.guestShareCard(c, p)
			})
		})
	})
}
