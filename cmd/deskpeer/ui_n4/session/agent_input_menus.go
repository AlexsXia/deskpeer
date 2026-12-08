package session

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/ui/desktop/icons"
	"syngnat.top/deskpeer/internal/ui/desktop/kit"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

func renderAgentCockpitStrip(
	c *ui.Context,
	tok styles.Tokens,
	ag uibridge.AgentSessionState,
	act uibridge.SessionActions,
	reduceMotion bool,
) {
	cAct := act.Agent.Cockpit
	ck := ag.Cockpit
	tasksLbl := act.Translate("Tasks")
	if len(ck.Tasks) > 0 {
		tasksLbl = fmt.Sprintf("%s (%d)", tasksLbl, len(ck.Tasks))
	}
	diffLbl := act.Translate("Diff")
	if ck.Diff.TotalFiles > 0 {
		diffLbl = fmt.Sprintf("%s (%d)", diffLbl, ck.Diff.TotalFiles)
	}
	ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Wrap().Shrink(0).Children(func() {
		kit.KeycapButton(c, tok, tasksLbl, kit.ButtonOpts{
			Icon: icons.ListChecks, Height: 26, ReduceMotion: reduceMotion,
		}, cAct.ToggleTasksDrawer)
		kit.KeycapButton(c, tok, diffLbl, kit.ButtonOpts{
			Icon: icons.GitDiff, Height: 26, Disabled: ag.CurrentCwd == "", ReduceMotion: reduceMotion,
		}, cAct.OpenDiff)
		kit.KeycapButton(c, tok, act.Translate("Handoff"), kit.ButtonOpts{
			Icon: icons.ArrowLeftRight, Height: 26, ReduceMotion: reduceMotion,
		}, cAct.OpenHandoffModal)
		kit.KeycapButton(c, tok, act.Translate("Cross-Review"), kit.ButtonOpts{
			Icon: icons.Shield, Height: 26, Disabled: ag.CurrentCwd == "", ReduceMotion: reduceMotion,
		}, func() { cAct.OpenCrossReview("") })
		if ck.CanEscalate {
			ui.Box(c).Grow(1)
			kit.KeycapButton(c, tok, act.Translate("Open Desktop View"), kit.ButtonOpts{
				Icon: icons.Monitor, Height: 26, ReduceMotion: reduceMotion,
			}, func() { cAct.EscalateSession("desktop") })
			kit.KeycapButton(c, tok, act.Translate("Browse Workspace Files"), kit.ButtonOpts{
				Icon: icons.Folder, Height: 26, ReduceMotion: reduceMotion,
			}, func() { cAct.EscalateSession("files") })
			kit.KeycapButton(c, tok, act.Translate("Open Shell in Workspace"), kit.ButtonOpts{
				Icon: icons.Terminal, Height: 26, ReduceMotion: reduceMotion,
			}, func() { cAct.EscalateSession("shell") })
		}
	})
}

func renderAgentComposerCockpitTools(
	c *ui.Context,
	tok styles.Tokens,
	ag uibridge.AgentSessionState,
	agentReadyToSend bool,
	act uibridge.SessionActions,
	reduceMotion bool,
) {
	cAct := act.Agent.Cockpit
	ck := ag.Cockpit

	// Approval Policy selector (Balanced / Safe Auto / Strict)
	policyLbl := uibridge.FormatApprovalPolicyLabel(ck.ApprovalPolicy, act.Translate)
	nextPolicy := "safe_auto"
	switch ck.ApprovalPolicy {
	case "safe_auto":
		nextPolicy = "strict"
	case "strict":
		nextPolicy = "balanced"
	}
	kit.KeycapButton(c, tok, act.Translate("Shield")+": "+policyLbl, kit.ButtonOpts{
		Key:          "agent-policy-btn",
		Icon:         icons.Shield,
		Height:       24,
		Radius:       styles.RadiusPill,
		ReduceMotion: reduceMotion,
	}, func() {
		cAct.SelectApprovalPolicy(nextPolicy)
	})

	peekLbl := act.Translate("Peek Host")
	if ck.SnapshotLoading {
		peekLbl = act.Translate("Capturing…")
	}
	kit.KeycapButton(c, tok, peekLbl, kit.ButtonOpts{
		Key:          "agent-peek-btn",
		Icon:         icons.Camera,
		Height:       24,
		Radius:       styles.RadiusPill,
		Disabled:     ck.SnapshotLoading || !ag.Ready,
		ReduceMotion: reduceMotion,
	}, cAct.CaptureSnapshot)

	diffLbl := act.Translate("Diff")
	if ck.Diff.TotalFiles > 0 {
		diffLbl = fmt.Sprintf("%s (%d)", diffLbl, ck.Diff.TotalFiles)
	}
	kit.KeycapButton(c, tok, diffLbl, kit.ButtonOpts{
		Key:          "agent-diff-btn",
		Icon:         icons.GitDiff,
		Height:       24,
		Radius:       styles.RadiusPill,
		Disabled:     !agentReadyToSend,
		ReduceMotion: reduceMotion,
	}, cAct.OpenDiff)
}

func renderAgentSlashMenu(
	c *ui.Context,
	tok styles.Tokens,
	ck uibridge.AgentCockpitState,
	act uibridge.SessionActions,
	reduceMotion bool,
) {
	if !ck.SlashMenuOpen || len(ck.SlashCommands) == 0 {
		return
	}
	cAct := act.Agent.Cockpit
	kit.Groove(c, tok, 8, 10, 4, styles.RadiusSM, func() {
		ui.Text(c, act.Translate("Commands")).FontSize(styles.TextXS).FontWeight(600).TextColor(tok.ColorTextMuted)
		for _, item := range ck.SlashCommands {
			cmd := item
			ui.Box(c).Key("slash-" + cmd.Command).WidthPercent(100).Children(func() {
				kit.ListRow(c, tok, cmd.Command, false, func() {
					cAct.SelectSlashCommand(cmd.Command)
				}, func() {
					ui.Text(c, cmd.Command).Font(styles.FontMono).FontSize(styles.TextXS).FontWeight(600).TextColor(tok.ColorTextPrimary)
					ui.Text(c, cmd.Description).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted).Grow(1).SingleLine().TruncateMiddle()
				})
			})
		}
	})
	_ = reduceMotion
}

func renderAgentAtMenu(
	c *ui.Context,
	tok styles.Tokens,
	ck uibridge.AgentCockpitState,
	act uibridge.SessionActions,
	reduceMotion bool,
) {
	if !ck.AtMenuOpen {
		return
	}
	cAct := act.Agent.Cockpit
	kit.Groove(c, tok, 8, 10, 4, styles.RadiusSM, func() {
		ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Text(c, act.Translate("Workspace files")).FontSize(styles.TextXS).FontWeight(600).TextColor(tok.ColorTextMuted).Grow(1)
			if ck.AtLoading {
				ui.Text(c, act.Translate("Searching…")).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted)
			}
		})
		if len(ck.AtMatches) == 0 && !ck.AtLoading {
			ui.Text(c, act.Translate("No matching files in workspace.")).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted)
			return
		}
		ui.Scroll(c).WidthPercent(100).MaxHeight(150).Children(func() {
			ui.Column(c).WidthPercent(100).Gap(3).Children(func() {
				for _, m := range ck.AtMatches {
					match := m
					ui.Box(c).Key("at-" + match.Path).WidthPercent(100).Children(func() {
						kit.ListRow(c, tok, match.Path, false, func() {
							cAct.SelectAtFile(match.Path)
						}, func() {
							ui.Icon(c, icons.SVG(icons.FileCode)).Size(13, 13).TextColor(tok.ColorTextSecondary)
							ui.Text(c, match.Path).Font(styles.FontMono).FontSize(styles.TextXS).TextColor(tok.ColorTextPrimary).Grow(1).SingleLine().TruncateMiddle()
						})
					})
				}
			})
		})
	})
	_ = reduceMotion
}
