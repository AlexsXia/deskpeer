package devices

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

func renderCarouselView(c *ui.Context, tok styles.Tokens, st uibridge.AppState, act uibridge.Actions, reduceMotion bool) {
	activeIdx := activeDeviceIndex(st.Devices, st.SelectedDeviceID)

	ui.Column(c).WidthPercent(100).Grow(1).MinHeight(0).Padding(0, 20).Children(func() {
		kit.DeviceCarousel(c, tok, len(st.Devices), activeIdx, reduceMotion, func(next int) {
			if next >= 0 && next < len(st.Devices) {
				act.SelectDevice(st.Devices[next].ID)
			}
		}, func(idx int, pose motion.CarouselSlotPose) {
			dev := st.Devices[idx]
			if pose.Role == motion.SlotCenterHero {
				renderCenterHeroCard(c, tok, st, dev, act, reduceMotion)
			} else {
				renderWingCard(c, tok, dev, pose, act, reduceMotion)
			}
		})
	})
}

func renderCenterHeroCard(c *ui.Context, tok styles.Tokens, st uibridge.AppState, dev uibridge.DeviceSummary, act uibridge.Actions, reduceMotion bool) {
	kit.HeroCard(c, tok, 16, 16, 12, func() {
		statusLbl := act.Translate("Offline")
		if dev.Online {
			statusLbl = act.Translate("Online")
			if st.Signal.RTTMs > 0 {
				statusLbl = fmt.Sprintf("%s · %dms", statusLbl, st.Signal.RTTMs)
			}
		}
		specLbl := formatPlatformSpec(dev)
		kit.DevicePreviewStage(c, tok, kit.DevicePreviewOpts{
			Bitmap:      dev.Preview,
			Height:      164,
			Online:      dev.Online,
			StatusLabel: statusLbl,
			SpecLabel:   specLbl,
			Platform:    strings.ToUpper(dev.Platform),
			Caption:     dev.LastIP,
		})

		// Recessed 4-column telemetry strip matching D01
		pathTone := styles.ToneNeutral
		if dev.Online {
			pathTone = styles.ToneSuccess
		}
		codecLbl := strings.ToUpper(strings.TrimSpace(dev.PreferredCodec))
		if codecLbl == "" {
			codecLbl = "AUTO"
		}
		kit.TelemetryStrip(c, tok, []kit.KVItem{
			{Label: act.Translate("Transport"), Value: st.Signal.TransportLabel, Tone: pathTone},
			{Label: act.Translate("Platform"), Value: displayPlatform(dev.Platform)},
			{Label: act.Translate("Codec"), Value: codecLbl},
			{Label: act.Translate("Policy"), Value: displayAuthPolicy(dev.AuthPolicy, act)},
		})

		// Identity & favorite / code header
		ui.Row(c).WidthPercent(100).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
					ui.Text(c, dev.Name).FontSize(styles.TextLG).FontWeight(600).TextColor(tok.ColorTextPrimary).SingleLine().TruncateMiddle()
					if dev.IsLocal {
						kit.StatusPill(c, tok, act.Translate("This PC"), styles.ToneAccent, false)
					} else if dev.Group != "" {
						kit.StatusPill(c, tok, dev.Group, styles.ToneNeutral, false)
					}
				})
				meta := dev.LastSeenLabel
				if dev.DeviceCode != "" {
					meta = fmt.Sprintf("%s · %s", dev.DeviceCode, meta)
				}
				ui.Text(c, meta).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted).SingleLine().TruncateMiddle()
			})

			favIc := icons.Star
			if dev.Favorite {
				favIc = icons.StarFilled
			}
			kit.IconKeycap(c, tok, favIc, act.Translate("Favorite"), 32, false, dev.Favorite, reduceMotion, func() {
				act.ToggleFavoriteDevice(dev.ID)
			})
			if !dev.Online && dev.WakeMAC != "" {
				kit.IconKeycap(c, tok, icons.Power, act.Translate("Wake-on-LAN"), 32, false, false, reduceMotion, func() {
					act.WakeDevice(dev.ID)
				})
			}
			kit.IconKeycap(c, tok, icons.Trash, act.Translate("Remove device"), 32, false, false, reduceMotion, func() {
				act.RequestDeleteDevice(dev.ID)
			})
		})

		if !dev.IsLocal && dev.Controllable {
			kit.SegmentedGroove(c, tok, []kit.SegmentItem{
				{Label: act.Translate("Remote Desktop"), Icon: icons.Monitor},
				{Label: act.Translate("Agent CLI"), Icon: icons.Cpu},
				{Label: act.Translate("Remote Shell"), Icon: icons.Terminal},
			}, st.Connect.SessionKind, true, false, reduceMotion, act.SetSessionKind)
		}

		// Optional inline Unattended PIN row
		if st.Connect.UnattendedMode && !dev.IsLocal {
			pinWrap := ui.Box(c).WidthPercent(100)
			motion.ApplyCollapseTransition(pinWrap, "carousel-pin-field", reduceMotion).Children(func() {
				showPIN := st.Connect.ShowPIN
				kit.TextField(c, tok, st.Connect.UnattendedPIN, kit.TextFieldOpts{
					Label:       act.Translate("6-digit PIN"),
					Placeholder: act.Translate("Enter 6-digit unattended PIN"),
					Icon:        icons.Key,
					Height:      34,
					Password:    true,
					ShowSecret:  &showPIN,
					MaxLength:   6,
					HasError:    st.Connect.AuthError != "",
					OnChange:    act.SetUnattendedPIN,
					OnSubmit: func() {
						act.ConnectDevice(dev.ID)
					},
				})
				if showPIN != st.Connect.ShowPIN {
					act.SetShowUnattendedPIN(showPIN)
				}
			})
		}

		// Bottom Action Row: Mode groove + Primary Obsidian CTA
		ui.Row(c).WidthPercent(100).Gap(10).AlignItems(ui.Center).Children(func() {
			modeIdx := 0
			if st.Connect.UnattendedMode {
				modeIdx = 1
			}
			kit.SegmentedGroove(c, tok, []kit.SegmentItem{
				{Label: act.Translate("Manual")},
				{Label: act.Translate("PIN"), Icon: icons.Key},
			}, modeIdx, false, false, reduceMotion, func(idx int) {
				act.SetUnattendedMode(idx == 1)
			})

			canConnect := dev.Online && dev.Controllable && !dev.IsLocal && !st.Busy
			ctaLabel := act.Translate("Connect now")
			if st.Connect.SessionKind == 1 {
				ctaLabel = act.Translate("Connect Agent CLI")
			} else if st.Connect.SessionKind == 2 {
				ctaLabel = act.Translate("Connect Remote Shell")
			}
			if dev.IsLocal {
				ctaLabel = act.Translate("Local device")
			} else if !dev.Online {
				ctaLabel = act.Translate("Offline")
			} else if st.Busy {
				ctaLabel = act.Translate("Connecting…")
			}
			ui.Box(c).Grow(1).Children(func() {
				kit.PrimaryButton(c, tok, ctaLabel, kit.ButtonOpts{
					Icon:         icons.Play,
					Height:       38,
					Radius:       styles.RadiusMD,
					Disabled:     !canConnect,
					FullWidth:    true,
					ReduceMotion: reduceMotion,
				}, func() {
					act.ConnectDevice(dev.ID)
				})
			})
		})
	}).Fill()
}

func renderWingCard(c *ui.Context, tok styles.Tokens, dev uibridge.DeviceSummary, pose motion.CarouselSlotPose, act uibridge.Actions, reduceMotion bool) {
	compact := pose.Role == motion.SlotRearLeft || pose.Role == motion.SlotRearRight
	btn := ui.ButtonBase(c).
		Label(dev.Name).
		Fill().
		Radius(styles.RadiusXL).
		Padding(14).
		Gap(10)
	motion.ApplyPressScale(btn, btn.Pressed(), reduceMotion)
	motion.ApplySurfaceTransition(btn, reduceMotion)
	styles.ApplySurface(btn, tok, styles.SurfaceRaised, btn.Hovered(), false).Children(func() {
		ui.Column(c).Fill().Gap(10).Children(func() {
			previewH := float32(190)
			if compact {
				previewH = 152
			}
			statusLbl := act.Translate("Offline")
			if dev.Online {
				statusLbl = act.Translate("Online")
			}
			kit.DevicePreviewStage(c, tok, kit.DevicePreviewOpts{
				Bitmap:      dev.Preview,
				Height:      previewH,
				Online:      dev.Online,
				StatusLabel: statusLbl,
				SpecLabel:   displayPlatform(dev.Platform),
				Platform:    strings.ToUpper(dev.Platform),
				Compact:     true,
			})
			ui.Column(c).WidthPercent(100).Gap(4).Children(func() {
				ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, dev.Name).FontSize(styles.TextMD).FontWeight(600).TextColor(tok.ColorTextPrimary).Grow(1).SingleLine().TruncateMiddle()
					tone := styles.ToneNeutral
					lbl := act.Translate("Offline")
					if dev.Online {
						tone = styles.ToneSuccess
						lbl = act.Translate("Ready")
					}
					kit.StatusPill(c, tok, lbl, tone, true)
				})
				sub := displayPlatform(dev.Platform)
				if dev.Group != "" {
					sub += " · " + dev.Group
				}
				ui.Text(c, sub).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted).SingleLine().TruncateMiddle()
			})
			ui.Box(c).Grow(1)
			ui.Text(c, act.Translate("Click to focus")).FontSize(styles.TextXS).FontWeight(500).TextColor(tok.ColorTextSecondary)
		})
	})
	if btn.Clicked() {
		act.SelectDevice(dev.ID)
	}
}
