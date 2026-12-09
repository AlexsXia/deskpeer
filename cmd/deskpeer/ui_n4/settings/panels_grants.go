package settings

import (
	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/ui/desktop/icons"
	"syngnat.top/deskpeer/internal/ui/desktop/kit"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

func renderIncomingGrantsCard(c *ui.Context, tok styles.Tokens, s uibridge.SettingsState, act uibridge.Actions, reduceMotion bool) {
	kit.Card(c, tok, 20, 22, 12, func() {
		kit.SectionHeader(c, tok,
			act.Translate("Authorized external controllers"),
			act.Translate("Accounts you granted long-term access to this PC. Revoking takes effect immediately."),
			func() {
				kit.KeycapButton(c, tok, act.Translate("Refresh"), kit.ButtonOpts{
					Icon:         icons.Refresh,
					Height:       28,
					Disabled:     s.IncomingGrantsBusy,
					ReduceMotion: reduceMotion,
				}, act.Settings.RefreshIncomingGrants)
			},
		)

		if len(s.IncomingGrants) == 0 {
			kit.Groove(c, tok, 10, 12, 4, styles.RadiusMD, func() {
				ui.Text(c, act.Translate("No external accounts have been authorized on this PC.")).
					FontSize(styles.TextSM).TextColor(tok.ColorTextMuted)
			})
			return
		}

		for _, g := range s.IncomingGrants {
			grant := g
			modeLbl := act.Translate("Ask on connect")
			modeTone := styles.ToneNeutral
			if grant.GrantMode == "trusted" {
				modeLbl = act.Translate("Direct unattended")
				modeTone = styles.ToneAccent
			}
			kit.GrooveRow(c, tok, 10, 12, 8, styles.RadiusMD, func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, grant.ControllerEmail).FontSize(styles.TextSM).FontWeight(650).TextColor(tok.ColorTextPrimary).SingleLine().TruncateMiddle()
					if grant.TargetName != "" {
						ui.Text(c, grant.TargetName).FontSize(styles.TextXS).TextColor(tok.ColorTextSecondary).SingleLine()
					}
				})
				kit.StatusPill(c, tok, modeLbl, modeTone, false)
				kit.DangerButton(c, tok, act.Translate("Revoke"), false, kit.ButtonOpts{
					Height:       28,
					ReduceMotion: reduceMotion,
				}, func() {
					act.Settings.RevokeIncomingGrant(grant.ID, grant.ControllerUserID)
				})
			})
		}
	})
}
