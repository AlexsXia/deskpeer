package settings

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/ui/desktop/icons"
	"syngnat.top/deskpeer/internal/ui/desktop/kit"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

func renderRemoteShellCard(c *ui.Context, tok styles.Tokens, s uibridge.SettingsState, act uibridge.Actions, reduceMotion bool) {
	curDefault := strings.ToLower(strings.TrimSpace(s.HostDefaultShell))
	activeName := act.Translate("Auto")
	for _, sh := range s.HostShells {
		if curDefault != "" && strings.EqualFold(sh.ID, curDefault) {
			activeName = sh.Name
			break
		}
	}

	kit.Card(c, tok, 20, 22, 12, func() {
		kit.SectionHeader(c, tok,
			act.Translate("Remote Shell"),
			act.Translate("Choose the default command-line shell launched when a controller opens a Remote Shell session on this PC."),
			func() {
				kit.StatusPill(c, tok, activeName, styles.ToneAccent, curDefault != "")
			},
		)

		ui.Column(c).WidthPercent(100).Gap(6).Children(func() {
			autoSelected := curDefault == ""
			ui.Box(c).Key("n4-shell-auto").WidthPercent(100).Children(func() {
				kit.GrooveRow(c, tok, 10, 12, 10, styles.RadiusSM, func() {
					ui.Icon(c, icons.SVG(icons.Terminal)).Size(float32(icons.SizeSM), float32(icons.SizeSM)).TextColor(tok.ColorTextSecondary).Shrink(0)
					ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Text(c, act.Translate("Auto")).FontSize(styles.TextSM).FontWeight(600).TextColor(tok.ColorTextPrimary)
							if autoSelected {
								kit.StatusPill(c, tok, act.Translate("Default"), styles.ToneSuccess, true)
							}
						})
						ui.Text(c, act.Translate("Automatically pick the platform's recommended shell.")).
							FontSize(styles.TextXS).TextColor(tok.ColorTextMuted).SingleLine().TruncateMiddle()
					})
					if !autoSelected {
						kit.KeycapButton(c, tok, act.Translate("Set as default"), kit.ButtonOpts{
							Key:          "n4-shell-set-auto",
							Height:       26,
							ReduceMotion: reduceMotion,
						}, func() {
							act.Settings.SetHostDefaultShell("")
						})
					}
				})
			})

			for _, item := range s.HostShells {
				sh := item
				selected := curDefault != "" && strings.EqualFold(curDefault, sh.ID)
				isEffectiveDefault := selected || (autoSelected && sh.IsDefault)
				ui.Box(c).Key("n4-shell-" + sh.ID).WidthPercent(100).Children(func() {
					kit.GrooveRow(c, tok, 10, 12, 10, styles.RadiusSM, func() {
						ui.Icon(c, icons.SVG(icons.Terminal)).Size(float32(icons.SizeSM), float32(icons.SizeSM)).TextColor(tok.ColorTextSecondary).Shrink(0)
						ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
							ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
								ui.Text(c, sh.Name).FontSize(styles.TextSM).FontWeight(600).TextColor(tok.ColorTextPrimary)
								if isEffectiveDefault {
									kit.StatusPill(c, tok, act.Translate("Default"), styles.ToneSuccess, true)
								}
							})
							if sh.Path != "" {
								ui.Text(c, sh.Path).Font(styles.FontMono).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted).SingleLine().TruncateMiddle()
							}
						})
						if !selected {
							kit.KeycapButton(c, tok, act.Translate("Set as default"), kit.ButtonOpts{
								Key:          "n4-shell-set-" + sh.ID,
								Height:       26,
								ReduceMotion: reduceMotion,
							}, func() {
								act.Settings.SetHostDefaultShell(sh.ID)
							})
						}
					})
				})
			}
		})
	})
}
