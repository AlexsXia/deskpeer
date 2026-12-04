package host

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/ui/desktop/icons"
	"syngnat.top/deskpeer/internal/ui/desktop/kit"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

// RenderActiveBanner draws the D09 main-window red-accent ceramic alert strip while this PC is being controlled.
func RenderActiveBanner(c *ui.Context, tok styles.Tokens, st uibridge.HostState, act uibridge.Actions, reduceMotion bool) {
	if !st.Active {
		return
	}
	title := fmt.Sprintf("%s · %s · %s", act.Translate("Remote session active"), st.ControllerName, st.ElapsedLabel)
	sub := act.Translate("Another device is controlling this PC. You can pause input or disconnect anytime.")
	if st.Paused {
		sub = act.Translate("Remote mouse & keyboard input paused")
	}

	ui.Row(c).WidthPercent(100).Justify(ui.Center).Padding(0, 20, 4, 20).Shrink(0).Children(func() {
		ui.Box(c).WidthPercent(100).MaxWidth(1160).Children(func() {
			kit.Banner(c, tok, icons.ShieldAlert, title, sub, styles.ToneDanger, func() {
				if st.TransportLabel != "" {
					kit.StatusPill(c, tok, st.TransportLabel, styles.ToneNeutral, false)
				}
				pauseLbl := act.Translate("Pause input")
				if st.Paused {
					pauseLbl = act.Translate("Resume input")
				}
				kit.KeycapButton(c, tok, pauseLbl, kit.ButtonOpts{
					Height:       30,
					Disabled:     st.Disconnecting,
					ReduceMotion: reduceMotion,
				}, act.Host.TogglePause)
				kit.KeycapButton(c, tok, act.Translate("Send file…"), kit.ButtonOpts{
					Icon:         icons.FileUpload,
					Height:       30,
					Disabled:     st.Disconnecting,
					ReduceMotion: reduceMotion,
				}, act.Host.SendFile)
				kit.DangerButton(c, tok, st.DisconnectLabel, true, kit.ButtonOpts{
					Height:       30,
					Disabled:     st.Disconnecting,
					ReduceMotion: reduceMotion,
				}, act.Host.Disconnect)
			})
		})
	})
}

// RenderFloatingOverlay draws D09: the always-on-top 660x82 floating ceramic pill and expandable shield console.
func RenderFloatingOverlay(c *ui.Context, tok styles.Tokens, st uibridge.HostState, act uibridge.Actions, reduceMotion bool) {
	statusText := fmt.Sprintf("%s · %s", st.ControllerName, st.ElapsedLabel)
	if st.RTTMs > 0 {
		statusText += fmt.Sprintf(" · %.0fms", st.RTTMs)
	}

	root := ui.Column(c).Fill().Background(tok.ColorCanvasBG)
	styles.ApplySurface(root, tok, styles.SurfaceHero, false, false).Children(func() {
		ui.Row(c).WidthPercent(100).Height(74).Padding(10, 14).Gap(10).AlignItems(ui.Center).Shrink(0).Children(func() {
			ui.Row(c).Grow(1).MinWidth(0).Gap(10).AlignItems(ui.Center).DragWindow().Children(func() {
				badge := ui.Column(c).Width(36).Height(36).Radius(styles.RadiusPill).Center().Shrink(0)
				tp := styles.ResolveTone(tok, styles.ToneDanger)
				badge.Background(tp.BG).Border(1, tp.Border).Children(func() {
					ui.Icon(c, icons.SVG(icons.Shield)).Size(float32(icons.SizeMD), float32(icons.SizeMD)).TextColor(tp.FG)
				})
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, act.Translate("Being controlled")).FontSize(styles.TextSM).FontWeight(600).TextColor(tok.ColorTextPrimary).SingleLine()
					ui.Text(c, statusText).FontSize(styles.TextXS).TextColor(tok.ColorTextSecondary).SingleLine().TruncateMiddle()
				})
			})

			pauseLbl := act.Translate("Pause")
			if st.Paused {
				pauseLbl = act.Translate("Resume")
			}
			kit.KeycapButton(c, tok, pauseLbl, kit.ButtonOpts{
				Height:       32,
				Disabled:     st.Disconnecting,
				ReduceMotion: reduceMotion,
			}, act.Host.TogglePause)
			kit.KeycapButton(c, tok, act.Translate("Send file"), kit.ButtonOpts{
				Icon:         icons.FileUpload,
				Height:       32,
				Disabled:     st.Disconnecting,
				ReduceMotion: reduceMotion,
			}, act.Host.SendFile)

			shieldLbl := act.Translate("Shield")
			if st.ShieldExpanded {
				shieldLbl = act.Translate("Collapse")
			}
			kit.KeycapButton(c, tok, shieldLbl, kit.ButtonOpts{
				Icon:         icons.Shield,
				Height:       32,
				ReduceMotion: reduceMotion,
			}, act.Host.ToggleShieldExpand)

			kit.DangerButton(c, tok, st.DisconnectLabel, true, kit.ButtonOpts{
				Height:       32,
				Disabled:     st.Disconnecting,
				ReduceMotion: reduceMotion,
			}, act.Host.Disconnect)
		})

		if st.ShieldExpanded {
			kit.Divider(c, tok)
			ui.Column(c).WidthPercent(100).Grow(1).Padding(12, 14).Gap(8).Children(func() {
				if st.PrivacySupported {
					kit.ToggleRow(c, tok,
						act.Translate("Privacy curtain"),
						act.Translate("Blank local screens while controlled (press Ctrl+Alt+P to exit)."),
						st.PrivacyCurtain, false, reduceMotion, act.Host.TogglePrivacy,
					)
				}
				kit.ToggleRow(c, tok,
					act.Translate("Local input priority"),
					act.Translate("Pause remote cursor automatically when local mouse or keyboard moves."),
					st.LocalInputPriority, false, reduceMotion, act.Host.ToggleLocalPriority,
				)
			})
		}
	})
}
