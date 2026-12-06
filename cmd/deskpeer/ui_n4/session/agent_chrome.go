package session

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/ui/desktop/icons"
	"syngnat.top/deskpeer/internal/ui/desktop/kit"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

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
			ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
				for _, opt := range ag.Agents {
					item := opt
					selected := item.ID == ag.SelectedAgentID
					if selected {
						kit.PrimaryButton(c, tok, item.Name, kit.ButtonOpts{
							Height:       28,
							Radius:       styles.RadiusPill,
							ReduceMotion: reduceMotion,
						}, func() { aAct.SelectAgent(item.ID) })
					} else {
						kit.KeycapButton(c, tok, item.Name, kit.ButtonOpts{
							Height:       28,
							Radius:       styles.RadiusPill,
							Disabled:     !item.Available,
							ReduceMotion: reduceMotion,
						}, func() { aAct.SelectAgent(item.ID) })
					}
				}
			})
		}

		cwdLabel := act.Translate("Select workspace")
		if strings.TrimSpace(ag.CurrentCwd) != "" {
			base := filepath.Base(strings.TrimRight(ag.CurrentCwd, `/\`))
			if base != "" && base != "." && base != string(filepath.Separator) {
				cwdLabel = base
			} else {
				cwdLabel = ag.CurrentCwd
			}
		}
		kit.KeycapButton(c, tok, cwdLabel, kit.ButtonOpts{
			Icon:         icons.Folder,
			TrailingIcon: icons.ChevronDown,
			Height:       30,
			ReduceMotion: reduceMotion,
		}, aAct.ToggleDirPicker)

		ui.Box(c).Grow(1).HeightPercent(100).DragWindow()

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
}

func renderAgentDirPickerModal(c *ui.Context, tok styles.Tokens, ag uibridge.AgentSessionState, act uibridge.SessionActions, reduceMotion bool) {
	aAct := act.Agent
	kit.ModalOverlay(c, tok, act.Translate("Select workspace directory"), true, aAct.ToggleDirPicker, func() {
		kit.HeroCard(c, tok, 20, 22, 12, func() {
			ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Icon(c, icons.SVG(icons.Folder)).Size(18, 18).TextColor(tok.ColorTextPrimary)
				ui.Text(c, act.Translate("Allowed Workspace Directories")).FontSize(styles.TextMD).FontWeight(600).TextColor(tok.ColorTextPrimary).Grow(1)
				kit.IconKeycap(c, tok, icons.Close, act.Translate("Close"), 28, true, false, reduceMotion, aAct.ToggleDirPicker)
			})

			if len(ag.AllowedRoots) == 0 {
				kit.Banner(c, tok, icons.Alert, act.Translate("No allowed directories on host"), act.Translate("Add at least one workspace directory in DeskPeer Settings on the remote host."), styles.ToneWarning, nil)
				return
			}

			ui.Text(c, act.Translate("Allowed roots")).FontSize(styles.TextXS).FontWeight(600).TextColor(tok.ColorTextMuted)
			ui.Column(c).WidthPercent(100).Gap(6).Children(func() {
				for _, root := range ag.AllowedRoots {
					r := root
					selected := ag.CurrentCwd == r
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
				}
			})

			if strings.TrimSpace(ag.BrowseDir) != "" {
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
				ui.Scroll(c).WidthPercent(100).MaxHeight(220).Children(func() {
					ui.Column(c).WidthPercent(100).Gap(5).Children(func() {
						if len(ag.DirEntries) == 0 {
							ui.Text(c, act.Translate("No subdirectories in this folder.")).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted).Padding(8, 4)
						}
						for _, entry := range ag.DirEntries {
							e := entry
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
						}
					})
				})
			}
		}).Width(560).MaxWidthPercent(92)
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

		ui.Scroll(c).WidthPercent(100).Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).WidthPercent(100).Gap(8).Children(func() {
				if len(ag.RecentSessions) == 0 {
					ui.Text(c, act.Translate("No recent Agent CLI conversations on this host yet.")).FontSize(styles.TextSM).TextColor(tok.ColorTextMuted).Padding(12, 4)
					return
				}
				for _, item := range ag.RecentSessions {
					h := item
					active := ag.ConversationID != "" && ag.ConversationID == h.ConversationID
					title := strings.TrimSpace(h.Title)
					if title == "" {
						title = h.ConversationID
					}
					kit.ListRow(c, tok, title, active, func() {
						aAct.SelectHistory(h.ConversationID)
					}, func() {
						ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
							ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Children(func() {
								ui.Text(c, title).FontSize(styles.TextSM).FontWeight(600).TextColor(tok.ColorTextPrimary).Grow(1).SingleLine().TruncateMiddle()
								kit.StatusPill(c, tok, h.AgentID, styles.ToneNeutral, false)
							})
							meta := filepath.Base(h.Cwd)
							if h.UpdatedLabel != "" {
								meta += " · " + h.UpdatedLabel
							}
							ui.Text(c, meta).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted).SingleLine().TruncateMiddle()
						})
					})
				}
			})
		})
	})
}
