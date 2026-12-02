package main

import (
	"fmt"
	"net"
	"runtime"
	"strings"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/client"
)

func signalingDisplayHost(baseURL string) string {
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

		// Live signaling RTT pill (clickable to ping)
		hostLabel := signalingDisplayHost(a.apiClient().BaseURL())
		rttLabel := hostLabel + tr(" · offline")
		dotColor := p.Warning
		pillBG := p.WarningSoft
		pillBorder := p.WarningBorder
		pillFG := p.Warning
		if a.signalOnline && a.signalRTTMs > 0 {
			rttLabel = fmt.Sprintf("%s · %dms", hostLabel, a.signalRTTMs)
			dotColor = p.Success
			pillBG = p.SuccessSoft
			pillBorder = p.SuccessBorder
			pillFG = p.Success
		}
		pingPill := ui.ButtonBase(c).
			Label(tr("Ping signaling server")).
			Tooltip(tr("Click to test signaling RTT")).
			Height(24).
			Padding(0, 10).
			Radius(999).
			Gap(6).
			AlignItems(ui.Center).
			Background(pillBG).
			Border(1, pillBorder).
			Shrink(0)
		pingPill.Children(func() {
			ui.Box(c).Width(6).Height(6).Radius(3).Background(dotColor).Shrink(0)
			ui.Text(c, rttLabel).FontSize(10.5).FontWeight(600).TextColor(pillFG).SingleLine().TruncateMiddle().MaxWidth(210)
		})
		if pingPill.Clicked() {
			a.pingSignalingNow()
		}

		if a.hasUpdateBadge() {
			a.updateBadge(c, p)
		}

		if a.user.ID != "" {
			accountHeaderChip(c, p, a.user.Email)
		} else {
			chip := ui.ButtonBase(c).
				Label(tr("Guest mode")).
				Height(24).
				Padding(0, 9).
				Radius(999).
				Gap(5).
				AlignItems(ui.Center).
				Background(p.NeutralBadgeBG).
				Border(1, p.NeutralBadgeBorder).
				Shrink(0)
			chip.Children(func() {
				ui.Box(c).Width(6).Height(6).Radius(3).Background(p.Amethyst)
				tText(c, "Guest mode").FontSize(10.5).FontWeight(600).TextColor(p.TextMuted)
			})
			if chip.Clicked() {
				a.selectNav(navWorkspace)
			}
		}
	})
}

func activeEditionTag(nav int, signedIn bool) (subtitle string, edition string) {
	switch nav {
	case navFleet:
		return "Managed Device Fleet", "D02-FLEET"
	case navQuickConnect, navLocalHost:
		return "Quick Connect & Guest Share", "D03-QUICKCODE"
	case navSettings:
		return "Preferences & Security", "SETTINGS"
	default:
		if !signedIn {
			return "Zero-Trust Enclave", "D01-ACCESS"
		}
		return "Obsidian Rose-Gold Workbench", "D01-WORKBENCH"
	}
}

// bottomTelemetryBar renders the 26px 12T status and cryptographic telemetry bar.
func (a *app) bottomTelemetryBar(c *ui.Context, p palette) {
	preset := ResolveThemePreset(a.accountPrefs.ThemePreset)
	fp := "UNVERIFIED"
	if a.identity != nil {
		if pub, err := a.identity.PublicBundle(); err == nil && pub != "" {
			fp = client.FormatPublicKeyFingerprint(pub)
		}
	}
	subtitle, edition := activeEditionTag(a.activeNav, a.user.ID != "")
	remote, _ := splitRemoteAndLocal(a.visibleDevices(), a.isLocalDevice)
	onlineCnt := 0
	for _, d := range remote {
		if d.Online {
			onlineCnt++
		}
	}

	ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)
	ui.Row(c).Height(26).WidthPercent(100).Shrink(0).Padding(0, 14).Gap(9).AlignItems(ui.Center).Background(p.TopBarBG).Children(func() {
		// Left brand & active screen descriptor
		ui.Row(c).Gap(5).AlignItems(ui.Center).Shrink(0).Children(func() {
			ui.Box(c).Width(6).Height(6).Radius(3).Background(p.Accent)
			ui.Text(c, "DeskPeer·12T").FontSize(10).FontWeight(700).TextColor(p.Accent)
			ui.Text(c, "·").FontSize(10).TextColor(p.TextMuted)
			tText(c, subtitle).FontSize(10).TextColor(p.TextMuted)
			if preset.DisplayName(appLocale()) != "" {
				ui.Text(c, "·").FontSize(10).TextColor(p.TextMuted)
				ui.Text(c, strings.Split(preset.DisplayName(appLocale()), " ")[0]).FontSize(10).TextColor(p.TextMuted)
			}
		})
		ui.Box(c).Width(1).Height(11).Background(p.Border)

		ui.Text(c, "Ed25519 "+fp).FontSize(10).TextColor(p.TextMuted).Shrink(0)

		if runtime.GOOS == "darwin" {
			ui.Box(c).Width(1).Height(11).Background(p.Border)
			permBtn := ui.ButtonBase(c).Label(tr("macOS permissions")).Height(20).Padding(0, 6).Radius(5).AlignItems(ui.Center)
			permReady := a.macPermissionsReady()
			permColor := p.Warning
			if permReady {
				permColor = p.Success
			}
			permBtn.Children(func() {
				ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Width(5).Height(5).Radius(3).Background(permColor)
					tText(c, "macOS permissions").FontSize(10).TextColor(p.TextMuted)
				})
			})
			if permBtn.Clicked() {
				a.showMacPermissions = true
				a.selectNav(navSettings)
			}
		}

		ui.Box(c).Grow(1)

		if a.user.ID != "" {
			ui.Row(c).Gap(5).AlignItems(ui.Center).Shrink(0).Children(func() {
				dot := p.TextMuted
				if onlineCnt > 0 {
					dot = p.Success
				}
				ui.Box(c).Width(5).Height(5).Radius(3).Background(dot)
				ui.Text(c, trf("%d devices (%d online)", len(remote), onlineCnt)).FontSize(10).TextColor(p.TextMuted)
			})
			ui.Box(c).Width(1).Height(11).Background(p.Border)
		}

		transportTag := tr("P2P Direct")
		transportFG := p.Success
		if a.transportMode == 1 {
			transportTag = tr("ONIE TURN Manual")
			transportFG = p.Warning
		}
		ui.Text(c, transportTag).FontSize(10).FontWeight(600).TextColor(transportFG).Shrink(0)
		ui.Box(c).Width(1).Height(11).Background(p.Border)
		ui.Text(c, "DTLS-SRTP").FontSize(10).TextColor(p.TextMuted).Shrink(0)
		ui.Box(c).Width(1).Height(11).Background(p.Border)
		ui.Text(c, edition).FontSize(10).FontWeight(700).TextColor(p.Amethyst).Shrink(0)
	})
}
