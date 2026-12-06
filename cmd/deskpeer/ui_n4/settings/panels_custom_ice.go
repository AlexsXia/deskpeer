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

// RenderCustomICEPreview draws the full Settings chrome (sidebar + right pane) focused
// directly on the Custom STUN / TURN Relay card for headless preview rendering.
func RenderCustomICEPreview(c *ui.Context, tok styles.Tokens, st uibridge.AppState, rawAct uibridge.Actions, reduceMotion bool) {
	act := rawAct.Safe()
	ui.Row(c).WidthPercent(100).Grow(1).MinHeight(0).Justify(ui.Center).Padding(12, 20, 16, 20).Children(func() {
		ui.Row(c).WidthPercent(100).MaxWidth(1160).HeightPercent(100).Gap(18).Children(func() {
			renderSidebar(c, tok, st, act, reduceMotion)
			ui.Scroll(c).Grow(1).MinWidth(0).HeightPercent(100).Children(func() {
				ui.Column(c).WidthPercent(100).Gap(16).Padding(0, 2, 12, 2).Children(func() {
					renderCustomICECard(c, tok, st.Settings, act, reduceMotion)
				})
			})
		})
	})
}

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
		}, ci.Mode, true, true, reduceMotion, cAct.SetMode)

		renderCustomICEModeHint(c, tok, ci.Mode, act)

		if ci.Mode > 0 {
			renderCustomICENodeList(c, tok, ci, act, cAct, reduceMotion)
			renderCustomICEDraftEditor(c, tok, ci, act, cAct, reduceMotion)
		}

		if ci.Error != "" {
			kit.Banner(c, tok, icons.ShieldAlert, ci.Error, "", styles.ToneDanger, nil)
		} else if ci.Status != "" {
			kit.Banner(c, tok, icons.Check, ci.Status, "", styles.ToneSuccess, nil)
		}

		showActions := ci.Mode > 0 || ci.SavedMode > 0 || len(ci.Nodes) > 0 || strings.TrimSpace(ci.STUNInput) != ""
		if showActions {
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
		}
	})
}

func renderCustomICEModeHint(c *ui.Context, tok styles.Tokens, mode int, act uibridge.Actions) {
	desc := act.Translate("Uses official server STUN / TURN relays automatically. No fields required.")
	dotColor := tok.ColorTextMuted
	if mode == 1 {
		desc = act.Translate("Replaces official relays — only your custom TURN nodes below will be used.")
		dotColor = tok.ColorSuccessIndicator
	} else if mode == 2 {
		desc = act.Translate("Combines your custom TURN nodes with official relays and auto-picks the lowest latency.")
		dotColor = tok.ColorFocusRingSolid
	}
	kit.GrooveRow(c, tok, 8, 12, 8, styles.RadiusSM, func() {
		ui.Box(c).Width(7).Height(7).Radius(styles.RadiusPill).Background(dotColor).Shrink(0)
		ui.Text(c, desc).FontSize(styles.TextXS).TextColor(tok.ColorTextSecondary).LineHeight(1.4).Grow(1)
	})
}

func renderCustomICEFieldHeader(c *ui.Context, tok styles.Tokens, title, helper string) {
	ui.Column(c).WidthPercent(100).Gap(2).Children(func() {
		ui.Text(c, title).FontSize(styles.TextXS).FontWeight(600).TextColor(tok.ColorTextPrimary)
		if helper != "" {
			ui.Text(c, helper).FontSize(styles.TextXS).LineHeight(1.35).TextColor(tok.ColorTextMuted)
		}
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
	kit.Groove(c, tok, 12, 14, 12, styles.RadiusMD, func() {
		// Row 1: TURN Server Address (Required)
		ui.Column(c).WidthPercent(100).Gap(5).Children(func() {
			renderCustomICEFieldHeader(c, tok,
				act.Translate("TURN Server Address (Required)"),
				act.Translate("Enter IP:port or domain:port (e.g. 203.0.113.10:3478); UDP & TCP URLs are generated automatically."),
			)
			kit.TextField(c, tok, ci.DraftHost, kit.TextFieldOpts{
				Label:       act.Translate("TURN Server Address (Required)"),
				Placeholder: act.Translate("203.0.113.10:3478 or turn:host:3478?transport=udp"),
				Icon:        icons.Server,
				Height:      36,
				OnChange:    cAct.SetDraftHost,
			})
		})

		// Row 2: Node Name (Optional) + Bandwidth Cap · Mbps (Optional)
		ui.Row(c).WidthPercent(100).Gap(10).AlignItems(ui.End).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
				renderCustomICEFieldHeader(c, tok, act.Translate("Node Name (Optional)"), "")
				kit.TextField(c, tok, ci.DraftLabel, kit.TextFieldOpts{
					Label:       act.Translate("Node Name (Optional)"),
					Placeholder: act.Translate("e.g. HK 200M"),
					Height:      36,
					OnChange:    cAct.SetDraftLabel,
				})
			})
			ui.Column(c).Width(200).Shrink(0).Gap(5).Children(func() {
				renderCustomICEFieldHeader(c, tok, act.Translate("Bandwidth Cap · Mbps (Optional)"), "")
				kit.TextField(c, tok, ci.DraftMaxMbps, kit.TextFieldOpts{
					Label:       act.Translate("Bandwidth Cap · Mbps (Optional)"),
					Placeholder: act.Translate("0 = unlimited"),
					Height:      36,
					OnChange:    cAct.SetDraftMaxMbps,
				})
			})
		})

		// Row 3: Authentication Method
		ui.Column(c).WidthPercent(100).Gap(5).Children(func() {
			renderCustomICEFieldHeader(c, tok, act.Translate("Authentication Method"), "")
			kit.SegmentedGroove(c, tok, []kit.SegmentItem{
				{Label: act.Translate("Shared Secret (coturn)")},
				{Label: act.Translate("Username / Password")},
			}, ci.DraftAuthType, true, true, reduceMotion, cAct.SetDraftAuthType)
		})

		// Row 4: Secret or Static Credentials
		if ci.DraftAuthType == 0 {
			ph := act.Translate("Matches static-auth-secret in turnserver.conf (≥8 chars)")
			if ci.EditingHost != "" {
				ph = act.Translate("Saved — leave blank to keep unchanged")
			}
			ui.Column(c).WidthPercent(100).Gap(5).Children(func() {
				renderCustomICEFieldHeader(c, tok, act.Translate("Shared Secret (Required)"), "")
				kit.TextField(c, tok, ci.DraftSecret, kit.TextFieldOpts{
					Label:       act.Translate("Shared Secret (Required)"),
					Placeholder: ph,
					Password:    true,
					Height:      36,
					OnChange:    cAct.SetDraftSecret,
				})
			})
		} else {
			ui.Row(c).WidthPercent(100).Gap(10).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
					renderCustomICEFieldHeader(c, tok, act.Translate("Username (Required)"), "")
					kit.TextField(c, tok, ci.DraftUsername, kit.TextFieldOpts{
						Label:       act.Translate("Username (Required)"),
						Placeholder: "turnuser",
						Height:      36,
						OnChange:    cAct.SetDraftUsername,
					})
				})
				ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
					renderCustomICEFieldHeader(c, tok, act.Translate("Password (Required)"), "")
					kit.TextField(c, tok, ci.DraftPassword, kit.TextFieldOpts{
						Label:       act.Translate("Password (Required)"),
						Placeholder: "••••••••",
						Password:    true,
						Height:      36,
						OnChange:    cAct.SetDraftPassword,
					})
				})
			})
		}

		// Row 5: Custom STUN Address (Optional)
		ui.Column(c).WidthPercent(100).Gap(5).Children(func() {
			renderCustomICEFieldHeader(c, tok,
				act.Translate("Custom STUN Address (Optional)"),
				act.Translate("Leave blank to automatically derive STUN from your TURN server above."),
			)
			kit.TextField(c, tok, ci.STUNInput, kit.TextFieldOpts{
				Label:       act.Translate("Custom STUN Address (Optional)"),
				Placeholder: "stun:203.0.113.10:3478",
				Height:      36,
				OnChange:    cAct.SetSTUNInput,
			})
		})
	})
}
