package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/autostart"
	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/clipboard"
	"syngnat.top/deskpeer/internal/netlink"
	"syngnat.top/deskpeer/internal/privacycurtain"
	"syngnat.top/deskpeer/internal/unattended"
	"syngnat.top/deskpeer/internal/winlock"
)

// settingsView implements D08 (Global Settings & Account Theme Sync) and routes to D09 when macOS permissions view is selected.
func (a *app) settingsView(c *ui.Context, p palette) {
	if a.showMacPermissions && runtime.GOOS == "darwin" {
		a.macPermissionsGuideView(c, p)
		return
	}
	linkInfo := a.localLinkSnapshot()
	maxLinkMbps := netlink.ClampLinkMbps(linkInfo.SpeedMbps)
	midLinkMbps := netlink.DefaultBitrateForLink(maxLinkMbps)
	if !a.bitrateSliderDirty {
		if a.accountPrefs.BitrateCapMbps <= 0 {
			a.settingsBitrateMbps = midLinkMbps
		} else {
			a.settingsBitrateMbps = clampInt(a.accountPrefs.BitrateCapMbps, netlink.MinLinkMbps, maxLinkMbps)
		}
	} else {
		a.settingsBitrateMbps = clampInt(a.settingsBitrateMbps, netlink.MinLinkMbps, maxLinkMbps)
	}

	autoStatus, autoErr := a.autostartSnapshot()
	autostartOn := autoErr == nil && strings.TrimSpace(autoStatus) != ""

	fp := "UNVERIFIED"
	if a.identity != nil {
		if pub, err := a.identity.PublicBundle(); err == nil && pub != "" {
			fp = client.FormatPublicKeyFingerprint(pub)
		}
	}

	ui.Row(c).Fill().Background(p.WindowBG).Children(func() {
		// LEFT SIDEBAR: Category Jump + FE01 Tray Icon Preview + Permissions / Updates
		ui.Column(c).
			Width(220).
			HeightPercent(100).
			Shrink(0).
			Padding(14, 12).
			Gap(8).
			Background(p.SidebarBG).
			Border(1, p.Border).
			Children(func() {
				tText(c, "Settings").FontSize(13).FontWeight(700).TextColor(p.Text).Padding(2, 6)

				// Account & Node Status Card
				ui.Column(c).WidthPercent(100).Padding(10).Radius(10).Background(p.CardBG).Border(1, p.Border).Gap(5).Children(func() {
					tText(c, "Account & Node").FontSize(9.5).FontWeight(700).TextColor(p.TextMuted)
					acctName := tr("Guest mode")
					if a.user.ID != "" && strings.TrimSpace(a.user.Email) != "" {
						acctName = strings.TrimSpace(a.user.Email)
					}
					ui.Text(c, acctName).FontSize(11).FontWeight(650).TextColor(p.Text).SingleLine().TruncateMiddle()
					hostLabel := signalingDisplayHost(a.apiClient().BaseURL())
					sigDot := p.Warning
					sigText := hostLabel + tr(" · offline")
					if a.signalOnline && a.signalRTTMs > 0 {
						sigDot = p.Success
						sigText = fmt.Sprintf("%s · %dms", hostLabel, a.signalRTTMs)
					}
					ui.Row(c).WidthPercent(100).Gap(5).AlignItems(ui.Center).Children(func() {
						ui.Box(c).Width(6).Height(6).Radius(3).Background(sigDot).Shrink(0)
						ui.Text(c, sigText).FontSize(10).TextColor(p.TextMuted).SingleLine().TruncateMiddle().Grow(1)
					})
					ui.Text(c, "Ed25519 "+fp).FontSize(9.5).TextColor(p.Amethyst).SingleLine().TruncateMiddle()
				})

				ui.Box(c).Grow(1)
				ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)
				ui.Column(c).WidthPercent(100).Gap(7).Children(func() {
					if runtime.GOOS == "darwin" {
						secondaryButton(c, p, "macOS permissions", shieldSVG, false, func() {
							a.showMacPermissions = true
							a.loadMacPermissionReport()
						}).WidthPercent(100).Height(32)
					}
					secondaryButton(c, p, "Check for updates", refreshSVG, false, a.openUpdateDrawer).WidthPercent(100).Height(32)
					if a.user.ID == "" {
						primaryButton(c, p, "Sign in", arrowRightSVG, false, func() {
							a.selectNav(navWorkspace)
						}).WidthPercent(100).Height(32)
					} else {
						dangerButton(c, p, "Sign out", logOutSVG, false, a.signOut).WidthPercent(100).Height(32)
					}
				})
			})

		// RIGHT 2x2 SETTINGS MATRIX
		ui.Scroll(c).Grow(1).HeightPercent(100).Children(func() {
			ui.Column(c).WidthPercent(100).Padding(18, 22, 26, 22).Gap(12).Children(func() {
				// Top Action Header
				ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(10).Children(func() {
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						tText(c, "Settings").FontSize(19).FontWeight(700).TextColor(p.Text)
						tText(c, "Manage appearance, language, unattended access, and updates.").FontSize(11.5).TextColor(p.TextMuted)
					})
					secondaryButton(c, p, "Reset Defaults", refreshSVG, false, func() {
						def := client.DefaultAccountPreferences()
						a.bitrateSliderDirty = false
						a.settingsBitrateMbps = midLinkMbps
						a.languageIdx = 0
						setLanguageByIndex(0)
						a.saveAccountPreferencesToServer(def)
					}).Height(32)
					primaryButton(c, p, "Save & Sync to Account", checkSVG, false, func() {
						next := a.currentEditedAccountPrefs()
						a.saveAccountPreferencesToServer(next)
					}).Height(32)
				})

				// Row 1: Theme Preset & Account Sync + Video Codec & Bitrate
				ui.Row(c).WidthPercent(100).Gap(12).AlignItems(ui.Stretch).Children(func() {
					// CARD 1: Account Theme Preset Sync
					elevatedCard(c, p, 14, 16, 10, func() {
						preset := ResolveThemePreset(a.accountPrefs.ThemePreset)
						ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Children(func() {
							tText(c, "Theme Preset & Account Sync").FontSize(13).FontWeight(700).TextColor(p.Text)
							ui.Box(c).Grow(1)
							pillBadge(c, p, trf("%s Active", strings.ToUpper(preset.ID)), badgeAccent)
						})
						presets := RegisteredThemePresets()
						ui.Row(c).WidthPercent(100).Gap(6).Children(func() {
							for _, opt := range presets {
								selected := opt.ID == preset.ID
								chip := filterChip(c, p, opt.DisplayName(appLocale()), selected, func() {
									if selected {
										return
									}
									next := a.accountPrefs
									next.ThemePreset = opt.ID
									a.saveAccountPreferencesToServer(next)
								})
								chip.Grow(1)
							}
						})
						ui.Column(c).WidthPercent(100).Padding(10, 12).Radius(9).Background(p.AccentSoft).Border(1, p.AccentSoftBorder).Gap(3).Children(func() {
							ui.Text(c, preset.DisplayName(appLocale())).FontSize(12.5).FontWeight(700).TextColor(p.Text)
							ui.Text(c, preset.DisplayDescription(appLocale())).FontSize(10.5).LineHeight(1.35).TextColor(p.TextMuted)
						})
						tText(c, "Android auto-follows account preset changes.").FontSize(10.5).TextColor(p.Success)

						tText(c, "Appearance").FontSize(11).FontWeight(650).TextColor(p.TextMuted)
						if craftedSegmentedFull(c, p, &a.appearance, tr("Appearance"), "Follow system", "Light", "Dark") {
							a.setAppearance(a.appearance)
							next := a.accountPrefs
							next.ColorMode = appearanceModeToString(a.appearance)
							a.saveAccountPreferencesToServer(next)
						}

						tText(c, "Display language").FontSize(11).FontWeight(650).TextColor(p.TextMuted)
						if craftedSegmentedFull(c, p, &a.languageIdx, tr("Display language"), "Follow system", "简体中文", "English") {
							langStr := languageIdxToString(a.languageIdx)
							setLanguageByIndex(a.languageIdx)
							a.persistSettingsChange(func(next *client.AccountPreferences) {
								next.Language = langStr
							})
						}
					}).Grow(1).MinWidth(0)

					// CARD 2: Video & Bitrate Pipeline
					elevatedCard(c, p, 14, 16, 10, func() {
						tText(c, "Video & Bitrate Pipeline").FontSize(13).FontWeight(700).TextColor(p.Text)
						tText(c, "Preferred Video Codec").FontSize(11).FontWeight(650).TextColor(p.TextMuted)
						if craftedSegmentedFull(c, p, &a.settingsCodecIdx, "Codec", "AUTO", "VP8", "VP9", "AV1") {
							codecName := codecNameForIdx(a.settingsCodecIdx)
							a.persistSettingsChange(func(next *client.AccountPreferences) {
								next.DefaultCodec = codecName
							})
						}

						ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Children(func() {
							tText(c, "Bitrate Cap").FontSize(11).FontWeight(650).TextColor(p.TextMuted)
							linkText := trf("Link %s", netlink.FormatSpeed(maxLinkMbps))
							if strings.TrimSpace(linkInfo.Interface) != "" {
								linkText += " · " + linkInfo.Interface
							}
							ui.Box(c).Padding(2, 7).Radius(999).Background(p.NeutralBadgeBG).Border(1, p.NeutralBadgeBorder).Children(func() {
								ui.Text(c, linkText).FontSize(9.5).FontWeight(600).TextColor(p.TextMuted).SingleLine()
							})
							headerIconButton(c, p, refreshSVG, "Re-detect link bandwidth", a.refreshLocalLinkSpeedAsync)
							ui.Box(c).Grow(1)
							ui.Text(c, fmt.Sprintf("%d Mbps", a.settingsBitrateMbps)).FontSize(12.5).FontWeight(700).TextColor(p.Accent).SingleLine()
							if a.settingsBitrateMbps == midLinkMbps {
								ui.Box(c).Padding(2, 6).Radius(999).Background(p.AccentSoft).Border(1, p.AccentSoftBorder).Children(func() {
									tText(c, "Midpoint").FontSize(9.5).FontWeight(650).TextColor(p.AccentOnSurface)
								})
							}
						})

						sliderVal := float64(a.settingsBitrateMbps)
						sliderEl := ui.SliderBase(c, &sliderVal, float64(netlink.MinLinkMbps), float64(maxLinkMbps)).
							Step(1).
							WidthPercent(100).
							Height(28).
							PaddingX(10).
							Label(tr("Bitrate Cap"))
						sliderEl.Draw(func(painter *ui.Painter, rect ui.Rect) {
							trackX := rect.X + 10
							trackW := max(rect.W-20, 1)
							trackY := rect.Y + rect.H*0.5 - 3
							span := max(float64(maxLinkMbps-netlink.MinLinkMbps), 1)
							ratio := clampF32(float32((sliderVal-float64(netlink.MinLinkMbps))/span), 0, 1)
							midRatio := clampF32(float32((float64(midLinkMbps)-float64(netlink.MinLinkMbps))/span), 0, 1)
							thumbX := trackX + trackW*ratio
							midX := trackX + trackW*midRatio

							// Unfilled track with visible 1px border
							painter.Fill(ui.Rect{X: trackX, Y: trackY, W: trackW, H: 6}, p.TrackBG, 3)
							painter.Stroke(ui.Rect{X: trackX, Y: trackY, W: trackW, H: 6}, p.BorderStrong, 3, 1)

							// Filled active portion
							if fillW := thumbX - trackX; fillW > 0 {
								painter.Fill(ui.Rect{X: trackX, Y: trackY, W: fillW, H: 6}, p.Accent, 3)
							}

							// Midpoint notch tick
							painter.Fill(ui.Rect{X: midX - 1, Y: trackY - 3, W: 2, H: 12}, p.BorderStrong, 1)

							// Focus halo & draggable thumb
							if sliderEl.Focused() {
								painter.Stroke(ui.Rect{X: thumbX - 11, Y: rect.Y + rect.H*0.5 - 11, W: 22, H: 22}, p.AccentBorder, 11, 2)
							}
							thumbBG := p.CardBG
							if p.Dark {
								thumbBG = p.FlatThumbBG
							}
							painter.Fill(ui.Rect{X: thumbX - 8, Y: rect.Y + rect.H*0.5 - 8, W: 16, H: 16}, thumbBG, 8)
							painter.Stroke(ui.Rect{X: thumbX - 8, Y: rect.Y + rect.H*0.5 - 8, W: 16, H: 16}, p.Accent, 8, 2.5)
						})
						if sliderEl.Changed() {
							a.settingsBitrateMbps = clampInt(int(math.Round(sliderVal)), netlink.MinLinkMbps, maxLinkMbps)
							a.bitrateSliderDirty = true
						}
						if a.bitrateSliderDirty && !sliderEl.Pressed() {
							a.bitrateSliderDirty = false
							chosen := a.settingsBitrateMbps
							a.persistSettingsChange(func(next *client.AccountPreferences) {
								next.BitrateCapMbps = chosen
							})
						}

						ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Children(func() {
							ui.Text(c, fmt.Sprintf("%d Mbps", netlink.MinLinkMbps)).FontSize(9.5).TextColor(p.TextMuted)
							ui.Box(c).Grow(1)
							ui.Text(c, trf("Midpoint %d Mbps", midLinkMbps)).FontSize(9.5).FontWeight(600).TextColor(p.AccentOnSurface)
							ui.Box(c).Grow(1)
							ui.Text(c, trf("Max %s", netlink.FormatSpeed(maxLinkMbps))).FontSize(9.5).TextColor(p.TextMuted)
						})

						type bitratePreset struct {
							mbps  int
							label string
							auto  bool
						}
						rawPresets := []bitratePreset{
							{mbps: max(netlink.MinLinkMbps, maxLinkMbps/4), label: netlink.FormatSpeed(max(netlink.MinLinkMbps, maxLinkMbps/4))},
							{mbps: midLinkMbps, label: netlink.FormatSpeed(midLinkMbps), auto: true},
							{mbps: max(netlink.MinLinkMbps, maxLinkMbps*3/4), label: netlink.FormatSpeed(max(netlink.MinLinkMbps, maxLinkMbps*3/4))},
							{mbps: maxLinkMbps, label: netlink.FormatSpeed(maxLinkMbps)},
						}
						ui.Row(c).WidthPercent(100).Gap(6).Children(func() {
							seen := map[int]bool{}
							for _, item := range rawPresets {
								if seen[item.mbps] {
									continue
								}
								seen[item.mbps] = true
								presetItem := item
								filterChip(c, p, presetItem.label, a.settingsBitrateMbps == presetItem.mbps, func() {
									a.bitrateSliderDirty = false
									a.settingsBitrateMbps = presetItem.mbps
									a.persistSettingsChange(func(next *client.AccountPreferences) {
										if presetItem.auto {
											next.BitrateCapMbps = 0
										} else {
											next.BitrateCapMbps = presetItem.mbps
										}
									})
								}).Grow(1).Padding(0, 6)
							}
						})

						ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)
						tText(c, "Pre-connect Channels").FontSize(11).FontWeight(650).TextColor(p.TextMuted)
						prevClip := a.preConnectChannels.Clipboard
						prevFiles := a.preConnectChannels.FileTransfer
						ui.Row(c).WidthPercent(100).Gap(8).Children(func() {
							ui.Row(c).Grow(1).MinWidth(0).Padding(8, 10).Radius(8).Background(p.SurfaceSubtle).Border(1, p.Border).AlignItems(ui.Center).Children(func() {
								tCheckbox(c, &a.preConnectChannels.Clipboard, "Clipboard")
							})
							ui.Row(c).Grow(1).MinWidth(0).Padding(8, 10).Radius(8).Background(p.SurfaceSubtle).Border(1, p.Border).AlignItems(ui.Center).Children(func() {
								tCheckbox(c, &a.preConnectChannels.FileTransfer, "File transfer")
							})
						})
						if a.preConnectChannels.Clipboard != prevClip || a.preConnectChannels.FileTransfer != prevFiles {
							clipVal := a.preConnectChannels.Clipboard
							filesVal := a.preConnectChannels.FileTransfer
							a.persistSettingsChange(func(next *client.AccountPreferences) {
								next.DefaultAllowClipboard = clipVal
								next.DefaultAllowFiles = filesVal
							})
						}
						tText(c, "Applied by default to newly opened remote sessions.").FontSize(10).TextColor(p.TextMuted)
					}).Grow(1).MinWidth(0)
				})

				// Row 2: Signaling/TURN + Security/Unattended/Autostart
				ui.Row(c).WidthPercent(100).Gap(12).AlignItems(ui.Stretch).Children(func() {
					// CARD 3: Signaling, STUN & ONIE TURN
					elevatedCard(c, p, 14, 16, 10, func() {
						ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Children(func() {
							tText(c, "Signaling, STUN & ONIE TURN").FontSize(13).FontWeight(700).TextColor(p.Text)
							ui.Box(c).Grow(1)
							if a.signalOnline && a.signalRTTMs > 0 {
								pillBadge(c, p, fmt.Sprintf("%d ms", a.signalRTTMs), badgeSuccess)
							}
						})
						ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Children(func() {
							textInputField(c, p, &a.serverURLInput, textInputOptions{
								Label:       "Signaling Server",
								Placeholder: defaultServerURL,
								Icon:        serverSVG,
								Height:      33,
								OnSubmit:    func() { a.applyServerURL(a.serverURLInput) },
							}).Grow(1)
							secondaryButton(c, p, "Test RTT", refreshSVG, false, func() {
								a.applyServerURL(a.serverURLInput)
							}).Height(33)
						})
						turnDefault := a.accountPrefs.DefaultTurn
						compactToggleRow(c, p, "ONIE TURN Relay", "P2P direct by default; TURN is only enabled manually.", &turnDefault, func(v bool) {
							a.persistSettingsChange(func(next *client.AccountPreferences) {
								next.DefaultTurn = v
							})
						})
						ui.Column(c).WidthPercent(100).Gap(5).Children(func() {
							tText(c, "When closing DeskPeer").FontSize(11).FontWeight(600).TextColor(p.TextMuted)
							if craftedSegmentedFull(c, p, &a.closeBehavior, tr("Window close behavior"), "Minimize to tray", "Exit directly") {
								a.setCloseBehavior(a.closeBehavior)
							}
						})
					}).Grow(1).MinWidth(0)

					// CARD 4: Security, Identity & Autostart
					elevatedCard(c, p, 14, 16, 10, func() {
						ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Children(func() {
							tText(c, "Security, Identity & Autostart").FontSize(13).FontWeight(700).TextColor(p.Text)
							ui.Box(c).Grow(1)
							if a.localUnattendedEnabled {
								ringStatusBadge(c, p, "Enabled", true)
							} else {
								ringStatusBadge(c, p, "Disabled", false)
							}
						})

						ui.Row(c).WidthPercent(100).Padding(7, 10).Radius(8).Background(p.SurfaceSubtle).Border(1, p.Border).AlignItems(ui.Center).Gap(8).Children(func() {
							ui.Text(c, "Ed25519 "+fp).FontSize(11).FontWeight(650).TextColor(p.Accent).Grow(1).SingleLine().TruncateMiddle()
							secondaryButton(c, p, "Copy", copySVG, fp == "UNVERIFIED", func() {
								if fp == "UNVERIFIED" {
									return
								}
								if err := clipboard.New().Write(clipboard.KindText, []byte(fp)); err != nil {
									a.showToast(tr("Copy failed"), badgeDanger)
								} else {
									a.showToast(tr("Copied"), badgeSuccess)
								}
							}).Height(26)
						})

						tField(c, "New unattended PIN", func() {
							passwordInputField(c, p, &a.settingsPassword, passwordInputOptions{
								Label:       "New unattended PIN",
								Placeholder: "Enter a 6-digit PIN",
								Show:        &a.showSettingsPassword,
								Height:      33,
								HasError:    a.settingsErr != "",
								OnSubmit:    a.saveUnattendedPassword,
								OnChange: func() {
									if pin := unattended.NormalizePIN(a.settingsPassword); pin != a.settingsPassword {
										a.settingsPassword = pin
									}
									a.settingsErr = ""
								},
							})
						}).Error(tr(a.settingsErr))

						ui.Row(c).WidthPercent(100).Gap(8).Children(func() {
							primaryButton(c, p, "Enable unattended access", shieldSVG, a.busy, a.saveUnattendedPassword).Grow(1).Height(32)
							secondaryButton(c, p, "Disable", nil, a.busy || !a.localUnattendedEnabled, a.disableUnattended).Height(32).PaddingX(14)
						})

						curtainOn := a.hostPrivacyCurtain
						curtainDesc := "Cover local screens in pure black while controlled; remote view and input stay normal (Ctrl+Alt+P to exit locally)."
						if !privacycurtain.Supported() {
							curtainDesc = "Supported on Windows 10 2004+, macOS, and Linux X11 controlled hosts (Linux Wayland is not supported)."
						}
						compactToggleRow(c, p, "Host privacy blackout screen", curtainDesc, &curtainOn, func(v bool) {
							a.setPersistentHostPrivacyCurtain(v)
						})

						autoLock := a.accountPrefs.AutoLockOnDisconnect
						compactToggleRow(c, p, "Auto-lock on disconnect", "", &autoLock, func(v bool) {
							a.persistSettingsChange(func(next *client.AccountPreferences) {
								next.AutoLockOnDisconnect = v
							})
						})
						if autoErr != autostart.ErrUnsupported {
							compactToggleRow(c, p, "Launch DeskPeer on system startup", autoStatus, &autostartOn, func(enable bool) {
								a.toggleOSAutostart(enable)
							})
						}
						if runtime.GOOS == "windows" {
							ui.Column(c).WidthPercent(100).Gap(8).Padding(10, 12).Radius(10).Background(p.SurfaceSubtle).Border(1, p.Border).Children(func() {
								svcLabel := "Not installed"
								svcTone := badgeNeutral
								switch a.winServiceStatus {
								case winlock.ServiceRunning:
									svcLabel = "Running"
									svcTone = badgeSuccess
								case winlock.ServiceStopped:
									svcLabel = "Stopped"
									svcTone = badgeAccent
								}
								ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(8).Children(func() {
									tText(c, "DeskPeer System Service").FontSize(12).FontWeight(650).TextColor(p.Text).Grow(1)
									pillBadge(c, p, tr(svcLabel), svcTone)
								})
								tText(c, "Allows remote control on the Windows lock screen and UAC prompts.").FontSize(11).TextColor(p.TextMuted)
								ui.Row(c).WidthPercent(100).Gap(8).Children(func() {
									if a.winServiceStatus != winlock.ServiceRunning {
										primaryButton(c, p, "Enable System Service", shieldSVG, a.winServiceBusy, a.enableWindowsService).Grow(1).Height(31)
									} else {
										secondaryButton(c, p, "Reinstall Service", refreshSVG, a.winServiceBusy, a.enableWindowsService).Grow(1).Height(31)
										secondaryButton(c, p, "Uninstall Service", nil, a.winServiceBusy, a.uninstallWindowsService).Height(31).PaddingX(12)
									}
								})

								autoUnlockOn := a.hostAutoUnlock
								compactToggleRow(
									c,
									p,
									"Auto-unlock Windows lock screen",
									"Automatically unlock this Windows PC when a same-account trusted device connects (requires DeskPeer System Service and a locally saved Windows password or PIN).",
									&autoUnlockOn,
									a.setPersistentHostAutoUnlock,
								)
								if a.hostAutoUnlock || a.unlockCredConfigured {
									credPlaceholder := "Enter Windows password or PIN"
									if a.unlockCredConfigured {
										credPlaceholder = "Saved locally (enter to replace)"
									}
									tField(c, "Windows sign-in password or PIN", func() {
										passwordInputField(c, p, &a.unlockPassword, passwordInputOptions{
											Label:       "Windows sign-in password or PIN",
											Placeholder: credPlaceholder,
											Show:        &a.showUnlockPassword,
											Height:      33,
											HasError:    a.unlockCredErr != "",
											OnSubmit:    a.saveWindowsUnlockCredential,
											OnChange: func() {
												a.unlockCredErr = ""
											},
										})
									}).Error(tr(a.unlockCredErr))
									tText(c, "Encrypted locally with Windows DPAPI; never uploaded to the server.").FontSize(11).TextColor(p.TextMuted)
									ui.Row(c).WidthPercent(100).Gap(8).Children(func() {
										primaryButton(c, p, "Save Unlock Credential", shieldSVG, false, a.saveWindowsUnlockCredential).Grow(1).Height(31)
										secondaryButton(c, p, "Clear", nil, !a.unlockCredConfigured, a.clearWindowsUnlockCredential).Height(31).PaddingX(14)
									})
								}
							})
						}
					}).Grow(1).MinWidth(0)
				})
			})
		})
	})
}

func (a *app) persistSettingsChange(mutate func(*client.AccountPreferences)) {
	next := a.currentEditedAccountPrefs()
	if mutate != nil {
		mutate(&next)
	}
	a.saveAccountPreferencesToServer(next)
}

func (a *app) currentEditedAccountPrefs() client.AccountPreferences {
	next := a.accountPrefs
	next.ThemePreset = ResolveThemePreset(next.ThemePreset).ID
	next.ColorMode = appearanceModeToString(a.appearance)
	next.Language = languageIdxToString(a.languageIdx)
	next.DefaultCodec = codecNameForIdx(a.settingsCodecIdx)
	maxMbps := a.effectiveMaxBitrateMbps()
	midMbps := netlink.DefaultBitrateForLink(maxMbps)
	if a.accountPrefs.BitrateCapMbps <= 0 && a.settingsBitrateMbps == midMbps {
		next.BitrateCapMbps = 0
	} else {
		next.BitrateCapMbps = clampInt(a.settingsBitrateMbps, netlink.MinLinkMbps, maxMbps)
	}
	next.DefaultAllowClipboard = a.preConnectChannels.Clipboard
	next.DefaultAllowFiles = a.preConnectChannels.FileTransfer
	return next
}

func (a *app) toggleOSAutostart(enable bool) {
	go func() {
		var err error
		if enable {
			exe, e := managedAgentExecutable()
			if e != nil {
				exe, e = os.Executable()
			}
			if e != nil {
				err = e
			} else {
				dir, _ := os.UserConfigDir()
				cfgPath := filepath.Join(dir, "DeskPeer", "agent.json")
				if _, statErr := os.Stat(cfgPath); os.IsNotExist(statErr) {
					if mkErr := os.MkdirAll(filepath.Dir(cfgPath), 0o700); mkErr != nil {
						err = mkErr
					} else {
						err = os.WriteFile(cfgPath, []byte("{}\n"), 0o600)
					}
				}
				if err == nil {
					err = autostart.Install(exe, cfgPath)
				}
			}
		} else {
			err = autostart.Uninstall()
		}
		a.refreshAutostartStatusAsync()
		a.update(func() {
			if err != nil {
				a.showToast(readableError(err), badgeDanger)
			} else if enable {
				a.showToast(tr("Autostart installed"), badgeSuccess)
			} else {
				a.showToast(tr("Autostart removed"), badgeNeutral)
			}
		})
	}()
}

func codecIndex(codec string) int {
	switch strings.ToLower(strings.TrimSpace(codec)) {
	case "vp8":
		return 1
	case "vp9":
		return 2
	case "av1":
		return 3
	default:
		return 0
	}
}

func codecNameForIdx(idx int) string {
	switch idx {
	case 1:
		return "vp8"
	case 2:
		return "vp9"
	case 3:
		return "av1"
	default:
		return "auto"
	}
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
