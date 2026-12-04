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
		width = 348
	}
	pop := ui.Box(c).Absolute().Top(56).Right(18).Width(width).ZIndex(11)
	motion.ApplyPopoverTransition(pop, "session-pop:"+st.OpenPopover, reduceMotion).Children(func() {
		kit.HeroCard(c, tok, 14, 16, 10, func() {
			switch st.OpenPopover {
			case "display":
				renderDisplayPopover(c, tok, st, act, reduceMotion)
			case "audio":
				ui.Text(c, act.Translate("Audio & microphone")).FontSize(styles.TextSM).FontWeight(700).TextColor(tok.ColorTextPrimary)
				kit.ToggleRow(c, tok, act.Translate("Remote sound"), "", st.AudioEnabled, false, reduceMotion, act.ToggleAudio)
				kit.ToggleRow(c, tok, act.Translate("Microphone"), st.MicLabel, st.MicEnabled, !st.MicSupported, reduceMotion, act.ToggleMic)
			case "actions":
				ui.Text(c, act.Translate("Remote actions")).FontSize(styles.TextSM).FontWeight(700).TextColor(tok.ColorTextPrimary)
				kit.KeycapButton(c, tok, act.Translate("Show All Windows"), kit.ButtonOpts{Icon: icons.AllWindows, FullWidth: true, Height: 34, Disabled: !st.KeyboardAllowed, ReduceMotion: reduceMotion}, act.SendShowAllWindows)
				kit.KeycapButton(c, tok, act.Translate("Show Desktop"), kit.ButtonOpts{Icon: icons.ShowDesktop, FullWidth: true, Height: 34, Disabled: !st.KeyboardAllowed, ReduceMotion: reduceMotion}, act.SendShowDesktop)
				kit.KeycapButton(c, tok, "Ctrl + Alt + Del", kit.ButtonOpts{Icon: icons.Keyboard, FullWidth: true, Height: 34, Disabled: !st.KeyboardAllowed, ReduceMotion: reduceMotion}, act.SendCtrlAltDel)
				kit.KeycapButton(c, tok, act.Translate("Lock remote screen"), kit.ButtonOpts{Icon: icons.Lock, FullWidth: true, Height: 34, Disabled: !st.KeyboardAllowed, ReduceMotion: reduceMotion}, act.SendLockScreen)
				kit.ToggleRow(c, tok, act.Translate("Clipboard sync"), "", st.ClipboardSync, false, reduceMotion, act.ToggleClipboardSync)
				if st.PrivacyAvail {
					kit.ToggleRow(c, tok, act.Translate("Privacy curtain"), "", st.PrivacyCurtain, false, reduceMotion, act.TogglePrivacy)
				}
			}
		})
	})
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

	renderSessionBitrateGroove(c, tok, st, act, reduceMotion)

	sharpSub := act.Translate("Full-chroma VP9 for crisp text on P2P.")
	if st.SharpTextDisabled {
		sharpSub = act.Translate("Disabled on TURN relay")
	}
	kit.ToggleRow(c, tok, act.Translate("Sharp Text (4:4:4)"), sharpSub, st.SharpText444 && !st.SharpTextDisabled, st.SharpTextDisabled, reduceMotion, act.ToggleSharpText444)
}

func renderSessionBitrateGroove(c *ui.Context, tok styles.Tokens, st uibridge.SessionState, act uibridge.SessionActions, reduceMotion bool) {
	minVal := st.MinBitrateMbps
	maxVal := st.MaxBitrateMbps
	midVal := st.MidBitrateMbps
	curVal := st.BitrateMbps
	if minVal <= 0 {
		minVal = 4
	}
	if maxVal < minVal {
		maxVal = 100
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
		candidates := []preset{
			{mbps: 0, label: act.Translate("Auto"), auto: true},
			{mbps: min(maxVal, 8), label: "8M"},
			{mbps: min(maxVal, 24), label: "24M"},
			{mbps: min(maxVal, 50), label: "50M"},
			{mbps: maxVal, label: fmt.Sprintf("%dM", maxVal)},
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
