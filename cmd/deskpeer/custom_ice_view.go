package main

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/client"
)

func customICEErrorText(err error) string {
	var httpErr *client.HTTPError
	if errors.As(err, &httpErr) && httpErr.Status == http.StatusNotFound {
		return tr("This signaling server does not support custom STUN/TURN yet; upgrade deskpeer-server.")
	}
	return readableError(err)
}

func customICEModeDescription(mode int) string {
	switch mode {
	case 1:
		return tr("Replaces official relays — only your custom TURN nodes below will be used.")
	case 2:
		return tr("Combines your custom TURN nodes with official relays and auto-picks the lowest latency.")
	default:
		return tr("Uses official server STUN / TURN relays automatically. No fields required.")
	}
}

func shouldShowCustomICEActions(mode, savedMode, nodeCount int, stunInput string) bool {
	return mode > 0 || savedMode > 0 || nodeCount > 0 || strings.TrimSpace(stunInput) != ""
}

func (a *app) buildBridgeCustomICEState() uibridge.CustomICEState {
	st := a.ensureCustomICEState()
	nodes := make([]uibridge.CustomTURNNodeItem, 0, len(st.nodes))
	for _, n := range st.nodes {
		nodes = append(nodes, uibridge.CustomTURNNodeItem{
			Host:        n.Host,
			Label:       n.Label,
			URLsText:    strings.Join(n.URLs, ", "),
			MaxMbps:     n.MaxKbps / 1000,
			AuthType:    n.AuthType,
			HasSecret:   n.HasSecret,
			Username:    n.Username,
			HasPassword: n.HasPassword,
		})
	}
	return uibridge.CustomICEState{
		SignedIn:      a.user.ID != "" && !a.guestMode,
		Mode:          st.mode,
		SavedMode:     st.savedMode,
		STUNInput:     st.stunInput,
		Nodes:         nodes,
		DraftHost:     st.draftHost,
		DraftLabel:    st.draftLabel,
		DraftMaxMbps:  st.draftMaxMbps,
		DraftAuthType: st.draftAuthType,
		DraftSecret:   st.draftSecret,
		DraftUsername: st.draftUsername,
		DraftPassword: st.draftPassword,
		EditingHost:   st.editingHost,
		Saving:        st.saving,
		Error:         st.errText,
		Status:        st.statusText,
	}
}

func (a *app) buildBridgeCustomICEActions() uibridge.CustomICEActions {
	st := a.ensureCustomICEState()
	return uibridge.CustomICEActions{
		SetMode:          func(m int) { st.mode = m; st.errText = "" },
		SetSTUNInput:     func(v string) { st.stunInput = v },
		SetDraftHost:     func(v string) { st.draftHost = v },
		SetDraftLabel:    func(v string) { st.draftLabel = v },
		SetDraftMaxMbps:  func(v string) { st.draftMaxMbps = v },
		SetDraftAuthType: func(v int) { st.draftAuthType = v },
		SetDraftSecret:   func(v string) { st.draftSecret = v },
		SetDraftUsername: func(v string) { st.draftUsername = v },
		SetDraftPassword: func(v string) { st.draftPassword = v },
		AddOrUpdateNode: func() {
			if err := st.commitDraftNode(); err != nil {
				st.errText = err.Error()
			} else {
				st.errText = ""
			}
		},
		EditNode:     st.editNode,
		RemoveNode:   st.removeNode,
		SaveAndProbe: a.saveCustomICE,
		Reset:        a.resetCustomICE,
	}
}

func renderLegacyFieldTitle(c *ui.Context, p palette, title, helper string) {
	ui.Column(c).WidthPercent(100).Gap(2).Children(func() {
		tText(c, title).FontSize(11).FontWeight(650).TextColor(p.Text)
		if helper != "" {
			tText(c, helper).FontSize(10).LineHeight(1.35).TextColor(p.TextMuted)
		}
	})
}

func (a *app) renderLegacyCustomICESection(c *ui.Context, p palette) {
	if a.user.ID == "" || a.guestMode {
		return
	}
	st := a.ensureCustomICEState()
	elevatedCard(c, p, 16, 18, 10, func() {
		tText(c, "Custom STUN / TURN Relay").FontSize(13).FontWeight(700).TextColor(p.Text)
		tText(c, "Use your own coturn server with either the official signaling server or a self-hosted one. Syncs automatically to all your devices.").FontSize(10).LineHeight(1.35).TextColor(p.TextMuted)
		if craftedSegmentedFull(c, p, &st.mode, tr("Custom relay mode"), "Server default", "Custom only", "Merge with server") {
			st.errText = ""
		}

		// Dynamic mode explanation directly below the 3-way switch.
		hintBG, hintBorder := p.SurfaceSubtle, p.Border
		if st.mode > 0 {
			hintBG, hintBorder = p.AccentSoft, p.AccentSoftBorder
		}
		ui.Row(c).WidthPercent(100).Padding(7, 10).Radius(7).Background(hintBG).Border(1, hintBorder).AlignItems(ui.Center).Children(func() {
			ui.Text(c, customICEModeDescription(st.mode)).FontSize(10.5).LineHeight(1.35).TextColor(p.Text).Grow(1)
		})

		if st.mode > 0 {
			for _, n := range st.nodes {
				node := n
				ui.Row(c).WidthPercent(100).Padding(6, 10).Radius(8).Background(p.SurfaceSubtle).Border(1, p.Border).AlignItems(ui.Center).Gap(6).Children(func() {
					title := node.Host
					if node.Label != "" {
						title = fmt.Sprintf("%s (%s)", node.Label, node.Host)
					}
					if node.MaxKbps > 0 {
						title += fmt.Sprintf(" · %dM", node.MaxKbps/1000)
					}
					ui.Text(c, title).FontSize(11).FontWeight(600).TextColor(p.Text).Grow(1).SingleLine()
					secondaryButton(c, p, "Edit", nil, false, func() { st.editNode(node.Host) }).Height(24)
					secondaryButton(c, p, "Remove", nil, false, func() { st.removeNode(node.Host) }).Height(24)
				})
			}

			// Row 1: TURN Server Address (Required)
			ui.Column(c).WidthPercent(100).Gap(4).Children(func() {
				renderLegacyFieldTitle(c, p,
					"TURN Server Address (Required)",
					"Enter IP:port or domain:port (e.g. 203.0.113.10:3478); UDP & TCP URLs are generated automatically.",
				)
				textInputField(c, p, &st.draftHost, textInputOptions{
					Label:       "TURN Server Address (Required)",
					Placeholder: "203.0.113.10:3478 or turn:host:3478?transport=udp",
					Height:      32,
				})
			})

			// Row 2: Node Name (Optional) + Bandwidth Cap · Mbps (Optional)
			ui.Row(c).WidthPercent(100).Gap(8).AlignItems(ui.End).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
					renderLegacyFieldTitle(c, p, "Node Name (Optional)", "")
					textInputField(c, p, &st.draftLabel, textInputOptions{
						Label:       "Node Name (Optional)",
						Placeholder: "e.g. HK 200M",
						Height:      32,
					})
				})
				ui.Column(c).Width(190).Shrink(0).Gap(4).Children(func() {
					renderLegacyFieldTitle(c, p, "Bandwidth Cap · Mbps (Optional)", "")
					textInputField(c, p, &st.draftMaxMbps, textInputOptions{
						Label:       "Bandwidth Cap · Mbps (Optional)",
						Placeholder: "0 = unlimited",
						Height:      32,
					})
				})
			})

			// Row 3: Authentication Method
			ui.Column(c).WidthPercent(100).Gap(4).Children(func() {
				renderLegacyFieldTitle(c, p, "Authentication Method", "")
				craftedSegmentedFull(c, p, &st.draftAuthType, tr("Authentication Method"), "Shared Secret (coturn)", "Username / Password")
			})

			// Row 4: Secret or Username/Password
			if st.draftAuthType == 0 {
				ph := tr("Matches static-auth-secret in turnserver.conf (≥8 chars)")
				if st.editingHost != "" {
					ph = tr("Saved — leave blank to keep unchanged")
				}
				ui.Column(c).WidthPercent(100).Gap(4).Children(func() {
					renderLegacyFieldTitle(c, p, "Shared Secret (Required)", "")
					passwordInputField(c, p, &st.draftSecret, passwordInputOptions{
						Label:       "Shared Secret (Required)",
						Placeholder: ph,
						Show:        &st.showSecret,
						Height:      32,
					})
				})
			} else {
				ui.Row(c).WidthPercent(100).Gap(8).Children(func() {
					ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
						renderLegacyFieldTitle(c, p, "Username (Required)", "")
						textInputField(c, p, &st.draftUsername, textInputOptions{
							Label:       "Username (Required)",
							Placeholder: "turnuser",
							Height:      32,
						})
					})
					ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
						renderLegacyFieldTitle(c, p, "Password (Required)", "")
						passwordInputField(c, p, &st.draftPassword, passwordInputOptions{
							Label:       "Password (Required)",
							Placeholder: "••••••••",
							Show:        &st.showSecret,
							Height:      32,
						})
					})
				})
			}

			// Row 5: Custom STUN Address (Optional)
			ui.Column(c).WidthPercent(100).Gap(4).Children(func() {
				renderLegacyFieldTitle(c, p,
					"Custom STUN Address (Optional)",
					"Leave blank to automatically derive STUN from your TURN server above.",
				)
				textInputField(c, p, &st.stunInput, textInputOptions{
					Label:       "Custom STUN Address (Optional)",
					Placeholder: "stun:203.0.113.10:3478",
					Height:      32,
				})
			})
		}

		if st.errText != "" {
			ui.Text(c, st.errText).FontSize(10.5).TextColor(p.Danger)
		} else if st.statusText != "" {
			ui.Text(c, st.statusText).FontSize(10.5).TextColor(p.Success)
		}

		if shouldShowCustomICEActions(st.mode, st.savedMode, len(st.nodes), st.stunInput) {
			ui.Row(c).WidthPercent(100).Gap(8).AlignItems(ui.Center).Children(func() {
				if st.mode > 0 && strings.TrimSpace(st.draftHost) != "" {
					secondaryButton(c, p, "Add node", nil, st.saving, func() {
						if err := st.commitDraftNode(); err != nil {
							st.errText = err.Error()
						}
					}).Height(30)
				}
				primaryButton(c, p, "Save & Probe", nil, st.saving, a.saveCustomICE).Height(30)
				secondaryButton(c, p, "Reset", nil, st.saving, a.resetCustomICE).Height(30)
			})
		}
	})
}
