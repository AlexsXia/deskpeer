package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/clipboard"
	"syngnat.top/deskpeer/internal/unattended"
	"syngnat.top/deskpeer/internal/wol"
)

func workspaceLabel(nav int) string {
	switch nav {
	case navFleet:
		return "My devices"
	case navQuickConnect:
		return "Remote code"
	case navLocalHost:
		return "Guest share"
	case navSettings:
		return "Settings"
	default:
		return "Workbench"
	}
}

func workspaceNavLabel(guest bool, nav int) string {
	if guest && nav == navWorkspace {
		return "Sign in & workspace"
	}
	return workspaceLabel(nav)
}

func accountHeaderChip(c *ui.Context, p palette, email string) {
	ui.Row(c).
		Height(24).
		Padding(0, 9, 0, 5).
		Radius(999).
		Background(p.AccentSoft).
		Border(1, p.AccentSoftBorder).
		Gap(5).
		AlignItems(ui.Center).
		Shrink(0).
		Tooltip(email).
		Children(func() {
			ui.Column(c).Width(16).Height(16).Radius(8).Background(p.Accent).Center().Children(func() {
				ui.Text(c, deviceInitial(email)).FontSize(9).FontWeight(700).TextColor(p.AccentText)
			})
			ui.Text(c, email).FontSize(10.5).FontWeight(600).TextColor(p.Text).MaxWidth(135).SingleLine().TruncateMiddle()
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

// fleetMatrixView implements D02: Stitch 12T Top-Filter + 3-Col Grid/List Matrix + 336px Device Inspector.
func (a *app) fleetMatrixView(c *ui.Context, p palette) {
	allRemote, _ := splitRemoteAndLocal(a.visibleDevices(), a.isLocalDevice)
	groups := collectDeviceGroups(allRemote)

	favCount := 0
	onlineCount := 0
	offlineCount := 0
	for _, d := range allRemote {
		if d.Favorite {
			favCount++
		}
		if d.Online {
			onlineCount++
		} else {
			offlineCount++
		}
	}

	// Filter by group/status & query
	filtered := filterDevices(allRemote, a.deviceQuery)
	groupFilter := strings.TrimSpace(a.fleetGroupFilter)
	gridDevices := make([]client.Device, 0, len(filtered))
	for _, d := range filtered {
		switch groupFilter {
		case "__fav":
			if !d.Favorite {
				continue
			}
		case "__offline":
			if d.Online {
				continue
			}
		case "__ungrouped":
			if strings.TrimSpace(d.GroupName) != "" {
				continue
			}
		default:
			if groupFilter != "" && strings.TrimSpace(d.GroupName) != groupFilter {
				continue
			}
		}
		gridDevices = append(gridDevices, d)
	}
	sort.SliceStable(gridDevices, func(i, j int) bool {
		if a.deviceSortByName {
			return strings.ToLower(gridDevices[i].Name) < strings.ToLower(gridDevices[j].Name)
		}
		if gridDevices[i].Favorite != gridDevices[j].Favorite {
			return gridDevices[i].Favorite
		}
		if gridDevices[i].Online != gridDevices[j].Online {
			return gridDevices[i].Online
		}
		return gridDevices[i].LastSeenAt > gridDevices[j].LastSeenAt
	})

	selectedDev, hasSelected := selectedRemoteDevice(gridDevices, a.selected)
	if !hasSelected {
		selectedDev, hasSelected = selectedRemoteDevice(allRemote, a.selected)
	}
	if hasSelected && a.fleetInspectorEditing != selectedDev.ID {
		a.fleetInspectorEditing = selectedDev.ID
		a.fleetInspectorGroup = selectedDev.GroupName
		a.fleetInspectorMAC = selectedDev.MACAddress
		a.fleetInspectorPolicy = selectedDev.AuthPolicy
		if a.fleetInspectorPolicy == "" {
			a.fleetInspectorPolicy = "trusted"
		}
		a.fleetInspectorCodec = selectedDev.PreferredCodec
		if a.fleetInspectorCodec == "" {
			a.fleetInspectorCodec = "auto"
		}
		a.unattendedPassword = ""
		a.sessionAuthErr = ""
	}

	activeFilterName := tr("All")
	switch groupFilter {
	case "__fav":
		activeFilterName = tr("Favorites")
	case "__offline":
		activeFilterName = tr("Offline")
	case "__ungrouped":
		activeFilterName = tr("Ungrouped")
	default:
		if groupFilter != "" {
			activeFilterName = groupFilter
		}
	}

	ui.Column(c).Fill().Background(p.WindowBG).Children(func() {
		// 1. TOP SUB-TOOLBAR (Stitch D02 46px unified fleet filter bar)
		ui.Row(c).WidthPercent(100).Height(46).Padding(0, 14).Gap(8).AlignItems(ui.Center).Background(p.TopBarBG).Shrink(0).Children(func() {
			ui.Column(c).Gap(1).Shrink(0).Children(func() {
				tText(c, "Managed Device Fleet").FontSize(13).FontWeight(700).TextColor(p.Text)
				ui.Text(c, trf("%d total · %d online", len(allRemote), onlineCount)).FontSize(10).TextColor(p.TextMuted)
			})
			ui.Box(c).Width(1).Height(22).Background(p.Border).Margin(0, 2)

			autoFocus := a.searchFocusRequested
			a.searchFocusRequested = false
			craftedSearchFieldFocus(c, p, &a.deviceQuery, "Search devices", "Search devices…", autoFocus).Width(185).Height(29)

			// Horizontal group/status pills
			ui.Row(c).Grow(1).MinWidth(0).Gap(4).AlignItems(ui.Center).Clip().Children(func() {
				filterChip(c, p, fmt.Sprintf("%s %d", tr("All"), len(allRemote)), groupFilter == "", func() { a.fleetGroupFilter = "" }).Padding(0, 9).Height(25)
				filterChip(c, p, fmt.Sprintf("%s %d", tr("Favorites"), favCount), groupFilter == "__fav", func() { a.fleetGroupFilter = "__fav" }).Padding(0, 9).Height(25)
				for _, g := range groups {
					gName := g.Name
					filterChip(c, p, fmt.Sprintf("%s %d", gName, g.Count), groupFilter == gName, func() { a.fleetGroupFilter = gName }).Padding(0, 9).Height(25)
				}
				if offlineCount > 0 {
					filterChip(c, p, fmt.Sprintf("%s %d", tr("Offline"), offlineCount), groupFilter == "__offline", func() { a.fleetGroupFilter = "__offline" }).Padding(0, 9).Height(25)
				}
			})

			// Grid / List Toggle + Batch Actions
			viewMode := 0
			if a.fleetListView {
				viewMode = 1
			}
			if craftedSegmented(c, p, &viewMode, tr("Grid"), "Grid", "List") {
				a.fleetListView = viewMode == 1
			}
			secondaryButton(c, p, "Wake", playSVG, false, func() {
				a.batchWakeOnLAN(gridDevices)
			}).Height(29).PaddingX(9)
			headerIconButton(c, p, copySVG, "Export Ed25519 Fingerprints", func() {
				a.exportFingerprintsJSON(gridDevices)
			})
			headerIconButton(c, p, refreshSVG, "Refresh", a.refreshDevices)
		})
		ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)

		// 2. MAIN WORKSPACE: LEFT MATRIX GRID/LIST + RIGHT 336px INSPECTOR
		ui.Row(c).Grow(1).WidthPercent(100).MinHeight(0).Children(func() {
			// LEFT MATRIX
			ui.Column(c).Grow(1).HeightPercent(100).MinWidth(0).Background(p.WindowBG).Children(func() {
				// Slim status/sort sub-bar
				ui.Row(c).WidthPercent(100).Height(30).Padding(0, 14).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, trf("Filter: %s (%d)", activeFilterName, len(gridDevices))).FontSize(10.5).FontWeight(600).TextColor(p.TextMuted)
					sortLbl := tr("Sort: Recent")
					if a.deviceSortByName {
						sortLbl = tr("Sort: Name")
					}
					sortBtn := ui.ButtonBase(c).Label(sortLbl).Height(21).Padding(0, 7).Radius(5).Background(p.FlatButtonBG).Border(1, p.Border)
					sortBtn.Children(func() {
						ui.Text(c, sortLbl).FontSize(10).FontWeight(600).TextColor(p.TextMuted)
					})
					if sortBtn.Clicked() {
						a.deviceSortByName = !a.deviceSortByName
					}
					ui.Box(c).Grow(1)
					ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
						ui.Box(c).Width(6).Height(6).Radius(3).Background(p.Success)
						tText(c, "P2P Direct ICE · Ed25519").FontSize(10.5).FontWeight(600).TextColor(p.Success)
					})
				})

				ui.Scroll(c).Grow(1).WidthPercent(100).Children(func() {
					ui.Column(c).WidthPercent(100).Padding(4, 14, 16, 14).Gap(10).Children(func() {
						if a.err != "" && a.err != a.sessionAuthErr {
							errorBanner(c, p, "", a.err)
						}
						if len(gridDevices) == 0 {
							if len(allRemote) == 0 {
								deviceEmptyCard(c, a, p)
							} else {
								filteredEmptyCard(c, a, p)
							}
							return
						}
						if a.fleetListView {
							for _, d := range gridDevices {
								fleetListRow(c, a, p, d, d.ID == selectedDev.ID)
							}
							return
						}
						cols := 2
						if w, _ := c.Size(); w >= 1120 {
							cols = 3
						}
						for idx := 0; idx < len(gridDevices); idx += cols {
							ui.Row(c).WidthPercent(100).Gap(10).Children(func() {
								for col := range cols {
									pos := idx + col
									if pos < len(gridDevices) {
										d := gridDevices[pos]
										fleetMatrixCard(c, a, p, d, d.ID == selectedDev.ID)
									} else {
										ui.Box(c).Grow(1)
									}
								}
							})
						}
					})
				})

				ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)
				ui.Row(c).WidthPercent(100).Height(26).Padding(0, 14).AlignItems(ui.Center).Children(func() {
					startIdx := 0
					if len(gridDevices) > 0 {
						startIdx = 1
					}
					ui.Text(c, trf("Showing %d–%d / %d", startIdx, len(gridDevices), len(allRemote))).FontSize(10).TextColor(p.TextMuted)
				})
			})

			// RIGHT INSPECTOR (336px, Stitch D02)
			a.fleetInspectorPanel(c, p, selectedDev, hasSelected)
		})
	})
	a.confirmDeleteDeviceModal(c, p)
}

func fleetMatrixCard(c *ui.Context, a *app, p palette, device client.Device, selected bool) {
	bg := p.CardBG
	border := p.Border
	if selected {
		bg = p.AccentSoft
		border = p.Accent
	}
	preview, hasPreview := a.devicePreview(device.ID)
	card := ui.ButtonBase(c).
		Label(device.Name).
		Grow(1).
		MinWidth(0).
		Padding(11, 12).
		Radius(11).
		Background(bg).
		Border(1, border)
	if !selected && card.Hovered() {
		card.Background(p.SurfaceHover)
		card.Border(1, p.AmethystBorder)
	}
	card.Children(func() {
		ui.Column(c).WidthPercent(100).Gap(8).Children(func() {
			// Card Header
			ui.Row(c).WidthPercent(100).Gap(7).AlignItems(ui.Center).Children(func() {
				iconWell(c, p, deviceIcon(device.Platform), 28, selected)
				ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
					ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
						ui.Text(c, device.Name).FontSize(12.5).FontWeight(700).TextColor(p.Text).SingleLine().TruncateMiddle()
						if device.Favorite {
							ui.Text(c, "★").FontSize(10.5).TextColor(p.Accent)
						}
					})
					sub := devicePlatformLabel(device.Platform)
					if strings.TrimSpace(device.LastIP) != "" {
						sub += " · " + device.LastIP
					} else if strings.TrimSpace(device.GroupName) != "" {
						sub += " · " + device.GroupName
					}
					ui.Text(c, sub).FontSize(10).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
				})
				if selected {
					ui.Box(c).Padding(2, 6).Radius(5).Background(p.Accent).Children(func() {
						tText(c, "ACTIVE TARGET").FontSize(8).FontWeight(700).TextColor(p.AccentText)
					})
				} else {
					deviceOnlineStatus(c, p, device.Online)
				}
			})

			// Miniature Preview / Hardware Diagnostic Box (80px, Stitch D02)
			stageBG := p.StageBG
			if !p.Dark {
				stageBG = p.SurfaceSubtle
			}
			ui.Column(c).WidthPercent(100).Height(80).Radius(8).Background(stageBG).Border(1, p.Border).Clip().Children(func() {
				if hasPreview {
					ui.Image(c, preview.Bitmap).Fill().Fit(ui.Cover)
				} else {
					ui.Column(c).Fill().Padding(8, 10).Gap(3).Children(func() {
						ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Children(func() {
							ui.Text(c, "Ed25519 "+device.Fingerprint()).FontSize(9.5).FontWeight(600).TextColor(p.Amethyst)
							ui.Box(c).Grow(1)
							if device.Online {
								tText(c, "P2P Direct").FontSize(9).FontWeight(650).TextColor(p.Success)
							} else {
								tText(c, "Offline").FontSize(9).TextColor(p.TextMuted)
							}
						})
						codec := strings.ToUpper(strings.TrimSpace(device.PreferredCodec))
						if codec == "" {
							codec = "AUTO"
						}
						ui.Text(c, fmt.Sprintf("DTLS-SRTP · %s · %s", codec, shortID(device.ID))).FontSize(9.5).TextColor(p.TextMuted).SingleLine()
						ui.Box(c).Grow(1)
						ui.Text(c, tr("Last seen")+": "+formatTimestamp(device.LastSeenAt)).FontSize(9).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
					})
				}
			})

			// Card Footer: Amethyst Ed25519 + Auth Policy + Quick Connect button
			ui.Row(c).WidthPercent(100).Gap(5).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Padding(2, 6).Radius(5).Background(p.AmethystSoft).Border(1, p.AmethystBorder).Children(func() {
					ui.Text(c, "Ed25519").FontSize(9).FontWeight(650).TextColor(p.Amethyst)
				})
				policy := device.AuthPolicy
				if policy == "" {
					policy = "trusted"
				}
				pillBadge(c, p, strings.ToUpper(policy), badgeNeutral)
				ui.Box(c).Grow(1)
				if device.Online {
					connectBtn := ui.ButtonBase(c).Label(tr("Connect Desktop")).Height(24).Padding(0, 9).Radius(6).Background(p.FlatButtonBG).Border(1, p.Border)
					if selected {
						connectBtn.Background(p.Accent).Border(1, p.AccentBorder)
					}
					connectBtn.Children(func() {
						fg := p.Text
						if selected {
							fg = p.AccentText
						}
						ui.Text(c, tr("Connect")+" ↗").FontSize(10).FontWeight(700).TextColor(fg)
					})
					if connectBtn.Clicked() {
						a.selected = device.ID
						a.startSession()
					}
				}
			})
		})
	})
	if card.Clicked() {
		a.selected = device.ID
		a.fleetInspectorEditing = ""
		a.unattendedPassword = ""
		a.sessionAuthErr = ""
	}
}

func fleetListRow(c *ui.Context, a *app, p palette, device client.Device, selected bool) {
	bg := p.CardBG
	border := p.Border
	if selected {
		bg = p.AccentSoft
		border = p.Accent
	}
	row := ui.ButtonBase(c).
		Label(device.Name).
		WidthPercent(100).
		Height(46).
		Padding(0, 12).
		Radius(9).
		Background(bg).
		Border(1, border).
		AlignItems(ui.Center)
	row.Children(func() {
		ui.Row(c).WidthPercent(100).Gap(10).AlignItems(ui.Center).Children(func() {
			iconWell(c, p, deviceIcon(device.Platform), 28, selected)
			ui.Text(c, device.Name).FontSize(12.5).FontWeight(700).TextColor(p.Text).Width(170).SingleLine().TruncateMiddle()
			ui.Text(c, devicePlatformLabel(device.Platform)).FontSize(10.5).TextColor(p.TextMuted).Width(74).SingleLine()
			groupStr := strings.TrimSpace(device.GroupName)
			if groupStr == "" {
				groupStr = "—"
			}
			ui.Text(c, groupStr).FontSize(10.5).TextColor(p.TextMuted).Width(90).SingleLine().TruncateMiddle()
			ui.Text(c, "Ed25519 "+device.Fingerprint()).FontSize(10).TextColor(p.Amethyst).Grow(1).SingleLine().TruncateMiddle()
			deviceOnlineStatus(c, p, device.Online)
			if device.Online {
				primaryButton(c, p, "Connect", playSVG, a.busy || a.session != nil, func() {
					a.selected = device.ID
					a.startSession()
				}).Height(26).PaddingX(9)
			}
		})
	})
	if row.Clicked() {
		a.selected = device.ID
		a.fleetInspectorEditing = ""
		a.unattendedPassword = ""
		a.sessionAuthErr = ""
	}
}

func (a *app) fleetInspectorPanel(c *ui.Context, p palette, device client.Device, hasSelected bool) {
	ui.Column(c).
		Width(336).
		HeightPercent(100).
		Shrink(0).
		Background(p.SidebarBG).
		Border(1, p.Border).
		Children(func() {
			// Inspector Header Strip
			ui.Row(c).WidthPercent(100).Height(34).Padding(0, 14).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Width(6).Height(6).Radius(3).Background(p.Accent)
				tText(c, "Device Inspector").FontSize(10.5).FontWeight(700).TextColor(p.Accent)
				ui.Box(c).Grow(1)
				ui.Text(c, "D02-FLEET").FontSize(9.5).FontWeight(650).TextColor(p.TextMuted)
			})
			ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)

			if !hasSelected {
				ui.Column(c).Fill().Padding(16).Gap(10).Center().Children(func() {
					iconWell(c, p, monitorSVG, 40, false)
					tText(c, "Select a device").FontSize(13).FontWeight(600).TextColor(p.Text)
				})
				return
			}

			ui.Row(c).WidthPercent(100).Padding(11, 14).Gap(9).AlignItems(ui.Center).Children(func() {
				iconWell(c, p, deviceIcon(device.Platform), 32, true)
				ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, device.Name).FontSize(14).FontWeight(700).TextColor(p.Text).SingleLine().TruncateMiddle()
						dot := p.TextMuted
						if device.Online {
							dot = p.Success
						}
						ui.Box(c).Width(7).Height(7).Radius(4).Background(dot)
					})
					sub := devicePlatformLabel(device.Platform)
					if strings.TrimSpace(device.LastIP) != "" {
						sub += " · " + device.LastIP
					}
					ui.Text(c, sub).FontSize(10).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
				})
				favLabel := "☆"
				if device.Favorite {
					favLabel = "★"
				}
				favBtn := ui.ButtonBase(c).Label(tr("Favorite")).Width(28).Height(28).Radius(7).Center().Background(p.FlatButtonBG).Border(1, p.Border)
				favBtn.Children(func() {
					ui.Text(c, favLabel).FontSize(14).TextColor(p.Accent)
				})
				if favBtn.Clicked() {
					a.toggleDeviceFavorite(device)
				}
			})
			ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)

			ui.Scroll(c).Grow(1).WidthPercent(100).Children(func() {
				ui.Column(c).WidthPercent(100).Padding(12, 14).Gap(10).Children(func() {
					tField(c, "Alias / Notes", func() {
						textInputField(c, p, &a.fleetInspectorGroup, textInputOptions{
							Label:       "Alias / Notes",
							Placeholder: "e.g. Lab / Home / Office",
							Height:      32,
						})
					})
					tField(c, "MAC Address", func() {
						textInputField(c, p, &a.fleetInspectorMAC, textInputOptions{
							Label:       "MAC Address",
							Placeholder: "AA:BB:CC:DD:EE:FF",
							Height:      32,
						})
					})

					tText(c, "Auth Policy").FontSize(10.5).FontWeight(650).TextColor(p.TextMuted)
					ui.Row(c).WidthPercent(100).Gap(5).Children(func() {
						filterChip(c, p, "Trusted", a.fleetInspectorPolicy == "trusted", func() { a.fleetInspectorPolicy = "trusted" }).Grow(1).Padding(0, 6)
						filterChip(c, p, "PIN Required", a.fleetInspectorPolicy == "pin", func() { a.fleetInspectorPolicy = "pin" }).Grow(1).Padding(0, 6)
						filterChip(c, p, "Attended Approval", a.fleetInspectorPolicy == "attended", func() { a.fleetInspectorPolicy = "attended" }).Grow(1).Padding(0, 6)
					})

					ui.Row(c).WidthPercent(100).Gap(8).Children(func() {
						secondaryButton(c, p, "Save Device Metadata", checkSVG, a.fleetInspectorSaving, func() {
							a.saveDeviceMetadata(device.ID)
						}).Grow(1).Height(32)
						if strings.TrimSpace(device.MACAddress) != "" && !device.Online {
							secondaryButton(c, p, "Wake", playSVG, false, func() {
								a.wakeSingleDevice(device)
							}).Height(32)
						}
					})

					// Recessed Ed25519 Fingerprint Box (Stitch D02)
					fpBoxBG := p.StageBG
					if !p.Dark {
						fpBoxBG = p.SurfaceSubtle
					}
					ui.Column(c).WidthPercent(100).Padding(9, 10).Gap(4).Radius(8).Background(fpBoxBG).Border(1, p.Border).Children(func() {
						ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Children(func() {
							tText(c, "Full Fingerprint").FontSize(10).FontWeight(650).TextColor(p.TextMuted)
							ui.Box(c).Grow(1)
							headerIconButton(c, p, copySVG, "Copy Device ID", func() {
								a.copyDeviceID(device.Fingerprint())
							})
						})
						ui.Text(c, device.Fingerprint()).FontSize(11.5).FontWeight(650).TextColor(p.Amethyst).SingleLine().TruncateMiddle()
					})

					// Hardware Telemetry Summary Box
					ui.Column(c).WidthPercent(100).Padding(9, 10).Gap(5).Radius(8).Background(p.CardBG).Border(1, p.Border).Children(func() {
						codecLabel := strings.ToUpper(strings.TrimSpace(a.fleetInspectorCodec))
						if codecLabel == "" {
							codecLabel = "AUTO"
						}
						inspectorMeta(c, p, "Codec", codecLabel+" / 60fps")
						inspectorMeta(c, p, "Transport", tr("DTLS-SRTP · E2EE"))
						inspectorMeta(c, p, "Device ID", shortID(device.ID))
						inspectorMeta(c, p, "Last seen", formatTimestamp(device.LastSeenAt))
					})
				})
			})

			ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)
			ui.Column(c).WidthPercent(100).Padding(10, 14).Gap(8).Children(func() {
				primaryButton(c, p, "Connect Desktop", playSVG, a.busy || a.session != nil || !device.Online, func() {
					a.selected = device.ID
					a.startSession()
				}).WidthPercent(100).Height(36)
				ui.Row(c).WidthPercent(100).Gap(8).Children(func() {
					secondaryButton(c, p, "Copy Device ID", copySVG, false, func() {
						a.copyDeviceID(device.ID)
					}).Grow(1).MinWidth(0).Height(31)
					dangerButton(c, p, "Remove device", closeSVG, false, func() {
						a.confirmDeleteDeviceID = device.ID
					}).Grow(1).MinWidth(0).Height(31)
				})
			})
		})
}

type groupSummary struct {
	Name  string
	Count int
}

func collectDeviceGroups(devices []client.Device) []groupSummary {
	counts := make(map[string]int)
	for _, d := range devices {
		g := strings.TrimSpace(d.GroupName)
		if g != "" {
			counts[g]++
		}
	}
	out := make([]groupSummary, 0, len(counts))
	for name, cnt := range counts {
		out = append(out, groupSummary{Name: name, Count: cnt})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (a *app) toggleDeviceFavorite(device client.Device) {
	if a.user.ID == "" {
		return
	}
	next := !device.Favorite
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		c := a.apiClient()
		updated, err := c.UpdateDevice(ctx, device.ID, client.DevicePatch{Favorite: &next})
		if err != nil && sessionInvalid(err) {
			if refErr := a.refreshAccessToken(ctx); refErr == nil {
				updated, err = c.UpdateDevice(ctx, device.ID, client.DevicePatch{Favorite: &next})
			}
		}
		a.update(func() {
			if err != nil {
				a.showToast(readableError(err), badgeDanger)
				return
			}
			for i := range a.devices {
				if a.devices[i].ID == updated.ID {
					a.devices[i] = updated
					break
				}
			}
		})
	}()
}

func (a *app) saveDeviceMetadata(deviceID string) {
	if a.fleetInspectorSaving || a.user.ID == "" {
		return
	}
	group := strings.TrimSpace(a.fleetInspectorGroup)
	mac := strings.TrimSpace(a.fleetInspectorMAC)
	if mac != "" {
		if _, err := net.ParseMAC(mac); err != nil {
			a.showToast(tr("Enter a valid MAC address (e.g. AA:BB:CC:DD:EE:FF)"), badgeDanger)
			return
		}
	}
	policy := strings.TrimSpace(a.fleetInspectorPolicy)
	codec := strings.TrimSpace(a.fleetInspectorCodec)
	a.fleetInspectorSaving = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		c := a.apiClient()
		patch := client.DevicePatch{
			GroupName:      &group,
			MACAddress:     &mac,
			AuthPolicy:     &policy,
			PreferredCodec: &codec,
		}
		updated, err := c.UpdateDevice(ctx, deviceID, patch)
		if err != nil && sessionInvalid(err) {
			if refErr := a.refreshAccessToken(ctx); refErr == nil {
				updated, err = c.UpdateDevice(ctx, deviceID, patch)
			}
		}
		a.update(func() {
			a.fleetInspectorSaving = false
			if err != nil {
				a.showToast(readableError(err), badgeDanger)
				return
			}
			for i := range a.devices {
				if a.devices[i].ID == updated.ID {
					a.devices[i] = updated
					break
				}
			}
			a.showToast(tr("Device metadata saved"), badgeSuccess)
		})
	}()
}

func (a *app) wakeSingleDevice(d client.Device) {
	go func() {
		if err := wol.Wake(d.MACAddress, ""); err != nil {
			a.update(func() { a.showToast(readableError(err), badgeDanger) })
			return
		}
		a.update(func() { a.showToast(tr("Wake-on-LAN sent")+" ("+d.Name+")", badgeSuccess) })
	}()
}

func (a *app) batchWakeOnLAN(devices []client.Device) {
	targets := make([]client.Device, 0)
	for _, d := range devices {
		if !d.Online && strings.TrimSpace(d.MACAddress) != "" {
			targets = append(targets, d)
		}
	}
	if len(targets) == 0 {
		a.showToast(tr("No offline devices with configured MAC address"), badgeNeutral)
		return
	}
	go func() {
		sent := 0
		for _, d := range targets {
			if err := wol.Wake(d.MACAddress, ""); err == nil {
				sent++
			}
		}
		a.update(func() {
			if sent == 0 {
				a.showToast(tr("Wake-on-LAN failed"), badgeDanger)
				return
			}
			a.showToast(fmt.Sprintf("%s (%d)", tr("Wake-on-LAN sent"), sent), badgeSuccess)
		})
	}()
}

func (a *app) exportFingerprintsJSON(devices []client.Device) {
	type fpItem struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		Platform    string `json:"platform"`
		Fingerprint string `json:"ed25519_fingerprint"`
		PublicKey   string `json:"public_key,omitempty"`
	}
	items := make([]fpItem, 0, len(devices))
	for _, d := range devices {
		items = append(items, fpItem{
			ID:          d.ID,
			Name:        d.Name,
			Platform:    d.Platform,
			Fingerprint: d.Fingerprint(),
			PublicKey:   d.PublicKey,
		})
	}
	data, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		a.showToast(readableError(err), badgeDanger)
		return
	}
	if err := clipboard.New().Write(clipboard.KindText, data); err != nil {
		a.showToast(tr("Copy failed"), badgeDanger)
		return
	}
	a.showToast(tr("Fingerprints JSON copied"), badgeSuccess)
}

func (a *app) deviceInspector(c *ui.Context, p palette) {
	allRemote, _ := splitRemoteAndLocal(a.visibleDevices(), a.isLocalDevice)
	selectedDev, ok := selectedRemoteDevice(allRemote, a.selected)
	a.fleetInspectorPanel(c, p, selectedDev, ok)
}

func remoteCodeStrip(c *ui.Context, a *app, p palette) {
	ui.Row(c).WidthPercent(100).Padding(9, 12).Gap(11).AlignItems(ui.Center).Background(p.CardBG).Border(1, p.Border).Radius(8).Children(func() {
		iconWell(c, p, linkSVG, 31, true)
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			tText(c, "Connect with a remote code").FontSize(11.5).FontWeight(620).TextColor(p.Text)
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
			ui.Column(c).Width(240).Shrink(0).Children(func() {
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
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				tText(c, "Encrypts the unattended PIN to the target device's X25519 key with no local prompt.").FontSize(10.5).LineHeight(1.4).TextColor(p.TextMuted)
				if a.sessionAuthErr != "" {
					tText(c, a.sessionAuthErr).FontSize(10.5).TextColor(p.Danger)
				}
			})
		})
	})
}

func deviceEmptyCard(c *ui.Context, a *app, p palette) {
	elevatedCard(c, p, 24, 20, 10, func() {
		ui.Column(c).WidthPercent(100).AlignItems(ui.Center).Gap(8).Children(func() {
			iconWell(c, p, monitorSVG, 40, true)
			tText(c, "No remote devices yet").FontSize(14).FontWeight(650).TextColor(p.Text)
			tText(c, "Install DeskPeer and sign in with the same account on another computer to control it from here in one click.").FontSize(11).LineHeight(1.45).TextColor(p.TextMuted)
			secondaryButton(c, p, "Refresh devices", refreshSVG, a.busy, a.refreshDevices)
		})
	})
}

func filteredEmptyCard(c *ui.Context, a *app, p palette) {
	elevatedCard(c, p, 22, 18, 8, func() {
		ui.Column(c).WidthPercent(100).AlignItems(ui.Center).Gap(7).Children(func() {
			tText(c, "No matching devices").FontSize(13.5).FontWeight(600).TextColor(p.Text)
			tText(c, "Try another keyword or clear the search filter.").FontSize(11).TextColor(p.TextMuted)
			secondaryButton(c, p, "Clear search", closeSVG, false, func() {
				a.deviceQuery = ""
				a.fleetStatusFilter = 0
				a.fleetGroupFilter = ""
			})
		})
	})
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

func devicePreviewPanel(c *ui.Context, a *app, p palette, device client.Device) {
	preview, hasPreview := a.devicePreview(device.ID)
	live := a.session != nil && a.session.targetID == device.ID
	panel := ui.Column(c).
		WidthPercent(100).
		Height(156).
		Background(p.StageBG).
		Border(1, p.BorderStrong).
		Radius(10).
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
					ui.Icon(c, monitorSVG).Size(36, 36).TextColor(p.OverlayText)
					tText(c, "No recent screen yet").FontSize(9.5).TextColor(ui.RGBA(246, 239, 250, 0.68)).SingleLine()
					tText(c, "Connect once to capture the last screen.").FontSize(8.5).TextColor(ui.RGBA(246, 239, 250, 0.50)).SingleLine()
				})
			}
			ui.Row(c).WidthPercent(100).Height(25).Padding(0, 9).Gap(6).AlignItems(ui.Center).Background(ui.RGBA(12, 10, 15, 0.72)).Children(func() {
				if hasPreview {
					dot := ui.RGBA(246, 239, 250, 0.55)
					if live {
						dot = p.Accent
					}
					ui.Box(c).Width(6).Height(6).Radius(3).Background(dot).Shrink(0)
					if live {
						tText(c, "Live screen").FontSize(8.5).FontWeight(600).TextColor(p.OverlayText)
					} else {
						tText(c, "Last screen").FontSize(8.5).FontWeight(600).TextColor(p.OverlayText)
					}
					ui.Text(c, "· "+preview.CapturedAt.Local().Format("15:04")).FontSize(8.5).TextColor(ui.RGBA(246, 239, 250, 0.65))
				} else {
					tText(c, "P2P").FontSize(8.5).FontWeight(600).TextColor(p.Accent)
					ui.Text(c, "DTLS-SRTP · E2EE").FontSize(8.5).TextColor(ui.RGBA(246, 239, 250, 0.65))
				}
				ui.Box(c).Grow(1)
				tText(c, "Up to 60 fps").FontSize(8.5).TextColor(p.OverlayText)
			})
		})
	panel.Tooltip(tr("Last remote screen captured on this controller."))
}

func deviceMoreButton(c *ui.Context, a *app, p palette, device client.Device) {
	btn := ui.ButtonBase(c).Label(tr("More")).Tooltip(tr("More")).Width(28).Height(28).Radius(7).Center().Shrink(0)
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
			a.confirmDeleteDeviceID = device.ID
		}
	})
}

func (a *app) confirmDeleteDeviceModal(c *ui.Context, p palette) {
	if a.confirmDeleteDeviceID == "" {
		return
	}
	open := true
	deviceName := a.confirmDeleteDeviceID
	for _, d := range a.devices {
		if d.ID == a.confirmDeleteDeviceID {
			deviceName = d.Name
			break
		}
	}
	modal := ui.DialogBase(c, &open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(10, 8, 14, 0.56))
		panel.
			Width(400).
			MaxWidthPercent(92).
			Padding(20).
			Gap(12).
			Background(p.CardBG).
			Border(1, p.Border).
			Radius(16).
			Shadow(0, 16, 40, 0, ui.RGBA(0, 0, 0, 0.42)).
			Children(func() {
				tText(c, "Remove device").FontSize(16).FontWeight(700).TextColor(p.Text)
				tText(c, trf("Remove %s from your account? Unattended sessions from this host will require re-enrollment.", deviceName)).FontSize(12).LineHeight(1.45).TextColor(p.TextMuted)
				ui.Row(c).WidthPercent(100).Gap(8).Justify(ui.End).Children(func() {
					secondaryButton(c, p, "Cancel", nil, false, func() {
						a.confirmDeleteDeviceID = ""
					}).Height(32)
					dangerButton(c, p, "Remove device", nil, a.busy, func() {
						id := a.confirmDeleteDeviceID
						a.confirmDeleteDeviceID = ""
						a.deleteDevice(id)
					}).Height(32)
				})
			})
	})
	modal.Label(tr("Remove device"))
	if !open || modal.Dismissed() {
		a.confirmDeleteDeviceID = ""
	}
}

func inspectorMeta(c *ui.Context, p palette, label, value string) {
	ui.Row(c).WidthPercent(100).Gap(8).AlignItems(ui.Start).Children(func() {
		ui.Text(c, tr(label)).Width(74).Shrink(0).FontSize(10).TextColor(p.TextMuted)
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
			strings.Contains(strings.ToLower(d.GroupName), q) ||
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
