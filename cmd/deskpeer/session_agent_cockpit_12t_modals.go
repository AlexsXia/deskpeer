package main

import (
	"bytes"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
)

var legacyArtifactBitmapCache sync.Map

func decodeLegacyArtifactBitmap(art *uibridge.AgentArtifactState) *ui.Bitmap {
	if art == nil || !art.IsImage || len(art.Data) == 0 {
		return nil
	}
	key := fmt.Sprintf("%s:%d", art.ID, len(art.Data))
	if cached, ok := legacyArtifactBitmapCache.Load(key); ok {
		if bmp, ok := cached.(*ui.Bitmap); ok {
			return bmp
		}
	}
	img, _, err := image.Decode(bytes.NewReader(art.Data))
	if err != nil {
		return nil
	}
	bmp := ui.NewBitmap(img)
	legacyArtifactBitmapCache.Store(key, bmp)
	return bmp
}

func (cs *controllerSession) renderLegacyAgentCockpitPanels(c *ui.Context, p palette, st uibridge.AgentSessionState) {
	ck := st.Cockpit
	if ck.Diff.Open {
		cs.renderLegacyAgentDiffPanel(c, p, st)
	}
	if ck.TasksOpen {
		cs.renderLegacyAgentTasksPanel(c, p, st)
	}
	if ck.FilePreview.Open {
		cs.renderLegacyAgentFilePreviewPanel(c, p, ck.FilePreview)
	}
	if ck.PreviewArtifact != nil {
		cs.renderLegacyAgentArtifactPanel(c, p, ck.PreviewArtifact)
	}
	if ck.HandoffOpen {
		cs.renderLegacyAgentHandoffPanel(c, p, st)
	}
	if ck.Review.Open {
		cs.renderLegacyAgentReviewPanel(c, p, ck.Review)
	}
}

func (cs *controllerSession) renderLegacyAgentDiffPanel(c *ui.Context, p palette, st uibridge.AgentSessionState) {
	diff := st.Cockpit.Diff
	ui.Column(c).WidthPercent(100).Padding(10, 12).Gap(6).Radius(8).Background(p.CardBG).Border(1, p.Border).Shrink(0).Children(func() {
		ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(6).Children(func() {
			tText(c, "Workspace Diff").FontSize(11.5).FontWeight(700).TextColor(p.Text).Grow(1)
			if diff.Branch != "" {
				pillBadge(c, p, diff.Branch, badgeNeutral)
			}
			sessionToolButton(c, p, tr("Refresh"), false, false, false, cs.requestAgentDiff).Height(22)
			sessionToolButton(c, p, tr("Close"), false, false, false, cs.closeAgentDiffDrawer).Height(22)
		})
		if diff.ErrorText != "" {
			ui.Text(c, diff.ErrorText).FontSize(11).TextColor(p.Danger)
			return
		}
		if diff.Loading {
			tText(c, "Loading diff…").FontSize(11).TextColor(p.TextMuted)
			return
		}
		if len(diff.Files) == 0 {
			tText(c, "Working tree is clean.").FontSize(11).TextColor(p.TextMuted)
			return
		}
		ui.Scroll(c).WidthPercent(100).MaxHeight(220).Children(func() {
			ui.Column(c).WidthPercent(100).Gap(6).Children(func() {
				for _, f := range diff.Files {
					file := f
					ui.Column(c).Key("legacy-diff-"+file.Path).WidthPercent(100).Padding(6, 8).Gap(4).Radius(6).Background(p.SurfaceSubtle).Border(1, p.Border).Children(func() {
						ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Children(func() {
							pillBadge(c, p, file.Status, badgeAccent)
							ui.Text(c, file.Path).Font("monospace").FontSize(11).TextColor(p.Text).Grow(1).SingleLine().TruncateMiddle()
							ui.Text(c, fmt.Sprintf("+%d -%d", file.Additions, file.Deletions)).Font("monospace").FontSize(10.5).TextColor(p.TextMuted)
							sessionToolButton(c, p, tr("Revert"), false, false, false, func() { cs.revertAgentDiffFile(file.Path) }).Height(20)
						})
						for _, h := range file.Hunks {
							for _, ln := range h.Lines {
								col := p.Text
								if strings.HasPrefix(ln, "+") && !strings.HasPrefix(ln, "+++") {
									col = p.Success
								} else if strings.HasPrefix(ln, "-") && !strings.HasPrefix(ln, "---") {
									col = p.Danger
								}
								ui.Text(c, ln).Font("monospace").FontSize(10.5).TextColor(col).Selectable()
							}
						}
					})
				}
			})
		})
	})
}

func (cs *controllerSession) renderLegacyAgentTasksPanel(c *ui.Context, p palette, st uibridge.AgentSessionState) {
	ck := st.Cockpit
	ui.Column(c).WidthPercent(100).Padding(10, 12).Gap(6).Radius(8).Background(p.CardBG).Border(1, p.Border).Shrink(0).Children(func() {
		ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(6).Children(func() {
			tText(c, "Background Tasks").FontSize(11.5).FontWeight(700).TextColor(p.Text).Grow(1)
			sessionToolButton(c, p, tr("Refresh"), false, false, false, cs.refreshAgentTasks).Height(22)
			sessionToolButton(c, p, tr("Close"), false, false, false, cs.toggleAgentTasksDrawer).Height(22)
		})
		if len(ck.Tasks) == 0 {
			tText(c, "No background tasks on host yet.").FontSize(11).TextColor(p.TextMuted)
			return
		}
		ui.Scroll(c).WidthPercent(100).MaxHeight(180).Children(func() {
			ui.Column(c).WidthPercent(100).Gap(5).Children(func() {
				for _, t := range ck.Tasks {
					task := t
					lbl, _ := uibridge.FormatTaskStatusLabel(task.Status, task.ChangedFiles, tr)
					ui.Row(c).Key("legacy-task-"+task.TaskID).WidthPercent(100).Gap(6).AlignItems(ui.Center).Children(func() {
						pillBadge(c, p, lbl, badgeNeutral)
						ui.Text(c, nonEmptyString(task.Title, task.TaskID)).FontSize(11).TextColor(p.Text).Grow(1).SingleLine().TruncateMiddle()
						sessionToolButton(c, p, tr("Attach"), task.TaskID == ck.ActiveTaskID, false, false, func() {
							cs.subscribeAgentTask(task.TaskID)
						}).Height(20)
						if task.Status == "running" || task.Status == "awaiting_approval" {
							sessionToolButton(c, p, tr("Cancel"), false, false, false, func() { cs.cancelAgentTask(task.TaskID) }).Height(20)
						} else {
							sessionToolButton(c, p, tr("Remove"), false, false, false, func() { cs.deleteAgentTask(task.TaskID) }).Height(20)
						}
					})
				}
			})
		})
	})
}

func (cs *controllerSession) renderLegacyAgentFilePreviewPanel(c *ui.Context, p palette, fp uibridge.AgentFilePreviewState) {
	ui.Column(c).WidthPercent(100).Padding(10, 12).Gap(6).Radius(8).Background(p.CardBG).Border(1, p.Border).Shrink(0).Children(func() {
		ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Text(c, nonEmptyString(fp.Path, tr("File Preview"))).Font("monospace").FontSize(11).FontWeight(700).TextColor(p.Text).Grow(1).SingleLine().TruncateMiddle()
			sessionToolButton(c, p, tr("Close"), false, false, false, cs.closeAgentFilePreview).Height(22)
		})
		if fp.ErrorText != "" {
			ui.Text(c, fp.ErrorText).FontSize(11).TextColor(p.Danger)
			return
		}
		if fp.Loading {
			tText(c, "Loading file…").FontSize(11).TextColor(p.TextMuted)
			return
		}
		ui.Scroll(c).WidthPercent(100).MaxHeight(200).Children(func() {
			ui.Column(c).WidthPercent(100).Gap(2).Children(func() {
				lines := strings.Split(fp.Content, "\n")
				start := fp.StartLine
				if start <= 0 {
					start = 1
				}
				for i, ln := range lines {
					ui.Text(c, fmt.Sprintf("%4d  %s", start+i, ln)).Font("monospace").FontSize(10.5).TextColor(p.Text).Selectable()
				}
			})
		})
	})
}

func (cs *controllerSession) renderLegacyAgentArtifactPanel(c *ui.Context, p palette, art *uibridge.AgentArtifactState) {
	ui.Column(c).WidthPercent(100).Padding(10, 12).Gap(6).Radius(8).Background(p.CardBG).Border(1, p.Border).Shrink(0).Children(func() {
		ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Text(c, art.Name).FontSize(11.5).FontWeight(700).TextColor(p.Text).Grow(1).SingleLine().TruncateMiddle()
			if art.AttachmentID != "" {
				primaryButton(c, p, tr("Attach to Prompt"), nil, false, func() {
					cs.attachSnapshotToPrompt(art.ID)
					cs.closeArtifactPreview()
				}).Height(22)
			}
			sessionToolButton(c, p, tr("Save"), false, false, false, func() { cs.saveArtifactLocal(art.ID) }).Height(22)
			sessionToolButton(c, p, tr("Close"), false, false, false, cs.closeArtifactPreview).Height(22)
		})
		if bmp := decodeLegacyArtifactBitmap(art); bmp != nil {
			ui.Image(c, bmp).MaxWidthPercent(100).MaxHeight(220).Fit(ui.Contain)
		}
	})
}

func (cs *controllerSession) renderLegacyAgentHandoffPanel(c *ui.Context, p palette, st uibridge.AgentSessionState) {
	note := st.Cockpit.HandoffNote
	ui.Column(c).WidthPercent(100).Padding(10, 12).Gap(6).Radius(8).Background(p.CardBG).Border(1, p.Border).Shrink(0).Children(func() {
		ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(6).Children(func() {
			tText(c, "Handoff to Agent").FontSize(11.5).FontWeight(700).TextColor(p.Text).Grow(1)
			sessionToolButton(c, p, tr("Close"), false, false, false, cs.closeAgentHandoffModal).Height(22)
		})
		textInputField(c, p, &note, textInputOptions{
			Placeholder: "Optional handoff note or instruction…", Height: 28,
			OnChange: func() { cs.setAgentHandoffNote(note) },
		})
		ui.Row(c).WidthPercent(100).Gap(6).Wrap().Children(func() {
			for _, opt := range st.Agents {
				item := opt
				if !item.Selectable() || item.ID == st.SelectedAgentID {
					continue
				}
				primaryButton(c, p, item.Name, nil, false, func() {
					cs.handoffToAgent(item.ID, note)
				}).Height(24)
			}
		})
	})
}

func (cs *controllerSession) renderLegacyAgentReviewPanel(c *ui.Context, p palette, rev uibridge.AgentReviewState) {
	ui.Column(c).WidthPercent(100).Padding(10, 12).Gap(6).Radius(8).Background(p.CardBG).Border(1, p.Border).Shrink(0).Children(func() {
		ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(6).Children(func() {
			tText(c, "Cross-Review").FontSize(11.5).FontWeight(700).TextColor(p.Text).Grow(1)
			primaryButton(c, p, tr("Fix Selected"), nil, len(rev.Findings) == 0, cs.fixSelectedReviewFindings).Height(22)
			sessionToolButton(c, p, tr("Close"), false, false, false, cs.closeAgentCrossReview).Height(22)
		})
		if rev.ErrorText != "" {
			ui.Text(c, rev.ErrorText).FontSize(11).TextColor(p.Danger)
			return
		}
		if rev.Loading {
			tText(c, "Running adversarial review on current diff…").FontSize(11).TextColor(p.TextMuted)
			return
		}
		for _, item := range rev.Findings {
			f := item
			prefix := "[ ] "
			if f.Selected {
				prefix = "[✓] "
			}
			sessionToolButton(c, p, fmt.Sprintf("%s[%s] %s", prefix, strings.ToUpper(f.Severity), f.Title), f.Selected, false, false, func() {
				cs.toggleReviewFinding(f.ID)
			}).Height(22)
		}
	})
}
