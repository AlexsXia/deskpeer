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

func renderAgentOverlays(c *ui.Context, tok styles.Tokens, st uibridge.SessionState, act uibridge.SessionActions, reduceMotion bool) {
	if !st.Agent.Active {
		return
	}
	if st.Agent.DirPickerOpen {
		renderAgentDirPickerModal(c, tok, st.Agent, act, reduceMotion)
	}
	if st.Agent.HistoryOpen {
		renderAgentHistoryDrawer(c, tok, st.Agent, act, reduceMotion)
	}
	if st.Agent.Cockpit.Diff.Open {
		renderAgentDiffDrawer(c, tok, st.Agent, act, reduceMotion)
	}
	if st.Agent.Cockpit.TasksOpen {
		renderAgentTasksDrawer(c, tok, st.Agent, act, reduceMotion)
	}
	if st.Agent.Cockpit.FilePreview.Open {
		renderAgentFilePreviewModal(c, tok, st.Agent.Cockpit.FilePreview, act, reduceMotion)
	}
	if st.Agent.Cockpit.PreviewArtifact != nil {
		renderAgentArtifactPreviewModal(c, tok, st.Agent.Cockpit.PreviewArtifact, act, reduceMotion)
	}
	if st.Agent.Cockpit.HandoffOpen {
		renderAgentHandoffModal(c, tok, st.Agent, act, reduceMotion)
	}
	if st.Agent.Cockpit.Review.Open {
		renderAgentCrossReviewModal(c, tok, st.Agent, act, reduceMotion)
	}
}

func renderAgentDirPickerModal(c *ui.Context, tok styles.Tokens, ag uibridge.AgentSessionState, act uibridge.SessionActions, reduceMotion bool) {
	aAct := act.Agent
	kit.ModalOverlay(c, tok, act.Translate("Select workspace directory"), true, aAct.ToggleDirPicker, func() {
		kit.HeroCard(c, tok, 20, 22, 12, func() {
			ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Icon(c, icons.SVG(icons.Folder)).Size(18, 18).TextColor(tok.ColorTextPrimary)
				ui.Text(c, act.Translate("Allowed Workspace Directories")).FontSize(styles.TextMD).FontWeight(600).TextColor(tok.ColorTextPrimary).Grow(1)
				kit.IconKeycap(c, tok, icons.Refresh, act.Translate("Refresh catalog"), 28, true, false, reduceMotion, aAct.RefreshCatalog)
				kit.IconKeycap(c, tok, icons.Close, act.Translate("Close"), 28, true, false, reduceMotion, aAct.ToggleDirPicker)
			})

			if ag.ErrorText != "" {
				kit.Banner(c, tok, icons.ShieldAlert, act.Translate("Agent CLI error"), ag.ErrorText, styles.ToneDanger, nil)
			} else if ag.StatusBanner != "" {
				kit.Banner(c, tok, icons.Info, act.Translate("Status"), ag.StatusBanner, styles.ToneNeutral, nil)
			}

			ui.Scroll(c).WidthPercent(100).MaxHeight(480).Children(func() {
				ui.Column(c).WidthPercent(100).Gap(10).Children(func() {
					if len(ag.AllowedRoots) == 0 {
						desc := act.Translate("Add at least one workspace directory in DeskPeer Settings on the remote host.")
						if ag.CanManageRoots {
							desc = act.Translate("Authorize a discovered workspace or add one in DeskPeer Settings on the remote host.")
						}
						kit.Banner(c, tok, icons.Alert, act.Translate("No allowed directories on host"), desc, styles.ToneWarning, nil)
					} else {
						renderAgentAllowedRootsSection(c, tok, ag, act, reduceMotion)
					}
					if len(ag.DiscoveredWorkspaces) > 0 {
						renderAgentDiscoveredWorkspaces(c, tok, ag, act, reduceMotion)
					}
					if ag.CanManageRoots {
						renderAgentRemoteRootForm(c, tok, ag, act, reduceMotion)
					}
				})
			})
		}).Width(600).MaxWidthPercent(92)
	})
}

func renderAgentAllowedRootsSection(c *ui.Context, tok styles.Tokens, ag uibridge.AgentSessionState, act uibridge.SessionActions, reduceMotion bool) {
	aAct := act.Agent
	ui.Text(c, act.Translate("Allowed roots")).FontSize(styles.TextXS).FontWeight(600).TextColor(tok.ColorTextMuted)
	ui.Column(c).WidthPercent(100).Gap(6).Children(func() {
		for _, root := range ag.AllowedRoots {
			r := root
			selected := ag.CurrentCwd == r
			ui.Box(c).Key("allowed-root-" + r).WidthPercent(100).Children(func() {
				kit.GrooveRow(c, tok, 8, 10, 8, styles.RadiusSM, func() {
					ui.Icon(c, icons.SVG(icons.Folder)).Size(14, 14).TextColor(tok.ColorTextSecondary).Shrink(0)
					ui.Text(c, r).Font(styles.FontMono).FontSize(styles.TextXS).TextColor(tok.ColorTextPrimary).Grow(1).SingleLine().TruncateMiddle()
					kit.KeycapButton(c, tok, act.Translate("Browse"), kit.ButtonOpts{Height: 26, ReduceMotion: reduceMotion}, func() {
						aAct.BrowseSubdir(r)
					})
					if selected {
						kit.StatusPill(c, tok, act.Translate("Current"), styles.ToneSuccess, true)
					} else {
						kit.PrimaryButton(c, tok, act.Translate("Select"), kit.ButtonOpts{Height: 26, ReduceMotion: reduceMotion}, func() {
							aAct.SelectCwd(r)
						})
					}
				})
			})
		}
	})

	if strings.TrimSpace(ag.BrowseDir) == "" {
		return
	}
	kit.Divider(c, tok)
	ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, ag.BrowseDir).Font(styles.FontMono).FontSize(styles.TextXS).TextColor(tok.ColorTextSecondary).Grow(1).SingleLine().TruncateMiddle()
		if parent, ok := uibridge.ParentDirWithinRoots(ag.BrowseDir, ag.AllowedRoots); ok {
			kit.KeycapButton(c, tok, act.Translate("Up"), kit.ButtonOpts{Height: 26, ReduceMotion: reduceMotion}, func() {
				aAct.BrowseSubdir(parent)
			})
		}
		kit.PrimaryButton(c, tok, act.Translate("Use this folder"), kit.ButtonOpts{Height: 26, ReduceMotion: reduceMotion}, func() {
			aAct.SelectCwd(ag.BrowseDir)
		})
	})
	ui.Scroll(c).WidthPercent(100).MaxHeight(180).Children(func() {
		ui.Column(c).WidthPercent(100).Gap(5).Children(func() {
			if len(ag.DirEntries) == 0 {
				ui.Text(c, act.Translate("No subdirectories in this folder.")).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted).Padding(8, 4)
			}
			for _, entry := range ag.DirEntries {
				e := entry
				ui.Box(c).Key("dir-entry-" + e.Path).WidthPercent(100).Children(func() {
					kit.GrooveRow(c, tok, 7, 10, 8, styles.RadiusSM, func() {
						ui.Icon(c, icons.SVG(icons.Folder)).Size(14, 14).TextColor(tok.ColorTextSecondary).Shrink(0)
						ui.Text(c, e.Name).FontSize(styles.TextSM).TextColor(tok.ColorTextPrimary).Grow(1).SingleLine().TruncateMiddle()
						if e.HasChildren {
							kit.KeycapButton(c, tok, act.Translate("Open"), kit.ButtonOpts{Height: 24, ReduceMotion: reduceMotion}, func() {
								aAct.BrowseSubdir(e.Path)
							})
						}
						kit.KeycapButton(c, tok, act.Translate("Select"), kit.ButtonOpts{Height: 24, ReduceMotion: reduceMotion}, func() {
							aAct.SelectCwd(e.Path)
						})
					})
				})
			}
		})
	})
}

func renderAgentDiscoveredWorkspaces(c *ui.Context, tok styles.Tokens, ag uibridge.AgentSessionState, act uibridge.SessionActions, reduceMotion bool) {
	aAct := act.Agent
	kit.Divider(c, tok)
	ui.Column(c).WidthPercent(100).Gap(2).Children(func() {
		ui.Text(c, act.Translate("Discovered Agent Workspaces")).FontSize(styles.TextXS).FontWeight(600).TextColor(tok.ColorTextPrimary)
		ui.Text(c, act.Translate("Detected from Claude Code, Codex, and Antigravity metadata on the host.")).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted)
	})
	ui.Column(c).WidthPercent(100).Gap(6).Children(func() {
		for _, item := range ag.DiscoveredWorkspaces {
			ws := item
			ui.Box(c).Key("disc-ws-" + ws.Path).WidthPercent(100).Children(func() {
				kit.GrooveRow(c, tok, 8, 10, 8, styles.RadiusSM, func() {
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
						if ag.CurrentCwd == ws.Path {
							kit.StatusPill(c, tok, act.Translate("Current"), styles.ToneSuccess, true)
						} else {
							kit.KeycapButton(c, tok, act.Translate("Select"), kit.ButtonOpts{
								Key:          "disc-sel-" + ws.Path,
								Height:       26,
								ReduceMotion: reduceMotion,
							}, func() { aAct.SelectCwd(ws.Path) })
						}
					} else if ag.CanManageRoots {
						kit.PrimaryButton(c, tok, act.Translate("Authorize & Use"), kit.ButtonOpts{
							Key:          "disc-auth-" + ws.Path,
							Height:       26,
							ReduceMotion: reduceMotion,
						}, func() { aAct.AuthorizeRoot(ws.Path) })
					} else {
						kit.StatusPill(c, tok, act.Translate("Not allowed"), styles.ToneNeutral, false)
					}
				})
			})
		}
	})
}

func renderAgentRemoteRootForm(c *ui.Context, tok styles.Tokens, ag uibridge.AgentSessionState, act uibridge.SessionActions, reduceMotion bool) {
	aAct := act.Agent
	kit.Divider(c, tok)
	ui.Text(c, act.Translate("Authorize a directory on the remote host")).FontSize(styles.TextXS).FontWeight(600).TextColor(tok.ColorTextPrimary)
	remoteDraft := ag.RemoteRootDraft
	ui.Row(c).WidthPercent(100).Gap(8).AlignItems(ui.Center).Children(func() {
		kit.TextField(c, tok, remoteDraft, kit.TextFieldOpts{
			Placeholder: act.Translate("Enter workspace path (e.g. ~/Projects/app)"),
			Icon:        icons.Folder,
			Height:      32,
			OnChange: func(v string) {
				remoteDraft = v
				aAct.ChangeRemoteRoot(v)
			},
			OnSubmit: func() {
				if strings.TrimSpace(remoteDraft) != "" {
					aAct.AuthorizeRoot(remoteDraft)
				}
			},
		}).Grow(1)
		kit.PrimaryButton(c, tok, act.Translate("Authorize & Use"), kit.ButtonOpts{
			Key:          "remote-root-auth",
			Height:       32,
			Disabled:     strings.TrimSpace(remoteDraft) == "",
			ReduceMotion: reduceMotion,
		}, func() {
			aAct.AuthorizeRoot(remoteDraft)
		})
	})
}

func renderAgentHistoryDrawer(c *ui.Context, tok styles.Tokens, ag uibridge.AgentSessionState, act uibridge.SessionActions, reduceMotion bool) {
	aAct := act.Agent
	kit.SideDrawerOverlay(c, tok, act.Translate("Recent sessions"), 380, aAct.ToggleHistory, func() {
		ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, act.Translate("Recent sessions")).FontSize(styles.TextMD).FontWeight(600).TextColor(tok.ColorTextPrimary).Grow(1)
			kit.PrimaryButton(c, tok, act.Translate("New Chat"), kit.ButtonOpts{
				Icon:         icons.Plus,
				Height:       28,
				ReduceMotion: reduceMotion,
			}, aAct.NewChat)
			kit.IconKeycap(c, tok, icons.Close, act.Translate("Close"), 28, true, false, reduceMotion, aAct.ToggleHistory)
		})

		if ag.ErrorText != "" {
			kit.Banner(c, tok, icons.ShieldAlert, act.Translate("Agent CLI error"), ag.ErrorText, styles.ToneDanger, nil)
		}

		ui.Scroll(c).WidthPercent(100).Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).WidthPercent(100).Gap(8).Children(func() {
				if len(ag.RecentSessions) == 0 {
					ui.Text(c, act.Translate("No recent Agent CLI conversations on this host yet.")).FontSize(styles.TextSM).TextColor(tok.ColorTextMuted).Padding(12, 4)
					return
				}
				for _, item := range ag.RecentSessions {
					h := item
					active := ag.ConversationID != "" && ag.ConversationID == h.ConversationID &&
						(h.AgentID == "" || ag.SelectedAgentID == "" || ag.SelectedAgentID == h.AgentID)
					title := strings.TrimSpace(h.Title)
					if title == "" {
						title = h.ConversationID
					}
					ui.Box(c).Key("hist-"+h.AgentID+"-"+h.ConversationID).WidthPercent(100).Children(func() {
						kit.ListRow(c, tok, title, active, func() {
							aAct.SelectHistory(h.AgentID, h.ConversationID)
						}, func() {
							ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
								ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Children(func() {
									ui.Text(c, title).FontSize(styles.TextSM).FontWeight(600).TextColor(tok.ColorTextPrimary).Grow(1).SingleLine().TruncateMiddle()
									if h.Source == "native" {
										kit.StatusPill(c, tok, act.Translate("Native"), styles.ToneAccent, false)
									}
									kit.StatusPill(c, tok, h.AgentID, styles.ToneNeutral, false)
								})
								meta := uibridge.ShortPathLabel(h.Cwd)
								if h.UpdatedLabel != "" {
									if meta != "" {
										meta += " · " + h.UpdatedLabel
									} else {
										meta = h.UpdatedLabel
									}
								}
								ui.Text(c, meta).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted).SingleLine().TruncateMiddle()
							})
						})
					})
				}
			})
		})
	})
}
