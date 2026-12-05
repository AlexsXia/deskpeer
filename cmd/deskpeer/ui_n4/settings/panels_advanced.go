package settings

import (
	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/ui/desktop/icons"
	"syngnat.top/deskpeer/internal/ui/desktop/kit"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

func renderShortcutsPanel(c *ui.Context, tok styles.Tokens, st uibridge.AppState, act uibridge.Actions, reduceMotion bool) {
	s := st.Settings
	kit.Card(c, tok, 20, 22, 14, func() {
		kit.SectionHeader(c, tok,
			act.Translate("Shortcuts & Keyboard Mapping"),
			act.Translate("Customize remote session hotkeys and cross-OS Cmd/Ctrl behavior."),
			func() {
				kit.KeycapButton(c, tok, act.Translate("Reset all"), kit.ButtonOpts{
					Icon:         icons.Refresh,
					Height:       30,
					ReduceMotion: reduceMotion,
				}, act.Settings.ResetAllShortcuts)
			},
		)

		kit.ToggleRow(c, tok,
			act.Translate("Enable remote session shortcuts"),
			act.Translate("Intercept configured DeskPeer shortcuts before forwarding keys to the remote host."),
			s.ShortcutsEnabled, false, reduceMotion, act.Settings.SetShortcutsEnabled,
		)

		kit.GrooveRow(c, tok, 10, 14, 10, styles.RadiusMD, func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, act.Translate("Cross-OS modifier mapping")).FontSize(styles.TextSM).FontWeight(700).TextColor(tok.ColorTextPrimary)
				ui.Text(c, act.Translate("Map macOS Command and Windows Ctrl automatically.")).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted)
			})
			kit.SegmentedGroove(c, tok, []kit.SegmentItem{
				{Label: act.Translate("Auto")},
				{Label: act.Translate("Swap Cmd/Ctrl")},
				{Label: act.Translate("Raw")},
			}, s.CrossOSMappingMode, false, true, reduceMotion, act.Settings.SetCrossOSMapping)
		})

		if s.ShortcutError != "" {
			kit.Banner(c, tok, icons.Alert, act.Translate("Shortcut conflict"), s.ShortcutError, styles.ToneDanger, nil)
		}

		ui.Column(c).WidthPercent(100).Gap(8).Children(func() {
			for _, row := range s.Shortcuts {
				r := row
				kit.GrooveRow(c, tok, 10, 12, 10, styles.RadiusSM, func() {
					ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
						ui.Text(c, r.Label).FontSize(styles.TextSM).FontWeight(650).TextColor(tok.ColorTextPrimary).SingleLine()
						if r.Description != "" {
							ui.Text(c, r.Description).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted).SingleLine().TruncateMiddle()
						}
					})
					if r.Recording {
						kit.PrimaryButton(c, tok, act.Translate("Press keys…"), kit.ButtonOpts{Height: 28, ReduceMotion: reduceMotion}, act.Settings.CancelRecordShortcut)
					} else {
						kit.KeycapButton(c, tok, r.BindingText, kit.ButtonOpts{Height: 28, ReduceMotion: reduceMotion}, func() {
							act.Settings.StartRecordShortcut(r.ID)
						})
					}
					if r.Custom {
						kit.KeycapButton(c, tok, act.Translate("Reset"), kit.ButtonOpts{Height: 28, ReduceMotion: reduceMotion}, func() {
							act.Settings.ResetShortcut(r.ID)
						})
					}
				})
			}
		})
	})
}

func renderSecurityPanel(c *ui.Context, tok styles.Tokens, st uibridge.AppState, act uibridge.Actions, reduceMotion bool) {
	s := st.Settings
	kit.Card(c, tok, 20, 22, 14, func() {
		pinTone := styles.ToneNeutral
		pinLbl := act.Translate("Disabled")
		if s.UnattendedEnabled {
			pinTone = styles.ToneSuccess
			pinLbl = act.Translate("PIN Active")
		}
		kit.SectionHeader(c, tok,
			act.Translate("Unattended Access & Host Security"),
			act.Translate("Configure a 6-digit PIN so trusted devices can connect without manual approval."),
			func() {
				kit.StatusPill(c, tok, pinLbl, pinTone, s.UnattendedEnabled)
			},
		)

		if s.SettingsError != "" {
			kit.Banner(c, tok, icons.Alert, act.Translate("Security settings error"), s.SettingsError, styles.ToneDanger, nil)
		} else if s.SettingsStatus != "" {
			kit.Banner(c, tok, icons.Check, s.SettingsStatus, "", styles.ToneSuccess, nil)
		}

		showPIN := s.ShowUnattendedPIN
		ui.Row(c).WidthPercent(100).Gap(8).AlignItems(ui.Center).Children(func() {
			kit.TextField(c, tok, s.UnattendedPINInput, kit.TextFieldOpts{
				Label:       act.Translate("6-digit unattended PIN"),
				Placeholder: act.Translate("Set 6-digit numeric PIN"),
				Icon:        icons.Key,
				Height:      38,
				Password:    true,
				ShowSecret:  &showPIN,
				MaxLength:   6,
				OnChange:    act.Settings.SetUnattendedPINInput,
				OnSubmit:    act.Settings.SaveUnattendedPIN,
			}).Grow(1)
			if showPIN != s.ShowUnattendedPIN {
				act.Settings.SetShowUnattendedPIN(showPIN)
			}
			kit.PrimaryButton(c, tok, act.Translate("Save PIN"), kit.ButtonOpts{Height: 38, ReduceMotion: reduceMotion}, act.Settings.SaveUnattendedPIN)
			if s.UnattendedEnabled {
				kit.DangerButton(c, tok, act.Translate("Disable"), false, kit.ButtonOpts{Height: 38, ReduceMotion: reduceMotion}, act.Settings.DisableUnattended)
			}
		})

		kit.ToggleRow(c, tok,
			act.Translate("Allow external permanent-code PIN login"),
			act.Translate("Permit devices outside your account to connect using this PC's permanent code + PIN."),
			s.UnattendedAllowExternal, !s.UnattendedEnabled, reduceMotion, act.Settings.SetUnattendedExternal,
		)
		kit.ToggleRow(c, tok,
			act.Translate("Auto-lock screen on disconnect"),
			act.Translate("Immediately lock the local OS session when a remote controller disconnects."),
			s.AutoLockOnDisconnect, false, reduceMotion, act.Settings.SetAutoLockOnDisconnect,
		)
		curtainDesc := act.Translate("Blank local monitors automatically during unattended sessions (Ctrl+Alt+P to exit).")
		if s.PrivacyCurtainUsesVDD {
			curtainDesc = act.Translate("Uses DeskPeer Virtual Display Driver to disconnect physical monitors while streaming (requires System Service; Ctrl+Alt+P to exit).")
		} else if !s.PrivacyCurtainSupported {
			if s.PrivacyCurtainNeedsVDD {
				curtainDesc = act.Translate("Windows 10 < 2004 (e.g. LTSC 2019 / 1809) requires installing DeskPeer Virtual Display Driver and System Service below.")
			} else {
				curtainDesc = act.Translate("Unsupported on this OS build. Requires Windows 10 2004 (Build 19041)+, macOS, or Linux X11 (Windows 10 1809/LTSC 2019 and Linux Wayland are not supported).")
			}
		}
		kit.ToggleRow(c, tok,
			act.Translate("Default privacy blackout curtain"),
			curtainDesc,
			s.PrivacyCurtainDefault && s.PrivacyCurtainSupported,
			!s.PrivacyCurtainSupported,
			reduceMotion,
			act.Settings.SetPrivacyCurtainDefault,
		)
		kit.ToggleRow(c, tok,
			act.Translate("Launch DeskPeer at login"),
			s.AutostartStatusText,
			s.AutostartEnabled, false, reduceMotion, act.Settings.ToggleAutostart,
		)
	})

	if s.IsWindows {
		renderWindowsServiceCard(c, tok, s, act, reduceMotion)
	}
}

func renderWindowsServiceCard(c *ui.Context, tok styles.Tokens, s uibridge.SettingsState, act uibridge.Actions, reduceMotion bool) {
	kit.Card(c, tok, 20, 22, 12, func() {
		svcTone := styles.ToneNeutral
		svcLbl := act.Translate("Not installed")
		if s.WinServiceRunning {
			svcTone = styles.ToneSuccess
			svcLbl = act.Translate("Running (SYSTEM)")
		} else if s.WinServiceInstalled {
			svcTone = styles.ToneWarning
			svcLbl = act.Translate("Installed · Stopped")
		}
		kit.SectionHeader(c, tok,
			act.Translate("Windows System Service & Lock-Screen Unlock"),
			act.Translate("Enables UAC elevation interaction, login-screen access, and DPAPI-encrypted unlock."),
			func() {
				kit.StatusPill(c, tok, svcLbl, svcTone, s.WinServiceRunning)
			},
		)

		kit.GrooveRow(c, tok, 10, 12, 8, styles.RadiusMD, func() {
			ui.Text(c, act.Translate("DeskPeer Host Service")).FontSize(styles.TextSM).FontWeight(650).TextColor(tok.ColorTextPrimary).Grow(1)
			if !s.WinServiceInstalled {
				kit.PrimaryButton(c, tok, act.Translate("Install service"), kit.ButtonOpts{Height: 32, Disabled: s.WinServiceBusy, ReduceMotion: reduceMotion}, act.Settings.InstallWinService)
			} else {
				kit.DangerButton(c, tok, act.Translate("Uninstall"), false, kit.ButtonOpts{Height: 32, Disabled: s.WinServiceBusy, ReduceMotion: reduceMotion}, act.Settings.UninstallWinService)
			}
		})

		if s.WinVDDSupportedOS {
			vddTone := styles.ToneNeutral
			vddLbl := act.Translate("Not installed")
			if s.WinVDDInstalled {
				vddTone = styles.ToneSuccess
				vddLbl = act.Translate("Installed")
			} else if !s.WinVDDBundled {
				vddLbl = act.Translate("Unavailable")
			}
			kit.GrooveRow(c, tok, 10, 12, 8, styles.RadiusMD, func() {
				ui.Column(c).Gap(2).Grow(1).MinWidth(0).Children(func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Text(c, act.Translate("Virtual Display Driver (Privacy Blackout)")).FontSize(styles.TextSM).FontWeight(650).TextColor(tok.ColorTextPrimary)
						kit.StatusPill(c, tok, vddLbl, vddTone, s.WinVDDInstalled)
					})
					ui.Text(c, act.Translate("Open-source MS-PL IddCx 1.2 driver enabling hardware-level privacy blackout on Windows 10 1809 / LTSC 2019 and newer.")).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted)
				})
				if !s.WinVDDInstalled {
					kit.PrimaryButton(c, tok, act.Translate("Install driver"), kit.ButtonOpts{Height: 32, Disabled: s.WinVDDBusy || !s.WinVDDBundled, ReduceMotion: reduceMotion}, act.Settings.InstallWinVDD)
				} else {
					kit.DangerButton(c, tok, act.Translate("Uninstall"), false, kit.ButtonOpts{Height: 32, Disabled: s.WinVDDBusy, ReduceMotion: reduceMotion}, act.Settings.UninstallWinVDD)
				}
			})
		}

		kit.ToggleRow(c, tok,
			act.Translate("Auto-unlock Windows lock screen"),
			act.Translate("Automatically unlock this Windows PC when a same-account trusted device connects (requires DeskPeer System Service and a locally saved Windows password or PIN)."),
			s.HostAutoUnlock, false, reduceMotion, act.Settings.SetHostAutoUnlock,
		)

		if s.UnlockCredError != "" {
			kit.Banner(c, tok, icons.Alert, act.Translate("Unlock credential error"), s.UnlockCredError, styles.ToneDanger, nil)
		}

		credPlaceholder := act.Translate("Enter Windows password or PIN")
		if s.UnlockCredConfigured {
			credPlaceholder = act.Translate("Saved locally (enter to replace)")
		}
		showUnlock := s.ShowUnlockPassword
		ui.Row(c).WidthPercent(100).Gap(8).AlignItems(ui.Center).Children(func() {
			kit.TextField(c, tok, s.UnlockPasswordInput, kit.TextFieldOpts{
				Label:       act.Translate("Windows sign-in password or PIN"),
				Placeholder: credPlaceholder,
				Icon:        icons.Lock,
				Height:      36,
				Password:    true,
				ShowSecret:  &showUnlock,
				OnChange:    act.Settings.SetUnlockPasswordInput,
				OnSubmit:    act.Settings.SaveUnlockCredential,
			}).Grow(1)
			if showUnlock != s.ShowUnlockPassword {
				act.Settings.SetShowUnlockPassword(showUnlock)
			}
			kit.PrimaryButton(c, tok, act.Translate("Save"), kit.ButtonOpts{Height: 36, ReduceMotion: reduceMotion}, act.Settings.SaveUnlockCredential)
			if s.UnlockCredConfigured {
				kit.KeycapButton(c, tok, act.Translate("Clear"), kit.ButtonOpts{Height: 36, ReduceMotion: reduceMotion}, act.Settings.ClearUnlockCredential)
			}
		})
		ui.Text(c, act.Translate("Encrypted locally with Windows DPAPI; never uploaded to the server.")).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted)
	})
}

func renderMacPermissionsPage(c *ui.Context, tok styles.Tokens, st uibridge.AppState, act uibridge.Actions, reduceMotion bool) {
	s := st.Settings
	ui.Column(c).WidthPercent(100).Grow(1).AlignItems(ui.Center).Padding(8, 20, 20, 20).Children(func() {
		ui.Column(c).WidthPercent(100).MaxWidth(760).Gap(14).Children(func() {
			kit.HeroCard(c, tok, 22, 24, 14, func() {
				ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(10).Children(func() {
					kit.KeycapButton(c, tok, act.Translate("Back"), kit.ButtonOpts{
						Icon:         icons.ChevronLeft,
						Height:       32,
						ReduceMotion: reduceMotion,
					}, func() {
						act.Settings.SetShowMacPermsPage(false)
					})
					ui.Text(c, act.Translate("macOS System Permissions")).FontSize(styles.TextLG).FontWeight(700).TextColor(tok.ColorTextPrimary).Grow(1)
					kit.KeycapButton(c, tok, act.Translate("Refresh"), kit.ButtonOpts{
						Icon:         icons.Refresh,
						Height:       32,
						Disabled:     s.MacPermsBusy,
						ReduceMotion: reduceMotion,
					}, act.Settings.RefreshMacPermissions)
				})

				if s.MacPermsError != "" {
					kit.Banner(c, tok, icons.Alert, act.Translate("Permission probe error"), s.MacPermsError, styles.ToneDanger, nil)
				}

				for _, perm := range s.MacPermissions {
					p := perm
					kit.GrooveRow(c, tok, 12, 14, 10, styles.RadiusMD, func() {
						ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
							ui.Text(c, p.Title).FontSize(styles.TextSM).FontWeight(700).TextColor(tok.ColorTextPrimary)
							ui.Text(c, p.Detail).FontSize(styles.TextXS).TextColor(tok.ColorTextSecondary).LineHeight(1.35)
						})
						tone := styles.ToneWarning
						lbl := act.Translate("Not granted")
						if p.Granted {
							tone = styles.ToneSuccess
							lbl = act.Translate("Granted")
						}
						kit.StatusPill(c, tok, lbl, tone, true)
						kit.KeycapButton(c, tok, act.Translate("Open settings"), kit.ButtonOpts{Height: 30, ReduceMotion: reduceMotion}, func() {
							act.Settings.OpenMacPermissionSettings(p.Key)
						})
					})
				}
			})
		})
	})
}
