package main

import (
	"fmt"
	"os"
	"runtime"
	"strings"

	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/unattended"
)

func (a *app) devicesView(c *ui.Context, p palette) {
	remoteAll, _ := splitRemoteAndLocal(a.visibleDevices(), a.isLocalDevice)

	ui.Column(c).Fill().Background(p.WindowBG).Children(func() {
		windowTitleBar(c, a, p, func() {
			topNavTab(c, p, monitorSVG, "Devices", fmt.Sprintf("%d", len(remoteAll)), a.activeNav == navWorkspace, func() {
				a.selectNav(navWorkspace)
			})
			topNavTab(c, p, linkSVG, "Remote code", "", a.activeNav == navQuickConnect, func() {
				a.selectNav(navQuickConnect)
			})
			topNavTab(c, p, laptopSVG, "Local PC", "", a.activeNav == navLocalHost, func() {
				a.selectNav(navLocalHost)
			})
			topNavTab(c, p, settingsSVG, "Settings", "", a.activeNav == navSettings, func() {
				a.selectNav(navSettings)
			})
		}, func() {
			if a.availableUpdateVersion != "" {
				updateBadgeButton(c, p, a.availableUpdateVersion, func() { updater.CheckForUpdates() })
			}
			if a.activeNav == navWorkspace {
				toolbarIconButton(c, p, refreshSVG, "Refresh", a.refreshDevices)
			}
			accountHeaderChip(c, p, a.user.Email)
			toolbarIconButton(c, p, logOutSVG, signOutCompactLabel(), a.signOut).Tooltip(tr("Sign out")).Shrink(0)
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
			a.devicesWorkspace(c, p)
		}

		if a.status != "" {
			ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)
			ui.Row(c).Height(26).Padding(0, 28).AlignItems(ui.Center).Background(p.TopBarBG).Children(func() {
				tText(c, a.status).FontSize(11).TextColor(p.TextMuted)
			})
		}
	})
}

func accountHeaderChip(c *ui.Context, p palette, email string) {
	chip := ui.Row(c).
		Height(28).
		Padding(0, 10, 0, 5).
		Gap(6).
		AlignItems(ui.Center).
		Radius(999).
		Background(p.FlatTrackBG).
		MaxWidth(182).
		Shrink(0)
	if c.Preferences().HighContrast {
		chip.Border(1, p.ControlBorder)
	}
	chip.Children(func() {
		ui.Column(c).Width(19).Height(19).Radius(10).Background(p.AccentSoft).Center().Shrink(0).Children(func() {
			ui.Text(c, deviceInitial(email)).FontSize(10).FontWeight(700).TextColor(p.AccentOnSurface)
		})
		ui.Text(c, email).Grow(1).Shrink(1).MinWidth(0).SingleLine().FontSize(11.5).FontWeight(500).TextColor(p.Text).TruncateMiddle().Tooltip(email)
	})
}

func (a *app) devicesWorkspace(c *ui.Context, p palette) {
	if a.unattendedConnect {
		a.connectMode = 1
	} else {
		a.connectMode = 0
	}

	allVisible := a.visibleDevices()
	allRemote, _ := splitRemoteAndLocal(allVisible, a.isLocalDevice)
	filtered := filterDevices(allVisible, a.deviceQuery)
	remote, _ := splitRemoteAndLocal(filtered, a.isLocalDevice)

	ui.Scroll(c).Grow(1).WidthPercent(100).Background(p.WindowBG).Children(func() {
		ui.Column(c).WidthPercent(100).AlignItems(ui.Center).Padding(16, 28, 24, 28).Children(func() {
			ui.Column(c).WidthPercent(100).MaxWidth(1040).Gap(16).Children(func() {
				localHostBanner(c, a, p)
				a.guestShareCard(c, p)

				// Toolbar row above the device card grid
				ui.Row(c).WidthPercent(100).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
						tText(c, "Remote devices").FontSize(16).FontWeight(700).TextColor(p.Text)
						pillBadge(c, p, fmt.Sprintf("%d", len(remote)), badgeNeutral)
					})
					ui.Box(c).Grow(1)
					craftedSearchField(c, p, &a.deviceQuery, "Search devices", "Search devices…").Width(220).Shrink(0)
					if craftedSegmented(c, p, &a.connectMode, tr("Connection mode"), "Attended", "Unattended") {
						a.unattendedConnect = a.connectMode == 1
						if !a.unattendedConnect {
							a.unattendedPassword = ""
							a.sessionAuthErr = ""
						}
					}
				})

				if a.unattendedConnect {
					elevatedCard(c, p, 12, 16, 8, func() {
						ui.Row(c).WidthPercent(100).Gap(12).AlignItems(ui.Center).Children(func() {
							iconWell(c, p, keySVG, 32, true)
							ui.Column(c).Width(280).Shrink(0).Children(func() {
								passwordInputField(c, p, &a.unattendedPassword, passwordInputOptions{
									Label:       "Unattended PIN",
									Placeholder: "Enter the 6-digit unattended PIN",
									ShowLabel:   "Show unattended PIN",
									HideLabel:   "Hide unattended PIN",
									Show:        &a.showUnattendedPassword,
									Height:      34,
									HasError:    a.sessionAuthErr != "",
									OnSubmit:    a.startSession,
									OnChange: func() {
										if pin := unattended.NormalizePIN(a.unattendedPassword); pin != a.unattendedPassword {
											a.unattendedPassword = pin
										}
										if a.sessionAuthErr != "" {
											a.sessionAuthErr = ""
											a.err = ""
										}
									},
								})
							})
							ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
								tText(c, "Encrypts the unattended PIN to the target device's X25519 key with no local prompt.").FontSize(11.5).LineHeight(1.35).TextColor(p.TextMuted)
								if a.sessionAuthErr != "" {
									tText(c, a.sessionAuthErr).FontSize(11.5).FontWeight(500).TextColor(p.Danger)
								}
							})
						})
					})
				}

				if a.err != "" && a.err != a.sessionAuthErr {
					errorBanner(c, p, "", a.err)
				}

				if len(allRemote) == 0 {
					elevatedCard(c, p, 34, 28, 12, func() {
						ui.Column(c).WidthPercent(100).AlignItems(ui.Center).Gap(10).Children(func() {
							iconWell(c, p, monitorSVG, 46, true)
							tText(c, "No remote devices yet").FontSize(16).FontWeight(700).TextColor(p.Text)
							ui.Box(c).MaxWidth(480).Children(func() {
								tText(c, "Install DeskPeer and sign in with the same account on another computer to control it from here in one click.").FontSize(12.5).LineHeight(1.45).TextColor(p.TextMuted)
							})
							secondaryButton(c, p, "Refresh devices", refreshSVG, a.busy, a.refreshDevices)
						})
					})
				} else if len(remote) == 0 {
					elevatedCard(c, p, 28, 24, 10, func() {
						ui.Column(c).WidthPercent(100).AlignItems(ui.Center).Gap(8).Children(func() {
							tText(c, "No matching devices").FontSize(15).FontWeight(600).TextColor(p.Text)
							tText(c, "Try another keyword or clear the search filter.").FontSize(12).TextColor(p.TextMuted)
							secondaryButton(c, p, "Clear search", closeSVG, false, func() {
								a.deviceQuery = ""
							})
						})
					})
				} else {
					ui.Grid(c).Columns(3).Gap(14).WidthPercent(100).Children(func() {
						for _, device := range remote {
							device := device
							remoteDeviceCard(c, a, p, device)
						}
					})
				}
			})
		})
	})
}

func localHostBanner(c *ui.Context, a *app, p palette) {
	localDev, hasLocalDev := a.localDevice()
	hostName := localDev.Name
	if hostName == "" {
		if h, err := os.Hostname(); err == nil && h != "" {
			hostName = h
		} else {
			hostName = tr("This PC")
		}
	}
	agentLabel, agentBody, agentOK := localAgentStatus(a)

	summaryText := agentBody
	if agentOK {
		summaryText = "Ready for remote access from your other devices or a remote code."
	}

	elevatedCard(c, p, 14, 18, 0, func() {
		ui.Row(c).WidthPercent(100).Gap(14).AlignItems(ui.Center).Children(func() {
			iconWell(c, p, laptopSVG, 40, agentOK)

			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(func() {
				ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
					ui.Text(c, hostName).FontSize(15).FontWeight(700).TextColor(p.Text).SingleLine().TruncateMiddle()
					pillBadge(c, p, "This PC", badgeAccent)
					ringStatusBadge(c, p, agentLabel, agentOK)
					if hasLocalDev {
						ui.Text(c, localDev.Platform+" · "+shortID(localDev.ID)).FontSize(11.5).TextColor(p.TextMuted).SingleLine()
					} else {
						ui.Text(c, runtime.GOOS+" · "+runtime.GOARCH).FontSize(11.5).TextColor(p.TextMuted).SingleLine()
					}
				})
				tText(c, summaryText).FontSize(12).LineHeight(1.4).TextColor(p.TextMuted)
			})

			ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
				if hasLocalDev {
					copied := a.copiedDeviceID == localDev.ID && a.copyStatus == "copied"
					failed := a.copiedDeviceID == localDev.ID && a.copyStatus == "failed"
					copyIcon := copySVG
					copyLabel := "Copy Device ID"
					if copied {
						copyIcon = checkSVG
						copyLabel = "Copied"
					} else if failed {
						copyLabel = "Copy failed"
					}
					secondaryButton(c, p, copyLabel, copyIcon, false, func() {
						a.copyDeviceID(localDev.ID)
					}).Height(32)
				}
				secondaryButton(c, p, "Unattended settings", keySVG, false, func() {
					a.activeNav = navSettings
				}).Height(32)
			})
		})
	})
}

func remoteDeviceCard(c *ui.Context, a *app, p palette, device client.Device) {
	expanded := a.expandedDeviceID == device.ID
	selectedSession := a.session != nil && a.session.targetID == device.ID
	bannerFrom, bannerTo, osLabel := platformBannerStyle(device.Platform)

	card := ui.Column(c).
		WidthPercent(100).
		Background(p.CardBG).
		Radius(12).
		Padding(10).
		Gap(10)
	if card.Hovered() {
		card.Shadow(0, 6, 18, 0, p.CardShadow)
	} else {
		card.Shadow(0, 2, 10, 0, p.CardShadow)
	}
	if p.Dark {
		card.InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.05))
	} else {
		card.InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.35))
	}
	if card.Hovered() || expanded || selectedSession {
		card.Border(1, p.BorderStrong)
	} else {
		card.Border(1, p.Border)
	}

	card.Children(func() {
		// Top 16:9 stylized monitor wallpaper preview
		ui.Column(c).
			WidthPercent(100).
			Height(110).
			Radius(10).
			Padding(9, 10).
			LinearGradient(ui.LinearGradient{From: bannerFrom, To: bannerTo, Angle: 135, Oklab: true}).
			Border(1, ui.RGBA(255, 255, 255, 0.14)).
			Children(func() {
				ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Children(func() {
					ui.Box(c).
						Padding(2, 8).
						Radius(999).
						Background(p.OverlayBG).
						Border(1, p.OverlayBorder).
						Children(func() {
							ui.Text(c, osLabel).FontSize(10.5).FontWeight(600).TextColor(p.OverlayText)
						})
					ui.Box(c).Grow(1)
					ui.Row(c).
						Gap(5).
						AlignItems(ui.Center).
						Padding(2, 8, 2, 6).
						Radius(999).
						Background(p.OverlayBG).
						Border(1, p.OverlayBorder).
						Children(func() {
							ui.Box(c).Width(6).Height(6).Radius(3).Background(ui.Hex("#4ADE80"))
							tText(c, "Registered").FontSize(10.5).FontWeight(600).TextColor(p.OverlayText)
						})
				})

				ui.Box(c).Grow(1)

				// Minimalist desktop window + taskbar silhouette
				ui.Column(c).WidthPercent(100).AlignItems(ui.Center).Gap(5).Children(func() {
					ui.Column(c).
						Width(116).
						Height(42).
						Radius(5).
						Padding(5, 7).
						Gap(5).
						Background(ui.RGBA(255, 255, 255, 0.15)).
						Border(1, ui.RGBA(255, 255, 255, 0.24)).
						Children(func() {
							ui.Row(c).Gap(3).Children(func() {
								ui.Box(c).Width(4).Height(4).Radius(2).Background(ui.RGBA(255, 255, 255, 0.52))
								ui.Box(c).Width(4).Height(4).Radius(2).Background(ui.RGBA(255, 255, 255, 0.36))
								ui.Box(c).Width(4).Height(4).Radius(2).Background(ui.RGBA(255, 255, 255, 0.36))
							})
							ui.Box(c).WidthPercent(74).Height(4).Radius(2).Background(ui.RGBA(255, 255, 255, 0.30))
							ui.Box(c).WidthPercent(52).Height(4).Radius(2).Background(ui.RGBA(255, 255, 255, 0.22))
						})
					ui.Box(c).Width(54).Height(3).Radius(2).Background(ui.RGBA(255, 255, 255, 0.38))
				})
			})

		// Device name & metadata
		ui.Column(c).WidthPercent(100).Padding(0, 4).Gap(3).Children(func() {
			ui.Text(c, device.Name).FontSize(14.5).FontWeight(700).TextColor(p.Text).SingleLine().TruncateMiddle().Tooltip(device.Name)
			ui.Text(c, shortID(device.ID)+" · "+tr("Last seen")+" "+formatTimestamp(device.LastSeenAt)).FontSize(11.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
			tText(c, "P2P first · E2EE").FontSize(11).FontWeight(500).TextColor(p.AccentOnSurface)
		})

		if expanded {
			ui.Column(c).
				WidthPercent(100).
				Background(p.SurfaceSubtle).
				Border(1, p.Border).
				Radius(8).
				Padding(9, 10).
				Gap(5).
				Children(func() {
					ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(1).Children(func() {
							tText(c, "Device ID").FontSize(10.5).TextColor(p.TextMuted)
							ui.Text(c, device.ID).FontSize(11).FontWeight(600).TextColor(p.Text).SingleLine().TruncateMiddle().Tooltip(device.ID)
						})
						copyIcon := copySVG
						copyTip := tr("Copy Device ID")
						if a.copiedDeviceID == device.ID && a.copyStatus == "copied" {
							copyIcon = checkSVG
							copyTip = tr("Copied")
						}
						copyBtn := ui.ButtonBase(c).Label(copyTip).Tooltip(copyTip).Width(26).Height(26).Radius(7).Center().Shrink(0)
						if copyBtn.Pressed() {
							copyBtn.Background(p.SurfacePressed)
						} else if copyBtn.Hovered() {
							copyBtn.Background(p.FlatNavHoverBG)
						}
						copyBtn.Children(func() {
							ui.Icon(c, copyIcon).Size(13, 13).TextColor(p.TextMuted)
						})
						if copyBtn.Clicked() {
							a.copyDeviceID(device.ID)
						}
					})
					ui.Row(c).WidthPercent(100).Gap(10).Children(func() {
						ui.Column(c).Grow(1).Gap(1).Children(func() {
							tText(c, "Created").FontSize(10.5).TextColor(p.TextMuted)
							ui.Text(c, formatTimestamp(device.CreatedAt)).FontSize(11).FontWeight(600).TextColor(p.Text).SingleLine()
						})
						ui.Column(c).Gap(1).Children(func() {
							tText(c, "Security").FontSize(10.5).TextColor(p.TextMuted)
							tText(c, "Ed25519 · DTLS-SRTP").FontSize(11).FontWeight(600).TextColor(p.Text)
						})
					})
				})
		}

		// Bottom action row pinned to card bottom for even grid row alignment
		ui.Box(c).Grow(1)
		ui.Row(c).WidthPercent(100).Gap(8).AlignItems(ui.Center).Children(func() {
			if selectedSession {
				ringStatusBadge(c, p, "Session window open", true)
				ui.Box(c).Grow(1)
			} else {
				label := "Connect now"
				if a.unattendedConnect {
					label = "Connect unattended"
				}
				primaryButton(c, p, label, playSVG, a.busy || a.session != nil, func() {
					a.selected = device.ID
					a.startSession()
				}).Grow(1).Height(34)
			}

			infoBtn := ui.ButtonBase(c).
				Label(tr("Device details")).
				Tooltip(tr("Device details")).
				Width(34).
				Height(34).
				Radius(8).
				Center().
				Shrink(0)
			if expanded {
				infoBtn.Background(p.AccentSoft)
			} else if infoBtn.Pressed() {
				infoBtn.Background(p.SurfacePressed)
			} else if infoBtn.Hovered() {
				infoBtn.Background(p.FlatButtonHoverBG)
			} else {
				infoBtn.Background(p.FlatButtonBG)
			}
			if c.Preferences().HighContrast {
				if expanded {
					infoBtn.Border(1, p.AccentSoftBorder)
				} else {
					infoBtn.Border(1, p.ControlBorder)
				}
			}
			infoBtn.Children(func() {
				fg := p.TextMuted
				if expanded {
					fg = p.AccentOnSurface
				}
				ui.Icon(c, infoSVG).Size(15, 15).TextColor(fg)
			})
			if infoBtn.Clicked() {
				if expanded {
					a.expandedDeviceID = ""
				} else {
					a.expandedDeviceID = device.ID
				}
			}
		})
	})
}

func platformBannerStyle(platform string) (from, to ui.Color, label string) {
	switch strings.ToLower(strings.TrimSpace(platform)) {
	case "windows":
		return ui.Hex("#16376B"), ui.Hex("#0D72C9"), "Windows"
	case "darwin", "macos":
		return ui.Hex("#282154"), ui.Hex("#6348A8"), "macOS"
	case "linux":
		return ui.Hex("#12363E"), ui.Hex("#1E7E8B"), "Linux"
	default:
		if platform == "" {
			platform = "Desktop"
		}
		return ui.Hex("#223047"), ui.Hex("#324A6D"), platform
	}
}

func filterDevices(devices []client.Device, query string) []client.Device {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return devices
	}
	out := make([]client.Device, 0, len(devices))
	for _, d := range devices {
		if strings.Contains(strings.ToLower(d.Name), q) ||
			strings.Contains(strings.ToLower(d.Platform), q) ||
			strings.Contains(strings.ToLower(d.ID), q) {
			out = append(out, d)
		}
	}
	return out
}

func splitRemoteAndLocal(devices []client.Device, isLocal func(client.Device) bool) (remote []client.Device, local []client.Device) {
	for _, d := range devices {
		if isLocal(d) {
			local = append(local, d)
		} else {
			remote = append(remote, d)
		}
	}
	return remote, local
}

func localAgentStatus(a *app) (label, body string, ok bool) {
	switch {
	case !a.localAgent.Configured:
		return "Unavailable", "DeskPeer could not start local sharing on this PC.", false
	case !a.localAgent.Registered:
		return "Starting", "DeskPeer is preparing this PC for remote access.", false
	case !a.localAgent.accountMatches(a.user.Email):
		return "Account changed", "Restart DeskPeer to reconnect this PC to the current account.", false
	default:
		if _, ok := a.localDevice(); !ok {
			return "Syncing", "This PC is connecting to your account.", false
		}
		return "Ready", "This PC is available from your other devices and remote codes.", true
	}
}

func detailMeta(c *ui.Context, p palette, label, value string) {
	ui.Column(c).Grow(1).Gap(3).Children(func() {
		tText(c, label).FontSize(11).TextColor(p.TextMuted)
		ui.Text(c, value).FontSize(12.5).FontWeight(600).TextColor(p.Text).TruncateMiddle().Tooltip(value)
	})
}

func deviceInitial(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "?"
	}
	return string([]rune(name)[0])
}
