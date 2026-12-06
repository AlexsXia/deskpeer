package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/client"
)

func (cs *controllerSession) renderLegacyNonVideoStage(c *ui.Context, p palette) bool {
	if cs == nil {
		return false
	}
	if cs.isAgentMode() {
		cs.renderLegacyAgentStage(c, p)
		return true
	}
	if cs.isHeadlessMode() {
		cs.renderLegacyTerminalStage(c, p)
		return true
	}
	return false
}

func (a *app) renderLegacyDeviceConnectButtons(c *ui.Context, p palette, device client.Device) {
	craftedSegmentedFull(c, p, &a.connectSessionKind, tr("Session kind"), "Remote Desktop", "Agent CLI")
	label := "Connect Desktop"
	if a.connectSessionKind == 1 {
		label = "Connect Agent CLI"
	}
	primaryButton(c, p, label, playSVG, a.busy || a.session != nil || !device.Online, func() {
		a.selected = device.ID
		a.startSession()
	}).WidthPercent(100).Height(36)
}

func (a *app) renderLegacyWorkbenchConnectControls(c *ui.Context, p palette, device client.Device) {
	craftedSegmented(c, p, &a.connectSessionKind, tr("Session kind"), "Remote Desktop", "Agent CLI")
	label := "Connect Desktop"
	if a.connectSessionKind == 1 {
		label = "Connect Agent CLI"
	} else if a.unattendedConnect {
		label = "Connect unattended"
	}
	primaryButton(c, p, label, playSVG, a.busy || a.session != nil || !device.Online, func() {
		a.selected = device.ID
		a.startSession()
	}).Height(34).PaddingX(14)
}

func (a *app) renderLegacyQuickConnectSessionControls(c *ui.Context, p palette, fp string) {
	ui.Column(c).WidthPercent(100).Gap(8).Children(func() {
		ui.Column(c).WidthPercent(100).Gap(5).Children(func() {
			tText(c, "Session kind").FontSize(10.5).FontWeight(700).TextColor(p.Text)
			craftedSegmentedFull(c, p, &a.quickConnectSessionKind, tr("Session kind"), "Remote Desktop", "Agent CLI")
		})
		if a.quickConnectSessionKind == 1 {
			ui.Row(c).WidthPercent(100).Padding(8, 10).Radius(8).Background(p.AccentSoft).Border(1, p.AccentSoftBorder).AlignItems(ui.Center).Gap(7).Children(func() {
				tText(c, "Agent CLI only — no screen sharing or free shell.").FontSize(10.5).TextColor(p.Text).Grow(1)
			})
		} else {
			ui.Column(c).WidthPercent(100).Gap(5).Children(func() {
				tText(c, "Access level").FontSize(10.5).FontWeight(700).TextColor(p.Text)
				craftedSegmentedFull(c, p, &a.quickPermissionMode, tr("Access level"), "Full Control", "View only", "Files Only")
			})
		}
		ui.Row(c).WidthPercent(100).Padding(8, 10).Radius(8).Background(p.SurfaceSubtle).Border(1, p.Border).AlignItems(ui.Center).Gap(8).Children(func() {
			tText(c, "Handshake summary").FontSize(10.5).FontWeight(700).TextColor(p.TextMuted).Shrink(0)
			ui.Text(c, "X25519 · Ed25519").FontSize(10.5).FontWeight(650).TextColor(p.Success).Shrink(0)
			ui.Box(c).Grow(1)
			ui.Text(c, "FP: "+fp).FontSize(9.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
		})
	})

	connectLabel := "Request connection"
	if a.quickConnectSessionKind == 1 {
		connectLabel = "Connect Agent CLI"
	} else if a.quickConnectMode == 1 {
		connectLabel = "Connect without approval"
	}
	if a.busy {
		connectLabel = "Connecting…"
	}
	primaryButton(c, p, connectLabel, arrowRightSVG, a.busy || a.session != nil, a.connectGuestCode).WidthPercent(100).Height(40)
}

func (cs *controllerSession) renderLegacyAgentStage(c *ui.Context, p palette) {
	st := cs.agentSnapshot()
	ui.Column(c).Fill().Padding(12).Gap(10).Background(p.StageBG).Children(func() {
		// Agent controls bar: Agent chips + Workspace picker + Chat/PTY mode + History/New Chat
		ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
			pillBadge(c, p, tr("Remote Agent CLI"), badgeAccent)
			for _, opt := range st.Agents {
				item := opt
				selected := item.ID == st.SelectedAgentID
				sessionToolButton(c, p, item.Name, selected, false, !item.Available, func() {
					cs.selectAgent(item.ID)
				}).Height(26)
			}
			sessionToolButton(c, p, formatAgentCwdShort(st.CurrentCwd), st.DirPickerOpen, false, false, cs.toggleAgentDirPicker).Height(26)
			ui.Box(c).Grow(1)
			modeIdx := st.ViewMode
			if craftedSegmented(c, p, &modeIdx, tr("Agent view mode"), "Chat Stream", "Raw CLI Terminal") {
				cs.switchAgentViewMode(modeIdx)
			}
			if st.ViewMode == 0 {
				sessionToolButton(c, p, tr("History"), st.HistoryOpen, false, false, cs.toggleAgentHistory).Height(26)
				sessionToolButton(c, p, tr("New Chat"), false, false, false, cs.startNewAgentChat).Height(26)
			}
		})

		if st.DirPickerOpen {
			cs.renderLegacyAgentDirPicker(c, p, st)
		}
		if st.HistoryOpen {
			cs.renderLegacyAgentHistory(c, p, st)
		}

		if st.ErrorText != "" {
			ui.Text(c, st.ErrorText).FontSize(11.5).TextColor(p.Danger)
		} else if st.StatusBanner != "" {
			ui.Text(c, st.StatusBanner).FontSize(11.5).TextColor(p.TextMuted)
		}

		if st.ViewMode == 1 {
			cs.renderLegacyAgentPTYBody(c, p, st)
		} else {
			cs.renderLegacyAgentChatBody(c, p, st)
		}
	})
}

func (cs *controllerSession) renderLegacyAgentDirPicker(c *ui.Context, p palette, st uibridge.AgentSessionState) {
	ui.Column(c).WidthPercent(100).Padding(10, 12).Gap(6).Radius(8).Background(p.CardBG).Border(1, p.Border).Shrink(0).Children(func() {
		ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(6).Children(func() {
			tText(c, "Allowed Workspace Directories").FontSize(11.5).FontWeight(700).TextColor(p.Text).Grow(1)
			sessionToolButton(c, p, tr("Close"), false, false, false, cs.toggleAgentDirPicker).Height(22)
		})
		if strings.TrimSpace(st.BrowseDir) != "" {
			ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, st.BrowseDir).Font("monospace").FontSize(10.5).TextColor(p.TextMuted).Grow(1).SingleLine().TruncateMiddle()
				if parent, ok := uibridge.ParentDirWithinRoots(st.BrowseDir, st.AllowedRoots); ok {
					sessionToolButton(c, p, tr("Up"), false, false, false, func() { cs.browseAgentSubdirs(parent) }).Height(22)
				}
				sessionToolButton(c, p, tr("Use this folder"), st.BrowseDir == st.CurrentCwd, false, false, func() { cs.selectAgentCwd(st.BrowseDir) }).Height(22)
			})
		}
		ui.Scroll(c).WidthPercent(100).MaxHeight(190).Children(func() {
			ui.Column(c).WidthPercent(100).Gap(5).Children(func() {
				for _, root := range st.AllowedRoots {
					r := root
					ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, r).Font("monospace").FontSize(11).TextColor(p.Text).Grow(1).SingleLine().TruncateMiddle()
						sessionToolButton(c, p, tr("Browse"), false, false, false, func() { cs.browseAgentSubdirs(r) }).Height(22)
						sessionToolButton(c, p, tr("Select"), r == st.CurrentCwd, false, false, func() { cs.selectAgentCwd(r) }).Height(22)
					})
				}
				if len(st.DirEntries) > 0 {
					ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)
					for _, entry := range st.DirEntries {
						e := entry
						ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Text(c, "  "+e.Name).FontSize(11).TextColor(p.TextMuted).Grow(1).SingleLine().TruncateMiddle()
							if e.HasChildren {
								sessionToolButton(c, p, tr("Open"), false, false, false, func() { cs.browseAgentSubdirs(e.Path) }).Height(20)
							}
							sessionToolButton(c, p, tr("Select"), e.Path == st.CurrentCwd, false, false, func() { cs.selectAgentCwd(e.Path) }).Height(20)
						})
					}
				}
			})
		})
	})
}

func (cs *controllerSession) renderLegacyAgentHistory(c *ui.Context, p palette, st uibridge.AgentSessionState) {
	ui.Column(c).WidthPercent(100).Padding(10, 12).Gap(6).Radius(8).Background(p.CardBG).Border(1, p.Border).Shrink(0).Children(func() {
		ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(6).Children(func() {
			tText(c, "Recent sessions").FontSize(11.5).FontWeight(700).TextColor(p.Text).Grow(1)
			sessionToolButton(c, p, tr("New Chat"), false, false, false, cs.startNewAgentChat).Height(22)
			sessionToolButton(c, p, tr("Close"), false, false, false, cs.toggleAgentHistory).Height(22)
		})
		if len(st.RecentSessions) == 0 {
			tText(c, "No recent Agent CLI conversations on this host yet.").FontSize(11).TextColor(p.TextMuted)
			return
		}
		ui.Scroll(c).WidthPercent(100).MaxHeight(180).Children(func() {
			ui.Column(c).WidthPercent(100).Gap(5).Children(func() {
				for _, item := range st.RecentSessions {
					h := item
					title := strings.TrimSpace(h.Title)
					if title == "" {
						title = h.ConversationID
					}
					ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, title).FontSize(11).TextColor(p.Text).Grow(1).SingleLine().TruncateMiddle()
						pillBadge(c, p, h.AgentID, badgeNeutral)
						sessionToolButton(c, p, tr("Resume"), h.ConversationID == st.ConversationID, false, false, func() {
							cs.selectAgentHistory(h.ConversationID)
						}).Height(22)
					})
				}
			})
		})
	})
}

func (cs *controllerSession) renderLegacyAgentChatBody(c *ui.Context, p palette, st uibridge.AgentSessionState) {
	ui.Scroll(c).WidthPercent(100).Grow(1).MinHeight(0).Padding(10).Radius(8).
		Background(p.CardBG).Border(1, p.Border).Children(func() {
		ui.Column(c).WidthPercent(100).Gap(10).Children(func() {
			if len(st.Messages) == 0 {
				tText(c, "Send a prompt to inspect code, edit files, or run tasks inside the allowed workspace. No screen video or free shell is active.").
					FontSize(12).TextColor(p.TextMuted)
				return
			}
			for _, msg := range st.Messages {
				m := msg
				if m.Role == "user" {
					ui.Row(c).WidthPercent(100).Justify(ui.End).Children(func() {
						ui.Column(c).MaxWidthPercent(78).Padding(8, 12).Radius(10).Background(p.AccentSoft).Border(1, p.AccentSoftBorder).Children(func() {
							ui.Text(c, m.Text).FontSize(12.5).LineHeight(1.45).TextColor(p.Text).Selectable()
						})
					})
					continue
				}
				ui.Column(c).WidthPercent(100).Padding(10, 12).Gap(6).Radius(10).Background(p.SurfaceSubtle).Border(1, p.Border).Children(func() {
					ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, legacyAgentDisplayName(st)).FontSize(11.5).FontWeight(700).TextColor(p.Text)
						if m.Streaming {
							pillBadge(c, p, tr("Streaming…"), badgeAccent)
						}
						ui.Box(c).Grow(1)
						if strings.TrimSpace(m.Text) != "" {
							sessionToolButton(c, p, tr("Copy"), false, false, false, func() { cs.copyAgentText(m.Text) }).Height(22)
						}
					})
					if strings.TrimSpace(m.Thinking) != "" {
						lbl := tr("Thinking")
						if m.ThinkingExpanded {
							lbl += " ▾"
						} else {
							lbl += " ▸"
						}
						sessionToolButton(c, p, lbl, m.ThinkingExpanded, false, false, func() { cs.toggleAgentThinking(m.ID) }).Height(22)
						if m.ThinkingExpanded {
							ui.Text(c, m.Thinking).FontSize(11).LineHeight(1.4).TextColor(p.TextMuted).Selectable()
						}
					}
					for _, tool := range m.Tools {
						tc := tool
						tone := badgeAccent
						if tc.Status == "success" {
							tone = badgeSuccess
						} else if tc.Status == "error" {
							tone = badgeDanger
						}
						ui.Column(c).WidthPercent(100).Padding(6, 8).Gap(4).Radius(6).Background(p.CardBG).Border(1, p.Border).Children(func() {
							ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Children(func() {
								pillBadge(c, p, tc.Status, tone)
								ui.Text(c, tc.Name).Font("monospace").FontSize(11).FontWeight(650).TextColor(p.Text)
								ui.Text(c, tc.Summary).FontSize(11).TextColor(p.TextMuted).Grow(1).SingleLine().TruncateMiddle()
								lbl := tr("Details")
								if tc.Expanded {
									lbl = tr("Hide")
								}
								sessionToolButton(c, p, lbl, tc.Expanded, false, false, func() { cs.toggleAgentToolCard(m.ID, tc.ID) }).Height(20)
							})
							if tc.Expanded {
								if strings.TrimSpace(tc.Output) != "" {
									ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Children(func() {
										ui.Text(c, tr("Tool output")).FontSize(10).FontWeight(600).TextColor(p.TextMuted).Grow(1)
										sessionToolButton(c, p, tr("Copy"), false, false, false, func() { cs.copyAgentText(tc.Output) }).Height(20)
									})
									ui.Text(c, tc.Output).Font("monospace").FontSize(11).LineHeight(1.35).TextColor(p.TextMuted).Selectable()
								} else {
									ui.Text(c, tr("No output")).FontSize(10.5).TextColor(p.TextMuted)
								}
							}
						})
					}
					if strings.TrimSpace(m.Text) != "" {
						cs.renderLegacyAgentMessageBody(c, p, m.Text)
					}
					if m.ErrorText != "" {
						ui.Text(c, m.ErrorText).FontSize(11.5).TextColor(p.Danger)
					}
					if !m.Streaming && (m.DurationMs > 0 || m.InputTokens > 0 || m.OutputTokens > 0) {
						ui.Text(c, fmt.Sprintf("%.1fs · %d/%d tokens", float64(m.DurationMs)/1000.0, m.InputTokens, m.OutputTokens)).
							FontSize(10.5).TextColor(p.TextMuted)
					}
				})
			}
		})
	})

	// Optional mode selector chips + multiline composer
	var activeModes []string
	for _, opt := range st.Agents {
		if opt.ID == st.SelectedAgentID {
			activeModes = opt.Modes
			break
		}
	}
	if len(activeModes) > 0 {
		ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
			tText(c, "Mode").FontSize(11).FontWeight(600).TextColor(p.TextMuted)
			for _, mv := range activeModes {
				modeVal := mv
				sessionToolButton(c, p, modeVal, st.SelectedMode == modeVal, false, false, func() {
					cs.selectAgentMode(modeVal)
				}).Height(22)
			}
		})
	}

	draft := st.Draft
	ui.Row(c).WidthPercent(100).Gap(8).AlignItems(ui.End).Shrink(0).Children(func() {
		ui.Box(c).Grow(1).MinWidth(0).Padding(6, 10).Radius(6).Background(p.CardBG).Border(1, p.Border).Children(func() {
			ta := ui.TextAreaBase(c, &draft).
				Label(tr("Prompt")).
				Placeholder(tr("Ask the remote Agent CLI…")).
				Lines(2, 5).
				WidthPercent(100).
				FocusRing(false).
				FontSize(12.5).
				TextColor(p.Text).
				PlaceholderColor(p.TextMuted)
			if ta.Changed() {
				cs.setAgentDraft(draft)
			}
		})
		if st.Running {
			dangerButton(c, p, "Stop", nil, false, cs.cancelAgentRun).Height(34)
		} else {
			disabled := strings.TrimSpace(st.Draft) == "" || st.SelectedAgentID == "" || st.CurrentCwd == ""
			primaryButton(c, p, "Send", nil, disabled, cs.sendAgentPrompt).Height(34)
		}
	})
}

func (cs *controllerSession) renderLegacyAgentPTYBody(c *ui.Context, p palette, st uibridge.AgentSessionState) {
	supportsStream := true
	for _, opt := range st.Agents {
		if opt.ID == st.SelectedAgentID {
			supportsStream = opt.SupportsStream
			break
		}
	}
	ui.Row(c).WidthPercent(100).Gap(5).AlignItems(ui.Center).Shrink(0).Children(func() {
		for _, item := range []struct{ label, key string }{
			{"Esc", "esc"}, {"Tab", "tab"}, {"Ctrl+C", "ctrl+c"}, {"Ctrl+D", "ctrl+d"},
			{"↑", "up"}, {"↓", "down"}, {"←", "left"}, {"→", "right"},
		} {
			k := item.key
			sessionToolButton(c, p, item.label, false, false, false, func() { cs.sendAgentPtySpecialKey(k) }).Height(24)
		}
		ui.Box(c).Grow(1)
		sessionToolButton(c, p, tr("Paste"), false, false, false, cs.pasteToAgentPty).Height(24)
		sessionToolButton(c, p, tr("Clear"), false, false, false, cs.clearAgentPtyScreen).Height(24)
		sessionToolButton(c, p, tr("Restart Agent"), false, false, false, cs.restartAgentPTY).Height(24)
		if supportsStream {
			sessionToolButton(c, p, tr("Back to Chat"), true, false, false, func() { cs.switchAgentViewMode(0) }).Height(24)
		}
	})
	if st.PtyError != "" {
		ui.Text(c, st.PtyError).FontSize(11.5).TextColor(p.Danger)
	}
	ui.Scroll(c).WidthPercent(100).Grow(1).MinHeight(0).Padding(10).Radius(8).
		Background(p.CardBG).Border(1, p.Border).Children(func() {
		output := strings.Join(st.PtyLines, "\n")
		if output == "" {
			output = tr("Waiting for Agent CLI terminal…")
		}
		ui.Text(c, output).Font("monospace").FontSize(12.5).LineHeight(1.4).TextColor(p.Text).Selectable()
	})
	draft := st.PtyDraft
	ui.Row(c).WidthPercent(100).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
		ui.Row(c).Grow(1).Height(34).Padding(0, 10).Radius(6).Background(p.CardBG).Border(1, p.Border).AlignItems(ui.Center).Children(func() {
			inp := ui.TextInputBase(c, &draft).
				Placeholder(tr("Send input to Agent CLI…")).
				Grow(1).HeightPercent(100).FocusRing(false).FontSize(12.5).
				TextColor(p.Text).PlaceholderColor(p.TextMuted).AutoFocus()
			if inp.Changed() {
				cs.setAgentPtyDraft(draft)
			}
			if inp.Submitted() {
				cs.submitAgentPtyDraft()
			}
		})
		primaryButton(c, p, "Send", nil, false, cs.submitAgentPtyDraft).Height(34)
	})
}

func (cs *controllerSession) renderLegacyAgentMessageBody(c *ui.Context, p palette, text string) {
	segs := uibridge.SplitMarkdownCodeBlocks(text)
	ui.Column(c).WidthPercent(100).Gap(6).Children(func() {
		for _, seg := range segs {
			s := seg
			if !s.IsCode {
				ui.Text(c, s.Body).FontSize(12.5).LineHeight(1.45).TextColor(p.Text).Selectable()
				continue
			}
			ui.Column(c).WidthPercent(100).Padding(8, 10).Gap(5).Radius(6).Background(p.CardBG).Border(1, p.Border).Children(func() {
				ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Children(func() {
					lang := s.Lang
					if lang == "" {
						lang = "code"
					}
					ui.Text(c, lang).Font("monospace").FontSize(10).FontWeight(650).TextColor(p.TextMuted).Grow(1)
					sessionToolButton(c, p, tr("Copy"), false, false, false, func() { cs.copyAgentText(s.Body) }).Height(20)
				})
				ui.Text(c, s.Body).Font("monospace").FontSize(11.5).LineHeight(1.4).TextColor(p.Text).Selectable()
			})
		}
	})
}

func legacyAgentDisplayName(st uibridge.AgentSessionState) string {
	for _, opt := range st.Agents {
		if opt.ID == st.SelectedAgentID && strings.TrimSpace(opt.Name) != "" {
			return opt.Name
		}
	}
	return nonEmptyString(st.SelectedAgentID, tr("Agent"))
}

func nonEmptyString(v, fallback string) string {
	if strings.TrimSpace(v) != "" {
		return v
	}
	return fallback
}
