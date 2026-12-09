package host

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/ui/desktop/icons"
	"syngnat.top/deskpeer/internal/ui/desktop/kit"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

// RenderPostGuestBanner shows a dismissible bar after ending a temporary remote session,
// offering one-click request to add the remote PC to My Devices.
func RenderPostGuestBanner(c *ui.Context, tok styles.Tokens, st uibridge.AppState, act uibridge.Actions, reduceMotion bool) {
	p := st.PostGuestPrompt
	if !p.Visible {
		return
	}
	ui.Column(c).WidthPercent(100).Padding(0, 20, 8, 20).Shrink(0).Children(func() {
		kit.GrooveRow(c, tok, 10, 14, 10, styles.RadiusMD, func() {
			ui.Icon(c, icons.SVG(icons.Plus)).Size(float32(icons.SizeMD), float32(icons.SizeMD)).TextColor(tok.ColorTextPrimary).Shrink(0)
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				msg := fmt.Sprintf(act.Translate("You just controlled %s via a temporary code. Add it to My devices for one-click access next time?"), p.TargetName)
				if !st.SignedIn {
					msg = fmt.Sprintf(act.Translate("You just controlled %s via a temporary code. Sign in to save it to My devices for next time."), p.TargetName)
				}
				ui.Text(c, msg).FontSize(styles.TextSM).FontWeight(600).TextColor(tok.ColorTextPrimary)
				if p.StatusText != "" {
					ui.Text(c, p.StatusText).FontSize(styles.TextXS).TextColor(tok.ColorTextSecondary)
				}
			})
			if st.SignedIn {
				btnLbl := act.Translate("Request to add")
				if p.Requesting {
					btnLbl = act.Translate("Waiting for host…")
				}
				kit.PrimaryButton(c, tok, btnLbl, kit.ButtonOpts{
					Icon:         icons.Plus,
					Height:       30,
					Disabled:     p.Requesting,
					ReduceMotion: reduceMotion,
				}, act.RequestPostGuestAdd)
			} else {
				kit.PrimaryButton(c, tok, act.Translate("Sign in"), kit.ButtonOpts{
					TrailingIcon: icons.ArrowRight,
					Height:       30,
					ReduceMotion: reduceMotion,
				}, func() {
					act.DismissPostGuestPrompt()
					act.SelectTab(uibridge.TabPrimary)
				})
			}
			kit.KeycapButton(c, tok, act.Translate("Not now"), kit.ButtonOpts{
				Height:       30,
				ReduceMotion: reduceMotion,
			}, act.DismissPostGuestPrompt)
		})
	})
}

// RenderAddExternalModal draws the N4 modal for manually adding an external device by 9-digit permanent code + optional PIN.
func RenderAddExternalModal(c *ui.Context, tok styles.Tokens, st uibridge.AppState, act uibridge.Actions, reduceMotion bool) {
	m := st.AddExternal
	if !m.Open {
		return
	}
	kit.ModalOverlay(c, tok, act.Translate("Add external device"), true, act.CloseAddExternal, func() {
		ui.Box(c).Width(476).MaxWidthPercent(94).Children(func() {
			kit.HeroCard(c, tok, 20, 22, 12, func() {
				ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(10).Children(func() {
					badge := ui.Column(c).Width(34).Height(34).Radius(styles.RadiusMD).Center().Shrink(0)
					styles.ApplySurface(badge, tok, styles.SurfacePrimary, false, false).Children(func() {
						ui.Icon(c, icons.SVG(icons.Plus)).Size(float32(icons.SizeMD), float32(icons.SizeMD)).TextColor(tok.ColorTextOnPrimary)
					})
					ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
						ui.Text(c, act.Translate("Add external device")).FontSize(styles.TextLG).FontWeight(700).TextColor(tok.ColorTextPrimary)
						ui.Text(c, act.Translate("Save another computer's 9-digit permanent code to your device list.")).FontSize(styles.TextXS).TextColor(tok.ColorTextSecondary)
					})
					kit.IconKeycap(c, tok, icons.Close, act.Translate("Close"), 28, true, false, reduceMotion, act.CloseAddExternal)
				})

				if m.ErrorText != "" {
					kit.Banner(c, tok, icons.Alert, act.Translate("Unable to add device"), m.ErrorText, styles.ToneDanger, nil)
				}

				ui.Column(c).WidthPercent(100).Gap(5).Children(func() {
					ui.Text(c, act.Translate("9-digit permanent device code")).FontSize(styles.TextXS).FontWeight(500).TextColor(tok.ColorTextSecondary)
					kit.TextField(c, tok, m.Code, kit.TextFieldOpts{
						Label:       act.Translate("9-digit permanent device code"),
						Placeholder: "477 650 277",
						Icon:        icons.Link,
						Height:      40,
						OnChange:    act.SetAddExternalCode,
						OnSubmit:    act.SubmitAddExternal,
					})
				})

				ui.Column(c).WidthPercent(100).Gap(5).Children(func() {
					ui.Text(c, act.Translate("Alias (optional)")).FontSize(styles.TextXS).FontWeight(500).TextColor(tok.ColorTextSecondary)
					kit.TextField(c, tok, m.Alias, kit.TextFieldOpts{
						Label:       act.Translate("Alias (optional)"),
						Placeholder: act.Translate("e.g. Parents' PC or Office Desktop"),
						Icon:        icons.Monitor,
						Height:      40,
						OnChange:    act.SetAddExternalAlias,
						OnSubmit:    act.SubmitAddExternal,
					})
				})

				showPIN := m.ShowPIN
				ui.Column(c).WidthPercent(100).Gap(5).Children(func() {
					ui.Text(c, act.Translate("6-digit unattended PIN (optional)")).FontSize(styles.TextXS).FontWeight(500).TextColor(tok.ColorTextSecondary)
					kit.TextField(c, tok, m.PIN, kit.TextFieldOpts{
						Label:       act.Translate("6-digit unattended PIN (optional)"),
						Placeholder: act.Translate("Leave blank to ask for approval on connect"),
						Icon:        icons.Key,
						Height:      40,
						Password:    true,
						ShowSecret:  &showPIN,
						MaxLength:   6,
						OnChange:    act.SetAddExternalPIN,
						OnSubmit:    act.SubmitAddExternal,
					})
					if showPIN != m.ShowPIN {
						act.SetAddExternalShowPIN(showPIN)
					}
					ui.Text(c, act.Translate("The optional PIN is stored locally on this computer (0600) and never uploaded to the server.")).
						FontSize(styles.TextXS).TextColor(tok.ColorTextMuted).LineHeight(1.35)
				})

				ui.Row(c).WidthPercent(100).Gap(8).Justify(ui.End).Children(func() {
					kit.KeycapButton(c, tok, act.Translate("Cancel"), kit.ButtonOpts{Height: 36, Disabled: m.Busy, ReduceMotion: reduceMotion}, act.CloseAddExternal)
					ctaLbl := act.Translate("Add to My devices")
					if m.Busy {
						ctaLbl = act.Translate("Adding…")
					}
					kit.PrimaryButton(c, tok, ctaLbl, kit.ButtonOpts{
						Icon:         icons.Plus,
						Height:       36,
						Disabled:     m.Busy,
						ReduceMotion: reduceMotion,
					}, act.SubmitAddExternal)
				})
			})
		})
	})
}

func renderDeviceGrantApprovalModal(c *ui.Context, tok styles.Tokens, st uibridge.HostState, act uibridge.Actions, reduceMotion bool) {
	callerName := strings.TrimSpace(st.ControllerName)
	if callerName == "" {
		callerName = act.Translate("Remote controller")
	}
	kit.ModalOverlay(c, tok, act.Translate("Long-term device access request"), false, nil, func() {
		ui.Box(c).Width(540).MaxWidthPercent(94).Children(func() {
			kit.HeroCard(c, tok, 22, 24, 14, func() {
				ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(10).Children(func() {
					well := ui.Column(c).Width(36).Height(36).Radius(styles.RadiusMD).Center().Shrink(0)
					styles.ApplySurface(well, tok, styles.SurfacePrimary, false, false).Children(func() {
						ui.Icon(c, icons.SVG(icons.Shield)).Size(float32(icons.SizeMD), float32(icons.SizeMD)).TextColor(tok.ColorTextOnPrimary)
					})
					ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
						ui.Text(c, act.Translate("Request to add this PC permanently")).FontSize(styles.TextLG).FontWeight(700).TextColor(tok.ColorTextPrimary)
						ui.Text(c, act.Translate("Another DeskPeer user wants to save this PC to their device list.")).FontSize(styles.TextSM).TextColor(tok.ColorTextSecondary)
					})
					if st.ApprovalExpiresSec > 0 {
						kit.StatusPill(c, tok, fmt.Sprintf("%ds", st.ApprovalExpiresSec), styles.ToneWarning, true)
					}
				})

				kit.Groove(c, tok, 12, 14, 8, styles.RadiusMD, func() {
					ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Text(c, act.Translate("Requester account")).FontSize(styles.TextXS).TextColor(tok.ColorTextSecondary).Width(100).Shrink(0)
						ui.Text(c, st.ControllerEmail).FontSize(styles.TextSM).FontWeight(700).TextColor(tok.ColorTextPrimary).Grow(1)
					})
					ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Text(c, act.Translate("Controller device")).FontSize(styles.TextXS).TextColor(tok.ColorTextSecondary).Width(100).Shrink(0)
						ui.Text(c, callerName).FontSize(styles.TextSM).FontWeight(600).TextColor(tok.ColorTextPrimary).Grow(1)
					})
				})

				if st.ApprovalError != "" {
					kit.Banner(c, tok, icons.Alert, act.Translate("Unable to respond"), st.ApprovalError, styles.ToneDanger, nil)
				}

				ui.Column(c).WidthPercent(100).Gap(8).Children(func() {
					kit.PrimaryButton(c, tok, act.Translate("Allow direct unattended access"), kit.ButtonOpts{
						Icon:         icons.Shield,
						Height:       38,
						FullWidth:    true,
						Disabled:     st.ApprovalSubmitting,
						ReduceMotion: reduceMotion,
					}, act.Host.ApproveGrantTrusted)
					ui.Text(c, act.Translate("They can reconnect without prompting. You can revoke access anytime in Settings → Security.")).
						FontSize(styles.TextXS).TextColor(tok.ColorTextMuted)

					kit.KeycapButton(c, tok, act.Translate("Allow adding (still ask me on each connect)"), kit.ButtonOpts{
						Icon:         icons.Check,
						Height:       36,
						FullWidth:    true,
						Disabled:     st.ApprovalSubmitting,
						ReduceMotion: reduceMotion,
					}, act.Host.ApproveGrantApproval)

					kit.DangerButton(c, tok, act.Translate("Decline"), false, kit.ButtonOpts{
						Icon:         icons.Close,
						Height:       34,
						FullWidth:    true,
						Disabled:     st.ApprovalSubmitting,
						ReduceMotion: reduceMotion,
					}, act.Host.RejectGrant)
				})
			})
		})
	})
}
