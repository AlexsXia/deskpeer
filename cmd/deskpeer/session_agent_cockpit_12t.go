package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
)

func (cs *controllerSession) renderLegacyAgentCockpitBar(c *ui.Context, p palette, st uibridge.AgentSessionState) {
	ck := st.Cockpit
	tasksLbl := tr("Tasks")
	if len(ck.Tasks) > 0 {
		tasksLbl = fmt.Sprintf("%s (%d)", tasksLbl, len(ck.Tasks))
	}
	diffLbl := tr("Diff")
	if ck.Diff.TotalFiles > 0 {
		diffLbl = fmt.Sprintf("%s (%d)", diffLbl, ck.Diff.TotalFiles)
	}
	ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Shrink(0).Wrap().Children(func() {
		sessionToolButton(c, p, tasksLbl, ck.TasksOpen, false, false, cs.toggleAgentTasksDrawer).Height(24)
		sessionToolButton(c, p, diffLbl, ck.Diff.Open, false, st.CurrentCwd == "", cs.openAgentDiffDrawer).Height(24)
		sessionToolButton(c, p, tr("Handoff"), ck.HandoffOpen, false, false, cs.openAgentHandoffModal).Height(24)
		sessionToolButton(c, p, tr("Cross-Review"), ck.Review.Open, false, st.CurrentCwd == "", func() {
			cs.runAgentCrossReview("")
		}).Height(24)

		policyLbl := uibridge.FormatApprovalPolicyLabel(ck.ApprovalPolicy, tr)
		nextPolicy := "safe_auto"
		switch ck.ApprovalPolicy {
		case "safe_auto":
			nextPolicy = "strict"
		case "strict":
			nextPolicy = "balanced"
		}
		sessionToolButton(c, p, tr("Shield")+": "+policyLbl, false, false, false, func() {
			cs.selectApprovalPolicy(nextPolicy)
		}).Height(24)

		peekLbl := tr("Peek Host")
		if ck.SnapshotLoading {
			peekLbl = tr("Capturing…")
		}
		sessionToolButton(c, p, peekLbl, false, false, ck.SnapshotLoading || !st.Ready, cs.captureHostSnapshot).Height(24)

		if ck.CanEscalate {
			ui.Box(c).Grow(1)
			sessionToolButton(c, p, tr("Open Desktop View"), false, false, false, func() {
				cs.escalateAgentSession("desktop")
			}).Height(24)
			sessionToolButton(c, p, tr("Browse Workspace Files"), false, false, false, func() {
				cs.escalateAgentSession("files")
			}).Height(24)
			sessionToolButton(c, p, tr("Open Shell in Workspace"), false, false, false, func() {
				cs.escalateAgentSession("shell")
			}).Height(24)
		}
	})
}

func (cs *controllerSession) renderLegacyAgentGroupedTools(c *ui.Context, p palette, m uibridge.AgentChatMessageState) {
	if len(m.Tools) == 0 {
		return
	}
	if len(m.Tools) == 1 {
		cs.renderLegacyAgentToolCard(c, p, m.ID, m.Tools[0])
		return
	}
	summary := uibridge.SummarizeToolsHeader(m.Tools, tr)
	lbl := summary + " ▸"
	if m.ToolsExpanded {
		lbl = summary + " ▾"
	}
	sessionToolButton(c, p, lbl, m.ToolsExpanded, false, false, func() {
		cs.toggleAgentToolsGroup(m.ID)
	}).Height(22)
	if m.ToolsExpanded {
		for _, tool := range m.Tools {
			cs.renderLegacyAgentToolCard(c, p, m.ID, tool)
		}
	}
}

func (cs *controllerSession) renderLegacyAgentMessageExtras(c *ui.Context, p palette, m uibridge.AgentChatMessageState) {
	if refs := uibridge.ExtractFileRefs(m.Text); len(refs) > 0 {
		ui.Row(c).WidthPercent(100).Gap(5).Wrap().Children(func() {
			for _, ref := range refs {
				r := ref
				sessionToolButton(c, p, r.Label, false, false, false, func() {
					cs.openAgentFilePreview(r.Path, r.Line)
				}).Height(20)
			}
		})
	}
	if m.Approval != nil {
		ap := m.Approval
		tone := badgeAccent
		if ap.Risk == "high" {
			tone = badgeDanger
		}
		ui.Column(c).Key("legacy-ap-"+ap.ID).WidthPercent(100).Padding(8, 10).Gap(6).Radius(6).Background(p.WarningSoft).Border(1, p.WarningBorder).Children(func() {
			ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Children(func() {
				pillBadge(c, p, nonEmptyString(strings.ToUpper(ap.Risk), "SHIELD"), tone)
				ui.Text(c, ap.Title).FontSize(11.5).FontWeight(700).TextColor(p.Text).Grow(1)
			})
			if strings.TrimSpace(ap.Detail) != "" {
				ui.Text(c, ap.Detail).Font("monospace").FontSize(11).TextColor(p.Text).Selectable()
			}
			if ap.Decision == "" {
				ui.Row(c).Gap(6).Wrap().Children(func() {
					primaryButton(c, p, tr("Approve Once"), nil, false, func() {
						cs.submitApprovalDecision(ap.TaskID, ap.RunID, ap.ID, "allow_once")
					}).Height(24)
					sessionToolButton(c, p, tr("Allow This Session"), false, false, false, func() {
						cs.submitApprovalDecision(ap.TaskID, ap.RunID, ap.ID, "allow_session")
					}).Height(24)
					dangerButton(c, p, tr("Reject"), nil, false, func() {
						cs.submitApprovalDecision(ap.TaskID, ap.RunID, ap.ID, "deny")
					}).Height(24)
				})
			} else {
				pillBadge(c, p, ap.Decision, badgeNeutral)
			}
		})
	}
	for _, art := range m.Artifacts {
		a := art
		ui.Row(c).Key("legacy-art-"+a.ID).WidthPercent(100).Padding(6, 8).Gap(6).Radius(6).Background(p.CardBG).Border(1, p.Border).AlignItems(ui.Center).Children(func() {
			ui.Text(c, a.Name).FontSize(11).TextColor(p.Text).Grow(1).SingleLine().TruncateMiddle()
			sessionToolButton(c, p, tr("Preview"), false, false, false, func() { cs.openArtifactPreview(a.ID) }).Height(22)
			sessionToolButton(c, p, tr("Save"), false, false, false, func() { cs.saveArtifactLocal(a.ID) }).Height(22)
		})
	}
	if strings.TrimSpace(m.CheckpointID) != "" || m.ChangedFiles > 0 {
		ui.Row(c).WidthPercent(100).Padding(5, 8).Gap(6).Radius(6).Background(p.CardBG).Border(1, p.Border).AlignItems(ui.Center).Children(func() {
			lbl := tr("Checkpoint saved")
			if m.ChangedFiles > 0 {
				lbl = fmt.Sprintf(tr("%d files changed (+%d / -%d)"), m.ChangedFiles, m.Additions, m.Deletions)
			}
			ui.Text(c, lbl).FontSize(10.5).TextColor(p.TextMuted).Grow(1)
			if m.ChangedFiles > 0 {
				sessionToolButton(c, p, tr("View Diff"), false, false, false, cs.openAgentDiffDrawer).Height(20)
			}
			if strings.TrimSpace(m.CheckpointID) != "" {
				sessionToolButton(c, p, tr("Undo Turn"), false, false, false, func() {
					cs.rollbackAgentCheckpoint(m.CheckpointID)
				}).Height(20)
			}
		})
	}
	if m.EscalateHint != nil && strings.TrimSpace(m.EscalateHint.Target) != "" {
		h := m.EscalateHint
		lbl := tr("Open Desktop View")
		if h.Target == "files" {
			lbl = tr("Browse Workspace Files")
		} else if h.Target == "shell" {
			lbl = tr("Open Shell in Workspace")
		}
		sessionToolButton(c, p, lbl, false, false, false, func() {
			cs.escalateAgentSession(h.Target)
		}).Height(22)
	}
}

func (cs *controllerSession) renderLegacyAgentComposerExtras(c *ui.Context, p palette, st uibridge.AgentSessionState) {
	ck := st.Cockpit
	if ck.LatestSnapshot != nil {
		snap := ck.LatestSnapshot
		ui.Row(c).WidthPercent(100).Padding(6, 10).Gap(6).Radius(6).Background(p.CardBG).Border(1, p.Border).AlignItems(ui.Center).Shrink(0).Children(func() {
			ui.Text(c, snap.Name).FontSize(11).FontWeight(600).TextColor(p.Text).Grow(1).SingleLine().TruncateMiddle()
			sessionToolButton(c, p, tr("Preview"), false, false, false, func() { cs.openArtifactPreview(snap.ID) }).Height(22)
			if snap.AttachmentID != "" {
				primaryButton(c, p, tr("Attach to Prompt"), nil, false, func() { cs.attachSnapshotToPrompt(snap.ID) }).Height(22)
			}
		})
	}
	if ck.SlashMenuOpen && len(ck.SlashCommands) > 0 {
		ui.Column(c).WidthPercent(100).Padding(6, 8).Gap(4).Radius(6).Background(p.CardBG).Border(1, p.Border).Shrink(0).Children(func() {
			for _, cmd := range ck.SlashCommands {
				item := cmd
				ui.Row(c).Key("legacy-slash-"+item.Command).WidthPercent(100).Gap(8).AlignItems(ui.Center).Children(func() {
					sessionToolButton(c, p, item.Command, false, false, false, func() { cs.selectAgentSlashCommand(item.Command) }).Height(22)
					ui.Text(c, item.Description).FontSize(10.5).TextColor(p.TextMuted).Grow(1).SingleLine().TruncateMiddle()
				})
			}
		})
	}
	if ck.AtMenuOpen {
		ui.Column(c).WidthPercent(100).Padding(6, 8).Gap(4).Radius(6).Background(p.CardBG).Border(1, p.Border).Shrink(0).Children(func() {
			if len(ck.AtMatches) == 0 {
				tText(c, "No matching files in workspace.").FontSize(10.5).TextColor(p.TextMuted)
				return
			}
			for _, m := range ck.AtMatches {
				match := m
				ui.Row(c).Key("legacy-at-"+match.Path).WidthPercent(100).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, match.Path).Font("monospace").FontSize(10.5).TextColor(p.Text).Grow(1).SingleLine().TruncateMiddle()
					sessionToolButton(c, p, tr("Select"), false, false, false, func() { cs.selectAgentAtFile(match.Path) }).Height(20)
				})
			}
		})
	}
}
