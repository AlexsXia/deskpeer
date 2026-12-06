package settings

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/ui/desktop/icons"
	"syngnat.top/deskpeer/internal/ui/desktop/kit"
	"syngnat.top/deskpeer/internal/ui/desktop/motion"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

// RenderAgentCLIPreview draws the full Settings chrome (sidebar + right pane) focused
// directly on the Remote Agent CLI card for headless preview rendering.
func RenderAgentCLIPreview(c *ui.Context, tok styles.Tokens, st uibridge.AppState, rawAct uibridge.Actions, reduceMotion bool) {
	act := rawAct.Safe()
	ui.Row(c).WidthPercent(100).Grow(1).MinHeight(0).Justify(ui.Center).Padding(12, 20, 16, 20).Children(func() {
		ui.Row(c).WidthPercent(100).MaxWidth(1160).HeightPercent(100).Gap(18).Children(func() {
			renderSidebar(c, tok, st, act, reduceMotion)
			ui.Scroll(c).Grow(1).MinWidth(0).HeightPercent(100).Children(func() {
				ui.Column(c).WidthPercent(100).Gap(16).Padding(0, 2, 12, 2).Children(func() {
					renderAgentCLICard(c, tok, st.Settings, act, reduceMotion)
				})
			})
		})
	})
}

func renderAgentCLICard(c *ui.Context, tok styles.Tokens, s uibridge.SettingsState, act uibridge.Actions, reduceMotion bool) {
	ag := s.AgentCLI
	aAct := act.Settings.AgentCLI

	kit.Card(c, tok, 20, 22, 14, func() {
		statusLbl := act.Translate("Disabled")
		statusTone := styles.ToneNeutral
		if ag.Enabled {
			statusLbl = act.Translate("Enabled")
			statusTone = styles.ToneSuccess
		}
		detectLbl := act.Translate("Re-detect")
		if ag.Detecting {
			detectLbl = act.Translate("Detecting…")
		}
		kit.SectionHeader(c, tok,
			act.Translate("Remote Agent CLI"),
			act.Translate("Allow whitelisted AI coding CLIs to run remotely with zero screen streaming and strict workspace boundaries."),
			func() {
				kit.StatusPill(c, tok, statusLbl, statusTone, ag.Enabled)
				kit.KeycapButton(c, tok, detectLbl, kit.ButtonOpts{
					Icon:         icons.Refresh,
					Height:       30,
					Disabled:     ag.Detecting,
					ReduceMotion: reduceMotion,
				}, aAct.Redetect)
			},
		)

		if ag.Error != "" {
			kit.Banner(c, tok, icons.ShieldAlert, act.Translate("Agent CLI settings error"), ag.Error, styles.ToneDanger, nil)
		} else if ag.Status != "" {
			kit.Banner(c, tok, icons.Check, ag.Status, "", styles.ToneSuccess, nil)
		}

		kit.ToggleRow(c, tok,
			act.Translate("Enable Remote Agent CLI"),
			act.Translate("Accept agent-only connections without screen capture, mouse/keyboard injection, or unrestricted shell access."),
			ag.Enabled, false, reduceMotion, aAct.SetEnabled,
		)
		kit.ToggleRow(c, tok,
			act.Translate("Allow external guest access"),
			act.Translate("When off, only trusted devices signed into your account or locally approved requests can run Agent CLIs."),
			ag.AllowExternalGuest, !ag.Enabled, reduceMotion, aAct.SetAllowExternalGuest,
		)

		kit.Divider(c, tok)
		renderAgentCLIList(c, tok, ag, act, aAct, reduceMotion)

		kit.Divider(c, tok)
		renderAgentAllowedRoots(c, tok, ag, act, aAct, reduceMotion)
	})
}

func renderAgentCLIList(
	c *ui.Context,
	tok styles.Tokens,
	ag uibridge.AgentCLISettingsState,
	act uibridge.Actions,
	aAct uibridge.AgentCLISettingsActions,
	reduceMotion bool,
) {
	ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, act.Translate("Whitelisted Agent CLIs")).FontSize(styles.TextSM).FontWeight(600).TextColor(tok.ColorTextPrimary)
			ui.Text(c, act.Translate("Only enabled binaries below can be launched in remote Agent CLI sessions.")).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted)
		})
		addLbl := act.Translate("Add custom CLI")
		addIcon := icons.Plus
		if ag.AddFormOpen {
			addLbl = act.Translate("Cancel")
			addIcon = icons.Close
		}
		kit.KeycapButton(c, tok, addLbl, kit.ButtonOpts{
			Icon:         addIcon,
			Height:       30,
			ReduceMotion: reduceMotion,
		}, func() {
			aAct.SetAddFormOpen(!ag.AddFormOpen)
		})
	})

	if ag.AddFormOpen {
		formWrap := ui.Box(c).WidthPercent(100)
		motion.ApplyCollapseTransition(formWrap, "agent-cli-add-form", reduceMotion).Children(func() {
			renderAgentCustomForm(c, tok, ag, act, aAct, reduceMotion)
		})
	}

	if len(ag.Agents) == 0 {
		kit.Banner(c, tok, icons.Info, act.Translate("No Agent CLIs detected yet"), act.Translate("Install agy, codex, claude, or gemini, or add a custom CLI binary above."), styles.ToneNeutral, nil)
		return
	}

	ui.Column(c).WidthPercent(100).Gap(8).Children(func() {
		for _, entry := range ag.Agents {
			item := entry
			kit.GrooveRow(c, tok, 10, 12, 10, styles.RadiusSM, func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
					ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, item.Name).FontSize(styles.TextSM).FontWeight(600).TextColor(tok.ColorTextPrimary).SingleLine()
						if item.Detected {
							verLbl := act.Translate("Detected")
							if strings.TrimSpace(item.Version) != "" {
								verLbl = strings.TrimSpace(item.Version)
							}
							kit.StatusPill(c, tok, verLbl, styles.ToneSuccess, true)
						} else {
							kit.StatusPill(c, tok, act.Translate("Not found"), styles.ToneNeutral, false)
						}
						if item.Custom {
							kit.StatusPill(c, tok, act.Translate("Custom"), styles.ToneAccent, false)
						}
						if item.Enabled {
							kit.StatusPill(c, tok, act.Translate("Enabled"), styles.ToneSuccess, false)
						}
					})
					pathText := strings.TrimSpace(item.BinaryPath)
					if pathText == "" {
						pathText = act.Translate("Not detected in PATH")
					}
					ui.Text(c, pathText).Font(styles.FontMono).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted).SingleLine().TruncateMiddle()
				})

				if item.Custom {
					kit.IconKeycap(c, tok, icons.Trash, act.Translate("Remove"), 28, false, false, reduceMotion, func() {
						aAct.RemoveCustomAgent(item.ID)
					})
				}
				disableToggle := !item.Detected && !item.Enabled && !item.Custom
				kit.ToggleSwitch(c, tok, item.Name, item.Enabled, disableToggle, reduceMotion, func(on bool) {
					aAct.ToggleAgent(item.ID, on)
				})
			})
		}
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
	kit.Groove(c, tok, 12, 14, 10, styles.RadiusMD, func() {
		ui.Text(c, act.Translate("Add custom Agent CLI")).FontSize(styles.TextSM).FontWeight(600).TextColor(tok.ColorTextPrimary)
		ui.Row(c).WidthPercent(100).Gap(8).Children(func() {
			kit.TextField(c, tok, ag.DraftName, kit.TextFieldOpts{
				Label:       act.Translate("Display name"),
				Placeholder: "My Custom CLI",
				Height:      36,
				OnChange:    aAct.SetDraftName,
			}).Grow(1)
			kit.TextField(c, tok, ag.DraftBinary, kit.TextFieldOpts{
				Label:       act.Translate("Binary path"),
				Placeholder: "/usr/local/bin/my-agent",
				Icon:        icons.Cpu,
				Height:      36,
				OnChange:    aAct.SetDraftBinary,
			}).Grow(2)
		})

		ui.Row(c).WidthPercent(100).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, act.Translate("Execution mode")).FontSize(styles.TextXS).FontWeight(600).TextColor(tok.ColorTextSecondary)
			kit.SegmentedGroove(c, tok, []kit.SegmentItem{
				{Label: act.Translate("PTY only")},
				{Label: act.Translate("Prompt flag")},
			}, ag.DraftMode, false, true, reduceMotion, aAct.SetDraftMode)
		})

		if ag.DraftMode == 1 {
			kit.TextField(c, tok, ag.DraftPromptArgs, kit.TextFieldOpts{
				Label:       act.Translate("Prompt arguments"),
				Placeholder: "-p {{prompt}} --output-format stream-json",
				Height:      36,
				OnChange:    aAct.SetDraftPromptArgs,
			})
		}

		kit.TextField(c, tok, ag.DraftPtyArgs, kit.TextFieldOpts{
			Label:       act.Translate("PTY arguments (optional)"),
			Placeholder: "--interactive",
			Height:      36,
			OnChange:    aAct.SetDraftPtyArgs,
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
				Disabled:     strings.TrimSpace(ag.DraftName) == "" || strings.TrimSpace(ag.DraftBinary) == "",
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

	if len(ag.AllowedRoots) == 0 {
		kit.Banner(c, tok, icons.Alert,
			act.Translate("No workspace directories added yet"),
			act.Translate("Add at least one folder before running remote Agent CLIs. Home and root directories are never exposed automatically."),
			styles.ToneWarning, nil,
		)
		return
	}

	ui.Column(c).WidthPercent(100).Gap(6).Children(func() {
		for _, rootPath := range ag.AllowedRoots {
			dir := rootPath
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
		}
	})
}
