package main

import (
	"fmt"
	"net"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/ui/desktop/icons"
	"syngnat.top/deskpeer/internal/ui/desktop/motion"
)

func signalingDisplayHost(baseURL string) string {
	if isDefaultServerURL(baseURL) {
		return tr("Default server")
	}
	host := signalingHostLabel(baseURL)
	if h, port, err := net.SplitHostPort(host); err == nil && (port == "8443" || port == "443") {
		return h
	}
	return host
}

// windowTitleBar renders the 42px 12T optical utility bar with single-row 4-tab navigation and live signaling telemetry.
func windowTitleBar(c *ui.Context, a *app, p palette, contextLabel string, right func()) {
	bar := c.TitleBar()
	h := max(bar.Height, float32(42))
	padLeft := bar.Left + 12
	padRight := bar.Right + 12

	remoteCount := 0
	if a.user.ID != "" {
		remote, _ := splitRemoteAndLocal(a.visibleDevices(), a.isLocalDevice)
		remoteCount = len(remote)
	}

	ui.Row(c).Height(h).WidthPercent(100).Shrink(0).Padding(0, padRight, 0, padLeft).Gap(8).AlignItems(ui.Center).Background(p.TopBarBG).Children(func() {
		ui.Row(c).Gap(7).AlignItems(ui.Center).Shrink(0).DragWindow().Children(func() {
			deskpeerMark(c, p, 22)
			ui.Text(c, "DeskPeer").FontSize(13).FontWeight(700).TextColor(p.Text)
			ui.Box(c).Padding(1, 6).Radius(999).Background(p.NeutralBadgeBG).Border(1, p.NeutralBadgeBorder).Children(func() {
				ui.Text(c, "v"+currentVersion()).FontSize(10).FontWeight(600).TextColor(p.TextMuted)
			})
		})

		if right == nil {
			// Primary single-row 12T navigation tabs (aligned to Stitch D01-D03)
			ui.Box(c).Width(1).Height(16).Background(p.Border).Margin(0, 2)
			ui.Row(c).Gap(3).AlignItems(ui.Center).Shrink(1).MinWidth(0).Children(func() {
				workLabel := "Sign in & workspace"
				if a.user.ID != "" {
					workLabel = "Workbench"
				}
				topNavTab(c, p, monitorSVG, workLabel, "", a.activeNav == navWorkspace, func() {
					a.selectNav(navWorkspace)
				})
				if a.user.ID != "" {
					countStr := ""
					if remoteCount > 0 {
						countStr = fmt.Sprintf("%d", remoteCount)
					}
					topNavTab(c, p, serverSVG, "My devices", countStr, a.activeNav == navFleet, func() {
						a.selectNav(navFleet)
					})
				}
				topNavTab(c, p, linkSVG, "Remote code", "", a.activeNav == navQuickConnect || a.activeNav == navLocalHost, func() {
					a.selectNav(navQuickConnect)
				})
				topNavTab(c, p, settingsSVG, "Settings", "", a.activeNav == navSettings, func() {
					a.selectNav(navSettings)
				})
			})
		} else if contextLabel != "" {
			ui.Box(c).Width(8).HeightPercent(100).DragWindow()
			ui.Box(c).Width(1).Height(15).Background(p.Border)
			tText(c, contextLabel).FontSize(12).FontWeight(500).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
		}

		ui.Box(c).Grow(1).HeightPercent(100).DragWindow()

		if right != nil {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(right)
			return
		}

		a.render12TActiveSessionsPill(c, p)
		if a.hasUpdateBadge() {
			a.updateBadge(c, p)
		}
		headerIconButton(c, p, icons.SVG(icons.Help), "Quick start guide", a.openOnboardingGuide)
	})
}

// bottomTelemetryBar renders the 26px 12T status telemetry bar.
func (a *app) bottomTelemetryBar(c *ui.Context, p palette) {
	remote, _ := splitRemoteAndLocal(a.visibleDevices(), a.isLocalDevice)
	totalCnt := 0
	onlineCnt := 0
	for _, d := range remote {
		if isWoLRelayDevice(d) {
			continue
		}
		totalCnt++
		if d.Online {
			onlineCnt++
		}
	}

	ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)
	ui.Row(c).Height(26).WidthPercent(100).Shrink(0).Padding(0, 14).Gap(9).AlignItems(ui.Center).Background(p.TopBarBG).Children(func() {
		ui.Box(c).Grow(1)

		if a.user.ID != "" {
			a.renderLocalHostTelemetryPill(c, p)
			ui.Row(c).Gap(5).AlignItems(ui.Center).Shrink(0).Children(func() {
				dot := p.TextMuted
				if onlineCnt > 0 {
					dot = p.Success
				}
				ui.Box(c).Width(5).Height(5).Radius(3).Background(dot)
				motion.ApplyNumericTransition(ui.Text(c, trf("%d devices (%d online)", totalCnt, onlineCnt)).FontSize(10).TextColor(p.TextMuted), reduceMotion12T(c))
			})
			ui.Box(c).Width(1).Height(11).Background(p.Border)
		}

		transportTag := tr("P2P Direct")
		transportFG := p.Success
		if a.transportMode == 1 {
			transportTag = tr("TURN Manual")
			transportFG = p.Warning
		}
		motion.ApplyTextSwap(ui.Text(c, transportTag).FontSize(10).FontWeight(600).TextColor(transportFG).Shrink(0), reduceMotion12T(c))
	})
}
