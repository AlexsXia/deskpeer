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

func (a *app) renderLegacyCustomICESection(c *ui.Context, p palette) {
	if a.user.ID == "" || a.guestMode {
		return
	}
	st := a.ensureCustomICEState()
	elevatedCard(c, p, 16, 18, 10, func() {
		tText(c, "Custom STUN / TURN Relay").FontSize(13).FontWeight(700).TextColor(p.Text)
		tText(c, "Use your own coturn server with either the official signaling server or a self-hosted one. Syncs automatically to all your devices.").FontSize(10).TextColor(p.TextMuted)
		if craftedSegmentedFull(c, p, &st.mode, tr("Custom relay mode"), "Server default", "Custom only", "Merge with server") {
			st.errText = ""
		}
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
			textInputField(c, p, &st.draftHost, textInputOptions{Label: "TURN host or URLs", Placeholder: "203.0.113.10:3478 or turn:host:3478?transport=udp", Height: 32})
			ui.Row(c).WidthPercent(100).Gap(6).Children(func() {
				textInputField(c, p, &st.draftLabel, textInputOptions{Label: "Label (optional)", Placeholder: "My HK 200M", Height: 32}).Grow(1)
				textInputField(c, p, &st.draftMaxMbps, textInputOptions{Label: "Bandwidth Mbps", Placeholder: "200", Height: 32}).Width(120)
			})
			craftedSegmentedFull(c, p, &st.draftAuthType, tr("TURN auth type"), "Shared Secret (coturn)", "Username / Password")
			if st.draftAuthType == 0 {
				ph := tr("static-auth-secret from turnserver.conf")
				if st.editingHost != "" {
					ph = tr("Saved — leave blank to keep unchanged")
				}
				passwordInputField(c, p, &st.draftSecret, passwordInputOptions{Label: "Shared Secret", Placeholder: ph, Show: &st.showSecret, Height: 32})
			} else {
				ui.Row(c).WidthPercent(100).Gap(6).Children(func() {
					textInputField(c, p, &st.draftUsername, textInputOptions{Label: "Username", Placeholder: "turnuser", Height: 32}).Grow(1)
					passwordInputField(c, p, &st.draftPassword, passwordInputOptions{Label: "Password", Placeholder: "••••••••", Show: &st.showSecret, Height: 32}).Grow(1)
				})
			}
			textInputField(c, p, &st.stunInput, textInputOptions{Label: "Custom STUN (optional)", Placeholder: "stun:203.0.113.10:3478", Height: 32})
		}
		if st.errText != "" {
			ui.Text(c, st.errText).FontSize(10.5).TextColor(p.Danger)
		} else if st.statusText != "" {
			ui.Text(c, st.statusText).FontSize(10.5).TextColor(p.Success)
		}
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
	})
}
