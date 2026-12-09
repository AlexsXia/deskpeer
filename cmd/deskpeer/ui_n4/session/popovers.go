package session

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/ui/desktop/icons"
	"syngnat.top/deskpeer/internal/ui/desktop/kit"
	"syngnat.top/deskpeer/internal/ui/desktop/motion"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

func renderOpenPopover(c *ui.Context, tok styles.Tokens, st uibridge.SessionState, act uibridge.SessionActions, reduceMotion bool) {
	if st.OpenPopover == "" {
		return
	}
	ui.Box(c).Key("session-pop-dismiss").Absolute().Left(0).Top(0).Right(0).Bottom(0).ZIndex(10).OnClick(act.ClosePopovers)
	width := float32(296)
	if st.OpenPopover == "display" {
		width = 372
	}
	renderPopBody := func(pop ui.Element) {
		motion.ApplyPopoverTransition(pop, "session-pop:"+st.OpenPopover, reduceMotion).Children(func() {
			kit.HeroCard(c, tok, 12, 14, 10, func() {
				switch st.OpenPopover {
				case "display":
					ui.Scroll(c).WidthPercent(100).MaxHeight(640).Children(func() {
						ui.Column(c).WidthPercent(100).Gap(8).Children(func() {
							renderDisplayPopover(c, tok, st, act, reduceMotion)
						})
					})
				case "audio":
					ui.Text(c, act.Translate("Audio & microphone")).FontSize(styles.TextSM).FontWeight(700).TextColor(tok.ColorTextPrimary)
					kit.ToggleRow(c, tok, act.Translate("Remote sound"), "", st.AudioEnabled, false, reduceMotion, act.ToggleAudio)
					kit.ToggleRow(c, tok, act.Translate("Microphone"), st.MicLabel, st.MicEnabled, !st.MicSupported, reduceMotion, act.ToggleMic)
				case "actions":
					ui.Scroll(c).WidthPercent(100).MaxHeight(640).Children(func() {
						ui.Column(c).WidthPercent(100).Gap(8).Children(func() {
							ui.Text(c, act.Translate("Remote actions")).FontSize(styles.TextSM).FontWeight(700).TextColor(tok.ColorTextPrimary)
							kit.KeycapButton(c, tok, act.Translate("Show All Windows"), kit.ButtonOpts{Icon: icons.AllWindows, FullWidth: true, Height: 34, Disabled: !st.KeyboardAllowed, ReduceMotion: reduceMotion}, act.SendShowAllWindows)
							kit.KeycapButton(c, tok, act.Translate("Show Desktop"), kit.ButtonOpts{Icon: icons.ShowDesktop, FullWidth: true, Height: 34, Disabled: !st.KeyboardAllowed, ReduceMotion: reduceMotion}, act.SendShowDesktop)
							kit.KeycapButton(c, tok, "Ctrl + Alt + Del", kit.ButtonOpts{Icon: icons.Keyboard, FullWidth: true, Height: 34, Disabled: !st.KeyboardAllowed, ReduceMotion: reduceMotion}, act.SendCtrlAltDel)
							kit.KeycapButton(c, tok, act.Translate("Lock remote screen"), kit.ButtonOpts{Icon: icons.Lock, FullWidth: true, Height: 34, Disabled: !st.KeyboardAllowed, ReduceMotion: reduceMotion}, act.SendLockScreen)
							kit.ToggleRow(c, tok, act.Translate("Clipboard sync"), "", st.ClipboardSync, false, reduceMotion, act.ToggleClipboardSync)
							if st.SwapCmdCtrlVisible {
								kit.ToggleRow(c, tok, act.Translate("Cmd↔Ctrl"), act.Translate("Swap Command and Control keys across macOS and Windows/Linux."), st.SwapCmdCtrl, false, reduceMotion, act.ToggleSwapCmdCtrl)
							}
							if st.CanAddGuestDevice {
								addLbl := act.Translate("Add to My devices")
								if st.AddGuestBusy {
									addLbl = act.Translate("Waiting for host…")
								}
								kit.PrimaryButton(c, tok, addLbl, kit.ButtonOpts{
									Icon:         icons.Plus,
									Height:       32,
									FullWidth:    true,
									Disabled:     st.AddGuestBusy,
									ReduceMotion: reduceMotion,
								}, act.RequestAddGuestDevice)
								kit.Divider(c, tok)
							}
							lockSub := act.Translate("Lock the remote screen automatically when this session disconnects.")
							if !st.KeyboardAllowed {
								lockSub = act.Translate("Permission off")
							}
							kit.ToggleRow(c, tok, act.Translate("Auto-lock on disconnect"), lockSub, st.LockOnDisconnect, !st.KeyboardAllowed, reduceMotion, act.ToggleLockOnDisconnect)
							if st.PrivacyAvail {
								kit.ToggleRow(c, tok, act.Translate("Privacy curtain"), "", st.PrivacyCurtain, false, reduceMotion, act.TogglePrivacy)
							}
							renderGamingControlsSection(c, tok, st, act, reduceMotion)
						})
					})
				}
			})
		})
	}
	if st.FullscreenChromeHidden && st.FullscreenChromePeek {
		_, winH := c.Size()
		switch st.FullscreenHandleEdge {
		case uibridge.FullscreenHandleEdgeLeft:
			topY := uibridge.FullscreenSideCapsuleTop(st.FullscreenHandlePos, winH, 368)
			renderPopBody(ui.Box(c).Absolute().Left(248).Top(topY).Width(width).ZIndex(11))
			return
		case uibridge.FullscreenHandleEdgeRight:
			topY := uibridge.FullscreenSideCapsuleTop(st.FullscreenHandlePos, winH, 368)
			renderPopBody(ui.Box(c).Absolute().Right(248).Top(topY).Width(width).ZIndex(11))
			return
		default:
			ui.Column(c).Absolute().Top(50).Left(0).Right(0).AlignItems(ui.Center).ZIndex(11).PassThrough().Children(func() {
				renderPopBody(ui.Box(c).Width(width))
			})
			return
		}
	}
	topOffset := float32(46)
	if st.Agent.Active {
		topOffset = 90
	}
	renderPopBody(ui.Box(c).Absolute().Top(topOffset).Right(14).Width(width).ZIndex(11))
}

func renderDisplayPopover(c *ui.Context, tok styles.Tokens, st uibridge.SessionState, act uibridge.SessionActions, reduceMotion bool) {
	ui.Text(c, act.Translate("Display & quality")).FontSize(styles.TextSM).FontWeight(700).TextColor(tok.ColorTextPrimary)

	for _, m := range st.Monitors {
		mon := m
		kit.ListRow(c, tok, mon.Label, mon.Active, func() { act.SelectMonitor(mon.Index) }, func() {
			ui.Text(c, mon.Label).FontSize(styles.TextSM).FontWeight(650).TextColor(tok.ColorTextPrimary).Grow(1)
			if mon.Active {
				ui.Icon(c, icons.SVG(icons.Check)).Size(14, 14).TextColor(tok.ColorSuccess)
			}
		})
	}

	renderSessionScalingSection(c, tok, st, act, reduceMotion)

	ui.Column(c).WidthPercent(100).Gap(4).Children(func() {
		ui.Text(c, act.Translate("Frame rate")).FontSize(styles.TextXS).FontWeight(600).TextColor(tok.ColorTextSecondary)
		kit.SegmentedGroove(c, tok, []kit.SegmentItem{
			{Label: "30"}, {Label: "60"}, {Label: "90"}, {Label: "120"},
		}, st.SelectedFPSIdx, true, false, reduceMotion, act.SetFPSIdx)
	})

	if len(st.Resolutions) > 0 {
		ui.Column(c).WidthPercent(100).Gap(4).Children(func() {
			ui.Text(c, act.Translate("Resolution")).FontSize(styles.TextXS).FontWeight(600).TextColor(tok.ColorTextSecondary)
			items := make([]kit.SegmentItem, len(st.Resolutions))
			for i, name := range st.Resolutions {
				items[i] = kit.SegmentItem{Label: name}
			}
			kit.SegmentedGroove(c, tok, items, st.SelectedResIdx, true, false, reduceMotion, act.SetResolutionIdx)
		})
	}

	if len(st.CodecOptions) > 1 {
		ui.Column(c).WidthPercent(100).Gap(4).Children(func() {
			ui.Text(c, act.Translate("Codec")).FontSize(styles.TextXS).FontWeight(600).TextColor(tok.ColorTextSecondary)
			items := make([]kit.SegmentItem, len(st.CodecOptions))
			for i, name := range st.CodecOptions {
				items[i] = kit.SegmentItem{Label: name}
			}
			kit.SegmentedGroove(c, tok, items, st.SelectedCodecIdx, true, false, reduceMotion, act.SetCodecIdx)
		})
	}

	if len(st.DecoderOptions) > 0 {
		ui.Column(c).WidthPercent(100).Gap(4).Children(func() {
			ui.Text(c, act.Translate("Decoder")).FontSize(styles.TextXS).FontWeight(600).TextColor(tok.ColorTextSecondary)
			items := make([]kit.SegmentItem, len(st.DecoderOptions))
			for i, name := range st.DecoderOptions {
				items[i] = kit.SegmentItem{Label: name}
			}
			kit.SegmentedGroove(c, tok, items, st.SelectedDecoderIdx, true, false, reduceMotion, act.SetDecoderIdx)
		})
	}

	renderSessionEncoderSpeedSection(c, tok, st, act, reduceMotion)

	renderSessionBitrateGroove(c, tok, st, act, reduceMotion)

	sharpSub := act.Translate("Full-chroma VP9 for crisp text on P2P.")
	if st.SharpTextDisabled {
		sharpSub = act.Translate("Disabled on TURN relay")
	}
	kit.ToggleRow(c, tok, act.Translate("Sharp Text (4:4:4)"), sharpSub, st.SharpText444 && !st.SharpTextDisabled, st.SharpTextDisabled, reduceMotion, act.ToggleSharpText444)

	renderSessionTURNNodeSection(c, tok, st, act, reduceMotion)
}

func renderSessionScalingSection(c *ui.Context, tok styles.Tokens, st uibridge.SessionState, act uibridge.SessionActions, reduceMotion bool) {
	ui.Column(c).WidthPercent(100).Gap(4).Children(func() {
		ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Text(c, act.Translate("Scaling")).FontSize(styles.TextXS).FontWeight(600).TextColor(tok.ColorTextSecondary)
			ui.Box(c).Grow(1)
			kit.KeycapButton(c, tok, act.Translate("Fit window"), kit.ButtonOpts{
				Height:       24,
				ReduceMotion: reduceMotion,
			}, act.SnapWindowToAspect).Tooltip(act.Translate("Trim empty black bars by resizing the window to match the remote display aspect ratio."))
		})
		kit.SegmentedGroove(c, tok, []kit.SegmentItem{
			{Label: act.Translate("Fit")},
			{Label: act.Translate("Fill")},
			{Label: act.Translate("1:1")},
		}, st.FitMode, true, false, reduceMotion, act.SetFitMode)
	})
}

func renderSessionEncoderSpeedSection(c *ui.Context, tok styles.Tokens, st uibridge.SessionState, act uibridge.SessionActions, reduceMotion bool) {
	if len(st.EncoderSpeedOptions) == 0 {
		return
	}
	ui.Column(c).WidthPercent(100).Gap(4).Children(func() {
		ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Text(c, act.Translate("Encoder speed")).FontSize(styles.TextXS).FontWeight(600).TextColor(tok.ColorTextSecondary)
			ui.Box(c).Grow(1)
			if st.SelectedEncoderSpeedIdx == 0 && st.ActiveEncoderSpeedLabel != "" {
				kit.StatusPill(c, tok, act.Translate("Auto")+" · "+st.ActiveEncoderSpeedLabel, styles.ToneNeutral, false)
			}
		})
		items := make([]kit.SegmentItem, len(st.EncoderSpeedOptions))
		for i, name := range st.EncoderSpeedOptions {
			items[i] = kit.SegmentItem{Label: name}
		}
		kit.SegmentedGroove(c, tok, items, st.SelectedEncoderSpeedIdx, true, false, reduceMotion, act.SetEncoderSpeedIdx)
		ui.Text(c, act.Translate("Auto picks by the remote computer's CPU and steps down if encoding can't keep up.")).
			FontSize(styles.TextXS).TextColor(tok.ColorTextSecondary)
	})
}

func renderSessionTURNNodeSection(c *ui.Context, tok styles.Tokens, st uibridge.SessionState, act uibridge.SessionActions, reduceMotion bool) {
	if len(st.TURNNodes) == 0 && !st.ForceRelay {
		return
	}
	kit.Groove(c, tok, 10, 12, 6, styles.RadiusMD, func() {
		ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Text(c, act.Translate("TURN relay node")).FontSize(styles.TextXS).FontWeight(600).TextColor(tok.ColorTextPrimary)
			ui.Box(c).Grow(1)
			if st.TURNProbeBusy {
				kit.StatusPill(c, tok, act.Translate("Probing…"), styles.ToneNeutral, false)
			} else if st.ActiveTURNLabel != "" && st.ForceRelay {
				kit.StatusPill(c, tok, st.ActiveTURNLabel, styles.ToneNeutral, false)
			}
			kit.IconKeycap(c, tok, icons.Refresh, act.Translate("Probe TURN nodes"), 24, true, false, reduceMotion, act.RefreshTURNNodes)
		})

		autoSelected := st.PreferredTURNNode == ""
		kit.ListRow(c, tok, act.Translate("Auto (lowest latency)"), autoSelected, func() {
			act.SelectTURNNode("")
		}, func() {
			ui.Text(c, act.Translate("Auto (lowest latency)")).FontSize(styles.TextXS).FontWeight(600).TextColor(tok.ColorTextPrimary).Grow(1)
			if autoSelected {
				ui.Icon(c, icons.SVG(icons.Check)).Size(13, 13).TextColor(tok.ColorSuccess)
			}
		})

		for _, item := range st.TURNNodes {
			node := item
			kit.ListRow(c, tok, node.Label, node.Selected, func() {
				act.SelectTURNNode(node.Host)
			}, func() {
				ui.Text(c, node.Label).FontSize(styles.TextXS).FontWeight(600).TextColor(tok.ColorTextPrimary).Grow(1).SingleLine()
				if node.Probed {
					if node.Reachable {
						kit.StatusPill(c, tok, fmt.Sprintf("%d ms", node.RTTMs), styles.ToneSuccess, false)
					} else {
						kit.StatusPill(c, tok, act.Translate("Unavailable"), styles.ToneDanger, false)
					}
				}
				if node.Selected {
					ui.Icon(c, icons.SVG(icons.Check)).Size(13, 13).TextColor(tok.ColorSuccess)
				}
			})
		}

		ui.Text(c, act.Translate("Selecting a node reconnects this session via TURN.")).
			FontSize(styles.TextXS).TextColor(tok.ColorTextSecondary)
	})
}

func renderSessionBitrateGroove(c *ui.Context, tok styles.Tokens, st uibridge.SessionState, act uibridge.SessionActions, reduceMotion bool) {
	minVal := st.MinBitrateMbps
	maxVal := st.MaxBitrateMbps
	midVal := st.MidBitrateMbps
	curVal := st.BitrateMbps
	if minVal <= 0 {
		minVal = 1
	}
	if maxVal < minVal {
		maxVal = max(minVal, 100)
	}
	if midVal < minVal || midVal > maxVal {
		midVal = min(16, maxVal)
	}
	if curVal < minVal {
		curVal = midVal
	}

	kit.Groove(c, tok, 10, 12, 8, styles.RadiusMD, func() {
		ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Text(c, act.Translate("Bitrate cap")).FontSize(styles.TextXS).FontWeight(600).TextColor(tok.ColorTextPrimary)
			if st.LinkSpeedLabel != "" {
				kit.StatusPill(c, tok, st.LinkSpeedLabel, styles.ToneNeutral, false)
			}
			kit.IconKeycap(c, tok, icons.Refresh, act.Translate("Re-detect link bandwidth"), 24, true, false, reduceMotion, act.RefreshLinkSpeed)
			ui.Box(c).Grow(1)
			valText := fmt.Sprintf("%d Mbps", curVal)
			if st.BitrateAuto {
				valText = fmt.Sprintf("%s · %dM", act.Translate("Auto"), curVal)
			}
			ui.Text(c, valText).FontSize(styles.TextSM).FontWeight(700).TextColor(tok.ColorTextPrimary)
		})

		kit.BitrateSlider(c, tok, act.Translate("Bitrate cap"), curVal, minVal, maxVal, midVal, act.ChangeBitrate, act.CommitBitrate)

		type preset struct {
			mbps  int
			label string
			auto  bool
		}
		candidates := []preset{{mbps: 0, label: act.Translate("Auto"), auto: true}}
		var steps []int
		switch {
		case maxVal <= 4:
			for m := minVal; m <= maxVal; m++ {
				steps = append(steps, m)
			}
		case maxVal <= 16:
			steps = []int{4, 8, maxVal}
		default:
			steps = []int{8, 24, 50, maxVal}
		}
		for _, m := range steps {
			if m < minVal || m > maxVal {
				continue
			}
			candidates = append(candidates, preset{mbps: m, label: fmt.Sprintf("%dM", m)})
		}
		ui.Row(c).WidthPercent(100).Gap(6).Children(func() {
			seen := map[int]bool{}
			for _, item := range candidates {
				if !item.auto && seen[item.mbps] {
					continue
				}
				if !item.auto {
					seen[item.mbps] = true
				}
				p := item
				selected := (p.auto && st.BitrateAuto) || (!p.auto && !st.BitrateAuto && curVal == p.mbps)
				if selected {
					kit.PrimaryButton(c, tok, p.label, kit.ButtonOpts{Height: 26, ReduceMotion: reduceMotion}, func() {
						if p.auto {
							act.ResetBitrateAuto()
						} else {
							act.CommitBitrate(p.mbps)
						}
					}).Grow(1)
				} else {
					kit.KeycapButton(c, tok, p.label, kit.ButtonOpts{Height: 26, ReduceMotion: reduceMotion}, func() {
						if p.auto {
							act.ResetBitrateAuto()
						} else {
							act.CommitBitrate(p.mbps)
						}
					}).Grow(1)
				}
			}
		})
	})
}
