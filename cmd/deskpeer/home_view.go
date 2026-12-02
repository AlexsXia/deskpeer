package main

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/clipboard"
	"syngnat.top/deskpeer/internal/guestcode"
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

	leftWidth := float32(364)
	corridorWidth := float32(205)
	if w, _ := c.Size(); w > 0 && w < 1100 {
		leftWidth = 320
		corridorWidth = 170
	}

	// Reset hover when not hovering left column
	hoveredNow := ""

	ui.Row(c).Fill().Background(p.WindowBG).Children(func() {
		// LEFT COLUMN: Local Origin Share Card + Quick Dial + Fleet List
		ui.Column(c).
			Width(leftWidth).
			HeightPercent(100).
			Shrink(0).
			Background(p.SidebarBG).
			Border(1, p.Border).
			Children(func() {
				// 1. Local Origin Share Code Strip
				a.workbenchLocalOriginCard(c, p)
				ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)

				// 2. Inline Quick Dial + Search + Filter Chips
				ui.Column(c).WidthPercent(100).Padding(10, 12, 8, 12).Gap(8).Children(func() {
					ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Children(func() {
						textInputField(c, p, &a.guestCodeInput, textInputOptions{
							Label:       "Quick Dial",
							Placeholder: "123 456 789",
							Icon:        linkSVG,
							Height:      32,
							MaxLength:   11,
							Format:      formatGuestCodeInputWithCaret,
							Selection:   &a.guestCodeSelection,
							OnSubmit:    a.connectGuestCode,
						}).Grow(1)
						primaryButton(c, p, "Connect", arrowRightSVG, a.busy || a.session != nil || len(guestCodeDigits(a.guestCodeInput)) != 9, a.connectGuestCode).Height(32).PaddingX(11)
					})

					autoFocus := a.searchFocusRequested
					a.searchFocusRequested = false
					ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Children(func() {
						craftedSearchFieldFocus(c, p, &a.deviceQuery, "Search devices", "Search devices…", autoFocus).Grow(1).Height(31)
						headerIconButton(c, p, refreshSVG, "Refresh", a.refreshDevices)
					})

					ui.Row(c).WidthPercent(100).Gap(5).AlignItems(ui.Center).Children(func() {
						filterChip(c, p, "All", a.fleetStatusFilter == 0, func() { a.fleetStatusFilter = 0 })
						filterChip(c, p, "Online", a.fleetStatusFilter == 1, func() { a.fleetStatusFilter = 1 })
						filterChip(c, p, "Favorites", a.fleetStatusFilter == 2, func() { a.fleetStatusFilter = 2 })
						ui.Box(c).Grow(1)
						sortBtnLabel := "Name"
						if !a.deviceSortByName {
							sortBtnLabel = "Recent first"
						}
						headerIconButton(c, p, sortSVG, sortBtnLabel, func() {
							a.deviceSortByName = !a.deviceSortByName
						})
					})
				})
				ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)

				// 3. Scrollable Device Rail (tracks fleetScroll & hoveredDeviceID)
				scroll := ui.Scroll(c).Grow(1).WidthPercent(100).TrackScroll(&a.fleetScroll)
				scroll.Children(func() {
					ui.Column(c).WidthPercent(100).Padding(8, 10, 14, 10).Gap(6).Children(func() {
						if len(remote) == 0 {
							if len(allRemote) == 0 {
								deviceEmptyCard(c, a, p)
							} else {
								filteredEmptyCard(c, a, p)
							}
							return
						}
						for _, d := range remote {
							isSel := d.ID == selectedDev.ID
							row := workbenchDeviceCard(c, p, d, isSel, a.copyDeviceID)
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
			})

		// CENTER COLUMN: Native GPU Optical Corridor (205px)
		a.opticalCorridor(c, p, corridorWidth)

		// RIGHT COLUMN: Target Stage
		ui.Column(c).Grow(1).HeightPercent(100).MinWidth(0).Background(p.WindowBG).Children(func() {
			ui.Scroll(c).Grow(1).WidthPercent(100).Children(func() {
				ui.Column(c).WidthPercent(100).Padding(14, 18, 20, 12).Gap(12).Children(func() {
					if a.err != "" && a.err != a.sessionAuthErr {
						errorBanner(c, p, "", a.err)
					}
					if !hasSelected {
						deviceEmptyCard(c, a, p)
						return
					}
					a.workbenchTargetStage(c, p, selectedDev)
				})
			})
		})
	})
	a.confirmDeleteDeviceModal(c, p)
}

func (a *app) workbenchLocalOriginCard(c *ui.Context, p palette) {
	state := a.guestShare
	active := state.Code != "" && !state.Expired(time.Now())
	codeDisplay := "••• ••• •••"
	if active {
		codeDisplay = formatRemoteCode(state.Code)
	}
	ui.Column(c).WidthPercent(100).Padding(11, 13).Gap(7).Background(p.CardBG).Children(func() {
		ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Box(c).Width(7).Height(7).Radius(4).Background(localAgentDot(p, active))
			tText(c, "Local Origin · Share Code").FontSize(10.5).FontWeight(650).TextColor(p.TextMuted)
			ui.Box(c).Grow(1)
			ui.Text(c, localHostName()).FontSize(10.5).FontWeight(600).TextColor(p.Text).SingleLine().TruncateMiddle()
		})
		ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Text(c, codeDisplay).FontSize(19).FontWeight(700).LetterSpacing(1.2).TextColor(p.Accent)
			ui.Box(c).Grow(1)
			headerIconButton(c, p, copySVG, "Copy code", func() {
				if !active {
					return
				}
				if err := clipboard.New().Write(clipboard.KindText, []byte(state.Code)); err != nil {
					a.showToast(tr("Copy failed"), badgeDanger)
					return
				}
				a.guestCodeCopySeq++
				seq := a.guestCodeCopySeq
				a.guestCodeCopied = state.Code
				a.showToast(tr("Remote code copied"), badgeSuccess)
				go func() {
					time.Sleep(2 * time.Second)
					a.update(func() {
						if a.guestCodeCopySeq == seq {
							a.guestCodeCopied = ""
						}
					})
				}()
			})
			headerIconButton(c, p, refreshSVG, "Rotate Code Now", func() {
				if err := guestcode.RequestRotate(guestcode.RotateRequestPathFor(managedAgentGuestCodePath())); err != nil {
					a.showToast(readableError(err), badgeDanger)
				} else {
					a.showToast(tr("Rotation requested"), badgeAccent)
				}
			})
		})
	})
}

func workbenchDeviceCard(c *ui.Context, p palette, device client.Device, selected bool, onCopy func(string)) ui.Element {
	bg := p.CardBG
	border := p.Border
	if selected {
		bg = p.AccentSoft
		border = p.AccentBorder
	}
	card := ui.ButtonBase(c).
		Label(device.Name).
		WidthPercent(100).
		Padding(10, 11).
		Radius(10).
		Background(bg).
		Border(1, border)
	if !selected && card.Hovered() {
		card.Border(1, p.AmethystBorder)
		card.Background(p.SurfaceHover)
	}
	card.Children(func() {
		ui.Row(c).WidthPercent(100).Gap(9).AlignItems(ui.Center).Children(func() {
			iconWell(c, p, deviceIcon(device.Platform), 32, selected)
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
				ui.Row(c).WidthPercent(100).Gap(5).AlignItems(ui.Center).Children(func() {
					ui.Text(c, device.Name).FontSize(12.5).FontWeight(650).TextColor(p.Text).SingleLine().TruncateMiddle().Tooltip(device.Name)
					if device.Favorite {
						ui.Text(c, "★").FontSize(11).TextColor(p.Accent)
					}
				})
				meta := devicePlatformLabel(device.Platform)
				if strings.TrimSpace(device.GroupName) != "" {
					meta += " · " + device.GroupName
				}
				ui.Text(c, meta).FontSize(10.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
			})
			deviceOnlineStatus(c, p, device.Online)
		})
	})
	_ = onCopy
	return card
}

func (a *app) workbenchTargetStage(c *ui.Context, p palette, device client.Device) {
	elevatedCard(c, p, 14, 16, 12, func() {
		// Header row: Target Device Identity + Online + Ed25519 Fingerprint
		ui.Row(c).WidthPercent(100).Gap(10).AlignItems(ui.Center).Children(func() {
			iconWell(c, p, deviceIcon(device.Platform), 38, true)
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
				ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
					ui.Text(c, device.Name).FontSize(16).FontWeight(700).TextColor(p.Text).SingleLine().TruncateMiddle()
					if strings.TrimSpace(device.GroupName) != "" {
						rawPillBadge(c, p, strings.TrimSpace(device.GroupName), badgeAccent)
					}
				})
				ui.Text(c, devicePlatformLabel(device.Platform)+" · Ed25519 "+device.Fingerprint()).FontSize(10.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
			})
			deviceOnlineStatus(c, p, device.Online)
			deviceMoreButton(c, a, p, device)
		})

		// Preview viewport + Display monitor selector pills
		devicePreviewPanel(c, a, p, device)

		ui.Row(c).WidthPercent(100).Gap(8).AlignItems(ui.Center).Children(func() {
			filterChip(c, p, "Display 1 (Primary)", a.selectedMonitorIdx == 0, func() { a.selectedMonitorIdx = 0 })
			filterChip(c, p, "All Displays", a.selectedMonitorIdx == 1, func() { a.selectedMonitorIdx = 1 })
			ui.Box(c).Grow(1)
			codecBadge := strings.ToUpper(strings.TrimSpace(a.accountPrefs.DefaultCodec))
			if codecBadge == "" {
				codecBadge = "AUTO"
			}
			pillBadge(c, p, codecBadge, badgeNeutral)
			if a.signalRTTMs > 0 {
				pillBadge(c, p, fmt.Sprintf("%dms RTT", a.signalRTTMs), badgeSuccess)
			}
		})

		ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)

		// Auth Mode + Transport Mode selectors
		ui.Row(c).WidthPercent(100).Gap(10).AlignItems(ui.Center).Children(func() {
			if craftedSegmented(c, p, &a.connectMode, tr("Connection mode"), "Direct", "Unattended") {
				a.unattendedConnect = a.connectMode == 1
				a.pinPopoverOpen = a.unattendedConnect
				if !a.unattendedConnect {
					a.unattendedPassword = ""
					a.sessionAuthErr = ""
				}
			}
			if craftedSegmented(c, p, &a.transportMode, tr("Transport"), "P2P", "TURN relay") {
				if a.transportMode == 1 {
					a.showToast(tr("TURN relay enabled manually for next session"), badgeAccent)
				} else {
					a.showToast(tr("Switched back to P2P-first direct mode"), badgeSuccess)
				}
			}
		})

		// Floating / inline 6-cell Unattended PIN Popover when Unattended mode active
		if a.unattendedConnect || a.pinPopoverOpen {
			unattendedConnectCard(c, a, p)
		}

		// Pre-connect DataChannel Checkboxes
		ui.Column(c).WidthPercent(100).Gap(6).Children(func() {
			tText(c, "Pre-connect Channels").FontSize(10.5).FontWeight(650).TextColor(p.TextMuted)
			ui.Row(c).WidthPercent(100).Gap(12).AlignItems(ui.Center).Children(func() {
				tCheckbox(c, &a.preConnectChannels.Input, "Remote Input")
				tCheckbox(c, &a.preConnectChannels.Clipboard, "Clipboard")
				tCheckbox(c, &a.preConnectChannels.FileTransfer, "File transfer")
				tCheckbox(c, &a.preConnectChannels.Audio, "Audio")
			})
		})

		ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)

		// Primary Rose-Gold Connect CTA
		ui.Row(c).WidthPercent(100).Gap(10).AlignItems(ui.Center).Children(func() {
			if !device.Online {
				tText(c, "Device is offline").FontSize(11).TextColor(p.Warning)
			} else if a.transportMode == 1 {
				tText(c, "TURN relay enabled for next session").FontSize(11).TextColor(p.Warning)
			} else {
				ui.Text(c, tr("P2P direct · TURN manual")).FontSize(11).TextColor(p.TextMuted)
			}
			ui.Box(c).Grow(1)
			secondaryButton(c, p, "Device details", serverSVG, false, func() {
				a.selected = device.ID
				a.selectNav(navFleet)
			})
			label := "Connect Desktop"
			if a.unattendedConnect {
				label = "Connect unattended"
			}
			primaryButton(c, p, label, playSVG, a.busy || a.session != nil || !device.Online, func() {
				a.selected = device.ID
				a.startSession()
			})
		})
	})
}

func (a *app) localHostView(c *ui.Context, p palette) {
	a.guestShareConsoleView(c, p)
}
