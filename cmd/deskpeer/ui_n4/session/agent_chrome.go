package session

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/ui/desktop/icons"
	"syngnat.top/deskpeer/internal/ui/desktop/kit"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

func hasSelectableAgent(agents []uibridge.AgentOption) bool {
	for _, item := range agents {
		if item.Selectable() {
			return true
		}
	}
	return false
}

func formatAgentOptionLabel(item uibridge.AgentOption, tr func(string) string) string {
	if item.Selectable() {
		return item.Name
	}
	if item.Disabled {
		return item.Name + " · " + tr("Disabled")
	}
	return item.Name + " · " + tr("Unavailable")
}

func agentOptionTooltip(item uibridge.AgentOption, tr func(string) string) string {
	if reason := strings.TrimSpace(item.StatusReason); reason != "" {
		return reason
	}
	if item.Disabled {
		return tr("Disabled in host settings")
	}
	if !item.Available {
		return tr("Not found in PATH")
	}
	return ""
}

func formatUnavailableAgentsSummary(agents []uibridge.AgentOption, tr func(string) string) string {
	parts := make([]string, 0, len(agents))
	for _, item := range agents {
		if item.Selectable() {
			continue
		}
		reason := agentOptionTooltip(item, tr)
		if reason != "" {
			parts = append(parts, item.Name+": "+reason)
		} else {
			parts = append(parts, item.Name)
		}
	}
	if len(parts) == 0 {
		return tr("Enable at least one detected Agent CLI in DeskPeer Settings on the remote host, then click Refresh.")
	}
	return strings.Join(parts, " · ")
}

func activeAgentOption(ag uibridge.AgentSessionState) (uibridge.AgentOption, bool) {
	for _, item := range ag.Agents {
		if item.ID == ag.SelectedAgentID {
			return item, true
		}
	}
	if len(ag.Agents) > 0 {
		return ag.Agents[0], true
	}
	return uibridge.AgentOption{}, false
}

func renderAgentTopBar(c *ui.Context, tok styles.Tokens, st uibridge.SessionState, act uibridge.SessionActions, reduceMotion bool) {
	ag := st.Agent
	aAct := act.Agent
	bar := c.TitleBar()
	h := max(bar.Height+12, float32(54))
	padLeft := max(bar.Left+12, float32(14))
	padRight := max(bar.Right+12, float32(14))

	ui.Row(c).WidthPercent(100).Height(h).Padding(0, padRight, 0, padLeft).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0).DragWindow().Children(func() {
			mark := ui.Column(c).Width(28).Height(28).Radius(styles.RadiusXS).Center()
			styles.ApplySurface(mark, tok, styles.SurfacePrimary, false, false).Children(func() {
				ui.Icon(c, icons.SVG(icons.Cpu)).Size(16, 16).TextColor(tok.ColorTextOnPrimary)
			})
			ui.Column(c).Gap(1).Children(func() {
				ui.Text(c, st.DeviceName).FontSize(styles.TextSM).FontWeight(600).TextColor(tok.ColorTextPrimary).SingleLine()
				ui.Text(c, act.Translate("Remote Agent CLI")).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted).SingleLine()
			})
		})

		if len(ag.Agents) > 0 {
			kit.VerticalDivider(c, tok, 22)
			ui.ScrollHorizontal(c).Shrink(1).MinWidth(0).MaxWidth(360).Height(32).Scrollbars(false).Children(func() {
				ui.Row(c).Gap(4).AlignItems(ui.Center).Height(32).Children(func() {
					for _, opt := range ag.Agents {
						item := opt
						selected := item.ID == ag.SelectedAgentID
						btnKey := "agent-select-" + item.ID
						label := formatAgentOptionLabel(item, act.Translate)
						tip := agentOptionTooltip(item, act.Translate)
						if selected && item.Selectable() {
							kit.PrimaryButton(c, tok, label, kit.ButtonOpts{
								Key:          btnKey,
								Tooltip:      tip,
								Height:       28,
								Radius:       styles.RadiusPill,
								ReduceMotion: reduceMotion,
							}, func() { aAct.SelectAgent(item.ID) })
						} else {
							kit.KeycapButton(c, tok, label, kit.ButtonOpts{
								Key:          btnKey,
								Tooltip:      tip,
								Height:       28,
								Radius:       styles.RadiusPill,
								Disabled:     !item.Selectable(),
								ReduceMotion: reduceMotion,
							}, func() { aAct.SelectAgent(item.ID) })
						}
					}
				})
			})
		}

		cwdLabel := uibridge.ShortPathLabel(ag.CurrentCwd)
		if cwdLabel == "" {
			cwdLabel = act.Translate("Select workspace")
		}
		kit.KeycapButton(c, tok, cwdLabel, kit.ButtonOpts{
			Icon:         icons.Folder,
			TrailingIcon: icons.ChevronDown,
			Height:       30,
			ReduceMotion: reduceMotion,
		}, aAct.ToggleDirPicker)

		kit.IconKeycap(c, tok, icons.Refresh, act.Translate("Refresh catalog"), 30, false, false, reduceMotion, aAct.RefreshCatalog).
			Tooltip(act.Translate("Refresh catalog"))

		histTip := act.Translate("History")
		if len(ag.RecentSessions) > 0 {
			histTip = fmt.Sprintf("%s (%d)", histTip, len(ag.RecentSessions))
		}
		kit.IconKeycap(c, tok, icons.Clock, act.Translate("History"), 30, false, ag.HistoryOpen, reduceMotion, aAct.ToggleHistory).
			Tooltip(histTip)
		kit.IconKeycap(c, tok, icons.Plus, act.Translate("New Chat"), 30, false, false, reduceMotion, aAct.NewChat).
			Tooltip(act.Translate("New Chat"))

		ui.Box(c).Grow(1).MinWidth(0).HeightPercent(100).DragWindow()

		kit.SegmentedGroove(c, tok, []kit.SegmentItem{
			{Label: act.Translate("Chat Stream")},
			{Label: act.Translate("Raw CLI Terminal")},
		}, ag.ViewMode, false, true, reduceMotion, aAct.SwitchViewMode)

		rttLabel := st.Diagnostics.PathLabel
		if rttLabel == "" {
			rttLabel = "P2P"
		}
		if st.Diagnostics.RTTMs > 0 {
			rttLabel = fmt.Sprintf("%.0f ms · %s", st.Diagnostics.RTTMs, rttLabel)
		}
		tone := styles.ToneNeutral
		if st.Connected || ag.Ready {
			tone = styles.ToneSuccess
		}
		kit.StatusPill(c, tok, rttLabel, tone, true)

		kit.DangerButton(c, tok, act.Translate("Disconnect"), true, kit.ButtonOpts{
			Height:       30,
			ReduceMotion: reduceMotion,
		}, act.Disconnect)
	})
}
