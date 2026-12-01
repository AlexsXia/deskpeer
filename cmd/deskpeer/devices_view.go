package main

import (
	"fmt"
	"os"
	"runtime"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/unattended"
)

func (a *app) devicesView(c *ui.Context, p palette) {
	ui.Column(c).Fill().Background(p.WindowBG).Children(func() {
		windowTitleBar(c, a, p, workspaceLabel(a.activeNav), func() {
			if a.hasUpdateBadge() {
				a.updateBadge(c, p)
			}
			ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Width(6).Height(6).Radius(3).Background(p.Accent)
				tText(c, "Synced").FontSize(10.5).TextColor(p.TextMuted)
			})
			accountHeaderChip(c, p, a.user.Email)
		})
		ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)
		a.hostSessionBanner(c, p)

		ui.Row(c).Grow(1).WidthPercent(100).MinHeight(0).Children(func() {
			a.desktopSidebar(c, p, false)
			a.workspaceContent(c, p)
			if a.activeNav == navWorkspace {
				a.deviceInspector(c, p)
			}
		})

		if a.status != "" {
			ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)
			ui.Row(c).Height(25).Padding(0, 20).AlignItems(ui.Center).Background(p.TopBarBG).Children(func() {
				tText(c, a.status).FontSize(10.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
			})
		}
	})
}

func (a *app) workspaceContent(c *ui.Context, p palette) {
	ui.Column(c).Grow(1).HeightPercent(100).MinWidth(0).Background(p.WindowBG).Children(func() {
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
	})
}

func workspaceLabel(nav int) string {
	switch nav {
	case navQuickConnect:
		return "Remote code"
	case navLocalHost:
		return "Local PC"
	case navSettings:
		return "Settings"
	default:
		return "My devices"
	}
}

func (a *app) desktopSidebar(c *ui.Context, p palette, guest bool) {
	width := float32(204)
	if w, _ := c.Size(); w < 1100 {
		width = 192
	}
	remote, _ := splitRemoteAndLocal(a.visibleDevices(), a.isLocalDevice)

	ui.Column(c).
		Width(width).
		HeightPercent(100).
		Shrink(0).
		Padding(12, 10, 10, 10).
		Gap(3).
		Background(p.SidebarBG).
		Border(1, p.Border).
		Children(func() {
			tText(c, "Workspace").FontSize(9.5).FontWeight(650).LetterSpacing(0.5).TextColor(p.TextMuted).Padding(0, 8, 3, 8)
			deviceCount := ""
			if !guest {
				deviceCount = fmt.Sprintf("%d", len(remote))
			}
			sidebarNavItem(c, p, monitorSVG, workspaceNavLabel(guest, navWorkspace), deviceCount, a.activeNav == navWorkspace, func() {
				a.selectNav(navWorkspace)
			})
			sidebarNavItem(c, p, linkSVG, "Remote code", "", a.activeNav == navQuickConnect, func() {
				a.selectNav(navQuickConnect)
			})
			sidebarNavItem(c, p, laptopSVG, "Local PC", "", a.activeNav == navLocalHost, func() {
				a.selectNav(navLocalHost)
			})
			sidebarNavItem(c, p, settingsSVG, "Settings", "", a.activeNav == navSettings, func() {
				a.selectNav(navSettings)
			})

			ui.Box(c).Grow(1)
			ui.Box(c).Height(1).WidthPercent(100).Background(p.Border).Margin(0, 6, 8, 6)
			if guest {
				ui.Row(c).Padding(5, 7).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Width(7).Height(7).Radius(4).Background(p.Warning).Shrink(0)
					ui.Column(c).Grow(1).Gap(1).Children(func() {
						tText(c, "Guest mode").FontSize(10.5).FontWeight(600).TextColor(p.Text).SingleLine()
						tText(c, "Temporary access").FontSize(9.5).TextColor(p.TextMuted).SingleLine()
					})
				})
			} else {
				_, body, ok := localAgentStatus(a)
				ui.Row(c).Padding(5, 7).Gap(8).AlignItems(ui.Center).Children(func() {
					iconWell(c, p, shieldSVG, 28, ok)
					ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
						title := "This PC"
						if ok {
							title = "This PC is ready"
						}
						tText(c, title).FontSize(10.5).FontWeight(600).TextColor(p.Text).SingleLine()
						detail := tr(body)
						if ok {
							detail = tr("Available for remote control.")
						}
						ui.Text(c, detail).FontSize(9).TextColor(p.TextMuted).SingleLine().TruncateMiddle().Tooltip(detail)
					})
					ui.Box(c).Width(6).Height(6).Radius(3).Background(localAgentDot(p, ok)).Shrink(0)
				})
			}
		})
}

func workspaceNavLabel(guest bool, nav int) string {
	if guest && nav == navWorkspace {
		return "Sign in"
	}
	switch nav {
	case navQuickConnect:
		return "Remote code"
	case navLocalHost:
		return "Local PC"
	case navSettings:
		return "Settings"
	default:
		return "Devices"
	}
}

func sidebarNavItem(c *ui.Context, p palette, icon *ui.SVG, label, count string, active bool, onClick func()) {
	item := ui.ButtonBase(c).
		WidthPercent(100).
		Height(34).
		Padding(0, 9).
		Radius(7).
		Gap(8).
		AlignItems(ui.Center).
		Shrink(0)
	item.Label(tr(label))
	if active {
		item.Background(p.CardBG)
		item.Border(1, p.Border)
	} else if item.Pressed() {
		item.Background(p.SurfacePressed)
	} else if item.Hovered() {
		item.Background(p.FlatNavHoverBG)
	}
	item.Justify(ui.Start)
	item.Children(func() {
		iconColor := p.TextMuted
		textColor := p.Text
		weight := 500
		if active {
			iconColor = p.AccentOnSurface
			weight = 600
		}
		ui.Icon(c, icon).Size(15, 15).TextColor(iconColor)
		ui.Text(c, tr(label)).FontSize(11.5).FontWeight(weight).TextColor(textColor).SingleLine().TruncateMiddle()
		if count != "" && count != "0" {
			ui.Box(c).Grow(1)
			ui.Text(c, count).FontSize(9.5).TextColor(p.TextMuted)
		}
	})
	if item.Clicked() && onClick != nil {
		onClick()
	}
}

func accountHeaderChip(c *ui.Context, p palette, email string) {
	ui.Column(c).
		Width(26).
		Height(26).
		Radius(13).
		Background(p.AccentSoft).
		Border(1, p.Border).
		Center().
		Shrink(0).
		Tooltip(email).
		Children(func() {
			ui.Text(c, deviceInitial(email)).FontSize(9.5).FontWeight(700).TextColor(p.AccentOnSurface)
		})
}

func headerIconButton(c *ui.Context, p palette, icon *ui.SVG, label string, onClick func()) {
	translated := tr(label)
	btn := ui.ButtonBase(c).
		Label(translated).
		Tooltip(translated).
		Width(28).
		Height(28).
		Radius(7).
		Center().
		Shrink(0)
	if btn.Pressed() {
		btn.Background(p.SurfacePressed)
	} else if btn.Hovered() {
		btn.Background(p.FlatNavHoverBG)
	}
	btn.Children(func() {
		ui.Icon(c, icon).Size(14, 14).TextColor(p.TextMuted)
	})
	if btn.Clicked() && onClick != nil {
		onClick()
	}
}

func (a *app) devicesWorkspace(c *ui.Context, p palette) {
	a.connectMode = 0
	if a.unattendedConnect {
		a.connectMode = 1
	}

	allVisible := a.visibleDevices()
	allRemote, _ := splitRemoteAndLocal(allVisible, a.isLocalDevice)
	filtered := filterDevices(allVisible, a.deviceQuery)
	remote, _ := splitRemoteAndLocal(filtered, a.isLocalDevice)
	sort.SliceStable(remote, func(i, j int) bool {
		if a.deviceSortByName {
			return strings.ToLower(remote[i].Name) < strings.ToLower(remote[j].Name)
		}
		if remote[i].Online != remote[j].Online {
			return remote[i].Online
		}
		return remote[i].LastSeenAt > remote[j].LastSeenAt
	})

	ui.Column(c).Fill().Background(p.WindowBG).Children(func() {
		ui.Row(c).WidthPercent(100).Padding(19, 20, 13, 20).Gap(12).AlignItems(ui.End).Children(func() {
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
				tText(c, "My devices").FontSize(21).FontWeight(650).LetterSpacing(-0.3).TextColor(p.Text)
				subtitle := trf("%d remote devices", len(allRemote))
				if label, _, ok := localAgentStatus(a); ok {
					subtitle += " · " + tr(label)
				}
				tText(c, subtitle).FontSize(11.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
			})
			craftedSearchField(c, p, &a.deviceQuery, "Search devices", "Search devices…").Width(210).Shrink(0)
			headerIconButton(c, p, refreshSVG, "Refresh", a.refreshDevices)
			toolbarIconButton(c, p, plusSVG, "Add", func() {
				a.status = tr("Install DeskPeer and sign in on another computer to add it to this list.")
			})
		})
		ui.Row(c).WidthPercent(100).Padding(0, 20, 11, 20).Gap(10).AlignItems(ui.Center).Children(func() {
			if craftedSegmented(c, p, &a.connectMode, tr("Connection mode"), "Direct", "Unattended") {
				a.unattendedConnect = a.connectMode == 1
				if !a.unattendedConnect {
					a.unattendedPassword = ""
					a.sessionAuthErr = ""
				}
			}
			if craftedSegmented(c, p, &a.transportMode, tr("Transport"), "P2P", "TURN relay") {
				if a.transportMode == 1 {
					a.status = tr("TURN relay selected manually")
				} else {
					a.status = tr("P2P only; TURN is disabled")
				}
			}
			ui.Box(c).Grow(1)
			sortLabel := "Recent first"
			if a.deviceSortByName {
				sortLabel = "Name"
			}
			toolbarIconButton(c, p, sortSVG, sortLabel, func() {
				a.deviceSortByName = !a.deviceSortByName
			})
		})
		ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)

		ui.Scroll(c).Grow(1).WidthPercent(100).Children(func() {
			ui.Column(c).WidthPercent(100).Padding(14, 20, 18, 20).Gap(12).Children(func() {
				if a.unattendedConnect {
					unattendedConnectCard(c, a, p)
				}
				if a.err != "" && a.err != a.sessionAuthErr {
					errorBanner(c, p, "", a.err)
				}

				ui.Row(c).WidthPercent(100).Gap(8).AlignItems(ui.Center).Children(func() {
					tText(c, "Remote devices").FontSize(12.5).FontWeight(650).TextColor(p.Text)
					pillBadge(c, p, fmt.Sprintf("%d", len(remote)), badgeNeutral)
					ui.Box(c).Grow(1)
					if a.deviceQuery != "" {
						secondaryButton(c, p, "Clear search", closeSVG, false, func() {
							a.deviceQuery = ""
						}).Height(28)
					}
				})

				switch {
				case len(allRemote) == 0:
					deviceEmptyCard(c, a, p)
				case len(remote) == 0:
					filteredEmptyCard(c, a, p)
				default:
					ui.Column(c).
						WidthPercent(100).
						Background(p.CardBG).
						Border(1, p.Border).
						Radius(10).
						Children(func() {
							for index, device := range remote {
								if index > 0 {
									ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)
								}
								remoteDeviceRow(c, a, p, device)
							}
						})
				}

				remoteCodeStrip(c, a, p)
			})
		})
	})
}

func remoteCodeStrip(c *ui.Context, a *app, p palette) {
	ui.Row(c).
		WidthPercent(100).
		Padding(9, 12).
		Gap(11).
		AlignItems(ui.Center).
		Background(p.CardBG).
		Border(1, p.Border).
		Radius(8).
		Children(func() {
			iconWell(c, p, linkSVG, 31, true)
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
				tText(c, "Connect with a remote code").FontSize(11.5).FontWeight(620).TextColor(p.Text)
				tText(c, "No DeskPeer account is required. The shared PC must approve the connection.").FontSize(10).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
			})
			ui.Row(c).Gap(4).Shrink(0).Children(func() {
				for range 3 {
					ui.Column(c).
						Width(28).
						Height(25).
						Center().
						Background(p.InputBG).
						Border(1, p.Border).
						Radius(5).
						Children(func() {
							ui.Text(c, "•••").FontSize(8).FontWeight(600).TextColor(p.TextMuted)
						})
				}
			})
			secondaryButton(c, p, "Enter code", arrowRightSVG, false, func() {
				a.selectNav(navQuickConnect)
			}).Height(29)
		})
}

func unattendedConnectCard(c *ui.Context, a *app, p palette) {
	elevatedCard(c, p, 10, 12, 8, func() {
		ui.Row(c).WidthPercent(100).Gap(11).AlignItems(ui.Center).Children(func() {
			iconWell(c, p, keySVG, 32, true)
			ui.Column(c).Width(250).Shrink(0).Children(func() {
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
				tText(c, "Encrypts the unattended PIN to the target device's X25519 key with no local prompt.").FontSize(10.5).LineHeight(1.4).TextColor(p.TextMuted)
				if a.sessionAuthErr != "" {
					tText(c, a.sessionAuthErr).FontSize(10.5).TextColor(p.Danger)
				}
			})
		})
	})
}

func deviceEmptyCard(c *ui.Context, a *app, p palette) {
	elevatedCard(c, p, 28, 24, 10, func() {
		ui.Column(c).WidthPercent(100).AlignItems(ui.Center).Gap(8).Children(func() {
			iconWell(c, p, monitorSVG, 42, true)
			tText(c, "No remote devices yet").FontSize(14.5).FontWeight(650).TextColor(p.Text)
			ui.Box(c).MaxWidth(460).Children(func() {
				tText(c, "Install DeskPeer and sign in with the same account on another computer to control it from here in one click.").FontSize(11.5).LineHeight(1.45).TextColor(p.TextMuted)
			})
			secondaryButton(c, p, "Refresh devices", refreshSVG, a.busy, a.refreshDevices)
		})
	})
}

func filteredEmptyCard(c *ui.Context, a *app, p palette) {
	elevatedCard(c, p, 24, 22, 8, func() {
		ui.Column(c).WidthPercent(100).AlignItems(ui.Center).Gap(7).Children(func() {
			tText(c, "No matching devices").FontSize(14).FontWeight(600).TextColor(p.Text)
			tText(c, "Try another keyword or clear the search filter.").FontSize(11).TextColor(p.TextMuted)
			secondaryButton(c, p, "Clear search", closeSVG, false, func() {
				a.deviceQuery = ""
			})
		})
	})
}

func remoteDeviceRow(c *ui.Context, a *app, p palette, device client.Device) {
	selected := device.ID == a.selected
	row := ui.ButtonBase(c).
		Label(device.Name).
		WidthPercent(100).
		Height(59).
		Padding(0, 10).
		Gap(10).
		AlignItems(ui.Center)
	if selected {
		row.Background(p.AccentSoft)
	} else if row.Pressed() {
		row.Background(p.SurfacePressed)
	} else if row.Hovered() {
		row.Background(p.SurfaceSubtle)
	}
	row.Children(func() {
		iconWell(c, p, deviceIcon(device.Platform), 31, selected)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, device.Name).FontSize(12.5).FontWeight(620).TextColor(p.Text).SingleLine().TruncateMiddle().Tooltip(device.Name)
			meta := devicePlatformLabel(device.Platform) + " · " + tr("Last seen") + " " + formatTimestamp(device.LastSeenAt)
			ui.Text(c, meta).FontSize(10.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
		})
		ui.Text(c, "P2P · E2EE").Width(68).Shrink(0).FontSize(10).TextColor(p.TextMuted).SingleLine()
		deviceOnlineStatus(c, p, device.Online)
		ui.Icon(c, chevronRightSVG).Size(14, 14).TextColor(p.TextMuted)
	})
	if row.Clicked() {
		a.selected = device.ID
		a.expandedDeviceID = ""
	}
}

func deviceOnlineStatus(c *ui.Context, p palette, online bool) {
	dotColor := p.TextMuted
	label := "Offline"
	textColor := p.TextMuted
	if online {
		dotColor = p.Success
		label = "Online"
		textColor = p.Text
	}
	ui.Row(c).Gap(5).AlignItems(ui.Center).Shrink(0).Children(func() {
		ui.Box(c).Width(6).Height(6).Radius(3).Background(dotColor)
		tText(c, label).FontSize(10).TextColor(textColor).SingleLine()
	})
}

func (a *app) deviceInspector(c *ui.Context, p palette) {
	width := float32(276)
	if w, _ := c.Size(); w < 1100 {
		width = 264
	}
	remote, _ := splitRemoteAndLocal(a.visibleDevices(), a.isLocalDevice)

	ui.Column(c).
		Width(width).
		HeightPercent(100).
		Shrink(0).
		Background(p.SidebarBG).
		Border(1, p.Border).
		Children(func() {
			device, ok := selectedRemoteDevice(remote, a.selected)
			if !ok {
				ui.Column(c).Fill().Padding(16).Gap(10).Center().Children(func() {
					iconWell(c, p, monitorSVG, 40, false)
					tText(c, "Select a device").FontSize(13).FontWeight(600).TextColor(p.Text)
					tText(c, "Choose a remote computer to see its details.").FontSize(10.5).LineHeight(1.4).TextColor(p.TextMuted)
				})
				return
			}

			ui.Row(c).WidthPercent(100).Padding(15, 13, 11, 13).Gap(9).AlignItems(ui.Center).Children(func() {
				iconWell(c, p, deviceIcon(device.Platform), 32, true)
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(1).Children(func() {
					ui.Text(c, device.Name).FontSize(12.5).FontWeight(650).TextColor(p.Text).SingleLine().TruncateMiddle().Tooltip(device.Name)
					ui.Text(c, devicePlatformLabel(device.Platform)).FontSize(10).TextColor(p.TextMuted).SingleLine()
				})
				deviceOnlineStatus(c, p, device.Online)
			})
			ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)

			ui.Scroll(c).Grow(1).WidthPercent(100).Children(func() {
				ui.Column(c).WidthPercent(100).Padding(12, 13, 12, 13).Gap(11).Children(func() {
					devicePreviewPanel(c, a, p, device)
					ui.Column(c).WidthPercent(100).Gap(6).Children(func() {
						inspectorMeta(c, p, "Device ID", shortID(device.ID))
						inspectorMeta(c, p, "Last seen", formatTimestamp(device.LastSeenAt))
						inspectorMeta(c, p, "Connection", tr("P2P direct · TURN manual"))
						inspectorMeta(c, p, "Security", "DTLS-SRTP · Ed25519")
					})
					ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)
					ui.Column(c).WidthPercent(100).Gap(4).Children(func() {
						tText(c, "Recent activity").FontSize(9.5).FontWeight(650).LetterSpacing(0.45).TextColor(p.TextMuted)
						inspectorActivity(c, p, clockSVG, "Last seen", formatTimestamp(device.LastSeenAt))
						inspectorActivity(c, p, checkSVG, "Registered", formatTimestamp(device.CreatedAt))
						inspectorActivity(c, p, shieldSVG, "Device key", "Ed25519 · DTLS-SRTP")
					})
				})
			})

			ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)
			if !device.Online {
				ui.Row(c).WidthPercent(100).Padding(8, 13, 0, 13).Children(func() {
					tText(c, "Device is offline").FontSize(10.5).TextColor(p.TextMuted)
				})
			}
			ui.Row(c).WidthPercent(100).Padding(11, 13, 11, 13).Gap(7).AlignItems(ui.Center).Children(func() {
				label := "Connect now"
				if a.unattendedConnect {
					label = "Connect unattended"
				}
				primaryButton(c, p, label, playSVG, a.busy || a.session != nil || !device.Online, func() {
					a.selected = device.ID
					a.startSession()
				}).Grow(1).Height(33)
				headerIconButton(c, p, copySVG, "Copy Device ID", func() {
					a.copyDeviceID(device.ID)
				})
				deviceMoreButton(c, a, p, device)
			})
		})
}

func devicePreviewPanel(c *ui.Context, a *app, p palette, device client.Device) {
	preview, hasPreview := a.devicePreview(device.ID)
	live := a.session != nil && a.session.targetID == device.ID
	panel := ui.Column(c).
		WidthPercent(100).
		Height(146).
		Background(p.StageBG).
		Border(1, p.BorderStrong).
		Radius(8).
		Clip().
		Children(func() {
			if hasPreview {
				ui.Box(c).Grow(1).WidthPercent(100).Clip().Children(func() {
					ui.Image(c, preview.Bitmap).
						Fill().
						Fit(ui.Cover).
						Role(ui.RoleImage).
						Label(tr("Last remote screen captured on this controller."))
				})
			} else {
				ui.Column(c).Grow(1).WidthPercent(100).Center().Gap(6).Children(func() {
					ui.Icon(c, monitorSVG).Size(38, 38).TextColor(p.OverlayText)
					tText(c, "No recent screen yet").FontSize(9).TextColor(ui.RGBA(248, 245, 237, 0.62)).SingleLine()
					tText(c, "Connect once to capture the last screen.").FontSize(8.5).TextColor(ui.RGBA(248, 245, 237, 0.50)).SingleLine()
				})
			}
			ui.Row(c).
				WidthPercent(100).
				Height(25).
				Padding(0, 7).
				Gap(6).
				AlignItems(ui.Center).
				Background(ui.RGBA(0, 0, 0, 0.64)).
				Children(func() {
					if hasPreview {
						dot := ui.RGBA(248, 245, 237, 0.55)
						if live {
							dot = p.Accent
						}
						ui.Box(c).Width(6).Height(6).Radius(3).Background(dot).Shrink(0)
						if live {
							tText(c, "Live screen").FontSize(8.5).FontWeight(600).TextColor(p.OverlayText)
						} else {
							tText(c, "Last screen").FontSize(8.5).FontWeight(600).TextColor(p.OverlayText)
						}
						ui.Text(c, "· "+preview.CapturedAt.Local().Format("15:04")).FontSize(8.5).TextColor(ui.RGBA(248, 245, 237, 0.62))
					} else {
						tText(c, "P2P").FontSize(8.5).FontWeight(600).TextColor(p.OverlayText)
						ui.Text(c, "E2EE").FontSize(8.5).TextColor(ui.RGBA(248, 245, 237, 0.62))
					}
					ui.Box(c).Grow(1)
					tText(c, "Up to 60 fps").FontSize(8.5).TextColor(p.OverlayText)
				})
		})
	panel.Tooltip(tr("Last remote screen captured on this controller."))
}

func inspectorActivity(c *ui.Context, p palette, icon *ui.SVG, label, value string) {
	ui.Row(c).WidthPercent(100).Gap(7).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, icon).Size(13, 13).TextColor(p.TextMuted)
		ui.Text(c, tr(label)).FontSize(10).TextColor(p.TextMuted)
		ui.Box(c).Grow(1)
		ui.Text(c, value).FontSize(9.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle().Tooltip(value)
	})
}

func deviceMoreButton(c *ui.Context, a *app, p palette, device client.Device) {
	btn := ui.ButtonBase(c).
		Label(tr("More")).
		Tooltip(tr("More")).
		Width(28).
		Height(28).
		Radius(7).
		Center().
		Shrink(0)
	if btn.Pressed() {
		btn.Background(p.SurfacePressed)
	} else if btn.Hovered() {
		btn.Background(p.FlatNavHoverBG)
	}
	btn.Children(func() {
		ui.Icon(c, moreSVG).Size(15, 15).TextColor(p.TextMuted)
	})
	btn.PopoverMenuButton(func(m *ui.Menu) {
		if m.Item(tr("Copy Device ID")).Chosen() {
			a.copyDeviceID(device.ID)
		}
		if m.Item(tr("Refresh")).Chosen() {
			a.refreshDevices()
		}
		if m.Item(tr("Settings")).Chosen() {
			a.selectNav(navSettings)
		}
		if m.Item(tr("Remove device")).Chosen() {
			a.deleteDevice(device.ID)
		}
	})
}

func inspectorMeta(c *ui.Context, p palette, label, value string) {
	ui.Row(c).WidthPercent(100).Gap(8).AlignItems(ui.Start).Children(func() {
		ui.Text(c, tr(label)).Width(67).Shrink(0).FontSize(9.5).TextColor(p.TextMuted)
		ui.Text(c, value).Grow(1).Shrink(1).MinWidth(0).FontSize(10.5).FontWeight(550).TextColor(p.Text).SingleLine().TruncateMiddle().Tooltip(value)
	})
}

func selectedRemoteDevice(devices []client.Device, selected string) (client.Device, bool) {
	for _, device := range devices {
		if device.ID == selected {
			return device, true
		}
	}
	if len(devices) > 0 {
		return devices[0], true
	}
	return client.Device{}, false
}

func deviceIcon(platform string) *ui.SVG {
	switch strings.ToLower(strings.TrimSpace(platform)) {
	case "darwin", "macos":
		return laptopSVG
	default:
		return monitorSVG
	}
}

func devicePlatformLabel(platform string) string {
	switch strings.ToLower(strings.TrimSpace(platform)) {
	case "windows":
		return "Windows"
	case "darwin", "macos":
		return "macOS"
	case "linux":
		return "Linux"
	default:
		if strings.TrimSpace(platform) == "" {
			return tr("Desktop")
		}
		return platform
	}
}

func localAgentDot(p palette, ok bool) ui.Color {
	if ok {
		return p.Accent
	}
	return p.Warning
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

func localHostName() string {
	if h, err := os.Hostname(); err == nil && strings.TrimSpace(h) != "" {
		return h
	}
	return tr("This PC")
}

func localPlatformLabel() string {
	if runtime.GOOS == "darwin" {
		return "macOS"
	}
	if runtime.GOOS == "windows" {
		return "Windows"
	}
	return runtime.GOOS
}

func detailMeta(c *ui.Context, p palette, label, value string) {
	ui.Column(c).Grow(1).Gap(3).Children(func() {
		tText(c, label).FontSize(10.5).TextColor(p.TextMuted)
		ui.Text(c, value).FontSize(12).FontWeight(600).TextColor(p.Text).TruncateMiddle().Tooltip(value)
	})
}

func deviceInitial(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "?"
	}
	return string([]rune(name)[0])
}
