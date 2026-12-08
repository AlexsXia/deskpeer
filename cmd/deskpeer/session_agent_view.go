package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

func (cs *controllerSession) renderLegacyNonVideoStage(c *ui.Context, p palette) bool {
	if cs == nil {
		return false
	}
	if cs.isAgentMode() {
		cs.renderLegacyAgentStage(c, p)
		return true
	}
	if cs.isFileManagerOpen() {
		cs.renderLegacyFileManagerStage(c, p)
		return true
	}
	if cs.isHeadlessMode() || cs.isShellMode() {
		cs.renderLegacyTerminalStage(c, p)
		return true
	}
	return false
}

func (a *app) legacyConnectCTALabel() string {
	switch a.connectSessionKind {
	case 1:
		return "Connect Agent CLI"
	case 2:
		return "Connect Remote Shell"
	case 3:
		return "Connect File Transfer"
	default:
		return "Connect Desktop"
	}
}

func (a *app) legacyConnectCardButtonText() string {
	switch a.connectSessionKind {
	case 1:
		return tr("Agent CLI") + " ↗"
	case 2:
		return tr("Remote Shell") + " ↗"
	case 3:
		return tr("File Transfer") + " ↗"
	default:
		return tr("Connect") + " ↗"
	}
}

func (a *app) renderLegacyWorkbenchChannelsRow(c *ui.Context, p palette) {
	if a.connectSessionKind == 1 {
		tText(c, "Agent CLI only — no screen sharing or free shell.").FontSize(10.5).TextColor(p.TextMuted).Shrink(0)
		return
	}
	if a.connectSessionKind == 2 {
		tText(c, "Remote Shell only — interactive command-line terminal, no screen video.").FontSize(10.5).TextColor(p.TextMuted).Shrink(0)
		return
	}
	if a.connectSessionKind == 3 {
		tText(c, "File Transfer only — dual-pane bidirectional browser, no screen video.").FontSize(10.5).TextColor(p.TextMuted).Shrink(0)
		return
	}
	tText(c, "Pre-connect Channels").FontSize(10.5).FontWeight(600).TextColor(p.TextMuted).Shrink(0)
	ui.Row(c).Gap(12).AlignItems(ui.Center).Shrink(0).Children(func() {
		prevInput := a.preConnectChannels.Input
		prevClip := a.preConnectChannels.Clipboard
		prevFiles := a.preConnectChannels.FileTransfer
		prevAudio := a.preConnectChannels.Audio
		tCheckbox(c, &a.preConnectChannels.Input, "Input")
		tCheckbox(c, &a.preConnectChannels.Clipboard, "Clipboard")
		tCheckbox(c, &a.preConnectChannels.FileTransfer, "Files")
		tCheckbox(c, &a.preConnectChannels.Audio, "Audio")
		if a.preConnectChannels.Input != prevInput || a.preConnectChannels.Audio != prevAudio ||
			a.preConnectChannels.Clipboard != prevClip || a.preConnectChannels.FileTransfer != prevFiles {
			a.localPrefs.DefaultChannels = a.preConnectChannels
			_ = saveLocalPrefs(a.localPrefs)
			if a.preConnectChannels.Clipboard != prevClip || a.preConnectChannels.FileTransfer != prevFiles {
				a.persistSettingsChange(func(next *client.AccountPreferences) {
					next.DefaultAllowClipboard = a.preConnectChannels.Clipboard
					next.DefaultAllowFiles = a.preConnectChannels.FileTransfer
				})
			}
		}
	})
}

func (a *app) renderLegacyDeviceConnectButtons(c *ui.Context, p palette, device client.Device) {
	craftedSegmentedFull(c, p, &a.connectSessionKind, tr("Session kind"), "Remote Desktop", "Agent CLI", "Remote Shell", "File Transfer")
	label := a.legacyConnectCTALabel()
	primaryButton(c, p, label, playSVG, a.busy || !device.Online, func() {
		a.selected = device.ID
		a.connectMode = 0
		a.unattendedConnect = false
		a.pinPopoverOpen = false
		a.unattendedPassword = ""
		a.startSession()
	}).WidthPercent(100).Height(36)
}

func workbenchDockActionWidth() float32 {
	if strings.HasPrefix(strings.ToLower(appLocale()), "zh") {
		return 142
	}
	return 172
}

func (a *app) renderLegacyWorkbenchActionDock(c *ui.Context, p palette, device client.Device) {
	actionW := workbenchDockActionWidth()

	// Row 1: Pre-connect channels / mode note (only show offline warning here;
	// P2P / TURN status already lives in the bottom-right global status bar)
	ui.Row(c).WidthPercent(100).Height(34).Padding(0, 12).Gap(10).AlignItems(ui.Center).Background(p.SurfaceSubtle).Shrink(0).Children(func() {
		a.renderLegacyWorkbenchChannelsRow(c, p)
		ui.Box(c).Grow(1)
		if !device.Online {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
				ui.Box(c).Width(6).Height(6).Radius(3).Background(p.TextMuted).Shrink(0)
				tText(c, "Device offline").FontSize(10.5).FontWeight(600).TextColor(p.TextMuted).SingleLine()
				if isRemoteControllableDevice(device) && strings.TrimSpace(device.MACAddress) != "" {
					secondaryButton(c, p, "Wake", playSVG, false, func() {
						a.wakeSingleDevice(device)
					}).Height(24).PaddingX(8)
				}
			})
		}
	})
	ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)

	// Row 2: 4-way session kind selector + Device details (keeps all 4 modes
	// unclipped at 1060px+ in both Chinese and English, with right-edge button
	// aligned cleanly to the Connect CTA directly below)
	ui.Row(c).WidthPercent(100).Height(44).Padding(0, 12).Gap(8).Justify(ui.SpaceBetween).AlignItems(ui.Center).Background(p.CardBG).Shrink(0).Children(func() {
		craftedSegmented(c, p, &a.connectSessionKind, tr("Session kind"), "Remote Desktop", "Agent CLI", "Remote Shell", "File Transfer")
		secondaryButton(c, p, "Device details", serverSVG, false, func() {
			a.selected = device.ID
			a.selectNav(navFleet)
		}).Width(actionW).Height(34).PaddingX(8)
	})
	ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)

	// Row 3: Transport (P2P / TURN) & primary Connect CTA anchored at right.
	// Same-account workbench devices always connect directly via SessionModeTrusted
	// without needing an unattended PIN.
	ui.Row(c).WidthPercent(100).Height(44).Padding(0, 12).Gap(8).Justify(ui.SpaceBetween).AlignItems(ui.Center).Background(p.CardBG).Shrink(0).Children(func() {
		if craftedSegmented(c, p, &a.transportMode, tr("Transport"), "P2P", "TURN") {
			a.setUserTransportMode(a.transportMode == 1)
		}
		a.renderLegacyWorkbenchConnectControls(c, p, device, actionW)
	})
}

func (a *app) renderLegacyWorkbenchConnectControls(c *ui.Context, p palette, device client.Device, width float32) {
	label := a.legacyConnectCTALabel()
	primaryButton(c, p, label, playSVG, a.busy || !device.Online, func() {
		a.selected = device.ID
		a.connectMode = 0
		a.unattendedConnect = false
		a.pinPopoverOpen = false
		a.unattendedPassword = ""
		a.startSession()
	}).Width(width).Height(34).PaddingX(8)
}

func (a *app) renderLegacyQuickConnectSessionControls(c *ui.Context, p palette, fp string) {
	ui.Column(c).WidthPercent(100).Gap(8).Children(func() {
		ui.Column(c).WidthPercent(100).Gap(5).Children(func() {
			tText(c, "Session kind").FontSize(10.5).FontWeight(700).TextColor(p.Text)
			craftedSegmentedFull(c, p, &a.quickConnectSessionKind, tr("Session kind"), "Remote Desktop", "Agent CLI", "Remote Shell", "File Transfer")
		})
		if a.quickConnectSessionKind == 1 {
			ui.Row(c).WidthPercent(100).Padding(8, 10).Radius(8).Background(p.AccentSoft).Border(1, p.AccentSoftBorder).AlignItems(ui.Center).Gap(7).Children(func() {
				tText(c, "Agent CLI only — no screen sharing or free shell.").FontSize(10.5).TextColor(p.Text).Grow(1)
			})
		} else if a.quickConnectSessionKind == 2 {
			ui.Row(c).WidthPercent(100).Padding(8, 10).Radius(8).Background(p.AccentSoft).Border(1, p.AccentSoftBorder).AlignItems(ui.Center).Gap(7).Children(func() {
				tText(c, "Remote Shell only — interactive command-line terminal, no screen video.").FontSize(10.5).TextColor(p.Text).Grow(1)
			})
		} else if a.quickConnectSessionKind == 3 {
			ui.Row(c).WidthPercent(100).Padding(8, 10).Radius(8).Background(p.AccentSoft).Border(1, p.AccentSoftBorder).AlignItems(ui.Center).Gap(7).Children(func() {
				tText(c, "File Transfer only — dual-pane bidirectional browser, no screen video.").FontSize(10.5).TextColor(p.Text).Grow(1)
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
	} else if a.quickConnectSessionKind == 2 {
		connectLabel = "Connect Remote Shell"
	} else if a.quickConnectSessionKind == 3 {
		connectLabel = "Connect File Transfer"
	} else if a.quickConnectMode == 1 {
		connectLabel = "Connect without approval"
	}
	if a.busy {
		connectLabel = "Connecting…"
	}
	primaryButton(c, p, connectLabel, arrowRightSVG, a.busy, a.connectGuestCode).WidthPercent(100).Height(40)
}

func (cs *controllerSession) renderLegacyAgentStage(c *ui.Context, p palette) {
	st := cs.agentSnapshot()
	ui.Column(c).Fill().Padding(12).Gap(10).Background(p.StageBG).Children(func() {
		// Agent controls bar: Agent chips + Workspace picker + Refresh + Chat/PTY mode + History/New Chat
		ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
			pillBadge(c, p, tr("Remote Agent CLI"), badgeAccent)
			ui.ScrollHorizontal(c).Shrink(1).MinWidth(0).Height(28).Scrollbars(false).Children(func() {
				ui.Row(c).Gap(5).AlignItems(ui.Center).Height(28).Children(func() {
					for _, opt := range st.Agents {
						item := opt
						selected := item.ID == st.SelectedAgentID
						c.Key("legacy-agent-" + item.ID)
						lbl := item.Name
						if !item.Selectable() {
							if item.Disabled {
								lbl = item.Name + " · " + tr("Disabled")
							} else {
								lbl = item.Name + " · " + tr("Unavailable")
							}
						}
						btn := sessionToolButton(c, p, lbl, selected && item.Selectable(), false, !item.Selectable(), func() {
							cs.selectAgent(item.ID)
						}).Height(26)
						tip := strings.TrimSpace(item.StatusReason)
						if tip == "" && !item.Selectable() {
							if item.Disabled {
								tip = tr("Disabled in host settings")
							} else {
								tip = tr("Not found in PATH")
							}
						}
						if tip != "" {
							btn.Tooltip(tip)
						}
					}
				})
			})
			sessionToolButton(c, p, formatAgentCwdShort(st.CurrentCwd), st.DirPickerOpen, false, false, cs.toggleAgentDirPicker).Height(26)
			sessionToolButton(c, p, tr("Refresh"), false, false, false, cs.refreshAgentCatalog).Height(26)
			ui.Box(c).Grow(1)
			modeIdx := st.ViewMode
			if craftedSegmented(c, p, &modeIdx, tr("Agent view mode"), "Chat Stream", "Raw CLI Terminal") {
				cs.switchAgentViewMode(modeIdx)
			}
			sessionToolButton(c, p, tr("History"), st.HistoryOpen, false, false, cs.toggleAgentHistory).Height(26)
			sessionToolButton(c, p, tr("New Chat"), false, false, false, cs.startNewAgentChat).Height(26)
		})

		if st.CatalogLoaded && !legacyHasSelectableAgent(st.Agents) {
			ui.Row(c).WidthPercent(100).Padding(8, 12).Gap(8).Radius(8).Background(p.WarningSoft).Border(1, p.WarningBorder).AlignItems(ui.Center).Shrink(0).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					tText(c, "No enabled Agent CLIs available").FontSize(11.5).FontWeight(700).TextColor(p.Warning)
					ui.Text(c, legacyUnavailableAgentsSummary(st.Agents)).FontSize(10.5).TextColor(p.TextMuted)
				})
				sessionToolButton(c, p, tr("Refresh"), false, false, false, cs.refreshAgentCatalog).Height(24)
			})
		}

		if st.CatalogLoaded && len(st.AllowedRoots) == 0 {
			emptyDesc := "Add at least one workspace directory in DeskPeer Settings on the remote host."
			emptyBtn := tr("Select workspace")
			if st.CanManageRoots {
				emptyDesc = "Authorize a discovered workspace or add one in DeskPeer Settings on the remote host."
				emptyBtn = tr("Authorize workspace")
			}
			ui.Row(c).WidthPercent(100).Padding(8, 12).Gap(8).Radius(8).Background(p.WarningSoft).Border(1, p.WarningBorder).AlignItems(ui.Center).Shrink(0).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					tText(c, "No allowed directories on host").FontSize(11.5).FontWeight(700).TextColor(p.Warning)
					tText(c, emptyDesc).FontSize(10.5).TextColor(p.TextMuted)
				})
				sessionToolButton(c, p, emptyBtn, st.DirPickerOpen, false, false, cs.toggleAgentDirPicker).Height(24)
			})
		}

		if st.DirPickerOpen {
			cs.renderLegacyAgentDirPicker(c, p, st)
		}
		if st.HistoryOpen {
			cs.renderLegacyAgentHistory(c, p, st)
		}
		cs.renderLegacyAgentCockpitPanels(c, p, st)

		if st.ErrorText != "" && !st.DirPickerOpen && !st.HistoryOpen {
			ui.Row(c).WidthPercent(100).Padding(6, 10).Gap(8).Radius(8).Background(p.DangerSoft).Border(1, p.DangerBorder).AlignItems(ui.Center).Shrink(0).Children(func() {
				ui.Text(c, st.ErrorText).FontSize(11.5).TextColor(p.Danger).Grow(1)
				sessionToolButton(c, p, tr("Close"), false, false, false, cs.dismissAgentError).Height(22)
			})
		} else if st.StatusBanner != "" {
			ui.Text(c, st.StatusBanner).FontSize(11.5).TextColor(p.TextMuted)
		}

		if st.ViewMode == 1 {
			cs.renderLegacyAgentPTYBody(c, p, st)
		} else {
			cs.renderLegacyAgentCockpitBar(c, p, st)
			cs.renderLegacyAgentChatBody(c, p, st)
		}
	})
}

func (cs *controllerSession) renderLegacyAgentDirPicker(c *ui.Context, p palette, st uibridge.AgentSessionState) {
	ui.Column(c).WidthPercent(100).Padding(10, 12).Gap(6).Radius(8).Background(p.CardBG).Border(1, p.Border).Shrink(0).Children(func() {
		ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(6).Children(func() {
			tText(c, "Allowed Workspace Directories").FontSize(11.5).FontWeight(700).TextColor(p.Text).Grow(1)
			sessionToolButton(c, p, tr("Refresh"), false, false, false, cs.refreshAgentCatalog).Height(22)
			sessionToolButton(c, p, tr("Close"), false, false, false, cs.toggleAgentDirPicker).Height(22)
		})
		if st.ErrorText != "" {
			ui.Text(c, st.ErrorText).FontSize(11).TextColor(p.Danger)
		} else if st.StatusBanner != "" {
			ui.Text(c, st.StatusBanner).FontSize(11).TextColor(p.TextMuted)
		}
		if len(st.AllowedRoots) == 0 {
			emptyDesc := "Add at least one workspace directory in DeskPeer Settings on the remote host."
			if st.CanManageRoots {
				emptyDesc = "Authorize a discovered workspace or add one in DeskPeer Settings on the remote host."
			}
			ui.Column(c).WidthPercent(100).Padding(10, 12).Gap(4).Radius(6).Background(p.WarningSoft).Border(1, p.WarningBorder).Children(func() {
				tText(c, "No allowed directories on host").FontSize(11.5).FontWeight(700).TextColor(p.Warning)
				tText(c, emptyDesc).FontSize(10.5).LineHeight(1.4).TextColor(p.TextMuted)
			})
		} else {
			if strings.TrimSpace(st.BrowseDir) != "" {
				ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, st.BrowseDir).Font("monospace").FontSize(10.5).TextColor(p.TextMuted).Grow(1).SingleLine().TruncateMiddle()
					if parent, ok := uibridge.ParentDirWithinRoots(st.BrowseDir, st.AllowedRoots); ok {
						sessionToolButton(c, p, tr("Up"), false, false, false, func() { cs.browseAgentSubdirs(parent) }).Height(22)
					}
					sessionToolButton(c, p, tr("Use this folder"), st.BrowseDir == st.CurrentCwd, false, false, func() { cs.selectAgentCwd(st.BrowseDir) }).Height(22)
				})
			}
			ui.Scroll(c).WidthPercent(100).MaxHeight(160).Children(func() {
				ui.Column(c).WidthPercent(100).Gap(5).Children(func() {
					for _, root := range st.AllowedRoots {
						r := root
						ui.Row(c).Key("legacy-root-"+r).WidthPercent(100).Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Text(c, r).Font("monospace").FontSize(11).TextColor(p.Text).Grow(1).SingleLine().TruncateMiddle()
							sessionToolButton(c, p, tr("Browse"), false, false, false, func() { cs.browseAgentSubdirs(r) }).Height(22)
							sessionToolButton(c, p, tr("Select"), r == st.CurrentCwd, false, false, func() { cs.selectAgentCwd(r) }).Height(22)
						})
					}
					if len(st.DirEntries) > 0 {
						ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)
						for _, entry := range st.DirEntries {
							e := entry
							ui.Row(c).Key("legacy-dir-"+e.Path).WidthPercent(100).Gap(6).AlignItems(ui.Center).Children(func() {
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
		}
		if len(st.DiscoveredWorkspaces) > 0 {
			ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)
			tText(c, "Discovered Agent Workspaces").FontSize(11).FontWeight(700).TextColor(p.Text)
			ui.Scroll(c).WidthPercent(100).MaxHeight(140).Children(func() {
				ui.Column(c).WidthPercent(100).Gap(5).Children(func() {
					for _, item := range st.DiscoveredWorkspaces {
						ws := item
						ui.Row(c).Key("legacy-disc-"+ws.Path).WidthPercent(100).Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
								ui.Text(c, ws.Path).Font("monospace").FontSize(10.5).TextColor(p.Text).SingleLine().TruncateMiddle()
								ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
									for _, aid := range ws.AgentIDs {
										pillBadge(c, p, aid, badgeNeutral)
									}
									if ws.SessionCount == 1 {
										tText(c, "1 session").FontSize(9.5).TextColor(p.TextMuted)
									} else if ws.SessionCount > 1 {
										ui.Text(c, trf("%d sessions", ws.SessionCount)).FontSize(9.5).TextColor(p.TextMuted)
									}
								})
							})
							if ws.Allowed {
								sessionToolButton(c, p, tr("Select"), ws.Path == st.CurrentCwd, false, false, func() { cs.selectAgentCwd(ws.Path) }).Height(22)
							} else if st.CanManageRoots {
								primaryButton(c, p, "Authorize & Use", nil, false, func() { cs.authorizeAgentRoot(ws.Path) }).Height(22)
							} else {
								pillBadge(c, p, tr("Not allowed"), badgeNeutral)
							}
						})
					}
				})
			})
		}
		if st.CanManageRoots {
			ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)
			tText(c, "Authorize a directory on the remote host").FontSize(10.5).FontWeight(650).TextColor(p.TextMuted)
			remoteDraft := st.RemoteRootDraft
			ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Children(func() {
				textInputField(c, p, &remoteDraft, textInputOptions{
					Placeholder: "Enter workspace path (e.g. ~/Projects/app)", Height: 28,
					OnChange: func() { cs.setAgentRemoteRootDraft(remoteDraft) },
					OnSubmit: func() {
						if strings.TrimSpace(remoteDraft) != "" {
							cs.authorizeAgentRoot(remoteDraft)
						}
					},
				}).Grow(1)
				primaryButton(c, p, "Authorize & Use", nil, strings.TrimSpace(remoteDraft) == "", func() {
					cs.authorizeAgentRoot(remoteDraft)
				}).Height(28)
			})
		}
	})
}

func (cs *controllerSession) renderLegacyAgentHistory(c *ui.Context, p palette, st uibridge.AgentSessionState) {
	ui.Column(c).WidthPercent(100).Padding(10, 12).Gap(6).Radius(8).Background(p.CardBG).Border(1, p.Border).Shrink(0).Children(func() {
		ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(6).Children(func() {
			tText(c, "Recent sessions").FontSize(11.5).FontWeight(700).TextColor(p.Text).Grow(1)
			sessionToolButton(c, p, tr("New Chat"), false, false, false, cs.startNewAgentChat).Height(22)
			sessionToolButton(c, p, tr("Close"), false, false, false, cs.toggleAgentHistory).Height(22)
		})
		if st.ErrorText != "" {
			ui.Text(c, st.ErrorText).FontSize(11).TextColor(p.Danger)
		} else if st.StatusBanner != "" {
			ui.Text(c, st.StatusBanner).FontSize(11).TextColor(p.TextMuted)
		}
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
					ui.Row(c).Key("legacy-hist-"+h.AgentID+"-"+h.ConversationID).WidthPercent(100).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, title).FontSize(11).TextColor(p.Text).Grow(1).SingleLine().TruncateMiddle()
						if h.Source == "native" {
							pillBadge(c, p, tr("Native"), badgeAccent)
						}
						pillBadge(c, p, h.AgentID, badgeNeutral)
						active := h.ConversationID == st.ConversationID && (h.AgentID == "" || st.SelectedAgentID == "" || h.AgentID == st.SelectedAgentID)
						sessionToolButton(c, p, tr("Resume"), active, false, false, func() {
							cs.selectAgentHistoryFor(h.AgentID, h.ConversationID)
						}).Height(22)
					})
				}
			})
		})
	})
}

func (cs *controllerSession) renderLegacyAgentChatBody(c *ui.Context, p palette, st uibridge.AgentSessionState) {
	uibridge.ApplyAutoScroll(st.ChatScroll, st.ChatScrollFollow, st.ChatForceToBottom)
	chatScroll := ui.Scroll(c).WidthPercent(100).Grow(1).MinHeight(0).Padding(10).Radius(8).
		Background(p.CardBG).Border(1, p.Border)
	if st.ChatScroll != nil {
		chatScroll.TrackScroll(st.ChatScroll)
	}
	chatScroll.Children(func() {
		ui.Column(c).WidthPercent(100).Gap(10).Children(func() {
			if len(st.Messages) == 0 {
				tText(c, "Send a prompt to inspect code, edit files, or run tasks inside the allowed workspace. No screen video or free shell is active.").
					FontSize(12).TextColor(p.TextMuted)
				return
			}
			for _, msg := range st.Messages {
				m := msg
				if m.Role == "user" {
					ui.Row(c).Key("legacy-msg-"+m.ID).WidthPercent(100).Justify(ui.End).Children(func() {
						ui.Column(c).MaxWidthPercent(78).Padding(8, 12).Gap(5).Radius(10).Background(p.AccentSoft).Border(1, p.AccentSoftBorder).Children(func() {
							if len(m.Attachments) > 0 {
								ui.Row(c).WidthPercent(100).Gap(5).Wrap().Children(func() {
									for _, att := range m.Attachments {
										tag := "📎 " + att.Name
										if att.IsImage {
											tag = "🖼 " + att.Name
										}
										pillBadge(c, p, tag, badgeNeutral)
									}
								})
							}
							if strings.TrimSpace(m.Text) != "" {
								ui.Text(c, m.Text).FontSize(12.5).LineHeight(1.45).TextColor(p.Text).Selectable()
							}
						})
					})
					continue
				}
				cs.renderLegacyAssistantMessage(c, p, m)
			}
		})
	})

	// Optional mode selector chips + multiline composer
	var activeOpt uibridge.AgentOption
	var hasOpt bool
	for _, opt := range st.Agents {
		if opt.ID == st.SelectedAgentID {
			activeOpt = opt
			hasOpt = true
			break
		}
	}
	agentReadyToSend := (!hasOpt || activeOpt.Selectable()) && st.SelectedAgentID != "" && st.CurrentCwd != ""
	ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
		if hasOpt && len(activeOpt.Modes) > 0 {
			tText(c, "Mode").FontSize(11).FontWeight(600).TextColor(p.TextMuted)
			for _, mv := range activeOpt.Modes {
				modeVal := mv
				modeLabel := uibridge.FormatAgentModeLabel(modeVal, tr)
				sessionToolButton(c, p, modeLabel, st.SelectedMode == modeVal, false, false, func() {
					cs.selectAgentMode(modeVal)
				}).Height(22)
			}
		}
		ui.Box(c).Grow(1)
		sessionToolButton(c, p, tr("Attach"), false, false, !agentReadyToSend || st.Running, cs.chooseAgentAttachments).Height(22)
		sessionToolButton(c, p, tr("Paste image"), false, false, !agentReadyToSend || st.Running, cs.pasteAgentClipboardImage).Height(22)
	})

	var hasReadyAtt, hasUploadingAtt bool
	cs.renderLegacyAgentComposerExtras(c, p, st)
	if len(st.PendingAttachments) > 0 {
		ui.ScrollHorizontal(c).WidthPercent(100).Height(28).Scrollbars(false).Shrink(0).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Height(28).Children(func() {
				for _, item := range st.PendingAttachments {
					att := item
					if att.Uploading {
						hasUploadingAtt = true
					}
					if att.Ready && att.ErrorText == "" {
						hasReadyAtt = true
					}
					lbl := att.Name
					if att.Uploading {
						lbl = fmt.Sprintf("%s (%d%%)", att.Name, int(att.Progress*100))
					} else if att.ErrorText != "" {
						lbl = att.Name + " · " + tr("Failed")
					}
					ui.Row(c).Key("legacy-patt-"+att.ID).Padding(2, 8).Gap(5).Radius(12).Background(p.CardBG).Border(1, p.Border).AlignItems(ui.Center).Shrink(0).Children(func() {
						ui.Text(c, lbl).FontSize(10.5).TextColor(p.Text).SingleLine().TruncateMiddle().MaxWidth(180)
						sessionToolButton(c, p, "×", false, false, false, func() { cs.removeAgentAttachment(att.ID) }).Height(18)
					})
				}
			})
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
				PlaceholderColor(p.TextMuted).
				OnTextKey(func(k ui.TextKey) bool {
					if k.Key != ui.KeyEnter {
						return false
					}
					if k.Mods != 0 && k.Mods != ui.Ctrl && k.Mods != ui.Super {
						return false
					}
					if st.Running || !agentReadyToSend || hasUploadingAtt || (strings.TrimSpace(k.Text()) == "" && !hasReadyAtt) {
						return true
					}
					if cs.submitAgentDraft(k.Text()) {
						k.SetText("")
					}
					return true
				})
			if ta.Changed() {
				cs.setAgentDraft(draft)
			}
		})
		if st.Running {
			dangerButton(c, p, "Stop", nil, false, cs.cancelAgentRun).Height(34)
		} else {
			disabled := (strings.TrimSpace(draft) == "" && !hasReadyAtt) || hasUploadingAtt || !agentReadyToSend
			primaryButton(c, p, "Send", nil, disabled, cs.sendAgentPrompt).Height(34)
		}
	})
}

func (cs *controllerSession) renderLegacyAssistantMessage(c *ui.Context, p palette, m uibridge.AgentChatMessageState) {
	ui.Column(c).Key("legacy-msg-"+m.ID).WidthPercent(100).Padding(10, 12).Gap(6).Radius(10).Background(p.SurfaceSubtle).Border(1, p.Border).Children(func() {
		ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Children(func() {
			senderName := nonEmptyString(m.AgentName, nonEmptyString(m.AgentID, tr("Agent")))
			ui.Text(c, senderName).FontSize(11.5).FontWeight(700).TextColor(p.Text)
			if m.Streaming {
				pillBadge(c, p, tr("Streaming…"), badgeAccent)
			} else if m.ErrorText != "" {
				pillBadge(c, p, tr("Failed"), badgeDanger)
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
		if len(m.Blocks) > 0 {
			if len(m.Tools) > 0 {
				cs.renderLegacyAgentGroupedTools(c, p, m)
			}
			for _, blk := range m.Blocks {
				if blk.Kind != "tool" && strings.TrimSpace(blk.Text) != "" {
					cs.renderLegacyAgentMessageBody(c, p, blk.Text)
				}
			}
		} else {
			if len(m.Tools) > 0 {
				cs.renderLegacyAgentGroupedTools(c, p, m)
			}
			if strings.TrimSpace(m.Text) != "" {
				cs.renderLegacyAgentMessageBody(c, p, m.Text)
			}
		}
		cs.renderLegacyAgentMessageExtras(c, p, m)
		if strings.TrimSpace(m.StatusText) != "" {
			ui.Text(c, m.StatusText).FontSize(11.5).TextColor(p.TextMuted)
		} else if m.Streaming && strings.TrimSpace(m.Text) == "" && len(m.Tools) == 0 && strings.TrimSpace(m.Thinking) == "" {
			ui.Text(c, tr("Waiting for agent output…")).FontSize(11.5).TextColor(p.TextMuted)
		}
		if m.ErrorText != "" {
			ui.Column(c).WidthPercent(100).Padding(8, 10).Gap(6).Radius(6).Background(p.DangerSoft).Border(1, p.DangerBorder).Children(func() {
				ui.Text(c, m.ErrorText).FontSize(11.5).TextColor(p.Danger).Selectable()
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					sessionToolButton(c, p, tr("Copy"), false, false, false, func() { cs.copyAgentText(m.ErrorText) }).Height(22)
					if !m.Streaming {
						sessionToolButton(c, p, tr("Retry"), true, false, false, func() { cs.retryAgentMessage(m.ID) }).Height(22)
					}
				})
			})
		}
		if meta := formatLegacyAgentTurnFooter(m); meta != "" {
			ui.Text(c, meta).FontSize(10.5).TextColor(p.TextMuted)
		}
	})
}

func (cs *controllerSession) renderLegacyAgentToolCard(c *ui.Context, p palette, msgID string, tc uibridge.AgentToolCardState) {
	tone := badgeAccent
	if tc.Status == "success" {
		tone = badgeSuccess
	} else if tc.Status == "error" {
		tone = badgeDanger
	}
	ui.Column(c).Key("legacy-tool-"+msgID+"-"+tc.ID).WidthPercent(100).Padding(6, 8).Gap(4).Radius(6).Background(p.CardBG).Border(1, p.Border).Children(func() {
		ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Children(func() {
			pillBadge(c, p, tc.Status, tone)
			ui.Text(c, tc.Name).Font("monospace").FontSize(11).FontWeight(650).TextColor(p.Text)
			ui.Text(c, tc.Summary).FontSize(11).TextColor(p.TextMuted).Grow(1).SingleLine().TruncateMiddle()
			lbl := tr("Details")
			if tc.Expanded {
				lbl = tr("Hide")
			}
			sessionToolButton(c, p, lbl, tc.Expanded, false, false, func() { cs.toggleAgentToolCard(msgID, tc.ID) }).Height(20)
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

func (cs *controllerSession) renderLegacyAgentPTYBody(c *ui.Context, p palette, st uibridge.AgentSessionState) {
	supportsStream := true
	for _, opt := range st.Agents {
		if opt.ID == st.SelectedAgentID {
			supportsStream = opt.SupportsStream
			break
		}
	}
	ptyInputDisabled := st.PtyExited || !st.PtyReady
	ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
		ui.ScrollHorizontal(c).Grow(1).MinWidth(0).Height(26).Scrollbars(false).Children(func() {
			ui.Row(c).Gap(5).AlignItems(ui.Center).Height(26).Children(func() {
				for _, item := range []struct{ label, key string }{
					{"Esc", "esc"}, {"Tab", "tab"}, {"Shift+Tab", "shift+tab"},
					{"Ctrl+C", "ctrl+c"}, {"Ctrl+D", "ctrl+d"}, {"⌫", "backspace"},
					{"↑", "up"}, {"↓", "down"}, {"←", "left"}, {"→", "right"},
				} {
					k := item.key
					sessionToolButton(c, p, item.label, false, false, ptyInputDisabled, func() { cs.sendAgentPtySpecialKey(k) }).Height(24)
				}
				sessionToolButton(c, p, tr("Paste"), false, false, ptyInputDisabled, cs.pasteToAgentPty).Height(24)
				sessionToolButton(c, p, tr("Copy"), false, false, false, cs.copyAgentPtyOutput).Height(24)
				sessionToolButton(c, p, tr("Clear"), false, false, false, cs.clearAgentPtyScreen).Height(24)
			})
		})
		ui.Row(c).Gap(5).AlignItems(ui.Center).Shrink(0).Children(func() {
			sessionToolButton(c, p, tr("Restart Agent"), false, false, false, cs.restartAgentPTY).Height(24)
			if supportsStream {
				sessionToolButton(c, p, tr("Back to Chat"), true, false, false, func() { cs.switchAgentViewMode(0) }).Height(24)
			}
		})
	})
	if st.PtyError != "" {
		ui.Text(c, st.PtyError).FontSize(11.5).TextColor(p.Danger)
	}
	uibridge.ApplyAutoScroll(st.PtyScroll, st.PtyScrollFollow, false)
	caretRect := uibridge.ComputeTerminalCaretRect(st.PtyCurRow, st.PtyCurCol, st.PtyScroll, 10, 10, 12.5, 1.4)
	ptyScroll := ui.Scroll(c).WidthPercent(100).Grow(1).MinHeight(0).Padding(10).Radius(8).
		Background(p.CardBG).Border(1, p.Border).
		Cursor(ui.CursorText).
		Focusable().
		TextCaret(caretRect).
		ContextMenu(func(m *ui.Menu) {
			if m.Item(tr("Copy")).Chosen() {
				cs.copyAgentPtyOutput()
			}
			if m.Item(tr("Paste")).Disabled(ptyInputDisabled).Chosen() {
				cs.pasteToAgentPty()
			}
			m.Separator()
			if m.Item(tr("Select all")).Chosen() {
				cs.selectAllAgentPtyOutput()
			}
			if m.Item(tr("Clear")).Chosen() {
				cs.clearAgentPtyScreen()
			}
		}).
		HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind == ui.InputPointerDown || ev.Kind == ui.InputPointerMove || ev.Kind == ui.InputPointerUp {
				if ev.Kind == ui.InputPointerDown && st.PtyHandle != nil {
					st.PtyHandle.Focus(c)
				}
				return cs.handleAgentPtyPointer(ev, 10, 10, 12.5, 1.4)
			}
			return cs.handleAgentPtyInput(ev)
		})
	if st.PtyHandle != nil {
		ptyScroll.Bind(st.PtyHandle)
	}
	if st.PtyFocusRequested {
		ptyScroll.Focus(ui.FocusOptions{PreventScroll: true})
	}
	if st.PtyScroll != nil {
		ptyScroll.TrackScroll(st.PtyScroll)
	}
	if cols, rows, ok := uibridge.EstimateAgentPtySize(ptyScroll.Bounds(), 10, 10, 12.5, 1.4); ok {
		cs.updateAgentPtyViewport(cols, rows)
	}
	ptyScroll.Children(func() {
		spans := uibridge.BuildTerminalRichSpans(st.PtyStyledLines, st.PtyLines, st.PtyCurRow, st.PtyCurCol, st.PtyReady && !st.PtyExited, st.PtySelection, p.Dark, p.Text, p.CardBG)
		if len(spans) == 0 {
			ui.Text(c, tr("Waiting for Agent CLI terminal…")).Font(styles.TerminalFontFamily).FontSize(12.5).LineHeight(1.4).TextColor(p.TextMuted)
		} else {
			ui.RichText(c, spans...).Font(styles.TerminalFontFamily).FontSize(12.5).LineHeight(1.4).TextColor(p.Text)
		}
	})
	draft := st.PtyDraft
	ui.Row(c).WidthPercent(100).Gap(8).AlignItems(ui.End).Shrink(0).Children(func() {
		ui.Box(c).Grow(1).MinWidth(0).MinHeight(34).Padding(6, 10).Radius(6).Background(p.CardBG).Border(1, p.Border).Children(func() {
			ta := ui.TextAreaBase(c, &draft).
				Label(tr("Send input to Agent CLI…")).
				Placeholder(tr("Send input to Agent CLI…")).
				Lines(1, 6).
				WidthPercent(100).
				FocusRing(false).
				Font(styles.TerminalFontFamily).
				FontSize(12.5).
				TextColor(p.Text).
				PlaceholderColor(p.TextMuted).
				Disabled(ptyInputDisabled).
				OnTextKey(func(k ui.TextKey) bool {
					if k.Key != ui.KeyEnter {
						return false
					}
					if k.Mods != 0 && k.Mods != ui.Ctrl && k.Mods != ui.Super {
						return false
					}
					if ptyInputDisabled {
						return true
					}
					cs.setAgentPtyDraft(k.Text())
					cs.submitAgentPtyDraft()
					k.SetText("")
					return true
				})
			if ta.Changed() {
				cs.setAgentPtyDraft(draft)
			}
		})
		primaryButton(c, p, "Send", nil, ptyInputDisabled, cs.submitAgentPtyDraft).Height(34)
	})
}

func formatLegacyAgentTurnFooter(m uibridge.AgentChatMessageState) string {
	if m.Streaming {
		return ""
	}
	var parts []string
	if strings.TrimSpace(m.Model) != "" {
		parts = append(parts, strings.TrimSpace(m.Model))
	}
	if m.DurationMs > 0 {
		parts = append(parts, fmt.Sprintf("%.1fs", float64(m.DurationMs)/1000.0))
	}
	if m.InputTokens > 0 || m.OutputTokens > 0 {
		parts = append(parts, fmt.Sprintf("%d/%d tokens", m.InputTokens, m.OutputTokens))
	}
	return strings.Join(parts, " · ")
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

func nonEmptyString(v, fallback string) string {
	if strings.TrimSpace(v) != "" {
		return v
	}
	return fallback
}

func legacyHasSelectableAgent(agents []uibridge.AgentOption) bool {
	for _, item := range agents {
		if item.Selectable() {
			return true
		}
	}
	return false
}

func legacyUnavailableAgentsSummary(agents []uibridge.AgentOption) string {
	parts := make([]string, 0, len(agents))
	for _, item := range agents {
		if item.Selectable() {
			continue
		}
		reason := strings.TrimSpace(item.StatusReason)
		if reason == "" {
			if item.Disabled {
				reason = tr("Disabled in host settings")
			} else {
				reason = tr("Not found in PATH")
			}
		}
		parts = append(parts, item.Name+": "+reason)
	}
	if len(parts) == 0 {
		return tr("Enable at least one detected Agent CLI in DeskPeer Settings on the remote host, then click Refresh.")
	}
	return strings.Join(parts, " · ")
}
