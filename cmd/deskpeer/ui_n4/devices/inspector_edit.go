package devices

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/ui/desktop/kit"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

func renderInspectorEditForm(c *ui.Context, tok styles.Tokens, st uibridge.AppState, dev uibridge.DeviceSummary, act uibridge.Actions, reduceMotion bool) {
	save := func() {
		act.SaveInspector(dev.ID)
	}
	ui.Column(c).WidthPercent(100).Gap(8).Grow(1).MinHeight(0).Children(func() {
		ui.Scroll(c).Grow(1).WidthPercent(100).MinHeight(0).Children(func() {
			ui.Column(c).WidthPercent(100).Gap(8).Padding(0, 2, 4, 2).Children(func() {
				ui.Text(c, act.Translate("Device Alias")).FontSize(styles.TextXS).FontWeight(600).TextColor(tok.ColorTextMuted)
				kit.TextField(c, tok, st.Connect.InspectorName, kit.TextFieldOpts{
					Label:       act.Translate("Device Alias"),
					Placeholder: act.Translate("Enter device alias"),
					Height:      34,
					OnChange:    act.SetInspectorName,
					OnSubmit:    save,
				})

				ui.Text(c, act.Translate("Device Group")).FontSize(styles.TextXS).FontWeight(600).TextColor(tok.ColorTextMuted)
				kit.TextField(c, tok, st.Connect.InspectorGroup, kit.TextFieldOpts{
					Label:       act.Translate("Device Group"),
					Placeholder: act.Translate("e.g. Studio / Office"),
					Height:      34,
					OnChange:    act.SetInspectorGroup,
					OnSubmit:    save,
				})

				if !dev.IsWoLRelay {
					renderN4InspectorMACSection(c, tok, st, dev, act, reduceMotion, save)
					renderN4InspectorPolicySection(c, tok, st, act, reduceMotion)
				}
			})
		})

		ui.Row(c).WidthPercent(100).Gap(8).Justify(ui.End).Shrink(0).Children(func() {
			kit.KeycapButton(c, tok, act.Translate("Cancel"), kit.ButtonOpts{Height: 34, ReduceMotion: reduceMotion}, act.CancelEditInspector)
			kit.PrimaryButton(c, tok, act.Translate("Save"), kit.ButtonOpts{
				Height:       34,
				Disabled:     st.Connect.InspectorSaving,
				ReduceMotion: reduceMotion,
			}, save)
		})
	})
}

func renderN4InspectorMACSection(c *ui.Context, tok styles.Tokens, st uibridge.AppState, dev uibridge.DeviceSummary, act uibridge.Actions, reduceMotion bool, onSubmit func()) {
	ui.Text(c, act.Translate("Wake-on-LAN MAC")).FontSize(styles.TextXS).FontWeight(600).TextColor(tok.ColorTextMuted)
	kit.SegmentedGroove(c, tok, []kit.SegmentItem{
		{Label: act.Translate("Auto-detect")},
		{Label: act.Translate("Manual input")},
	}, st.Connect.InspectorMACMode, true, false, reduceMotion, act.SetInspectorMACMode)

	if st.Connect.InspectorMACMode == 1 {
		kit.TextField(c, tok, st.Connect.InspectorMAC, kit.TextFieldOpts{
			Label:       act.Translate("Wake-on-LAN MAC"),
			Placeholder: "AA:BB:CC:DD:EE:FF",
			Height:      34,
			OnChange:    act.SetInspectorMAC,
			OnSubmit:    onSubmit,
		})
		return
	}

	if len(dev.MACCandidates) > 0 {
		if len(dev.MACCandidates) > 1 {
			ui.Text(c, act.Translate("Select a detected network adapter")).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted)
		}
		ui.Column(c).WidthPercent(100).Gap(6).Children(func() {
			for _, cand := range dev.MACCandidates {
				mc := cand
				selected := strings.EqualFold(strings.TrimSpace(st.Connect.InspectorMAC), strings.TrimSpace(mc.MAC))
				renderN4MACCandidateRow(c, tok, mc, selected, act)
			}
		})
		return
	}

	savedMAC := strings.TrimSpace(st.Connect.InspectorMAC)
	if savedMAC == "" {
		savedMAC = strings.TrimSpace(dev.WakeMAC)
	}
	kit.Groove(c, tok, 8, 10, 4, styles.RadiusSM, func() {
		if savedMAC != "" {
			ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, savedMAC).FontSize(styles.TextSM).FontWeight(600).TextColor(tok.ColorTextPrimary).SingleLine()
				ui.Box(c).Grow(1)
				kit.StatusPill(c, tok, act.Translate("Auto-detected"), styles.ToneAccent, false)
			})
			ui.Text(c, act.Translate("Switch to Manual input to enter a MAC address")).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted)
		} else {
			ui.Text(c, act.Translate("Waiting for device to report MAC address")).FontSize(styles.TextXS).FontWeight(600).TextColor(tok.ColorTextSecondary)
			ui.Text(c, act.Translate("Switch to Manual input to enter a MAC address")).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted)
		}
	})
}

func renderN4MACCandidateRow(c *ui.Context, tok styles.Tokens, mc uibridge.DeviceMACCandidate, selected bool, act uibridge.Actions) {
	title := strings.TrimSpace(mc.Interface)
	if title == "" {
		title = act.Translate("Auto-detected")
	}
	kit.ListRow(c, tok, title+" "+mc.MAC, selected, func() {
		act.SetInspectorMAC(mc.MAC)
	}, func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, title).FontSize(styles.TextSM).FontWeight(600).TextColor(tok.ColorTextPrimary).SingleLine().TruncateMiddle()
				if mc.Wired {
					kit.StatusPill(c, tok, act.Translate("Wired"), styles.ToneSuccess, false)
				} else if strings.TrimSpace(mc.Interface) != "" {
					kit.StatusPill(c, tok, act.Translate("Wireless"), styles.ToneNeutral, false)
				}
				if mc.Primary {
					kit.StatusPill(c, tok, act.Translate("Primary"), styles.ToneAccent, false)
				}
			})
			sub := mc.MAC
			if strings.TrimSpace(mc.IPv4) != "" {
				sub += " · " + mc.IPv4
			}
			ui.Text(c, sub).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted).SingleLine().TruncateMiddle()
		})
	})
}

func renderN4InspectorPolicySection(c *ui.Context, tok styles.Tokens, st uibridge.AppState, act uibridge.Actions, reduceMotion bool) {
	ui.Text(c, act.Translate("Auth Policy")).FontSize(styles.TextXS).FontWeight(600).TextColor(tok.ColorTextMuted)
	idx := 0
	switch strings.ToLower(strings.TrimSpace(st.Connect.InspectorPolicy)) {
	case "pin":
		idx = 1
	case "attended":
		idx = 2
	}
	kit.SegmentedGroove(c, tok, []kit.SegmentItem{
		{Label: act.Translate("Trusted")},
		{Label: act.Translate("PIN Required")},
		{Label: act.Translate("Attended Approval")},
	}, idx, true, false, reduceMotion, func(i int) {
		switch i {
		case 1:
			act.SetInspectorPolicy("pin")
		case 2:
			act.SetInspectorPolicy("attended")
		default:
			act.SetInspectorPolicy("trusted")
		}
	})
}
