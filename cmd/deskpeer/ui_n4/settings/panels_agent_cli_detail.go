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

func renderAgentConfigEditor(
	c *ui.Context,
	tok styles.Tokens,
	ag uibridge.AgentCLISettingsState,
	item uibridge.AgentCLISettingsItem,
	act uibridge.Actions,
	aAct uibridge.AgentCLISettingsActions,
	reduceMotion bool,
) {
	editBin := ag.EditBinaryPath
	editModel := ag.EditDefaultModel
	editExtra := ag.EditExtraArgs

	kit.Groove(c, tok, 12, 14, 10, styles.RadiusMD, func() {
		ui.Text(c, act.Translate("Configure")+" · "+item.Name).FontSize(styles.TextSM).FontWeight(600).TextColor(tok.ColorTextPrimary)
		ui.Row(c).WidthPercent(100).Gap(8).AlignItems(ui.End).Children(func() {
			kit.TextField(c, tok, editBin, kit.TextFieldOpts{
				Label:       act.Translate("Binary path override (optional)"),
				Placeholder: act.Translate("Leave blank to auto-detect in PATH"),
				Icon:        icons.Cpu,
				Height:      36,
				OnChange: func(v string) {
					editBin = v
					aAct.SetEditBinaryPath(v)
				},
			}).Grow(1)
			kit.KeycapButton(c, tok, act.Translate("Browse…"), kit.ButtonOpts{
				Icon:         icons.Folder,
				Height:       36,
				ReduceMotion: reduceMotion,
			}, aAct.PickEditBinaryPath)
		})
		ui.Row(c).WidthPercent(100).Gap(8).Children(func() {
			kit.TextField(c, tok, editModel, kit.TextFieldOpts{
				Label:       act.Translate("Default model (optional)"),
				Placeholder: "claude-sonnet-4-5 / o3 / gemini-2.5-pro",
				Height:      36,
				OnChange: func(v string) {
					editModel = v
					aAct.SetEditDefaultModel(v)
				},
			}).Grow(1)
			kit.TextField(c, tok, editExtra, kit.TextFieldOpts{
				Label:       act.Translate("Extra CLI arguments (optional)"),
				Placeholder: "--verbose",
				Height:      36,
				OnChange: func(v string) {
					editExtra = v
					aAct.SetEditExtraArgs(v)
				},
			}).Grow(1)
		})
		ui.Row(c).WidthPercent(100).Gap(8).Justify(ui.End).Children(func() {
			kit.KeycapButton(c, tok, act.Translate("Cancel"), kit.ButtonOpts{
				Height:       30,
				ReduceMotion: reduceMotion,
			}, aAct.CancelEditAgent)
			kit.PrimaryButton(c, tok, act.Translate("Save"), kit.ButtonOpts{
				Icon:         icons.Check,
				Height:       30,
				ReduceMotion: reduceMotion,
			}, aAct.SaveAgentConfig)
		})
	})
}

func renderAgentCustomForm(
	c *ui.Context,
	tok styles.Tokens,
	ag uibridge.AgentCLISettingsState,
	act uibridge.Actions,
	aAct uibridge.AgentCLISettingsActions,
	reduceMotion bool,
) {
	draftName := ag.DraftName
	draftBinary := ag.DraftBinary
	draftMode := ag.DraftMode
	draftPromptArgs := ag.DraftPromptArgs
	draftPtyArgs := ag.DraftPtyArgs

	kit.Groove(c, tok, 12, 14, 10, styles.RadiusMD, func() {
		ui.Text(c, act.Translate("Add custom Agent CLI")).FontSize(styles.TextSM).FontWeight(600).TextColor(tok.ColorTextPrimary)
		ui.Row(c).WidthPercent(100).Gap(8).AlignItems(ui.End).Children(func() {
			kit.TextField(c, tok, draftName, kit.TextFieldOpts{
				Label:       act.Translate("Display name"),
				Placeholder: "My Custom CLI",
				Height:      36,
				OnChange: func(v string) {
					draftName = v
					aAct.SetDraftName(v)
				},
			}).Grow(1)
			kit.TextField(c, tok, draftBinary, kit.TextFieldOpts{
				Label:       act.Translate("Binary path"),
				Placeholder: "/usr/local/bin/my-agent",
				Icon:        icons.Cpu,
				Height:      36,
				OnChange: func(v string) {
					draftBinary = v
					aAct.SetDraftBinary(v)
				},
			}).Grow(2)
			kit.KeycapButton(c, tok, act.Translate("Browse…"), kit.ButtonOpts{
				Icon:         icons.Folder,
				Height:       36,
				ReduceMotion: reduceMotion,
			}, aAct.PickDraftBinary)
		})

		ui.Row(c).WidthPercent(100).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, act.Translate("Execution mode")).FontSize(styles.TextXS).FontWeight(600).TextColor(tok.ColorTextSecondary)
			kit.SegmentedGroove(c, tok, []kit.SegmentItem{
				{Label: act.Translate("PTY only")},
				{Label: act.Translate("Prompt flag")},
			}, draftMode, false, true, reduceMotion, func(m int) {
				draftMode = m
				aAct.SetDraftMode(m)
			})
		})

		if draftMode == 1 {
			kit.TextField(c, tok, draftPromptArgs, kit.TextFieldOpts{
				Label:       act.Translate("Prompt arguments"),
				Placeholder: "-p {{prompt}} --output-format stream-json",
				Height:      36,
				OnChange: func(v string) {
					draftPromptArgs = v
					aAct.SetDraftPromptArgs(v)
				},
			})
		}

		kit.TextField(c, tok, draftPtyArgs, kit.TextFieldOpts{
			Label:       act.Translate("PTY arguments (optional)"),
			Placeholder: "--interactive",
			Height:      36,
			OnChange: func(v string) {
				draftPtyArgs = v
				aAct.SetDraftPtyArgs(v)
			},
		})

		ui.Row(c).WidthPercent(100).Gap(8).Justify(ui.End).Children(func() {
			kit.KeycapButton(c, tok, act.Translate("Cancel"), kit.ButtonOpts{
				Height:       32,
				ReduceMotion: reduceMotion,
			}, func() {
				aAct.SetAddFormOpen(false)
			})
			kit.PrimaryButton(c, tok, act.Translate("Add CLI"), kit.ButtonOpts{
				Icon:         icons.Plus,
				Height:       32,
				Disabled:     strings.TrimSpace(draftName) == "" || strings.TrimSpace(draftBinary) == "",
				ReduceMotion: reduceMotion,
			}, aAct.AddCustomAgent)
		})
	})
}

func renderAgentAllowedRoots(
	c *ui.Context,
	tok styles.Tokens,
	ag uibridge.AgentCLISettingsState,
	act uibridge.Actions,
	aAct uibridge.AgentCLISettingsActions,
	reduceMotion bool,
) {
	ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, act.Translate("Allowed Workspace Directories")).FontSize(styles.TextSM).FontWeight(600).TextColor(tok.ColorTextPrimary)
			ui.Text(c, fmt.Sprintf("%s (%d)", act.Translate("Remote Agent CLIs may only run inside these folders."), len(ag.AllowedRoots))).
				FontSize(styles.TextXS).TextColor(tok.ColorTextMuted)
		})
		kit.KeycapButton(c, tok, act.Translate("Add directory"), kit.ButtonOpts{
			Icon:         icons.Folder,
			Height:       30,
			ReduceMotion: reduceMotion,
		}, aAct.PickAllowedDir)
	})

	draftRoot := ag.DraftRootPath
	ui.Row(c).WidthPercent(100).Gap(8).AlignItems(ui.Center).Children(func() {
		kit.TextField(c, tok, draftRoot, kit.TextFieldOpts{
			Placeholder: act.Translate("Enter workspace path (e.g. ~/Projects/app)"),
			Icon:        icons.Folder,
			Height:      34,
			OnChange: func(v string) {
				draftRoot = v
				aAct.SetDraftRootPath(v)
			},
			OnSubmit: aAct.AddDraftRootPath,
		}).Grow(1)
		kit.PrimaryButton(c, tok, act.Translate("Add path"), kit.ButtonOpts{
			Icon:         icons.Plus,
			Height:       34,
			Disabled:     strings.TrimSpace(draftRoot) == "",
			ReduceMotion: reduceMotion,
		}, aAct.AddDraftRootPath)
	})

	if len(ag.AllowedRoots) == 0 {
		kit.Banner(c, tok, icons.Alert,
			act.Translate("No workspace directories added yet"),
			act.Translate("Add at least one folder before running remote Agent CLIs. Home and root directories are never exposed automatically."),
			styles.ToneWarning, nil,
		)
	} else {
		ui.Column(c).WidthPercent(100).Gap(6).Children(func() {
			for _, rootPath := range ag.AllowedRoots {
				dir := rootPath
				ui.Box(c).Key("n4-root-" + dir).WidthPercent(100).Children(func() {
					kit.GrooveRow(c, tok, 8, 12, 8, styles.RadiusSM, func() {
						ui.Icon(c, icons.SVG(icons.Folder)).Size(float32(icons.SizeSM), float32(icons.SizeSM)).TextColor(tok.ColorTextSecondary).Shrink(0)
						ui.Text(c, dir).Font(styles.FontMono).FontSize(styles.TextXS).TextColor(tok.ColorTextPrimary).Grow(1).SingleLine().TruncateMiddle()
						kit.KeycapButton(c, tok, act.Translate("Remove"), kit.ButtonOpts{
							Height:       26,
							ReduceMotion: reduceMotion,
						}, func() {
							aAct.RemoveAllowedDir(dir)
						})
					})
				})
			}
		})
	}

	if len(ag.DiscoveredWorkspaces) > 0 {
		renderAgentDiscoveredSettingsWorkspaces(c, tok, ag, act, aAct, reduceMotion)
	}
}

func renderAgentDiscoveredSettingsWorkspaces(
	c *ui.Context,
	tok styles.Tokens,
	ag uibridge.AgentCLISettingsState,
	act uibridge.Actions,
	aAct uibridge.AgentCLISettingsActions,
	reduceMotion bool,
) {
	kit.Divider(c, tok)
	ui.Column(c).WidthPercent(100).Gap(2).Children(func() {
		ui.Text(c, act.Translate("Discovered Agent Workspaces")).FontSize(styles.TextSM).FontWeight(600).TextColor(tok.ColorTextPrimary)
		ui.Text(c, act.Translate("Recent project folders detected from Claude Code, Codex, and Antigravity on this device.")).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted)
	})
	ui.Column(c).WidthPercent(100).Gap(6).Children(func() {
		for _, item := range ag.DiscoveredWorkspaces {
			ws := item
			ui.Box(c).Key("n4-disc-ws-" + ws.Path).WidthPercent(100).Children(func() {
				kit.GrooveRow(c, tok, 8, 12, 8, styles.RadiusSM, func() {
					ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
						ui.Text(c, ws.Path).Font(styles.FontMono).FontSize(styles.TextXS).TextColor(tok.ColorTextPrimary).SingleLine().TruncateMiddle()
						ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
							for _, aid := range ws.AgentIDs {
								kit.StatusPill(c, tok, aid, styles.ToneNeutral, false)
							}
							if ws.SessionCount == 1 {
								ui.Text(c, act.Translate("1 session")).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted)
							} else if ws.SessionCount > 1 {
								ui.Text(c, fmt.Sprintf(act.Translate("%d sessions"), ws.SessionCount)).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted)
							}
						})
					})
					if ws.Allowed {
						kit.StatusPill(c, tok, act.Translate("Allowed"), styles.ToneSuccess, true)
					} else {
						kit.PrimaryButton(c, tok, act.Translate("Add"), kit.ButtonOpts{
							Key:          "n4-disc-add-" + ws.Path,
							Icon:         icons.Plus,
							Height:       26,
							ReduceMotion: reduceMotion,
						}, func() {
							aAct.AddAllowedDirPath(ws.Path)
						})
					}
				})
			})
		}
	})
}
