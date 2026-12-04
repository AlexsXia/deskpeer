package main

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/client"
)

func (a *app) devicesView(c *ui.Context, p palette) {
	ui.Column(c).Fill().Background(p.WindowBG).Children(func() {
		windowTitleBar(c, a, p, workspaceLabel(a.activeNav), nil)
		ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)
		a.hostSessionBanner(c, p)

		ui.Row(c).Grow(1).WidthPercent(100).MinHeight(0).Children(func() {
			switch a.activeNav {
			case navFleet:
				a.fleetMatrixView(c, p)
			case navQuickConnect:
				a.quickConnectView(c, p)
			case navLocalHost:
				a.localHostView(c, p)
			case navSettings:
				a.settingsView(c, p)
			default:
				a.workbenchView(c, p)
			}
		})

		a.bottomTelemetryBar(c, p)
	})
}

func (a *app) guestView(c *ui.Context, p palette) {
	ui.Column(c).Fill().Background(p.WindowBG).Children(func() {
		windowTitleBar(c, a, p, workspaceNavLabel(true, a.activeNav), nil)
		ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)
		a.hostSessionBanner(c, p)

		ui.Row(c).Grow(1).WidthPercent(100).MinHeight(0).Children(func() {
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

		a.bottomTelemetryBar(c, p)
	})
}

func (a *app) filteredWorkbenchDevices() []client.Device {
	allVisible := a.visibleDevices()
	remote, _ := splitRemoteAndLocal(allVisible, a.isLocalDevice)
	filtered := filterDevices(remote, a.deviceQuery)
	out := make([]client.Device, 0, len(filtered))
	for _, d := range filtered {
		if a.fleetStatusFilter == 1 && !d.Online {
			continue
		}
		if a.fleetStatusFilter == 2 && !d.Favorite {
			continue
		}
		out = append(out, d)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if a.deviceSortByName {
			return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
		}
		if out[i].Favorite != out[j].Favorite {
			return out[i].Favorite
		}
		if out[i].Online != out[j].Online {
			return out[i].Online
		}
		return out[i].LastSeenAt > out[j].LastSeenAt
	})
	return out
}

// workbenchView implements D01: 12T 3-Column Optical Jumper Workbench.
func (a *app) workbenchView(c *ui.Context, p palette) {
	a.connectMode = 0
	if a.unattendedConnect {
		a.connectMode = 1
	}

	allRemote, _ := splitRemoteAndLocal(a.visibleDevices(), a.isLocalDevice)
	remote := a.filteredWorkbenchDevices()
	selectedDev, hasSelected := selectedRemoteDevice(remote, a.selected)
	if !hasSelected {
		selectedDev, hasSelected = selectedRemoteDevice(allRemote, a.selected)
	}
	onlineCount := 0
	favCount := 0
	for _, d := range allRemote {
		if d.Online {
			onlineCount++
		}
		if d.Favorite {
			favCount++
		}
	}

	leftWidth := float32(316)
	corridorWidth := float32(156)
	if w, _ := c.Size(); w > 0 && w < 1140 {
		leftWidth = 286
		corridorWidth = 132
	}

	// Reset hover when not hovering left column
	hoveredNow := ""

	ui.Row(c).Fill().Background(p.WindowBG).Children(func() {
		// LEFT COLUMN: Local Origin Share Card + Quick Dial + Dense Fleet List
		ui.Column(c).
			Width(leftWidth).
			HeightPercent(100).
			Shrink(0).
			Background(p.SidebarBG).
			Border(1, p.Border).
			Children(func() {
				// 1. Compact Local Origin Share Code Strip + Quick Dial
				a.workbenchLocalOriginCard(c, p)
				ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)

				// 2. Fleet Header + Compact Search + Filter Chips
				ui.Column(c).WidthPercent(100).Padding(8, 10).Gap(6).Children(func() {
					ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(6).Children(func() {
						ui.Box(c).Width(6).Height(6).Radius(3).Background(p.Accent)
						tText(c, "Managed Fleet").FontSize(11).FontWeight(700).TextColor(p.Text)
						ui.Box(c).Grow(1)
						ui.Text(c, trf("%d online / %d", onlineCount, len(allRemote))).FontSize(10).FontWeight(600).TextColor(p.TextMuted)
					})

					autoFocus := a.searchFocusRequested
					a.searchFocusRequested = false
					ui.Row(c).WidthPercent(100).Gap(5).AlignItems(ui.Center).Children(func() {
						craftedSearchFieldFocus(c, p, &a.deviceQuery, "Search devices", "Search devices…", autoFocus).Grow(1).Height(29)
						sortBtnLabel := "Name"
						if !a.deviceSortByName {
							sortBtnLabel = "Recent first"
						}
						headerIconButton(c, p, sortSVG, sortBtnLabel, func() {
							a.deviceSortByName = !a.deviceSortByName
						})
					})

					ui.Row(c).WidthPercent(100).Gap(4).AlignItems(ui.Center).Children(func() {
						filterChip(c, p, fmt.Sprintf("%s %d", tr("All"), len(allRemote)), a.fleetStatusFilter == 0, func() { a.fleetStatusFilter = 0 }).Padding(0, 8).Height(23)
						filterChip(c, p, fmt.Sprintf("%s %d", tr("Online"), onlineCount), a.fleetStatusFilter == 1, func() { a.fleetStatusFilter = 1 }).Padding(0, 8).Height(23)
						filterChip(c, p, fmt.Sprintf("%s %d", tr("Favorites"), favCount), a.fleetStatusFilter == 2, func() { a.fleetStatusFilter = 2 }).Padding(0, 8).Height(23)
					})
				})
				ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)

				// 3. Scrollable Dense Device Rail (tracks fleetScroll & hoveredDeviceID)
				scroll := ui.Scroll(c).Grow(1).WidthPercent(100).TrackScroll(&a.fleetScroll)
				scroll.Children(func() {
					ui.Column(c).WidthPercent(100).Gap(0).Children(func() {
						if len(remote) == 0 {
							return
						}
						for _, d := range remote {
							isSel := d.ID == selectedDev.ID
							row := workbenchDeviceCard(c, p, d, isSel, a.signalRTTMs)
							if row.Hovered() {
								hoveredNow = d.ID
							}
							if row.Clicked() {
								a.selected = d.ID
								a.expandedDeviceID = ""
								a.unattendedPassword = ""
								a.sessionAuthErr = ""
							}
						}
					})
				})
				a.hoveredDeviceID = hoveredNow

				// 4. Bottom Rail Footer
				ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)
				ui.Row(c).WidthPercent(100).Height(28).Padding(0, 10).AlignItems(ui.Center).Children(func() {
					startIdx := 0
					if len(remote) > 0 {
						startIdx = 1
					}
					ui.Text(c, trf("Showing %d–%d / %d", startIdx, len(remote), len(allRemote))).FontSize(10).TextColor(p.TextMuted)
					ui.Box(c).Grow(1)
					headerIconButton(c, p, refreshSVG, "Refresh", a.refreshDevices)
				})
			})

		// CENTER COLUMN: Compact Native GPU Optical Corridor (only when a remote device is present/selected)
		rightLeftPad := float32(0)
		if hasSelected {
			a.opticalCorridor(c, p, corridorWidth)
		} else {
			rightLeftPad = 10
		}

		// RIGHT COLUMN: Edge-to-Edge Full-Height Target Stage (Stitch D01)
		ui.Column(c).Grow(1).HeightPercent(100).MinWidth(0).Padding(8, 10, 8, rightLeftPad).Children(func() {
			if a.err != "" && a.err != a.sessionAuthErr {
				errorBanner(c, p, "", a.err)
				ui.Box(c).Height(8)
			}
			if !hasSelected {
				ui.Column(c).Fill().Center().Children(func() {
					ui.Column(c).WidthPercent(100).MaxWidth(420).Children(func() {
						if len(allRemote) == 0 {
							deviceEmptyCard(c, a, p)
						} else {
							filteredEmptyCard(c, a, p)
						}
					})
				})
				return
			}
			a.workbenchTargetStage(c, p, selectedDev)
		})
	})
	a.confirmDeleteDeviceModal(c, p)
}

func (a *app) workbenchMobileStage(c *ui.Context, p palette, device client.Device) {
	ui.Column(c).
		Fill().
		Background(p.CardBG).
		Border(1, p.Border).
		Radius(10).
		Clip().
		Children(func() {
			ui.Row(c).WidthPercent(100).Height(48).Padding(0, 12).Gap(8).AlignItems(ui.Center).Background(p.CardBG).Shrink(0).Children(func() {
				dot := p.TextMuted
				if device.Online {
					dot = p.Success
				}
				ui.Box(c).Width(8).Height(8).Radius(4).Background(dot).Shrink(0)
				ui.Column(c).Gap(1).MinWidth(0).Shrink(1).Children(func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, device.Name).FontSize(13.5).FontWeight(700).TextColor(p.Text).SingleLine().TruncateMiddle()
						if strings.TrimSpace(device.GroupName) != "" {
							rawPillBadge(c, p, strings.TrimSpace(device.GroupName), badgeAccent)
						}
					})
					ui.Text(c, devicePlatformLabel(device.Platform)).FontSize(10).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
				})
				ui.Box(c).Grow(1)
				if device.Online {
					pillBadge(c, p, "Online", badgeSuccess)
				} else {
					pillBadge(c, p, "Offline", badgeNeutral)
				}
				deviceMoreButton(c, a, p, device)
			})
			ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)

			ui.Column(c).WidthPercent(100).Grow(1).Center().Padding(24).Gap(12).Children(func() {
				iconWell(c, p, smartphoneSVG, 48, device.Online)
				ui.Text(c, device.Name+" · "+devicePlatformLabel(device.Platform)).FontSize(15).FontWeight(700).TextColor(p.Text)
				ui.Row(c).Padding(8, 14).Radius(8).Gap(8).AlignItems(ui.Center).Background(p.SurfaceSubtle).Border(1, p.Border).Children(func() {
					ui.Icon(c, smartphoneSVG).Size(15, 15).TextColor(p.TextMuted).Shrink(0)
					tText(c, "Phone / tablet remote control is not supported yet").FontSize(12).TextColor(p.TextMuted)
				})
			})
		})
}

func (a *app) workbenchLocalOriginCard(c *ui.Context, p palette) {
	state := a.guestShare
	active := state.Code != "" && !state.Expired(time.Now())
	ui.Column(c).WidthPercent(100).Padding(9, 10).Gap(6).Background(p.CardBG).Children(func() {
		ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Box(c).Width(7).Height(7).Radius(4).Background(localAgentDot(p, active)).Shrink(0)
			ui.Text(c, trf("Local · %s", localHostName())).FontSize(11.5).FontWeight(700).TextColor(p.Text).SingleLine().TruncateMiddle().Grow(1)
			secondaryButton(c, p, "Remote code", linkSVG, false, func() {
				a.selectNav(navQuickConnect)
			}).Height(24).PaddingX(8)
		})
	})
}

func workbenchDeviceCard(c *ui.Context, p palette, device client.Device, selected bool, rttMs int) ui.Element {
	bg := p.SidebarBG
	barColor := ui.Transparent
	hovered := false
	row := ui.ButtonBase(c).
		Label(device.Name).
		WidthPercent(100).
		Height(56).
		Padding(0, 10, 0, 0).
		AlignItems(ui.Center)
	if selected {
		bg = p.AccentSoft
		barColor = p.Accent
	} else if row.Hovered() {
		bg = p.SurfaceHover
		barColor = p.Amethyst
		hovered = true
	}
	row.Background(bg)

	row.Children(func() {
		ui.Column(c).Fill().Children(func() {
			ui.Row(c).WidthPercent(100).Grow(1).AlignItems(ui.Center).Children(func() {
				// 3px Left Active/Hover Indicator Bar
				ui.Box(c).Width(3).HeightPercent(100).Background(barColor).Shrink(0)
				ui.Column(c).Grow(1).MinWidth(0).Padding(0, 2, 0, 9).Gap(3).Children(func() {
					ui.Row(c).WidthPercent(100).Gap(5).AlignItems(ui.Center).Children(func() {
						dot := p.TextMuted
						if device.Online {
							dot = p.Success
						}
						ui.Box(c).Width(6).Height(6).Radius(3).Background(dot).Shrink(0)
						ui.Icon(c, deviceIcon(device.Platform)).Size(12, 12).TextColor(p.TextMuted).Shrink(0)
						ui.Text(c, device.Name).FontSize(12).FontWeight(700).TextColor(p.Text).SingleLine().TruncateMiddle().Tooltip(device.Name)
						if device.Favorite {
							ui.Text(c, "★").FontSize(10.5).TextColor(p.Accent)
						}
						if selected && isRemoteControllableDevice(device) {
							ui.Box(c).Padding(1, 5).Radius(4).Background(p.AccentSoft).Border(1, p.AccentSoftBorder).Children(func() {
								tText(c, "Active").FontSize(8.5).FontWeight(700).TextColor(p.Accent)
							})
						} else if hovered {
							ui.Box(c).Padding(1, 5).Radius(4).Background(p.AmethystSoft).Border(1, p.AmethystBorder).Children(func() {
								tText(c, "Standby").FontSize(8.5).FontWeight(700).TextColor(p.Amethyst)
							})
						}
						ui.Box(c).Grow(1)
						if selected {
							if !device.Online {
								ui.Text(c, tr("Offline")).FontSize(9).FontWeight(600).TextColor(p.TextMuted)
							} else if !isRemoteControllableDevice(device) {
								ui.Text(c, tr("Online")).FontSize(9).FontWeight(650).TextColor(p.Success)
							} else {
								ui.Text(c, tr("P2P Direct")).FontSize(9).FontWeight(650).TextColor(p.Accent)
							}
							ui.Box(c).Width(7).Height(7).Radius(4).Border(1.5, p.Accent).Background(p.CardBG)
						} else {
							if !device.Online {
								tText(c, "Offline").FontSize(9).TextColor(p.TextMuted)
							}
							if hovered {
								ui.Box(c).Width(7).Height(7).Radius(4).Border(1.5, p.Amethyst).Background(p.CardBG)
							}
						}
					})

					ui.Row(c).WidthPercent(100).Gap(5).AlignItems(ui.Center).Children(func() {
						meta := devicePlatformLabel(device.Platform)
						if strings.TrimSpace(device.LastIP) != "" {
							meta += " · " + device.LastIP
						} else if device.Online {
							meta += " · " + tr("Online")
						}
						ui.Text(c, meta).FontSize(10).TextColor(p.TextMuted).SingleLine().TruncateMiddle().Grow(1)
						if strings.TrimSpace(device.GroupName) != "" {
							ui.Text(c, strings.TrimSpace(device.GroupName)).FontSize(9.5).TextColor(p.TextMuted).SingleLine().MaxWidth(78)
						}
					})
				})
			})
			ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)
		})
	})
	return row
}

func (a *app) workbenchTargetStage(c *ui.Context, p palette, device client.Device) {
	if !isRemoteControllableDevice(device) {
		a.workbenchMobileStage(c, p, device)
		return
	}
	codecBadge := strings.ToUpper(strings.TrimSpace(device.PreferredCodec))
	if codecBadge == "" || codecBadge == "AUTO" {
		codecBadge = strings.ToUpper(strings.TrimSpace(a.accountPrefs.DefaultCodec))
	}
	if codecBadge == "" {
		codecBadge = "AUTO"
	}
	preview, hasPreview := a.devicePreview(device.ID)
	live := a.session != nil && a.session.targetID == device.ID
	sessionRTTMs := 0
	if live {
		if tel, _, _ := a.session.telemetrySnapshot(); tel.RTTMs > 0 {
			sessionRTTMs = int(tel.RTTMs + 0.5)
		}
	}

	ui.Column(c).
		Fill().
		Background(p.CardBG).
		Border(1, p.Border).
		Radius(10).
		Clip().
		Children(func() {
			// 1. Top Telemetry Header Bar (Stitch D01 48px single-row strip)
			ui.Row(c).WidthPercent(100).Height(48).Padding(0, 12).Gap(8).AlignItems(ui.Center).Background(p.CardBG).Shrink(0).Children(func() {
				dot := p.TextMuted
				if device.Online {
					dot = p.Success
				}
				ui.Box(c).Width(8).Height(8).Radius(4).Background(dot).Shrink(0)
				ui.Column(c).Gap(1).MinWidth(0).Shrink(1).Children(func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, device.Name).FontSize(13.5).FontWeight(700).TextColor(p.Text).SingleLine().TruncateMiddle()
						if strings.TrimSpace(device.GroupName) != "" {
							rawPillBadge(c, p, strings.TrimSpace(device.GroupName), badgeAccent)
						}
					})
					sub := devicePlatformLabel(device.Platform)
					if strings.TrimSpace(device.LastIP) != "" {
						sub += " · " + device.LastIP
					}
					ui.Text(c, sub).FontSize(10).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
				})

				ui.Box(c).Width(1).Height(20).Background(p.Border).Margin(0, 2)
				pillBadge(c, p, codecBadge+" 120fps", badgeNeutral)
				if live && sessionRTTMs > 0 {
					pillBadge(c, p, fmt.Sprintf("%d ms", sessionRTTMs), badgeAccent)
				}

				ui.Box(c).Grow(1)

				// Blocky 2-slot Display Switcher (Primary 1 | All Displays)
				ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
					for idx, lbl := range []string{"Display 1", "All Displays"} {
						slotIdx := idx
						activeSlot := a.selectedMonitorIdx == slotIdx
						slotBG := p.FlatButtonBG
						slotBorder := p.Border
						slotFG := p.TextMuted
						if activeSlot {
							slotBG = p.Accent
							slotBorder = p.AccentBorder
							slotFG = p.AccentText
						}
						btn := ui.ButtonBase(c).
							Label(tr(lbl)).
							Height(28).
							Padding(0, 10).
							Radius(6).
							Center().
							Background(slotBG).
							Border(1, slotBorder)
						btn.Children(func() {
							ui.Text(c, tr(lbl)).FontSize(10.5).FontWeight(700).TextColor(slotFG)
						})
						if btn.Clicked() {
							a.selectedMonitorIdx = slotIdx
						}
					}
				})

				deviceMoreButton(c, a, p, device)
			})
			ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)

			// 2. Full-Height Stage Canvas (Grow(1), Stitch D01 centerpiece)
			ui.Column(c).WidthPercent(100).Grow(1).MinHeight(220).Background(p.StageBG).Children(func() {
				// Top Stream Sub-Header
				ui.Row(c).WidthPercent(100).Height(26).Padding(0, 12).Gap(6).AlignItems(ui.Center).Background(ui.RGBA(12, 10, 15, 0.88)).Children(func() {
					subDot := p.TextMuted
					if live {
						subDot = p.Accent
					} else if device.Online {
						subDot = p.Success
					}
					ui.Box(c).Width(6).Height(6).Radius(3).Background(subDot).Shrink(0)
					if live {
						tText(c, "WebRTC DataChannel [ACTIVE]").FontSize(10).FontWeight(600).TextColor(p.Accent)
					} else if hasPreview {
						tText(c, "Last screen").FontSize(10).FontWeight(600).TextColor(p.OverlayText)
						ui.Text(c, "· "+preview.CapturedAt.Local().Format("15:04")).FontSize(10).TextColor(ui.RGBA(246, 239, 250, 0.65))
					} else {
						tText(c, "WebRTC DataChannel [ACTIVE]").FontSize(10).FontWeight(600).TextColor(ui.RGBA(246, 239, 250, 0.72))
					}
					ui.Box(c).Grow(1)
					rttStr := "—"
					if live && sessionRTTMs > 0 {
						rttStr = fmt.Sprintf("%d ms", sessionRTTMs)
					}
					ui.Text(c, fmt.Sprintf("60 FPS · RTT %s · %s", rttStr, codecBadge)).FontSize(10).FontWeight(600).TextColor(p.Success)
				})

				// Center Screen Canvas
				if hasPreview {
					ui.Box(c).WidthPercent(100).Grow(1).Clip().Background(p.StageBG).Children(func() {
						ui.Image(c, preview.Bitmap).
							Fill().
							Fit(ui.Contain).
							Role(ui.RoleImage).
							Label(tr("Last remote screen captured on this controller."))
					})
				} else {
					ui.Column(c).WidthPercent(100).Grow(1).Padding(20).Center().Gap(10).Children(func() {
						iconWell(c, p, monitorSVG, 44, device.Online)
						ui.Text(c, device.Name+" · "+devicePlatformLabel(device.Platform)).FontSize(14).FontWeight(700).TextColor(p.OverlayText)
						ui.Text(c, "Ed25519 "+device.Fingerprint()+" · DTLS-SRTP E2EE").FontSize(11).TextColor(p.Success)
						tText(c, "No recent frame · Ready to capture on connect").FontSize(11).TextColor(ui.RGBA(246, 239, 250, 0.62))
					})
				}

				// Bottom Viewport Meta Strip
				ui.Row(c).WidthPercent(100).Height(24).Padding(0, 12).Gap(8).AlignItems(ui.Center).Background(ui.RGBA(12, 10, 15, 0.88)).Children(func() {
					tText(c, "Scale: Fit window · E2EE").FontSize(9.5).TextColor(ui.RGBA(246, 239, 250, 0.62))
					ui.Box(c).Grow(1)
					tText(c, "Keyboard: Direct · Mouse: Absolute").FontSize(9.5).TextColor(ui.RGBA(246, 239, 250, 0.62))
				})
			})

			// Optional Unattended 6-digit PIN Bar when Unattended is active
			if a.unattendedConnect || a.pinPopoverOpen {
				ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)
				ui.Column(c).WidthPercent(100).Padding(8, 12).Background(p.SurfaceSubtle).Children(func() {
					unattendedConnectCard(c, a, p)
				})
			}

			ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)

			// 3. Two-Row Bottom Action Dock (prevents segmented/checkbox collisions at 1060-1280px)
			// Row 1: Pre-connect channels + route readiness
			ui.Row(c).WidthPercent(100).Height(34).Padding(0, 12).Gap(10).AlignItems(ui.Center).Background(p.SurfaceSubtle).Shrink(0).Children(func() {
				tText(c, "Pre-connect Channels").FontSize(10.5).FontWeight(600).TextColor(p.TextMuted).Shrink(0)
				ui.Row(c).Gap(12).AlignItems(ui.Center).Shrink(0).Children(func() {
					prevInput := a.preConnectChannels.Input
					prevClip := a.preConnectChannels.Clipboard
					prevFiles := a.preConnectChannels.FileTransfer
					prevAudio := a.preConnectChannels.Audio
					tCheckbox(c, &a.preConnectChannels.Input, "Input")
					tCheckbox(c, &a.preConnectChannels.Clipboard, "Clipboard")
					tCheckbox(c, &a.preConnectChannels.FileTransfer, "Files")
					tCheckbox(c, &a.preConnectChannels.Audio, "Audio")
					if a.preConnectChannels.Input != prevInput || a.preConnectChannels.Audio != prevAudio ||
						a.preConnectChannels.Clipboard != prevClip || a.preConnectChannels.FileTransfer != prevFiles {
						a.localPrefs.DefaultChannels = a.preConnectChannels
						_ = saveLocalPrefs(a.localPrefs)
						if a.preConnectChannels.Clipboard != prevClip || a.preConnectChannels.FileTransfer != prevFiles {
							a.persistSettingsChange(func(next *client.AccountPreferences) {
								next.DefaultAllowClipboard = a.preConnectChannels.Clipboard
								next.DefaultAllowFiles = a.preConnectChannels.FileTransfer
							})
						}
					}
				})
				ui.Box(c).Grow(1)
				statusDot := p.TextMuted
				statusLabel := "Device offline"
				statusColor := p.TextMuted
				if device.Online {
					statusDot = p.Success
					statusLabel = "P2P Direct"
					statusColor = p.Success
				}
				ui.Row(c).Gap(5).AlignItems(ui.Center).Shrink(0).Children(func() {
					ui.Box(c).Width(6).Height(6).Radius(3).Background(statusDot).Shrink(0)
					tText(c, statusLabel).FontSize(10.5).FontWeight(600).TextColor(statusColor).SingleLine()
				})
			})
			ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)

			// Row 2: Mode, transport & primary actions
			ui.Row(c).WidthPercent(100).Height(48).Padding(0, 12).Gap(8).AlignItems(ui.Center).Background(p.CardBG).Shrink(0).Children(func() {
				if craftedSegmented(c, p, &a.connectMode, tr("Connection mode"), "Direct", "Unattended") {
					a.unattendedConnect = a.connectMode == 1
					a.pinPopoverOpen = a.unattendedConnect
					if !a.unattendedConnect {
						a.unattendedPassword = ""
						a.sessionAuthErr = ""
					}
				}
				if craftedSegmented(c, p, &a.transportMode, tr("Transport"), "P2P", "TURN") {
					if a.transportMode == 1 {
						a.showToast(tr("TURN relay enabled manually for next session"), badgeAccent)
					} else {
						a.showToast(tr("Switched back to P2P-first direct mode"), badgeSuccess)
					}
				}

				ui.Box(c).Grow(1)

				secondaryButton(c, p, "Device details", serverSVG, false, func() {
					a.selected = device.ID
					a.selectNav(navFleet)
				}).Height(34).PaddingX(11)

				label := "Connect Desktop"
				if a.unattendedConnect {
					label = "Connect unattended"
				}
				primaryButton(c, p, label, playSVG, a.busy || a.session != nil || !device.Online, func() {
					a.selected = device.ID
					a.startSession()
				}).Height(34).PaddingX(14)
			})
		})
}

func (a *app) localHostView(c *ui.Context, p palette) {
	a.quickConnectView(c, p)
}
