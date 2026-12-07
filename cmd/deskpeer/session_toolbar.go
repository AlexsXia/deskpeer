package main

import (
	"fmt"
	"runtime"
	"strings"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/audio"
	"syngnat.top/deskpeer/internal/protocol"
)

type sessionToolbarCache struct {
	valid           bool
	locale          string
	shortcutEnabled bool
	shortcutRaw     [10]string
	prefs           ShortcutPrefs
	filesTooltip    string
	diagTooltip     string
	disconnectTip   string
	builds          int

	metaValid     bool
	metaHeight    int
	metaFPS       int
	metaChroma444 bool
	metaTransport uint8 // 0=none, 1=P2P, 2=TURN
	metaText      string
}

func (cs *controllerSession) filesChannelReady() bool {
	if cs == nil {
		return false
	}
	if cs.filesReadyBound.Load() {
		return cs.filesReadyAtomic.Load()
	}
	cs.mu.Lock()
	ready := cs.filesReady
	cs.mu.Unlock()
	return ready
}

func (a *app) cachedToolbarShortcuts(cs *controllerSession) (prefs ShortcutPrefs, filesTip, diagTip, disconnectTip string) {
	if a == nil {
		return defaultShortcutPrefs(), tr("File Transfer"), tr("Toggle Diagnostics"), tr("Disconnect Session")
	}
	if cs == nil || len(shortcutSpecs) > len(cs.toolbarCache.shortcutRaw) {
		p := a.shortcutPrefs()
		return p,
			formatSessionToolTipWithShortcut("File Transfer", "", p, shortcutSendFile, runtime.GOOS),
			formatSessionToolTipWithShortcut("Toggle Diagnostics", "", p, shortcutToggleDiagnostics, runtime.GOOS),
			formatSessionToolTipWithShortcut("Disconnect Session", "", p, shortcutDisconnect, runtime.GOOS)
	}
	rawPrefs := a.localPrefs.Shortcuts
	enabled := rawPrefs.Enabled == nil || *rawPrefs.Enabled
	locale := appLocale()
	var sig [10]string
	for i, spec := range shortcutSpecs {
		if rawPrefs.Bindings != nil {
			if v, ok := rawPrefs.Bindings[spec.ID]; ok {
				sig[i] = v
				continue
			}
		}
		sig[i] = spec.DefaultCombo
	}
	if cs.toolbarCache.valid &&
		cs.toolbarCache.locale == locale &&
		cs.toolbarCache.shortcutEnabled == enabled &&
		cs.toolbarCache.shortcutRaw == sig {
		return cs.toolbarCache.prefs, cs.toolbarCache.filesTooltip, cs.toolbarCache.diagTooltip, cs.toolbarCache.disconnectTip
	}
	p := a.shortcutPrefs()
	filesTip = formatSessionToolTipWithShortcut("File Transfer", "", p, shortcutSendFile, runtime.GOOS)
	diagTip = formatSessionToolTipWithShortcut("Toggle Diagnostics", "", p, shortcutToggleDiagnostics, runtime.GOOS)
	disconnectTip = formatSessionToolTipWithShortcut("Disconnect Session", "", p, shortcutDisconnect, runtime.GOOS)
	cs.toolbarCache.valid = true
	cs.toolbarCache.locale = locale
	cs.toolbarCache.shortcutEnabled = enabled
	cs.toolbarCache.shortcutRaw = sig
	cs.toolbarCache.prefs = p
	cs.toolbarCache.filesTooltip = filesTip
	cs.toolbarCache.diagTooltip = diagTip
	cs.toolbarCache.disconnectTip = disconnectTip
	cs.toolbarCache.builds++
	return p, filesTip, diagTip, disconnectTip
}

func (cs *controllerSession) closeAllSessionPopovers() {
	if cs == nil {
		return
	}
	cs.displayPopoverOpen = false
	cs.audioPopoverOpen = false
	cs.actionsPopoverOpen = false
}

func compactSessionMeta(cs *controllerSession) string {
	if cs == nil {
		return ""
	}
	height := 0
	fps := -1
	if cs.videoFPSIndex >= 0 && cs.videoFPSIndex < len(protocol.VideoFPSOptions) &&
		cs.videoResolutionIndex >= 0 && cs.videoResolutionIndex < len(cs.resolutionPresets) {
		height = cs.resolutionPresets[cs.videoResolutionIndex].Height
		if cs.hasMeasuredFPS.Load() {
			fps = max(0, int(cs.renderedFPS.Load()))
		} else if target := protocol.VideoFPSOptions[cs.videoFPSIndex]; target > 0 {
			fps = target
		}
	}
	chroma444 := cs.videoChroma444Active.Load()
	var transport uint8
	if cs.forceRelay || cs.videoRelayActive.Load() {
		transport = 2
	} else if cs.pathLabelBound.Load() {
		if cs.pathKnownAtomic.Load() {
			if cs.pathIsRelayAtomic.Load() {
				transport = 2
			} else {
				transport = 1
			}
		}
	} else {
		cs.mu.Lock()
		pathLabel := strings.TrimSpace(cs.pathLabel)
		cs.mu.Unlock()
		if pathLabel != "" {
			if strings.Contains(strings.ToLower(pathLabel), "relay") {
				transport = 2
			} else {
				transport = 1
			}
		}
	}
	if cs.toolbarCache.metaValid &&
		cs.toolbarCache.metaHeight == height &&
		cs.toolbarCache.metaFPS == fps &&
		cs.toolbarCache.metaChroma444 == chroma444 &&
		cs.toolbarCache.metaTransport == transport {
		return cs.toolbarCache.metaText
	}
	var parts []string
	if height > 0 {
		parts = append(parts, fmt.Sprintf("%dp", height))
	}
	if fps >= 0 {
		parts = append(parts, fmt.Sprintf("%dfps", fps))
	}
	if chroma444 {
		parts = append(parts, "4:4:4")
	}
	switch transport {
	case 1:
		parts = append(parts, "P2P")
	case 2:
		parts = append(parts, "TURN")
	}
	text := strings.Join(parts, " · ")
	cs.toolbarCache.metaValid = true
	cs.toolbarCache.metaHeight = height
	cs.toolbarCache.metaFPS = fps
	cs.toolbarCache.metaChroma444 = chroma444
	cs.toolbarCache.metaTransport = transport
	cs.toolbarCache.metaText = text
	return text
}

func sessionCompactPillButton(
	c *ui.Context,
	p palette,
	icon *ui.SVG,
	visibleLabel string,
	accessibleLabel string,
	chevron bool,
	active bool,
	danger bool,
	disabled bool,
	onClick func(),
) ui.Element {
	translated := tr(visibleLabel)
	a11yLabel := translated
	if strings.TrimSpace(accessibleLabel) != "" {
		a11yLabel = tr(accessibleLabel)
	}
	btn := ui.ButtonBase(c).
		Label(a11yLabel).
		Height(26).
		PaddingX(8).
		Radius(7).
		Gap(5).
		AlignItems(ui.Center).
		Shrink(0).
		Disabled(disabled)
	bg := p.FlatButtonBG
	border := p.Border
	fg := p.Text
	if active {
		bg = p.Accent
		border = p.AccentBorder
		fg = p.AccentText
	}
	if danger {
		bg = p.DangerSoft
		border = p.DangerBorder
		fg = p.Danger
	}
	if !disabled {
		if btn.Pressed() {
			bg = p.SurfacePressed
		} else if btn.Hovered() && !active && !danger {
			bg = p.FlatButtonHoverBG
		}
	}
	btn.Background(bg).Border(1, border)
	btn.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(13, 13).TextColor(fg)
		}
		if translated != "" {
			ui.Text(c, translated).FontSize(11.5).FontWeight(500).TextColor(fg).SingleLine()
		}
		if chevron {
			ui.Icon(c, chevronDownSVG).Size(10, 10).TextColor(fg)
		}
	})
	if btn.Clicked() && !disabled && onClick != nil {
		onClick()
	}
	return btn
}

func shortcutHintLabel(prefs ShortcutPrefs, actionID string) string {
	if !prefs.IsEnabled() {
		return ""
	}
	binding := strings.TrimSpace(prefs.Binding(actionID))
	if binding == "" {
		return ""
	}
	return formatShortcutDisplay(binding, runtime.GOOS)
}

func styleSessionPopoverPanel(p palette, panel ui.Element, anchor ui.Element) {
	panel.AttachTo(anchor, ui.AnchorBottomEnd, ui.AnchorTopEnd).
		Margin(6, 0, 0, 0).
		Radius(12).
		Background(p.CardBG).
		Border(1, p.Border).
		Shadow(0, 12, 32, 0, ui.RGBA(0, 0, 0, 0.52))
}

func sessionPopoverActionRow(c *ui.Context, p palette, icon *ui.SVG, title, subtitle, shortcutHint string, disabled bool, onClick func()) {
	btn := ui.ButtonBase(c).
		Label(tr(title)).
		WidthPercent(100).
		Padding(8, 10).
		Radius(8).
		Background(p.SurfaceSubtle).
		Border(1, p.Border).
		Disabled(disabled)
	if !disabled {
		if btn.Pressed() {
			btn.Background(p.SurfacePressed)
		} else if btn.Hovered() {
			btn.Background(p.FlatButtonHoverBG)
		}
	}
	titleColor := p.Text
	iconColor := p.TextMuted
	if disabled {
		titleColor = p.TextMuted
	}
	btn.Children(func() {
		ui.Row(c).WidthPercent(100).Gap(10).AlignItems(ui.Center).Children(func() {
			if icon != nil {
				ui.Box(c).Width(16).Height(16).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
					ui.Icon(c, icon).Size(15, 15).TextColor(iconColor)
				})
			}
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
				tText(c, title).FontSize(12).FontWeight(600).TextColor(titleColor)
				if strings.TrimSpace(subtitle) != "" {
					tText(c, subtitle).FontSize(10.5).LineHeight(1.3).TextColor(p.TextMuted)
				}
			})
			if shortcutHint != "" {
				ui.Box(c).Padding(2, 6).Radius(5).Background(p.TopBarBG).Border(1, p.Border).Shrink(0).Children(func() {
					ui.Text(c, shortcutHint).FontSize(10).TextColor(p.TextMuted)
				})
			}
		})
	})
	if btn.Clicked() && !disabled && onClick != nil {
		onClick()
	}
}

func sessionPopoverToggleRow(c *ui.Context, p palette, title, subtitle, shortcutHint string, on bool, disabled bool, onToggle func()) {
	btn := ui.ButtonBase(c).
		Label(tr(title)).
		WidthPercent(100).
		Padding(8, 10).
		Radius(8).
		Background(p.SurfaceSubtle).
		Border(1, p.Border).
		Disabled(disabled)
	if on && !disabled {
		btn.Background(p.AccentSoft).Border(1, p.AccentSoftBorder)
	}
	if !disabled {
		if btn.Pressed() {
			btn.Background(p.SurfacePressed)
		} else if btn.Hovered() && !on {
			btn.Background(p.FlatButtonHoverBG)
		}
	}
	titleColor := p.Text
	if disabled {
		titleColor = p.TextMuted
	}
	btn.Children(func() {
		ui.Row(c).WidthPercent(100).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					tText(c, title).FontSize(12).FontWeight(600).TextColor(titleColor)
					if shortcutHint != "" {
						ui.Box(c).Padding(1, 5).Radius(4).Background(p.TopBarBG).Border(1, p.Border).Shrink(0).Children(func() {
							ui.Text(c, shortcutHint).FontSize(9.5).TextColor(p.TextMuted)
						})
					}
				})
				if strings.TrimSpace(subtitle) != "" {
					tText(c, subtitle).FontSize(10.5).LineHeight(1.3).TextColor(p.TextMuted)
				}
			})
			renderLegacyTogglePill(c, p, on, disabled)
		})
	})
	if btn.Clicked() && !disabled && onToggle != nil {
		onToggle()
	}
}

func (cs *controllerSession) renderDisplayPopoverContent(c *ui.Context, p palette) {
	ui.Column(c).Width(332).Padding(14, 14).Gap(8).Children(func() {
		tText(c, "Display settings").FontSize(12.5).FontWeight(700).TextColor(p.Text)
		if len(cs.monitors) > 0 {
			ui.Column(c).WidthPercent(100).Gap(6).Children(func() {
				tText(c, "Screen").FontSize(10.5).FontWeight(650).TextColor(p.TextMuted)
				for _, monitor := range cs.monitors {
					id := monitor.ID
					active := id == cs.selectedMonitor
					label := fmt.Sprintf(tr("Display %d"), monitor.ID+1)
					meta := fmt.Sprintf("%dx%d · %d Hz", monitor.Width, monitor.Height, monitor.RefreshRate)
					if monitor.Primary {
						meta += " · " + tr("primary")
					}
					btn := ui.ButtonBase(c).
						Label(fmt.Sprintf("%d · %s", monitor.ID+1, meta)).
						WidthPercent(100).
						Padding(7, 10).
						Radius(8).
						Background(p.SurfaceSubtle).
						Border(1, p.Border)
					if active {
						btn.Background(p.AccentSoft).Border(1, p.AccentSoftBorder)
					} else if btn.Hovered() {
						btn.Background(p.FlatButtonHoverBG)
					}
					btn.Children(func() {
						ui.Row(c).WidthPercent(100).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(1).Children(func() {
								ui.Text(c, label).FontSize(11.5).FontWeight(600).TextColor(p.Text)
								ui.Text(c, meta).FontSize(10.5).TextColor(p.TextMuted)
							})
							if active {
								ui.Icon(c, checkSVG).Size(14, 14).TextColor(p.AccentOnSurface)
							}
						})
					})
					if btn.Clicked() {
						cs.selectMonitor(id)
					}
				}
			})
		}

		if len(cs.resolutionPresets) > 0 {
			if len(cs.monitors) > 0 {
				ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)
			}
			ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Children(func() {
				tText(c, "Frame rate").FontSize(11).FontWeight(600).TextColor(p.TextMuted)
				ui.Box(c).Grow(1)
				if cs.videoFPSIndex < 0 || cs.videoFPSIndex >= len(protocol.VideoFPSOptions) {
					cs.videoFPSIndex = protocol.FPSIndex(60)
				}
				fps := ui.Segmented(c, &cs.videoFPSIndex, "30", "60", "90", "120").
					Label(tr("Frame rate")).
					Tooltip(tr("Up to 120 fps on P2P (60 fps default). TURN supports up to 60 fps on standard relays (<16 Mbps) and up to 120 fps on ≥16 Mbps or uncapped custom relays."))
				if fps.Changed() {
					if cs.videoFPSIndex < 0 || cs.videoFPSIndex >= len(protocol.VideoFPSOptions) {
						cs.videoFPSIndex = protocol.FPSIndex(60)
					}
					cs.status = fmt.Sprintf(tr("Frame rate: %d fps"), protocol.VideoFPSOptions[cs.videoFPSIndex])
					cs.sendVideoSettings()
				}
			})

			ui.Column(c).WidthPercent(100).Gap(6).Children(func() {
				ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(6).Children(func() {
					tText(c, "Resolution").FontSize(11).FontWeight(600).TextColor(p.TextMuted)
					ui.Box(c).Grow(1)
				})
				ui.Row(c).WidthPercent(100).Wrap().Gap(6).Children(func() {
					for idx, preset := range cs.resolutionPresets {
						presetIdx := idx
						active := presetIdx == cs.videoResolutionIndex
						sessionToolButton(c, p, preset.Name, active, false, false, func() {
							if cs.videoResolutionIndex != presetIdx {
								cs.videoResolutionIndex = presetIdx
								cs.status = fmt.Sprintf(tr("Resolution: %s"), preset.Name)
								cs.sendVideoSettings()
							}
						})
					}
				})
			})

			choices := cs.videoCodecChoicesSnapshot()
			if len(choices) > 1 {
				ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Children(func() {
					tText(c, "Codec").FontSize(11).FontWeight(600).TextColor(p.TextMuted)
					ui.Box(c).Grow(1)
					labels := make([]string, len(choices))
					for index, codec := range choices {
						if codec == protocol.VideoCodecAuto {
							labels[index] = tr("Auto")
							continue
						}
						labels[index] = strings.ToUpper(string(codec))
					}
					selectedIdx := cs.clampedVideoCodecIndex(len(labels))
					codec := ui.Segmented(c, &selectedIdx, labels...).
						Label(tr("Codec")).
						Tooltip(tr("Auto selects AV1 → VP9 → VP8 by device support. Select a codec explicitly to switch live."))
					if codec.Changed() {
						cs.applyVideoCodecChoice(selectedIdx)
					}
				})
			}
			cs.renderSessionDecoderSection(c, p)
			cs.renderSessionEncoderSpeedSection(c, p)
			cs.renderSessionBitrateSection(c, p)
			if !cs.isAndroidSession() {
				relaySharp := cs.sharpTextDisabledForRelay()
				sharpSub := "Full-chroma VP9 for crisp text on P2P."
				if relaySharp {
					sharpSub = "Disabled on TURN relay"
				}
				sessionPopoverToggleRow(
					c, p, "Sharp Text (4:4:4)", sharpSub,
					"",
					cs.sharpText444 && !relaySharp, relaySharp,
					cs.toggleSharpText444,
				)
			}
			if cs.app != nil {
				cs.app.renderLegacyTURNNodeSelector(c, p, true)
			}
		}

		if len(cs.monitors) == 0 && len(cs.resolutionPresets) == 0 {
			tText(c, "Waiting for remote display info…").FontSize(11.5).TextColor(p.TextMuted)
		}
	})
}

func (cs *controllerSession) renderAudioPopoverContent(c *ui.Context, p palette, access protocol.Permissions, scPrefs ShortcutPrefs, sysOn, micOn bool) {
	ui.Column(c).Width(284).Padding(14, 14).Gap(8).Children(func() {
		tText(c, "Audio settings").FontSize(12.5).FontWeight(700).TextColor(p.Text)
		sysSub := "Play audio from the remote computer."
		if !access.AudioSystem {
			sysSub = "Permission off"
		}
		sessionPopoverToggleRow(
			c, p, "System sound", sysSub,
			shortcutHintLabel(scPrefs, shortcutToggleSystemAudio),
			sysOn, !access.AudioSystem,
			func() { cs.toggleAudio(audio.SourceSystem) },
		)
		micSub := "Stream remote microphone audio."
		if !access.AudioMic {
			micSub = "Permission off"
		}
		sessionPopoverToggleRow(
			c, p, "Microphone", micSub,
			shortcutHintLabel(scPrefs, shortcutToggleMic),
			micOn, !access.AudioMic,
			func() { cs.toggleAudio(audio.SourceMicrophone) },
		)
	})
}

func (cs *controllerSession) renderActionsPopoverContent(c *ui.Context, p palette, access protocol.Permissions, scPrefs ShortcutPrefs) {
	if cs.isAndroidSession() {
		cs.renderLegacyAndroidActionsPopover(c, p, access, scPrefs)
		return
	}
	ui.Column(c).Width(340).Padding(14, 14).Gap(10).Children(func() {
		tText(c, "Quick actions").FontSize(11).FontWeight(700).TextColor(p.TextMuted)
		ui.Column(c).WidthPercent(100).Gap(6).Children(func() {
			allWindowsSub := "View and switch all open remote windows."
			showDesktopSub := "Minimize open windows to reveal the remote desktop."
			cadSub := "Send system security attention sequence to remote PC."
			if !access.Keyboard {
				allWindowsSub = "Permission off"
				showDesktopSub = "Permission off"
				cadSub = "Permission off"
			}
			sessionPopoverActionRow(
				c, p, allWindowsSVG, "Show All Windows", allWindowsSub,
				remoteSystemActionHint(cs.targetPlatform, protocol.SystemActionShowAllWindows),
				!access.Keyboard,
				func() {
					cs.actionsPopoverOpen = false
					cs.sendShowAllWindows()
				},
			)
			sessionPopoverActionRow(
				c, p, showDesktopSVG, "Show Desktop", showDesktopSub,
				remoteSystemActionHint(cs.targetPlatform, protocol.SystemActionShowDesktop),
				!access.Keyboard,
				func() {
					cs.actionsPopoverOpen = false
					cs.sendShowDesktop()
				},
			)
			sessionPopoverActionRow(
				c, p, shieldSVG, "Send Ctrl+Alt+Del", cadSub,
				shortcutHintLabel(scPrefs, shortcutSendCtrlAltDel),
				!access.Keyboard,
				func() {
					cs.actionsPopoverOpen = false
					cs.sendCtrlAltDel()
				},
			)
			sessionPopoverActionRow(
				c, p, monitorSVG, "Toggle Full Screen", "",
				shortcutHintLabel(scPrefs, shortcutToggleFullscreen),
				false,
				func() {
					cs.actionsPopoverOpen = false
					cs.executeSessionShortcut(shortcutToggleFullscreen)
				},
			)
		})
		ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)
		tText(c, "Input options").FontSize(11).FontWeight(700).TextColor(p.TextMuted)
		ui.Column(c).WidthPercent(100).Gap(6).Children(func() {
			sessionPopoverToggleRow(
				c, p, "Local cursor", "Show the local pointer over the remote screen when the remote cursor is hidden.",
				shortcutHintLabel(scPrefs, shortcutToggleLocalCursor),
				cs.showLocalCursor.Load(), false,
				cs.toggleLocalCursor,
			)
			if runtime.GOOS == "darwin" || strings.EqualFold(cs.targetPlatform, "darwin") || cs.swapCmdCtrl {
				sessionPopoverToggleRow(
					c, p, "Cmd↔Ctrl", "Swap Command and Control keys across macOS and Windows/Linux.",
					"",
					cs.swapCmdCtrl, false,
					cs.toggleSwapCmdCtrl,
				)
			}
		})
	})
}

func (a *app) renderSessionTopBar(c *ui.Context, p palette, cs *controllerSession, stageStatus sessionStageStatus) {
	bar := c.TitleBar()
	h := max(bar.Height, float32(40))
	ui.Row(c).
		Height(h).
		WidthPercent(100).
		Shrink(0).
		Padding(0, bar.Right+8, 0, bar.Left+12).
		Gap(6).
		AlignItems(ui.Center).
		Background(p.TopBarBG).
		Children(func() {
			ui.Row(c).Gap(7).AlignItems(ui.Center).Shrink(0).DragWindow().Children(func() {
				deskpeerMark(c, p, 18)
				title := tr("DeskPeer Session")
				if cs != nil && strings.TrimSpace(cs.targetName) != "" {
					title = strings.TrimSpace(cs.targetName)
				}
				ui.Text(c, title).FontSize(12.5).FontWeight(600).TextColor(p.Text).SingleLine().TruncateMiddle().MaxWidth(180)
			})
			if cs != nil {
				access := cs.permissionSnapshot()
				if cs.isAgentMode() {
					pillBadge(c, p, tr("Agent CLI"), badgeAccent)
					if tel, _, _ := cs.telemetrySnapshot(); tel.RTTMs > 0 {
						pillBadge(c, p, fmt.Sprintf("%.0f ms", tel.RTTMs), badgeSuccess)
					}
				} else if cs.isShellMode() {
					pillBadge(c, p, tr("Remote Shell"), badgeAccent)
					if tel, _, _ := cs.telemetrySnapshot(); tel.RTTMs > 0 {
						pillBadge(c, p, fmt.Sprintf("%.0f ms", tel.RTTMs), badgeSuccess)
					}
				} else if cs.isFilesMode() {
					pillBadge(c, p, tr("File Transfer"), badgeAccent)
					if tel, _, _ := cs.telemetrySnapshot(); tel.RTTMs > 0 {
						pillBadge(c, p, fmt.Sprintf("%.0f ms", tel.RTTMs), badgeSuccess)
					}
				} else if !access.Mouse && !access.Keyboard {
					pillBadge(c, p, "View only", badgeNeutral)
				} else if !stageStatus.Visible {
					if meta := compactSessionMeta(cs); meta != "" {
						ui.Box(c).Padding(2, 7).Radius(999).Background(p.SurfaceSubtle).Shrink(0).Children(func() {
							ui.Text(c, meta).FontSize(10.5).TextColor(p.TextMuted).SingleLine()
						})
					}
				}
			}
			ui.Box(c).Grow(1).HeightPercent(100).DragWindow()
			scPrefs, filesTip, diagTip, disconnectTip := a.cachedToolbarShortcuts(cs)
			if cs != nil && !cs.isNonDesktopMode() {
				access := cs.permissionSnapshot()
				filesReady := cs.filesChannelReady()
				sysOn := cs.audioSystemOn.Load()
				micOn := cs.audioMicOn.Load()

				displayBtn := sessionCompactPillButton(
					c, p, monitorSVG, "Display", "Display settings", true, cs.displayPopoverOpen, false, false,
					func() {
						next := !cs.displayPopoverOpen
						cs.closeAllSessionPopovers()
						cs.displayPopoverOpen = next
					},
				).Tooltip(tr("Display settings"))
				ui.PopoverBase(c, displayBtn, &cs.displayPopoverOpen, func(panel ui.Element) {
					styleSessionPopoverPanel(p, panel, displayBtn)
					cs.renderDisplayPopoverContent(c, p)
				})

				soundBtn := sessionCompactPillButton(
					c, p, volumeSVG, "Sound", "Audio settings", true, cs.audioPopoverOpen || sysOn || micOn, false, false,
					func() {
						next := !cs.audioPopoverOpen
						cs.closeAllSessionPopovers()
						cs.audioPopoverOpen = next
					},
				).Tooltip(tr("Audio settings"))
				ui.PopoverBase(c, soundBtn, &cs.audioPopoverOpen, func(panel ui.Element) {
					styleSessionPopoverPanel(p, panel, soundBtn)
					cs.renderAudioPopoverContent(c, p, access, scPrefs, sysOn, micOn)
				})

				actionsBtn := sessionCompactPillButton(
					c, p, slidersSVG, "Controls", "Control actions", true, cs.actionsPopoverOpen, false, false,
					func() {
						next := !cs.actionsPopoverOpen
						cs.closeAllSessionPopovers()
						cs.actionsPopoverOpen = next
					},
				).Tooltip(tr("Control actions"))
				ui.PopoverBase(c, actionsBtn, &cs.actionsPopoverOpen, func(panel ui.Element) {
					styleSessionPopoverPanel(p, panel, actionsBtn)
					cs.renderActionsPopoverContent(c, p, access, scPrefs)
				})

				sessionCompactPillButton(
					c, p, fileUploadSVG, "Files", "File Transfer", false, cs.isFileManagerOpen(), false, !filesReady || !access.Files,
					func() {
						cs.closeAllSessionPopovers()
						cs.toggleFileManager()
					},
				).Tooltip(filesTip)

				sessionCompactPillButton(
					c, p, activitySVG, "Diagnostics", "Diagnostics / PIN", false, cs.diagnosticsOpen.Load(), false, false,
					func() {
						cs.closeAllSessionPopovers()
						cs.diagnosticsOpen.Store(!cs.diagnosticsOpen.Load())
					},
				).Tooltip(diagTip)
			}
			sessionCompactPillButton(
				c, p, nil, "Disconnect", "Disconnect", false, false, true, false,
				func() {
					if cs != nil {
						cs.closeAllSessionPopovers()
					}
					a.closeSession()
				},
			).Tooltip(disconnectTip)
		})
}

func clampSegmentedIndex(index, count int) int {
	if count <= 0 || index < 0 || index >= count {
		return 0
	}
	return index
}

func (cs *controllerSession) clampedVideoCodecIndex(count int) int {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	clamped := clampSegmentedIndex(cs.videoCodecIndex, count)
	if cs.videoCodecIndex != clamped {
		cs.videoCodecIndex = clamped
	}
	return clamped
}

func (cs *controllerSession) setVideoCodecIndex(index int) {
	cs.mu.Lock()
	cs.videoCodecIndex = clampSegmentedIndex(index, len(cs.videoCodecChoices))
	cs.mu.Unlock()
}

func (cs *controllerSession) reconcileVideoCodecIndex(activeCodec protocol.VideoCodec) {
	choices := cs.videoCodecChoicesSnapshot()
	if len(choices) == 0 {
		cs.setVideoCodecIndex(0)
		return
	}
	if cs.preferredVideoCodec != "" && cs.preferredVideoCodec != protocol.VideoCodecAuto {
		for index, choice := range choices {
			if choice == cs.preferredVideoCodec {
				cs.setVideoCodecIndex(index)
				return
			}
		}
		if activeCodec != "" && activeCodec != protocol.VideoCodecAuto {
			for index, choice := range choices {
				if choice == activeCodec {
					cs.preferredVideoCodec = activeCodec
					cs.setVideoCodecIndex(index)
					return
				}
			}
		}
		cs.preferredVideoCodec = protocol.VideoCodecAuto
	}
	cs.setVideoCodecIndex(0)
}
