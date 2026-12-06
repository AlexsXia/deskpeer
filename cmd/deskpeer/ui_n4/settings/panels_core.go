package settings

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/ui/desktop/icons"
	"syngnat.top/deskpeer/internal/ui/desktop/kit"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

func renderAppearancePanel(c *ui.Context, tok styles.Tokens, st uibridge.AppState, act uibridge.Actions, reduceMotion bool) {
	// Card 1: Theme Preset & Account Sync (compact tactile SegmentedGroove with luminous white thumb!)
	kit.Card(c, tok, 20, 22, 14, func() {
		kit.SectionHeader(c, tok,
			act.Translate("Theme Preset & Account Sync"),
			act.Translate("Switch live between N4 Ceramic, 12T Optical, and Classic surfaces."),
			func() {
				kit.StatusPill(c, tok, fmt.Sprintf("%s · %s", strings.ToUpper(st.ActivePresetID), act.Translate("Active")), styles.ToneSuccess, true)
			},
		)

		items := make([]kit.SegmentItem, 0, len(st.Presets))
		activeIdx := 0
		activeDesc := ""
		for i, opt := range st.Presets {
			items = append(items, kit.SegmentItem{Label: opt.Name})
			if opt.Active {
				activeIdx = i
				activeDesc = opt.Description
			}
		}
		ui.Row(c).WidthPercent(100).Children(func() {
			kit.SegmentedGroove(c, tok, items, activeIdx, false, true, reduceMotion, func(i int) {
				if i >= 0 && i < len(st.Presets) && !st.Presets[i].Active {
					act.SelectThemePreset(st.Presets[i].ID)
				}
			})
		})

		kit.GrooveRow(c, tok, 10, 14, 10, styles.RadiusMD, func() {
			ui.Box(c).Width(7).Height(7).Radius(styles.RadiusPill).Background(tok.ColorSuccessIndicator).Shrink(0)
			desc := activeDesc
			if desc == "" {
				desc = act.Translate("Account preferences automatically sync across your Desktop, Android, and iOS devices.")
			}
			ui.Text(c, desc).FontSize(styles.TextSM).TextColor(tok.ColorTextSecondary).Grow(1).LineHeight(1.4)
		})
	})

	// Card 2: Color Appearance & Display Language (compact right-aligned SegmentedGrooves matching D04!)
	kit.Card(c, tok, 20, 22, 14, func() {
		kit.SectionHeader(c, tok,
			act.Translate("Appearance & Display Language"),
			act.Translate("Follow OS dark/light mode or lock to a preferred surface tone."),
			nil,
		)

		kit.GrooveRow(c, tok, 10, 14, 12, styles.RadiusMD, func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, act.Translate("Color mode")).FontSize(styles.TextSM).FontWeight(600).TextColor(tok.ColorTextPrimary)
				ui.Text(c, act.Translate("Synced with your account preference.")).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted)
			})
			kit.SegmentedGroove(c, tok, []kit.SegmentItem{
				{Label: act.Translate("Follow system")},
				{Label: act.Translate("Light")},
				{Label: act.Translate("Dark")},
			}, st.AppearanceMode, false, true, reduceMotion, act.SetAppearanceMode)
		})

		kit.GrooveRow(c, tok, 10, 14, 12, styles.RadiusMD, func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, act.Translate("Display language")).FontSize(styles.TextSM).FontWeight(600).TextColor(tok.ColorTextPrimary)
				ui.Text(c, act.Translate("Applies immediately across all panels.")).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted)
			})
			kit.SegmentedGroove(c, tok, []kit.SegmentItem{
				{Label: act.Translate("Follow system")},
				{Label: "简体中文"},
				{Label: "English"},
			}, st.LanguageIdx, false, true, reduceMotion, act.SetLanguageIdx)
		})
	})
}

func renderMediaPanel(c *ui.Context, tok styles.Tokens, st uibridge.AppState, act uibridge.Actions, reduceMotion bool) {
	s := st.Settings
	kit.Card(c, tok, 20, 22, 14, func() {
		kit.SectionHeader(c, tok,
			act.Translate("Session Channels & Display"),
			act.Translate("Configure default pre-connect channels. Video codec and bitrate cap are adjusted live in the control session Display menu."),
			nil,
		)

		ui.Column(c).WidthPercent(100).Gap(8).Children(func() {
			ui.Text(c, act.Translate("Default pre-connect channels")).FontSize(styles.TextXS).FontWeight(500).TextColor(tok.ColorTextSecondary)
			ui.Row(c).WidthPercent(100).Gap(8).Children(func() {
				ui.Box(c).Grow(1).Children(func() {
					kit.ToggleRow(c, tok, act.Translate("Clipboard sync"), "", s.AllowClipboard, false, reduceMotion, func(v bool) {
						act.Settings.SetDefaultChannel("clipboard", v)
					})
				})
				ui.Box(c).Grow(1).Children(func() {
					kit.ToggleRow(c, tok, act.Translate("File transfer"), "", s.AllowFileTransfer, false, reduceMotion, func(v bool) {
						act.Settings.SetDefaultChannel("files", v)
					})
				})
			})
			ui.Row(c).WidthPercent(100).Gap(8).Children(func() {
				ui.Box(c).Grow(1).Children(func() {
					kit.ToggleRow(c, tok, act.Translate("Remote audio"), "", s.AllowAudio, false, reduceMotion, func(v bool) {
						act.Settings.SetDefaultChannel("audio", v)
					})
				})
				ui.Box(c).Grow(1).Children(func() {
					kit.ToggleRow(c, tok, act.Translate("Remote input"), "", s.AllowInput, false, reduceMotion, func(v bool) {
						act.Settings.SetDefaultChannel("input", v)
					})
				})
			})
		})

		kit.GrooveRow(c, tok, 10, 14, 10, styles.RadiusMD, func() {
			ui.Box(c).Width(7).Height(7).Radius(styles.RadiusPill).Background(tok.ColorSuccessIndicator).Shrink(0)
			ui.Text(c, act.Translate("Adjust video codec and bitrate cap directly from the Display menu while controlling a remote device.")).
				FontSize(styles.TextSM).TextColor(tok.ColorTextSecondary).Grow(1).LineHeight(1.4)
		})
	})
}

func renderNetworkPanel(c *ui.Context, tok styles.Tokens, st uibridge.AppState, act uibridge.Actions, reduceMotion bool) {
	s := st.Settings
	kit.Card(c, tok, 20, 22, 14, func() {
		sigTone := styles.ToneNeutral
		sigLbl := act.Translate("Offline")
		if st.Signal.Online {
			sigTone = styles.ToneSuccess
			sigLbl = fmt.Sprintf("%s · %dms", act.Translate("Connected"), st.Signal.RTTMs)
		}
		kit.SectionHeader(c, tok,
			act.Translate("Signaling Server & TURN Relay"),
			act.Translate("Point to your self-hosted signaling endpoint or force TURN relay."),
			func() {
				kit.StatusPill(c, tok, sigLbl, sigTone, true)
			},
		)

		ui.Column(c).WidthPercent(100).Gap(5).Children(func() {
			ui.Text(c, act.Translate("Signaling Server URL (Optional)")).FontSize(styles.TextXS).FontWeight(600).TextColor(tok.ColorTextPrimary)
			ui.Row(c).WidthPercent(100).Gap(8).AlignItems(ui.Center).Children(func() {
				kit.TextField(c, tok, s.ServerURLInput, kit.TextFieldOpts{
					Label:       act.Translate("Signaling Server URL (Optional)"),
					Placeholder: "https://signal.syngnat.top",
					Icon:        icons.Server,
					Height:      38,
					OnChange:    act.Settings.SetServerURLInput,
					OnSubmit:    act.Settings.ApplyServerURL,
				}).Grow(1)
				kit.KeycapButton(c, tok, act.Translate("Apply"), kit.ButtonOpts{Height: 38, ReduceMotion: reduceMotion}, act.Settings.ApplyServerURL)
				kit.KeycapButton(c, tok, act.Translate("Default"), kit.ButtonOpts{Height: 38, ReduceMotion: reduceMotion}, act.Settings.ResetDefaultServerURL)
			})
		})

		kit.ToggleRow(c, tok,
			act.Translate("Default to TURN relay"),
			act.Translate("Bypass strict symmetric NAT or corporate firewalls when direct P2P fails."),
			s.DefaultTurn, false, reduceMotion, act.Settings.SetDefaultTurn,
		)

		renderTURNNodeCardSection(c, tok, s, act, reduceMotion)
	})

	renderCustomICECard(c, tok, s, act, reduceMotion)

	kit.Card(c, tok, 20, 22, 14, func() {
		kit.SectionHeader(c, tok,
			act.Translate("Window & System Tray Behavior"),
			act.Translate("Choose what happens when clicking the main window close button."),
			nil,
		)
		kit.GrooveRow(c, tok, 10, 14, 12, styles.RadiusMD, func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, act.Translate("Close button action")).FontSize(styles.TextSM).FontWeight(600).TextColor(tok.ColorTextPrimary)
				ui.Text(c, act.Translate("Minimize to tray keeps local unattended hosting available.")).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted)
			})
			kit.SegmentedGroove(c, tok, []kit.SegmentItem{
				{Label: act.Translate("Hide to tray")},
				{Label: act.Translate("Quit app")},
			}, s.CloseBehavior, false, true, reduceMotion, act.Settings.SetCloseBehavior)
		})
	})
}

func renderTURNNodeCardSection(c *ui.Context, tok styles.Tokens, s uibridge.SettingsState, act uibridge.Actions, reduceMotion bool) {
	kit.Groove(c, tok, 10, 14, 8, styles.RadiusMD, func() {
		ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, act.Translate("TURN relay node")).FontSize(styles.TextSM).FontWeight(600).TextColor(tok.ColorTextPrimary)
				ui.Text(c, act.Translate("Auto picks the lowest-latency reachable TURN server. Choose a node manually to pin relay traffic.")).
					FontSize(styles.TextXS).TextColor(tok.ColorTextMuted).LineHeight(1.35)
			})
			if s.TURNProbeBusy {
				kit.StatusPill(c, tok, act.Translate("Probing…"), styles.ToneNeutral, false)
			}
			kit.IconKeycap(c, tok, icons.Refresh, act.Translate("Probe TURN nodes"), 28, true, false, reduceMotion, act.Settings.RefreshTURNNodes)
		})

		autoSelected := s.PreferredTURNNode == ""
		kit.ListRow(c, tok, act.Translate("Auto (lowest latency)"), autoSelected, func() {
			act.Settings.SelectTURNNode("")
		}, func() {
			ui.Text(c, act.Translate("Auto (lowest latency)")).FontSize(styles.TextSM).FontWeight(600).TextColor(tok.ColorTextPrimary).Grow(1)
			if autoSelected {
				ui.Icon(c, icons.SVG(icons.Check)).Size(14, 14).TextColor(tok.ColorSuccess)
			}
		})

		if len(s.TURNNodes) == 0 {
			ui.Text(c, act.Translate("Sign in to discover available TURN relay nodes.")).
				FontSize(styles.TextXS).TextColor(tok.ColorTextMuted)
			return
		}

		for _, item := range s.TURNNodes {
			node := item
			kit.ListRow(c, tok, node.Label, node.Selected, func() {
				act.Settings.SelectTURNNode(node.Host)
			}, func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, node.Label).FontSize(styles.TextSM).FontWeight(600).TextColor(tok.ColorTextPrimary).SingleLine()
						if node.Custom {
							kit.StatusPill(c, tok, act.Translate("Custom"), styles.ToneAccent, false)
						}
					})
					if node.Label != node.Host {
						ui.Text(c, node.Host).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted).SingleLine()
					}
				})
				if node.Probed {
					if node.Reachable {
						kit.StatusPill(c, tok, fmt.Sprintf("%d ms", node.RTTMs), styles.ToneSuccess, false)
					} else {
						kit.StatusPill(c, tok, act.Translate("Unavailable"), styles.ToneDanger, false)
					}
				}
				if node.Selected {
					ui.Icon(c, icons.SVG(icons.Check)).Size(14, 14).TextColor(tok.ColorSuccess)
				}
			})
		}
	})
}
