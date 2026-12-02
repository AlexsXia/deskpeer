package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/autostart"
	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/clipboard"
	"syngnat.top/deskpeer/internal/unattended"
)

// settingsView implements D08 (Global Settings & Account Theme Sync) and routes to D09 when macOS permissions view is selected.
func (a *app) settingsView(c *ui.Context, p palette) {
	if a.showMacPermissions && runtime.GOOS == "darwin" {
		a.macPermissionsGuideView(c, p)
		return
	}
	a.languageIdx = currentLanguageIndex()
	if a.settingsBitrateMbps < 4 || a.settingsBitrateMbps > 50 {
		a.settingsBitrateMbps = max(4, a.accountPrefs.BitrateCapMbps)
		if a.settingsBitrateMbps == 0 {
			a.settingsBitrateMbps = 24
		}
	}
	a.settingsCodecIdx = codecIndex(a.accountPrefs.DefaultCodec)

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

				// FE01 Dark / Light Tray Preview Card
				ui.Column(c).WidthPercent(100).Padding(10).Radius(10).Background(p.CardBG).Border(1, p.Border).Gap(6).Children(func() {
					ui.Text(c, "FE01 · TRAY PREVIEW").FontSize(9).FontWeight(700).LetterSpacing(0.8).TextColor(p.TextMuted)
					ui.Row(c).WidthPercent(100).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Column(c).Width(32).Height(32).Radius(8).Background(ui.Hex("#141117")).Border(1, ui.Hex("#322938")).Center().Children(func() {
							ui.Icon(c, deskpeerLogoSVG).Size(20, 20).TextColor(ui.Hex("#FDF9EE"))
						})
						ui.Column(c).Width(32).Height(32).Radius(8).Background(ui.Hex("#FDF9EE")).Border(1, ui.Hex("#D5CCB9")).Center().Children(func() {
							ui.Icon(c, deskpeerLogoSVG).Size(20, 20).TextColor(ui.Hex("#303030"))
						})
						ui.Column(c).Grow(1).Children(func() {
							ui.Text(c, "12T Synced").FontSize(10.5).FontWeight(650).TextColor(p.Accent)
							ui.Text(c, "v"+currentVersion()).FontSize(9.5).TextColor(p.TextMuted)
						})
					})
				})

				ui.Box(c).Grow(1)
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
					secondaryButton(c, p, "Sign out", logOutSVG, false, a.signOut).WidthPercent(100).Height(32)
				}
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
						a.settingsBitrateMbps = def.BitrateCapMbps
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
						if craftedSegmented(c, p, &a.appearance, tr("Appearance"), "Follow system", "Light", "Dark") {
							a.setAppearance(a.appearance)
							next := a.accountPrefs
							next.ColorMode = appearanceModeToString(a.appearance)
							a.saveAccountPreferencesToServer(next)
						}

						tText(c, "Display language").FontSize(11).FontWeight(650).TextColor(p.TextMuted)
						if craftedSegmented(c, p, &a.languageIdx, tr("Display language"), "Follow system", "简体中文", "English") {
							setLanguageByIndex(a.languageIdx)
							a.localPrefs.Language = languageIdxToString(a.languageIdx)
							_ = saveLocalPrefs(a.localPrefs)
						}
					}).Grow(1).MinWidth(0)

					// CARD 2: Video & Bitrate Pipeline
					elevatedCard(c, p, 14, 16, 10, func() {
						tText(c, "Video & Bitrate Pipeline").FontSize(13).FontWeight(700).TextColor(p.Text)
						tText(c, "Preferred Video Codec").FontSize(11).FontWeight(650).TextColor(p.TextMuted)
						if craftedSegmentedFull(c, p, &a.settingsCodecIdx, "Codec", "AUTO", "VP8", "VP9", "AV1") {
							a.accountPrefs.DefaultCodec = codecNameForIdx(a.settingsCodecIdx)
						}

						tText(c, "Bitrate Cap").FontSize(11).FontWeight(650).TextColor(p.TextMuted)
						ui.Row(c).WidthPercent(100).Gap(8).AlignItems(ui.Center).Children(func() {
							secondaryButton(c, p, "-", nil, a.settingsBitrateMbps <= 4, func() {
								a.settingsBitrateMbps = max(4, a.settingsBitrateMbps-4)
							}).Height(28).PaddingX(12)
							ui.Box(c).Grow(1).Padding(6, 10).Radius(8).Background(p.SurfaceSubtle).Border(1, p.Border).Children(func() {
								ui.Text(c, fmt.Sprintf("%d Mbps", a.settingsBitrateMbps)).FontSize(12.5).FontWeight(700).TextColor(p.Accent)
							})
							secondaryButton(c, p, "+", nil, a.settingsBitrateMbps >= 50, func() {
								a.settingsBitrateMbps = min(50, a.settingsBitrateMbps+4)
							}).Height(28).PaddingX(12)
						})

						ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)
						tText(c, "Pre-connect Channels").FontSize(11).FontWeight(650).TextColor(p.TextMuted)
						tCheckbox(c, &a.preConnectChannels.Clipboard, "Clipboard")
						tCheckbox(c, &a.preConnectChannels.FileTransfer, "File transfer")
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
							a.accountPrefs.DefaultTurn = v
							if v {
								a.transportMode = 1
							} else {
								a.transportMode = 0
							}
						})
						ui.Column(c).WidthPercent(100).Gap(5).Children(func() {
							tText(c, "When closing DeskPeer").FontSize(11).FontWeight(600).TextColor(p.TextMuted)
							if craftedSegmented(c, p, &a.closeBehavior, tr("Window close behavior"), "Minimize to tray", "Exit directly") {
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

						ui.Row(c).Gap(6).Children(func() {
							primaryButton(c, p, "Enable unattended access", shieldSVG, a.busy, a.saveUnattendedPassword).Height(30)
							secondaryButton(c, p, "Disable", nil, a.busy || !a.localUnattendedEnabled, a.disableUnattended).Height(30)
						})

						autoLock := a.accountPrefs.AutoLockOnDisconnect
						compactToggleRow(c, p, "Auto-lock on disconnect", "", &autoLock, func(v bool) {
							a.accountPrefs.AutoLockOnDisconnect = v
						})
						if autoErr != autostart.ErrUnsupported {
							compactToggleRow(c, p, "Launch DeskPeer on system startup", autoStatus, &autostartOn, func(enable bool) {
								a.toggleOSAutostart(enable)
							})
						}
					}).Grow(1).MinWidth(0)
				})
			})
		})
	})
}

func (a *app) currentEditedAccountPrefs() client.AccountPreferences {
	next := a.accountPrefs
	next.ThemePreset = ResolveThemePreset(next.ThemePreset).ID
	next.ColorMode = appearanceModeToString(a.appearance)
	next.DefaultCodec = codecNameForIdx(a.settingsCodecIdx)
	next.BitrateCapMbps = clampInt(a.settingsBitrateMbps, 4, 50)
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
