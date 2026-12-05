package main

import (
	"runtime"
	"strings"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/autostart"
	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/clipboard"
	"syngnat.top/deskpeer/internal/unattended"
	"syngnat.top/deskpeer/internal/winlock"
)

func (a *app) settingsAppearancePanel(c *ui.Context, p palette) {
	// Card A: Theme Preset & Account Sync
	elevatedCard(c, p, 16, 18, 12, func() {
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
					a.selectThemePreset(opt.ID)
				})
				chip.Grow(1)
			}
		})
		ui.Column(c).WidthPercent(100).Padding(10, 12).Radius(9).Background(p.AccentSoft).Border(1, p.AccentSoftBorder).Gap(3).Children(func() {
			ui.Text(c, preset.DisplayName(appLocale())).FontSize(12.5).FontWeight(700).TextColor(p.Text)
			ui.Text(c, preset.DisplayDescription(appLocale())).FontSize(10.5).LineHeight(1.35).TextColor(p.TextMuted)
		})
		tText(c, "Android auto-follows account preset changes.").FontSize(10.5).TextColor(p.Success)
	})

	// Card B: Appearance & Display Language
	elevatedCard(c, p, 16, 18, 12, func() {
		tText(c, "Appearance & Display Language").FontSize(13).FontWeight(700).TextColor(p.Text)

		ui.Column(c).WidthPercent(100).Gap(6).Children(func() {
			tText(c, "Appearance").FontSize(11).FontWeight(650).TextColor(p.TextMuted)
			if craftedSegmentedFull(c, p, &a.appearance, tr("Appearance"), "Follow system", "Light", "Dark") {
				a.setAppearance(a.appearance)
				next := a.accountPrefs
				next.ColorMode = appearanceModeToString(a.appearance)
				a.saveAccountPreferencesToServer(next)
			}
		})

		ui.Column(c).WidthPercent(100).Gap(6).Children(func() {
			tText(c, "Display language").FontSize(11).FontWeight(650).TextColor(p.TextMuted)
			if craftedSegmentedFull(c, p, &a.languageIdx, tr("Display language"), "Follow system", "简体中文", "English") {
				langStr := languageIdxToString(a.languageIdx)
				setLanguageByIndex(a.languageIdx)
				a.persistSettingsChange(func(next *client.AccountPreferences) {
					next.Language = langStr
				})
			}
		})
	})
}

func (a *app) settingsMediaPanel(c *ui.Context, p palette) {
	// Card A: Sharp Text & Session Video Controls Note
	elevatedCard(c, p, 16, 18, 12, func() {
		tText(c, "Session Channels & Display").FontSize(13).FontWeight(700).TextColor(p.Text)
		prevSharp444 := a.localPrefs.SharpText444
		ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
				tText(c, "Sharp Text (4:4:4)").FontSize(12).FontWeight(600).TextColor(p.Text)
				tText(c, "Full-chroma VP9 for crisp text on P2P.").FontSize(10).TextColor(p.TextMuted)
			})
			tToggle(c, &a.localPrefs.SharpText444, "Sharp Text (4:4:4)")
		})
		if a.localPrefs.SharpText444 != prevSharp444 {
			_ = saveLocalPrefs(a.localPrefs)
			if a.session != nil && a.session.sharpText444 != a.localPrefs.SharpText444 {
				a.session.sharpText444 = a.localPrefs.SharpText444
				go a.session.sendVideoSettings()
			}
		}
		ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)
		tText(c, "Adjust video codec and bitrate cap directly from the Display menu while controlling a remote device.").FontSize(11).TextColor(p.TextMuted)
	})

	// Card B: Pre-connect Channels
	elevatedCard(c, p, 16, 18, 12, func() {
		tText(c, "Pre-connect Channels").FontSize(13).FontWeight(700).TextColor(p.Text)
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
	})
}

func (a *app) settingsNetworkPanel(c *ui.Context, p palette) {
	// Card A: Signaling, STUN & ONIE TURN
	elevatedCard(c, p, 16, 18, 12, func() {
		ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Children(func() {
			tText(c, "Signaling, STUN & ONIE TURN").FontSize(13).FontWeight(700).TextColor(p.Text)
			ui.Box(c).Grow(1)
			if a.signalOnline && a.signalRTTMs > 0 {
				pillBadge(c, p, formatSignalRTTBadge(a.signalRTTMs, a.signalEdgePOP), badgeSuccess)
			}
		})
		tText(c, "Leave blank to use the default server; enter a custom https:// URL to override.").FontSize(10).TextColor(p.TextMuted)
		ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Children(func() {
			textInputField(c, p, &a.serverURLInput, textInputOptions{
				Label:       "Signaling Server",
				Placeholder: "Leave blank for default server",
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
		a.renderLegacyTURNNodeSelector(c, p, false)
	})

	a.renderLegacyCustomICESection(c, p)

	// Card B: Window & Tray Behavior
	elevatedCard(c, p, 16, 18, 12, func() {
		tText(c, "Window & Tray Behavior").FontSize(13).FontWeight(700).TextColor(p.Text)
		ui.Column(c).WidthPercent(100).Gap(6).Children(func() {
			tText(c, "When closing DeskPeer").FontSize(11).FontWeight(600).TextColor(p.TextMuted)
			if craftedSegmentedFull(c, p, &a.closeBehavior, tr("Window close behavior"), "Minimize to tray", "Exit directly") {
				a.setCloseBehavior(a.closeBehavior)
			}
			if !a.closeBehaviorChosen {
				tText(c, "Not set yet — DeskPeer will ask the first time you close the window.").FontSize(10.5).TextColor(p.TextMuted)
			}
		})
	})
}

func (a *app) settingsSecurityPanel(c *ui.Context, p palette, fp, autoStatus string, autoErr error, autostartOn bool) {
	// Card A: Identity & Unattended Access
	elevatedCard(c, p, 16, 18, 12, func() {
		ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Children(func() {
			tText(c, "Identity & Unattended Access").FontSize(13).FontWeight(700).TextColor(p.Text)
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

		if fixedCode := a.localFixedDeviceCode(); len(fixedCode) == 9 {
			ui.Row(c).WidthPercent(100).Padding(7, 10).Radius(8).Background(p.SurfaceSubtle).Border(1, p.Border).AlignItems(ui.Center).Gap(8).Children(func() {
				tText(c, "Fixed device code").FontSize(11).FontWeight(650).TextColor(p.TextMuted).Shrink(0)
				ui.Text(c, formatRemoteCode(fixedCode)).FontSize(12).FontWeight(700).LetterSpacing(1.1).TextColor(p.Accent).Grow(1).SingleLine()
				copyLbl := "Copy"
				if a.fixedCodeCopied == fixedCode {
					copyLbl = "Copied"
				}
				secondaryButton(c, p, copyLbl, copySVG, false, func() {
					a.copyFixedDeviceCode(fixedCode)
				}).Height(26)
			})
		}

		tField(c, "New unattended PIN", func() {
			ui.Column(c).WidthPercent(100).Gap(4).Children(func() {
				tText(c, "6 digits. Stored locally as an Argon2id hash.").FontSize(10).TextColor(p.TextMuted)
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
			})
		}).Error(tr(a.settingsErr))

		ui.Row(c).WidthPercent(100).Gap(8).Children(func() {
			primaryButton(c, p, "Enable unattended access", shieldSVG, a.busy, a.saveUnattendedPassword).Grow(1).Height(32)
			secondaryButton(c, p, "Disable", nil, a.busy || !a.localUnattendedEnabled, a.disableUnattended).Height(32).PaddingX(14)
		})

		allowExternal := a.localUnattendedAllowExternal
		compactToggleRow(c, p,
			"Allow external device-code + PIN access",
			"When off, only devices signed into your own account can use unattended PIN.",
			&allowExternal,
			a.setUnattendedAllowExternal,
		)
	})

	// Card B: Privacy, Lock & Startup
	elevatedCard(c, p, 16, 18, 12, func() {
		tText(c, "Privacy, Lock & Startup").FontSize(13).FontWeight(700).TextColor(p.Text)

		curtainSupported := privacyCurtainSupported()
		curtainOn := a.hostPrivacyCurtain && curtainSupported
		curtainDesc := "Cover local screens in pure black while controlled; remote view and input stay normal (Ctrl+Alt+P to exit locally)."
		if privacyCurtainUsesVDD() {
			curtainDesc = "Uses DeskPeer Virtual Display Driver to disconnect physical monitors while streaming (requires System Service; Ctrl+Alt+P to exit)."
		} else if !curtainSupported {
			if privacyCurtainNeedsVDD() {
				curtainDesc = "Windows 10 < 2004 (e.g. LTSC 2019 / 1809) requires installing DeskPeer Virtual Display Driver and System Service below."
			} else {
				curtainDesc = "Unsupported on this OS build. Requires Windows 10 2004 (Build 19041)+, macOS, or Linux X11 (Windows 10 1809/LTSC 2019 and Linux Wayland are not supported)."
			}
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
			a.settingsWindowsServiceSection(c, p)
		}
	})
}

func (a *app) settingsWindowsServiceSection(c *ui.Context, p palette) {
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

		if a.winVDDStatus.SupportedOS {
			vddLabel := "Not installed"
			vddTone := badgeNeutral
			if a.winVDDStatus.Installed {
				vddLabel = "Installed"
				vddTone = badgeSuccess
			} else if !a.winVDDStatus.Bundled {
				vddLabel = "Unavailable"
			}
			ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(8).Children(func() {
				tText(c, "Virtual Display Driver (Privacy Blackout)").FontSize(12).FontWeight(650).TextColor(p.Text).Grow(1)
				pillBadge(c, p, tr(vddLabel), vddTone)
			})
			tText(c, "Open-source MS-PL IddCx 1.2 driver enabling hardware-level privacy blackout on Windows 10 1809 / LTSC 2019 and newer.").FontSize(11).TextColor(p.TextMuted)
			ui.Row(c).WidthPercent(100).Gap(8).Children(func() {
				if !a.winVDDStatus.Installed {
					primaryButton(c, p, "Install driver", shieldSVG, a.winVDDBusy || !a.winVDDStatus.Bundled, a.installWindowsVDD).Grow(1).Height(31)
				} else {
					secondaryButton(c, p, "Uninstall", nil, a.winVDDBusy, a.uninstallWindowsVDD).Height(31).PaddingX(14)
				}
			})
		}

		autoUnlockOn := a.hostAutoUnlock
		compactToggleRow(c, p, "Auto-unlock Windows lock screen",
			"Automatically unlock this Windows PC when a same-account trusted device connects (requires DeskPeer System Service and a locally saved Windows password or PIN).",
			&autoUnlockOn, a.setPersistentHostAutoUnlock)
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
