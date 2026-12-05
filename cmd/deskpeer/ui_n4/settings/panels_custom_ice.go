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

func renderCustomICECard(c *ui.Context, tok styles.Tokens, s uibridge.SettingsState, act uibridge.Actions, reduceMotion bool) {
	ci := s.CustomICE
	cAct := act.Settings.CustomICE
	if !ci.SignedIn {
		return
	}

	kit.Card(c, tok, 20, 22, 12, func() {
		badge := act.Translate("Server default")
		badgeTone := styles.ToneNeutral
		if ci.Mode == 1 {
			badge = act.Translate("Custom only")
			badgeTone = styles.ToneSuccess
		} else if ci.Mode == 2 {
			badge = act.Translate("Merge with server")
			badgeTone = styles.ToneAccent
		}
		kit.SectionHeader(c, tok,
			act.Translate("Custom STUN / TURN Relay"),
			act.Translate("Use your own coturn server with either the official signaling server or a self-hosted one. Syncs automatically to all your devices."),
			func() {
				kit.StatusPill(c, tok, badge, badgeTone, ci.Mode > 0)
			},
		)

		kit.SegmentedGroove(c, tok, []kit.SegmentItem{
			{Label: act.Translate("Server default")},
			{Label: act.Translate("Custom only")},
			{Label: act.Translate("Merge with server")},
		}, ci.Mode, false, true, reduceMotion, cAct.SetMode)

		if ci.Mode > 0 {
			renderCustomICENodeList(c, tok, ci, act, cAct, reduceMotion)
			renderCustomICEDraftEditor(c, tok, ci, act, cAct, reduceMotion)
		}

		if ci.Error != "" {
			kit.Banner(c, tok, icons.ShieldAlert, ci.Error, "", styles.ToneDanger, nil)
		} else if ci.Status != "" {
			kit.Banner(c, tok, icons.Check, ci.Status, "", styles.ToneSuccess, nil)
		}

		ui.Row(c).WidthPercent(100).Gap(8).AlignItems(ui.Center).Children(func() {
			if ci.Mode > 0 && strings.TrimSpace(ci.DraftHost) != "" {
				kit.KeycapButton(c, tok, act.Translate("Add node"), kit.ButtonOpts{
					Height:       34,
					Disabled:     ci.Saving,
					ReduceMotion: reduceMotion,
				}, cAct.AddOrUpdateNode)
			}
			kit.PrimaryButton(c, tok, act.Translate("Save & Probe"), kit.ButtonOpts{
				Height:       34,
				Disabled:     ci.Saving,
				ReduceMotion: reduceMotion,
			}, cAct.SaveAndProbe)
			kit.KeycapButton(c, tok, act.Translate("Reset"), kit.ButtonOpts{
				Height:       34,
				Disabled:     ci.Saving,
				ReduceMotion: reduceMotion,
			}, cAct.Reset)
		})
	})
}

func renderCustomICENodeList(c *ui.Context, tok styles.Tokens, ci uibridge.CustomICEState, act uibridge.Actions, cAct uibridge.CustomICEActions, reduceMotion bool) {
	if len(ci.Nodes) == 0 {
		return
	}
	kit.Groove(c, tok, 10, 12, 6, styles.RadiusMD, func() {
		for _, item := range ci.Nodes {
			node := item
			ui.Row(c).WidthPercent(100).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
					title := node.Host
					if node.Label != "" {
						title = fmt.Sprintf("%s · %s", node.Label, node.Host)
					}
					ui.Text(c, title).FontSize(styles.TextSM).FontWeight(600).TextColor(tok.ColorTextPrimary).SingleLine()
					meta := act.Translate("Shared Secret (coturn)")
					if node.AuthType == "static" {
						meta = fmt.Sprintf("%s: %s", act.Translate("Username"), node.Username)
					}
					if node.MaxMbps > 0 {
						meta += fmt.Sprintf(" · %d Mbps", node.MaxMbps)
					}
					ui.Text(c, meta).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted).SingleLine()
				})
				kit.KeycapButton(c, tok, act.Translate("Edit"), kit.ButtonOpts{Height: 28, ReduceMotion: reduceMotion}, func() {
					cAct.EditNode(node.Host)
				})
				kit.KeycapButton(c, tok, act.Translate("Remove"), kit.ButtonOpts{Height: 28, ReduceMotion: reduceMotion}, func() {
					cAct.RemoveNode(node.Host)
				})
			})
		}
	})
}

func renderCustomICEDraftEditor(c *ui.Context, tok styles.Tokens, ci uibridge.CustomICEState, act uibridge.Actions, cAct uibridge.CustomICEActions, reduceMotion bool) {
	kit.Groove(c, tok, 12, 14, 10, styles.RadiusMD, func() {
		kit.TextField(c, tok, ci.DraftHost, kit.TextFieldOpts{
			Label:       act.Translate("TURN host or URLs"),
			Placeholder: act.Translate("203.0.113.10:3478 or turn:host:3478?transport=udp"),
			Icon:        icons.Server,
			Height:      36,
			OnChange:    cAct.SetDraftHost,
		})

		ui.Row(c).WidthPercent(100).Gap(8).Children(func() {
			kit.TextField(c, tok, ci.DraftLabel, kit.TextFieldOpts{
				Label:       act.Translate("Label (optional)"),
				Placeholder: "My HK 200M",
				Height:      36,
				OnChange:    cAct.SetDraftLabel,
			}).Grow(1)
			kit.TextField(c, tok, ci.DraftMaxMbps, kit.TextFieldOpts{
				Label:       act.Translate("Bandwidth Mbps"),
				Placeholder: "200",
				Height:      36,
				OnChange:    cAct.SetDraftMaxMbps,
			}).Width(130)
		})

		kit.SegmentedGroove(c, tok, []kit.SegmentItem{
			{Label: act.Translate("Shared Secret (coturn)")},
			{Label: act.Translate("Username / Password")},
		}, ci.DraftAuthType, false, true, reduceMotion, cAct.SetDraftAuthType)

		if ci.DraftAuthType == 0 {
			ph := act.Translate("static-auth-secret from turnserver.conf")
			if ci.EditingHost != "" {
				ph = act.Translate("Saved — leave blank to keep unchanged")
			}
			kit.TextField(c, tok, ci.DraftSecret, kit.TextFieldOpts{
				Label:       act.Translate("Shared Secret"),
				Placeholder: ph,
				Password:    true,
				Height:      36,
				OnChange:    cAct.SetDraftSecret,
			})
		} else {
			ui.Row(c).WidthPercent(100).Gap(8).Children(func() {
				kit.TextField(c, tok, ci.DraftUsername, kit.TextFieldOpts{
					Label:       act.Translate("Username"),
					Placeholder: "turnuser",
					Height:      36,
					OnChange:    cAct.SetDraftUsername,
				}).Grow(1)
				kit.TextField(c, tok, ci.DraftPassword, kit.TextFieldOpts{
					Label:       act.Translate("Password"),
					Placeholder: "••••••••",
					Password:    true,
					Height:      36,
					OnChange:    cAct.SetDraftPassword,
				}).Grow(1)
			})
		}

		kit.TextField(c, tok, ci.STUNInput, kit.TextFieldOpts{
			Label:       act.Translate("Custom STUN (optional)"),
			Placeholder: "stun:203.0.113.10:3478",
			Height:      36,
			OnChange:    cAct.SetSTUNInput,
		})
	})
}
