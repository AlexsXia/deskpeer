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

// fleetMatrixView implements D02: Scalable 36+ Device Fleet Matrix with Batch WoL, Export & Device Patch.
func (a *app) fleetMatrixView(c *ui.Context, p palette) {
	allRemote, _ := splitRemoteAndLocal(a.visibleDevices(), a.isLocalDevice)
	groups := collectDeviceGroups(allRemote)

	// Filter by group & query
	filtered := filterDevices(allRemote, a.deviceQuery)
	groupFilter := strings.TrimSpace(a.fleetGroupFilter)
	gridDevices := make([]client.Device, 0, len(filtered))
	for _, d := range filtered {
		if groupFilter == "__fav" && !d.Favorite {
			continue
		} else if groupFilter == "__ungrouped" && strings.TrimSpace(d.GroupName) != "" {
			continue
		} else if groupFilter != "" && groupFilter != "__fav" && groupFilter != "__ungrouped" && strings.TrimSpace(d.GroupName) != groupFilter {
			continue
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

	ui.Row(c).Fill().Background(p.WindowBG).Children(func() {
		// LEFT RAIL (218px): Groups + Stats + Batch Actions
		ui.Column(c).
			Width(218).
			HeightPercent(100).
			Shrink(0).
			Background(p.SidebarBG).
			Border(1, p.Border).
			Children(func() {
				ui.Scroll(c).Grow(1).WidthPercent(100).Children(func() {
					ui.Column(c).WidthPercent(100).Padding(12, 10).Gap(5).Children(func() {
						tText(c, "Group").FontSize(10).FontWeight(700).LetterSpacing(0.5).TextColor(p.TextMuted).Padding(2, 8)
						fleetGroupRow(c, p, "All", fmt.Sprintf("%d", len(allRemote)), a.fleetGroupFilter == "", func() { a.fleetGroupFilter = "" })
						favCount := 0
						onlineCount := 0
						ungroupedCount := 0
						for _, d := range allRemote {
							if d.Favorite {
								favCount++
							}
							if d.Online {
								onlineCount++
							}
							if strings.TrimSpace(d.GroupName) == "" {
								ungroupedCount++
							}
						}
						fleetGroupRow(c, p, "Favorites", fmt.Sprintf("%d", favCount), a.fleetGroupFilter == "__fav", func() { a.fleetGroupFilter = "__fav" })
						for _, g := range groups {
							gName := g.Name
							fleetGroupRowRaw(c, p, gName, fmt.Sprintf("%d", g.Count), a.fleetGroupFilter == gName, func() { a.fleetGroupFilter = gName })
						}
						fleetGroupRow(c, p, "Ungrouped", fmt.Sprintf("%d", ungroupedCount), a.fleetGroupFilter == "__ungrouped", func() { a.fleetGroupFilter = "__ungrouped" })

						ui.Box(c).Height(1).WidthPercent(100).Background(p.Border).Margin(6, 4)

						// Trust Posture Stats
						ui.Column(c).WidthPercent(100).Padding(8, 10).Radius(8).Background(p.CardBG).Border(1, p.Border).Gap(4).Children(func() {
							ui.Row(c).WidthPercent(100).Children(func() {
								tText(c, "Online").FontSize(10.5).TextColor(p.TextMuted)
								ui.Box(c).Grow(1)
								ui.Text(c, fmt.Sprintf("%d / %d", onlineCount, len(allRemote))).FontSize(10.5).FontWeight(700).TextColor(p.Success)
							})
							ui.Row(c).WidthPercent(100).Children(func() {
								tText(c, "Security").FontSize(10.5).TextColor(p.TextMuted)
								ui.Box(c).Grow(1)
								ui.Text(c, "Ed25519").FontSize(10.5).FontWeight(650).TextColor(p.Accent)
							})
						})

						secondaryButton(c, p, "Batch Wake-on-LAN", playSVG, false, func() {
							a.batchWakeOnLAN(gridDevices)
						}).WidthPercent(100).Height(31)

						secondaryButton(c, p, "Export Ed25519 Fingerprints", copySVG, false, func() {
							a.exportFingerprintsJSON(gridDevices)
						}).WidthPercent(100).Height(31)
					})
				})
			})

		// CENTER MATRIX GRID
		ui.Column(c).Grow(1).HeightPercent(100).MinWidth(0).Background(p.WindowBG).Children(func() {
			ui.Row(c).WidthPercent(100).Padding(12, 16).Gap(10).AlignItems(ui.Center).Children(func() {
				autoFocus := a.searchFocusRequested
				a.searchFocusRequested = false
				craftedSearchFieldFocus(c, p, &a.deviceQuery, "Search devices", "Search devices…", autoFocus).Width(260)
				sortLabel := "Recent first"
				if a.deviceSortByName {
					sortLabel = "Name"
				}
				toolbarIconButton(c, p, sortSVG, sortLabel, func() {
					a.deviceSortByName = !a.deviceSortByName
				})
				headerIconButton(c, p, refreshSVG, "Refresh", a.refreshDevices)
				ui.Box(c).Grow(1)
				pillBadge(c, p, fmt.Sprintf("%d", len(gridDevices)), badgeNeutral)
			})
			ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)

			ui.Scroll(c).Grow(1).WidthPercent(100).Children(func() {
				ui.Column(c).WidthPercent(100).Padding(14, 16, 20, 16).Gap(10).Children(func() {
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
					cols := 2
					if w, _ := c.Size(); w >= 1220 {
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
		})

		// RIGHT INSPECTOR (336px)
		a.fleetInspectorPanel(c, p, selectedDev, hasSelected)
	})
	a.confirmDeleteDeviceModal(c, p)
}

func fleetGroupRow(c *ui.Context, p palette, label, count string, active bool, onClick func()) {
	fleetGroupRowText(c, p, tr(label), count, active, onClick)
}

func fleetGroupRowRaw(c *ui.Context, p palette, label, count string, active bool, onClick func()) {
	fleetGroupRowText(c, p, label, count, active, onClick)
}

func fleetGroupRowText(c *ui.Context, p palette, displayLabel, count string, active bool, onClick func()) {
	btn := ui.ButtonBase(c).Label(displayLabel).WidthPercent(100).Height(31).Padding(0, 10).Radius(8).AlignItems(ui.Center)
	fg := p.TextMuted
	if active {
		btn.Background(p.FlatNavActiveBG)
		fg = p.Text
	} else if btn.Hovered() {
		btn.Background(p.FlatNavHoverBG)
		fg = p.Text
	}
	btn.Children(func() {
		ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Text(c, displayLabel).FontSize(11.5).FontWeight(600).TextColor(fg).SingleLine().TruncateMiddle().Grow(1)
			if count != "" {
				ui.Text(c, count).FontSize(10.5).FontWeight(600).TextColor(p.TextMuted)
			}
		})
	})
	if btn.Clicked() && onClick != nil {
		onClick()
	}
}

func fleetMatrixCard(c *ui.Context, a *app, p palette, device client.Device, selected bool) {
	bg := p.CardBG
	border := p.Border
	if selected {
		bg = p.AccentSoft
		border = p.AccentBorder
	}
	card := ui.ButtonBase(c).
		Label(device.Name).
		Grow(1).
		MinWidth(0).
		Padding(12, 13).
		Radius(11).
		Background(bg).
		Border(1, border)
	if !selected && card.Hovered() {
		card.Background(p.SurfaceHover)
		card.Border(1, p.AmethystBorder)
	}
	card.Children(func() {
		ui.Column(c).WidthPercent(100).Gap(8).Children(func() {
			ui.Row(c).WidthPercent(100).Gap(8).AlignItems(ui.Center).Children(func() {
				iconWell(c, p, deviceIcon(device.Platform), 30, selected)
				ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
					ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
						ui.Text(c, device.Name).FontSize(12.5).FontWeight(650).TextColor(p.Text).SingleLine().TruncateMiddle()
						if device.Favorite {
							ui.Text(c, "★").FontSize(11).TextColor(p.Accent)
						}
					})
					ui.Text(c, devicePlatformLabel(device.Platform)).FontSize(10).TextColor(p.TextMuted).SingleLine()
				})
				deviceOnlineStatus(c, p, device.Online)
			})
			ui.Row(c).WidthPercent(100).Gap(5).AlignItems(ui.Center).Children(func() {
				if strings.TrimSpace(device.GroupName) != "" {
					rawPillBadge(c, p, strings.TrimSpace(device.GroupName), badgeAccent)
				}
				policy := device.AuthPolicy
				if policy == "" {
					policy = "trusted"
				}
				pillBadge(c, p, strings.ToUpper(policy), badgeNeutral)
				ui.Box(c).Grow(1)
				ui.Text(c, shortID(device.ID)).FontSize(9.5).TextColor(p.TextMuted)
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

func (a *app) fleetInspectorPanel(c *ui.Context, p palette, device client.Device, hasSelected bool) {
	ui.Column(c).
		Width(336).
		HeightPercent(100).
		Shrink(0).
		Background(p.SidebarBG).
		Border(1, p.Border).
		Children(func() {
			if !hasSelected {
				ui.Column(c).Fill().Padding(16).Gap(10).Center().Children(func() {
					iconWell(c, p, monitorSVG, 40, false)
					tText(c, "Select a device").FontSize(13).FontWeight(600).TextColor(p.Text)
				})
				return
			}
			ui.Row(c).WidthPercent(100).Padding(13, 14).Gap(9).AlignItems(ui.Center).Children(func() {
				iconWell(c, p, deviceIcon(device.Platform), 32, true)
				ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
					ui.Text(c, device.Name).FontSize(13).FontWeight(650).TextColor(p.Text).SingleLine().TruncateMiddle()
					ui.Text(c, "Ed25519 "+device.Fingerprint()).FontSize(10).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
				})
				favLabel := "☆"
				if device.Favorite {
					favLabel = "★"
				}
				favBtn := ui.ButtonBase(c).Label(tr("Favorite")).Width(28).Height(28).Radius(7).Center().Background(p.FlatButtonBG)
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
					miniOpticalBridge(c, p, 34, "Optical fiber peer bridge")
					devicePreviewPanel(c, a, p, device)

					tText(c, "Device Metadata").FontSize(10.5).FontWeight(700).TextColor(p.TextMuted)
					textInputField(c, p, &a.fleetInspectorGroup, textInputOptions{
						Label:       "Group",
						Placeholder: "e.g. Lab / Home / Office",
						Height:      33,
					})
					textInputField(c, p, &a.fleetInspectorMAC, textInputOptions{
						Label:       "MAC Address",
						Placeholder: "AA:BB:CC:DD:EE:FF",
						Height:      33,
					})

					tText(c, "Auth Policy").FontSize(10.5).FontWeight(650).TextColor(p.TextMuted)
					ui.Row(c).WidthPercent(100).Gap(5).Children(func() {
						filterChip(c, p, "Trusted", a.fleetInspectorPolicy == "trusted", func() { a.fleetInspectorPolicy = "trusted" })
						filterChip(c, p, "PIN Required", a.fleetInspectorPolicy == "pin", func() { a.fleetInspectorPolicy = "pin" })
						filterChip(c, p, "Attended Approval", a.fleetInspectorPolicy == "attended", func() { a.fleetInspectorPolicy = "attended" })
					})

					ui.Row(c).WidthPercent(100).Gap(8).Children(func() {
						secondaryButton(c, p, "Save Device Metadata", checkSVG, a.fleetInspectorSaving, func() {
							a.saveDeviceMetadata(device.ID)
						}).Grow(1).Height(31)
						if strings.TrimSpace(device.MACAddress) != "" && !device.Online {
							secondaryButton(c, p, "Wake", playSVG, false, func() {
								a.wakeSingleDevice(device)
							}).Height(31)
						}
					})

					ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)
					inspectorMeta(c, p, "Device ID", shortID(device.ID))
					inspectorMeta(c, p, "Last seen", formatTimestamp(device.LastSeenAt))
					if device.LastIP != "" {
						inspectorMeta(c, p, "Last IP", device.LastIP)
					}
				})
			})

			ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)
			ui.Row(c).WidthPercent(100).Padding(11, 14).Gap(8).Children(func() {
				primaryButton(c, p, "Connect Desktop", playSVG, a.busy || a.session != nil || !device.Online, func() {
					a.selected = device.ID
					a.startSession()
				}).Grow(1).Height(34)
				headerIconButton(c, p, copySVG, "Copy Device ID", func() {
					a.copyDeviceID(device.ID)
				})
				deviceMoreButton(c, a, p, device)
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
