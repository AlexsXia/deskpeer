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

func renderAgentChatStage(c *ui.Context, tok styles.Tokens, st uibridge.SessionState, act uibridge.SessionActions, reduceMotion bool) {
	ag := st.Agent
	aAct := act.Agent
	opt, hasOpt := activeAgentOption(ag)

	ui.Column(c).Fill().Background(tok.ColorCanvasBG).Padding(12, 16, 14, 16).Gap(10).Children(func() {
		// Session context strip: active agent + workspace + History / New Chat
		kit.GrooveRow(c, tok, 8, 12, 8, styles.RadiusMD, func() {
			agentTitle := ag.SelectedAgentID
			if hasOpt {
				agentTitle = opt.Name
				if opt.Version != "" {
					agentTitle += " · " + opt.Version
				}
			}
			if agentTitle == "" {
				agentTitle = act.Translate("Agent CLI")
			}
			agentTone := styles.ToneAccent
			if hasOpt && !opt.Selectable() {
				agentTone = styles.ToneNeutral
			}
			kit.StatusPill(c, tok, agentTitle, agentTone, ag.Running)
			cwd := strings.TrimSpace(ag.CurrentCwd)
			if cwd == "" {
				cwd = act.Translate("No workspace selected")
			}
			ui.Text(c, cwd).Font(styles.FontMono).FontSize(styles.TextXS).TextColor(tok.ColorTextSecondary).Grow(1).SingleLine().TruncateMiddle()
			histLbl := act.Translate("History")
			if len(ag.RecentSessions) > 0 {
				histLbl = fmt.Sprintf("%s (%d)", histLbl, len(ag.RecentSessions))
			}
			kit.KeycapButton(c, tok, histLbl, kit.ButtonOpts{
				Icon:         icons.Clock,
				Height:       28,
				ReduceMotion: reduceMotion,
			}, aAct.ToggleHistory)
			kit.KeycapButton(c, tok, act.Translate("New Chat"), kit.ButtonOpts{
				Icon:         icons.Plus,
				Height:       28,
				ReduceMotion: reduceMotion,
			}, aAct.NewChat)
		})

		renderAgentCockpitStrip(c, tok, ag, act, reduceMotion)

		if ag.CatalogLoaded && !hasSelectableAgent(ag.Agents) {
			kit.Banner(c, tok, icons.Alert,
				act.Translate("No enabled Agent CLIs available"),
				formatUnavailableAgentsSummary(ag.Agents, act.Translate),
				styles.ToneWarning,
				func() {
					kit.KeycapButton(c, tok, act.Translate("Refresh"), kit.ButtonOpts{
						Icon:         icons.Refresh,
						Height:       28,
						ReduceMotion: reduceMotion,
					}, aAct.RefreshCatalog)
				},
			)
		}

		if ag.CatalogLoaded && len(ag.AllowedRoots) == 0 {
			emptyDesc := act.Translate("Add at least one workspace directory in DeskPeer Settings on the remote host.")
			emptyBtn := act.Translate("Select workspace")
			if ag.CanManageRoots {
				emptyDesc = act.Translate("Authorize a discovered workspace or add one in DeskPeer Settings on the remote host.")
				emptyBtn = act.Translate("Authorize workspace")
			}
			kit.Banner(c, tok, icons.Alert,
				act.Translate("No allowed directories on host"),
				emptyDesc,
				styles.ToneWarning,
				func() {
					kit.KeycapButton(c, tok, emptyBtn, kit.ButtonOpts{
						Icon:         icons.Folder,
						Height:       28,
						ReduceMotion: reduceMotion,
					}, aAct.ToggleDirPicker)
				},
			)
		}

		if ag.ErrorText != "" {
			kit.Banner(c, tok, icons.ShieldAlert, act.Translate("Agent CLI error"), ag.ErrorText, styles.ToneDanger, func() {
				kit.IconKeycap(c, tok, icons.Close, act.Translate("Close"), 24, true, false, reduceMotion, aAct.DismissError)
			})
		} else if ag.StatusBanner != "" {
			kit.Banner(c, tok, icons.Info, act.Translate("Status"), ag.StatusBanner, styles.ToneNeutral, nil)
		}

		// Scrollable chat timeline with bottom-pinned auto-scroll
		uibridge.ApplyAutoScroll(ag.ChatScroll, ag.ChatScrollFollow, ag.ChatForceToBottom)
		chatScroll := ui.Scroll(c).WidthPercent(100).Grow(1).MinHeight(0)
		if ag.ChatScroll != nil {
			chatScroll.TrackScroll(ag.ChatScroll)
		}
		chatScroll.Children(func() {
			ui.Column(c).WidthPercent(100).Padding(4, 4, 10, 4).Gap(12).Children(func() {
				if len(ag.Messages) == 0 {
					renderAgentChatEmpty(c, tok, ag, opt, hasOpt, act)
					return
				}
				for _, m := range ag.Messages {
					renderAgentMessage(c, tok, m, act, reduceMotion)
				}
			})
		})

		renderAgentComposer(c, tok, ag, opt, hasOpt, act, reduceMotion)
	})
}

func renderAgentChatEmpty(c *ui.Context, tok styles.Tokens, ag uibridge.AgentSessionState, opt uibridge.AgentOption, hasOpt bool, act uibridge.SessionActions) {
	ui.Column(c).WidthPercent(100).Padding(24, 16).AlignItems(ui.Center).Children(func() {
		kit.Card(c, tok, 22, 24, 10, func() {
			title := act.Translate("Remote Agent CLI")
			if hasOpt && opt.Selectable() && ag.CurrentCwd != "" {
				if opt.Name != "" {
					title = fmt.Sprintf("%s · %s", opt.Name, act.Translate("Ready"))
				} else {
					title = act.Translate("Remote Agent CLI ready")
				}
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icons.SVG(icons.Cpu)).Size(18, 18).TextColor(tok.ColorTextPrimary)
				ui.Text(c, title).FontSize(styles.TextMD).FontWeight(600).TextColor(tok.ColorTextPrimary)
			})
			ui.Text(c, act.Translate("Send a prompt to inspect code, edit files, or run tasks inside the allowed workspace. No screen video or free shell is active.")).
				FontSize(styles.TextSM).LineHeight(1.45).TextColor(tok.ColorTextSecondary)
			if ag.CurrentCwd != "" {
				kit.GrooveRow(c, tok, 8, 10, 8, styles.RadiusSM, func() {
					ui.Icon(c, icons.SVG(icons.Folder)).Size(14, 14).TextColor(tok.ColorTextMuted)
					ui.Text(c, ag.CurrentCwd).Font(styles.FontMono).FontSize(styles.TextXS).TextColor(tok.ColorTextPrimary).SingleLine().TruncateMiddle()
				})
			}
		}).MaxWidth(560)
	})
}

func renderAgentMessage(
	c *ui.Context,
	tok styles.Tokens,
	msg uibridge.AgentChatMessageState,
	act uibridge.SessionActions,
	reduceMotion bool,
) {
	aAct := act.Agent
	if msg.Role == "user" {
		ui.Row(c).Key("msg-"+msg.ID).WidthPercent(100).Justify(ui.End).Children(func() {
			bubble := ui.Column(c).MaxWidthPercent(76).Padding(11, 14).Gap(6).Radius(styles.RadiusLG)
			styles.ApplySurface(bubble, tok, styles.SurfacePrimary, false, false).Children(func() {
				renderAgentUserAttachments(c, tok, msg.Attachments)
				if strings.TrimSpace(msg.Text) != "" {
					ui.Text(c, msg.Text).FontSize(styles.TextBase).LineHeight(1.45).TextColor(tok.ColorTextOnPrimary).Selectable()
				}
			})
		})
		return
	}

	ui.Row(c).Key("msg-"+msg.ID).WidthPercent(100).Justify(ui.Start).Children(func() {
		kit.Card(c, tok, 14, 16, 10, func() {
			ui.Row(c).WidthPercent(100).Gap(8).AlignItems(ui.Center).Children(func() {
				agentName := strings.TrimSpace(msg.AgentName)
				if agentName == "" {
					agentName = strings.TrimSpace(msg.AgentID)
				}
				if agentName == "" {
					agentName = act.Translate("Agent")
				}
				ui.Icon(c, icons.SVG(icons.Cpu)).Size(14, 14).TextColor(tok.ColorTextSecondary)
				ui.Text(c, agentName).FontSize(styles.TextSM).FontWeight(600).TextColor(tok.ColorTextPrimary)
				if msg.Streaming {
					kit.StatusPill(c, tok, act.Translate("Streaming…"), styles.ToneAccent, true)
				} else if msg.ErrorText != "" {
					kit.StatusPill(c, tok, act.Translate("Failed"), styles.ToneDanger, true)
				}
				ui.Box(c).Grow(1)
				if strings.TrimSpace(msg.Text) != "" {
					kit.KeycapButton(c, tok, act.Translate("Copy"), kit.ButtonOpts{
						Icon:         icons.Copy,
						Height:       24,
						ReduceMotion: reduceMotion,
					}, func() { aAct.CopyText(msg.Text) })
				}
			})

			if strings.TrimSpace(msg.Thinking) != "" {
				renderThinkingBlock(c, tok, msg, act, reduceMotion)
			}

			if len(msg.Blocks) > 0 {
				if len(msg.Tools) > 0 {
					renderAgentGroupedTools(c, tok, msg, act, reduceMotion)
				}
				for _, blk := range msg.Blocks {
					if blk.Kind != "tool" && strings.TrimSpace(blk.Text) != "" {
						renderAgentTextSegments(c, tok, blk.Text, act, reduceMotion)
					}
				}
			} else {
				if len(msg.Tools) > 0 {
					renderAgentGroupedTools(c, tok, msg, act, reduceMotion)
				}
				if strings.TrimSpace(msg.Text) != "" {
					renderAgentTextSegments(c, tok, msg.Text, act, reduceMotion)
				}
			}

			renderAgentFileRefsStrip(c, tok, msg.ID, msg.Text, act, reduceMotion)
			renderAgentApprovalCard(c, tok, msg.Approval, act, reduceMotion)
			renderAgentArtifactCards(c, tok, msg.Artifacts, act, reduceMotion)
			renderAgentCheckpointRow(c, tok, msg, act, reduceMotion)
			renderAgentEscalateHint(c, tok, msg.EscalateHint, act, reduceMotion)

			if strings.TrimSpace(msg.StatusText) != "" {
				ui.Text(c, msg.StatusText).FontSize(styles.TextSM).TextColor(tok.ColorTextMuted)
			} else if strings.TrimSpace(msg.Text) == "" && msg.Streaming && len(msg.Tools) == 0 && msg.Thinking == "" {
				ui.Text(c, act.Translate("Waiting for agent output…")).FontSize(styles.TextSM).TextColor(tok.ColorTextMuted)
			}

			if msg.ErrorText != "" {
				renderAgentAssistantErrorBanner(c, tok, msg, act, reduceMotion)
			}

			if meta := formatAgentTurnFooter(msg, act); meta != "" {
				ui.Text(c, meta).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted)
			}
		}).MaxWidthPercent(90)
	})
}

func renderAgentComposer(
	c *ui.Context,
	tok styles.Tokens,
	ag uibridge.AgentSessionState,
	opt uibridge.AgentOption,
	hasOpt bool,
	act uibridge.SessionActions,
	reduceMotion bool,
) {
	aAct := act.Agent
	agentReadyToSend := (!hasOpt || opt.Selectable()) && ag.SelectedAgentID != "" && ag.CurrentCwd != ""
	kit.Card(c, tok, 12, 14, 10, func() {
		ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Children(func() {
			if hasOpt && len(opt.Modes) > 0 {
				ui.Text(c, act.Translate("Agent mode")).FontSize(styles.TextXS).FontWeight(600).TextColor(tok.ColorTextMuted)
				for _, m := range opt.Modes {
					modeVal := m
					modeLabel := uibridge.FormatAgentModeLabel(modeVal, act.Translate)
					active := ag.SelectedMode == modeVal
					btnKey := "agent-mode-" + modeVal
					if active {
						kit.PrimaryButton(c, tok, modeLabel, kit.ButtonOpts{Key: btnKey, Height: 24, Radius: styles.RadiusPill, ReduceMotion: reduceMotion}, func() {
							aAct.SelectMode(modeVal)
						})
					} else {
						kit.KeycapButton(c, tok, modeLabel, kit.ButtonOpts{Key: btnKey, Height: 24, Radius: styles.RadiusPill, ReduceMotion: reduceMotion}, func() {
							aAct.SelectMode(modeVal)
						})
					}
				}
			}
			ui.Box(c).Grow(1)
			renderAgentComposerCockpitTools(c, tok, ag, agentReadyToSend, act, reduceMotion)
			kit.KeycapButton(c, tok, act.Translate("Attach"), kit.ButtonOpts{
				Icon:         icons.FileUpload,
				Height:       24,
				Radius:       styles.RadiusPill,
				Disabled:     !agentReadyToSend || ag.Running,
				ReduceMotion: reduceMotion,
			}, aAct.PickAttachments)
			kit.KeycapButton(c, tok, act.Translate("Paste image"), kit.ButtonOpts{
				Icon:         icons.Clipboard,
				Height:       24,
				Radius:       styles.RadiusPill,
				Disabled:     !agentReadyToSend || ag.Running,
				ReduceMotion: reduceMotion,
			}, aAct.PasteClipboardImage)
		})

		renderAgentSnapshotBanner(c, tok, ag.Cockpit.LatestSnapshot, act, reduceMotion)
		renderAgentSlashMenu(c, tok, ag.Cockpit, act, reduceMotion)
		renderAgentAtMenu(c, tok, ag.Cockpit, act, reduceMotion)
		renderAgentPendingAttachmentsStrip(c, tok, ag.PendingAttachments, act, reduceMotion)

		hasReadyAtt, hasUploadingAtt := hasReadyOrUploadingAttachments(ag.PendingAttachments)
		draft := ag.Draft
		ui.Row(c).WidthPercent(100).Gap(10).AlignItems(ui.End).Children(func() {
			box := ui.Box(c).Grow(1).MinWidth(0).Padding(8, 12).Radius(styles.RadiusMD)
			styles.ApplySurface(box, tok, styles.SurfaceGroove, false, box.FocusWithin()).Children(func() {
				ta := ui.TextAreaBase(c, &draft).
					Label(act.Translate("Prompt")).
					Placeholder(act.Translate("Ask the remote Agent CLI…")).
					Lines(2, 5).
					WidthPercent(100).
					FocusRing(false).
					FontSize(styles.TextBase).
					TextColor(tok.ColorTextPrimary).
					PlaceholderColor(tok.ColorTextMuted).
					OnTextKey(func(k ui.TextKey) bool {
						if k.Key != ui.KeyEnter {
							return false
						}
						if k.Mods != 0 && k.Mods != ui.Ctrl && k.Mods != ui.Super {
							return false
						}
						if ag.Running || !agentReadyToSend || hasUploadingAtt || (strings.TrimSpace(k.Text()) == "" && !hasReadyAtt) {
							return true
						}
						if aAct.SubmitDraft(k.Text()) {
							k.SetText("")
						}
						return true
					})
				if ta.Changed() {
					aAct.ChangeDraft(draft)
				}
			})

			if ag.Running {
				kit.DangerButton(c, tok, act.Translate("Stop"), true, kit.ButtonOpts{
					Height:       38,
					ReduceMotion: reduceMotion,
				}, aAct.CancelRun)
			} else {
				canSend := (strings.TrimSpace(draft) != "" || hasReadyAtt) && !hasUploadingAtt && agentReadyToSend
				kit.PrimaryButton(c, tok, act.Translate("Send"), kit.ButtonOpts{
					Icon:         icons.ArrowRight,
					Height:       38,
					Disabled:     !canSend,
					ReduceMotion: reduceMotion,
				}, aAct.SendPrompt)
			}
		})
	}).Shrink(0)
}
