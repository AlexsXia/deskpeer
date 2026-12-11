package settings

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/ui/desktop/icons"
	"syngnat.top/deskpeer/internal/ui/desktop/kit"
	"syngnat.top/deskpeer/internal/ui/desktop/motion"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

func renderUpdateProxyCard(c *ui.Context, tok styles.Tokens, s uibridge.SettingsState, act uibridge.Actions, reduceMotion bool) {
	up := s.UpdateProxy
	uAct := act.Settings.UpdateProxy

	kit.Card(c, tok, 20, 22, 12, func() {
		badge := act.Translate("Follow system")
		badgeTone := styles.ToneNeutral
		if up.SavedMode == 1 {
			badge = act.Translate("Direct (no proxy)")
		} else if up.SavedMode == 2 && up.Summary != "" {
			badge = up.Summary
			badgeTone = styles.ToneAccent
		}

		kit.SectionHeader(c, tok,
			act.Translate("Update Download Proxy"),
			act.Translate("Used only for update checks and installer downloads; signaling and remote sessions stay direct."),
			func() {
				kit.StatusPill(c, tok, badge, badgeTone, up.SavedMode == 2)
			},
		)

		// Download source first: it picks the origin (Alibaba ShenZhen mirror with
		// GitHub fallback), while the proxy below only decides how the connection
		// leaves this machine.
		ui.Text(c, act.Translate("Download source")).FontSize(styles.TextXS).FontWeight(600).TextColor(tok.ColorTextSecondary)
		kit.SegmentedGroove(c, tok, []kit.SegmentItem{
			{Label: act.Translate("Auto (mirror first)")},
			{Label: act.Translate("Mirror")},
			{Label: "GitHub"},
		}, up.SourceMode, true, true, reduceMotion, uAct.SetSourceMode)
		ui.Text(c, act.Translate("Updates download from the AliCloud ShenZhen mirror first; GitHub is the automatic fallback when the mirror is unreachable or missing an asset.")).
			FontSize(styles.TextXS).LineHeight(1.35).TextColor(tok.ColorTextMuted)

		kit.SegmentedGroove(c, tok, []kit.SegmentItem{
			{Label: act.Translate("Follow system")},
			{Label: act.Translate("Direct (no proxy)")},
			{Label: act.Translate("Manual proxy")},
		}, up.Mode, true, true, reduceMotion, uAct.SetMode)

		renderUpdateProxyModeHint(c, tok, up.Mode, act)

		if up.Mode == 2 {
			manualWrap := ui.Column(c).WidthPercent(100).Gap(10)
			motion.ApplyCollapseTransition(manualWrap, "update-proxy-manual", reduceMotion).Children(func() {
				ui.Row(c).WidthPercent(100).Gap(8).AlignItems(ui.Center).Children(func() {
					kit.SegmentedGroove(c, tok, []kit.SegmentItem{
						{Label: "HTTP"},
						{Label: "HTTPS"},
						{Label: "SOCKS5"},
					}, up.Scheme, false, false, reduceMotion, uAct.SetScheme)
					kit.TextField(c, tok, up.Address, kit.TextFieldOpts{
						Label:       act.Translate("Proxy address"),
						Placeholder: "127.0.0.1:7890",
						Icon:        icons.Server,
						Height:      36,
						HasError:    up.Error != "",
						OnChange:    uAct.SetAddress,
						OnSubmit:    uAct.Save,
					}).Grow(1)
				})
				ui.Row(c).WidthPercent(100).Gap(8).AlignItems(ui.Center).Children(func() {
					kit.TextField(c, tok, up.Username, kit.TextFieldOpts{
						Label:       act.Translate("Username (optional)"),
						Placeholder: act.Translate("Username (optional)"),
						Height:      36,
						OnChange:    uAct.SetUsername,
					}).Grow(1)
					showPw := up.ShowPassword
					kit.TextField(c, tok, up.Password, kit.TextFieldOpts{
						Label:       act.Translate("Password (optional)"),
						Placeholder: act.Translate("Password (optional)"),
						Height:      36,
						Password:    true,
						ShowSecret:  &showPw,
						OnChange:    uAct.SetPassword,
						OnSubmit:    uAct.Save,
					}).Grow(1)
					if showPw != up.ShowPassword {
						uAct.SetShowPassword(showPw)
					}
				})
			})
		}

		if up.Error != "" {
			kit.Banner(c, tok, icons.ShieldAlert, up.Error, "", styles.ToneDanger, nil)
		} else if up.Status != "" {
			kit.Banner(c, tok, icons.Check, up.Status, "", styles.ToneSuccess, nil)
		}

		ui.Row(c).WidthPercent(100).Gap(8).AlignItems(ui.Center).Children(func() {
			testLbl := act.Translate("Test proxy")
			if up.Testing {
				testLbl = act.Translate("Testing…")
			}
			kit.KeycapButton(c, tok, testLbl, kit.ButtonOpts{
				Icon:         icons.Refresh,
				Height:       34,
				Disabled:     up.Testing,
				ReduceMotion: reduceMotion,
			}, uAct.Test)
			if up.Mode == 2 {
				kit.PrimaryButton(c, tok, act.Translate("Save proxy"), kit.ButtonOpts{
					Icon:         icons.Check,
					Height:       34,
					Disabled:     up.Testing,
					ReduceMotion: reduceMotion,
				}, uAct.Save)
			}
			if up.Mode != 0 || up.SavedMode != 0 || strings.TrimSpace(up.Address) != "" {
				kit.KeycapButton(c, tok, act.Translate("Reset"), kit.ButtonOpts{
					Height:       34,
					Disabled:     up.Testing,
					ReduceMotion: reduceMotion,
				}, uAct.Reset)
			}
		})
	})
}

func renderUpdateProxyModeHint(c *ui.Context, tok styles.Tokens, mode int, act uibridge.Actions) {
	desc := act.Translate("Uses your OS or environment proxy automatically for update checks and downloads.")
	dotColor := tok.ColorTextMuted
	if mode == 1 {
		desc = act.Translate("Connects directly to GitHub for updates and ignores system proxy settings.")
		dotColor = tok.ColorSuccessIndicator
	} else if mode == 2 {
		desc = act.Translate("Routes update checks and installer downloads through the proxy below (saved only on this device).")
		dotColor = tok.ColorFocusRingSolid
	}
	kit.GrooveRow(c, tok, 8, 12, 8, styles.RadiusSM, func() {
		ui.Box(c).Width(7).Height(7).Radius(styles.RadiusPill).Background(dotColor).Shrink(0)
		ui.Text(c, desc).FontSize(styles.TextXS).TextColor(tok.ColorTextSecondary).LineHeight(1.4).Grow(1)
	})
}
