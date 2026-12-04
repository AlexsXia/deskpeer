package host

import (
	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/ui/desktop/icons"
	"syngnat.top/deskpeer/internal/ui/desktop/kit"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

// RenderClosePromptModal draws the first-close preference prompt matching v0.0.50+/v0.0.51 behavior.
func RenderClosePromptModal(c *ui.Context, tok styles.Tokens, open bool, act uibridge.Actions, reduceMotion bool) {
	if !open {
		return
	}
	kit.ModalOverlay(c, tok, act.Translate("When closing DeskPeer"), true, act.DismissClosePrompt, func() {
		ui.Box(c).Width(440).MaxWidthPercent(92).Children(func() {
			kit.HeroCard(c, tok, 22, 24, 14, func() {
				ui.Column(c).WidthPercent(100).Gap(4).Children(func() {
					ui.Text(c, act.Translate("When closing DeskPeer")).
						FontSize(styles.TextLG).FontWeight(600).TextColor(tok.ColorTextPrimary)
					ui.Text(c, act.Translate("Choose what happens when you click the close button. Your choice will be saved and can be changed anytime in Settings.")).
						FontSize(styles.TextSM).LineHeight(1.45).TextColor(tok.ColorTextSecondary)
				})

				ui.Column(c).WidthPercent(100).Gap(8).Children(func() {
					kit.PrimaryButton(c, tok, act.Translate("Minimize to tray"), kit.ButtonOpts{
						Height:       40,
						FullWidth:    true,
						ReduceMotion: reduceMotion,
					}, func() {
						act.ConfirmCloseBehavior(true)
					})
					ui.Text(c, act.Translate("Keep DeskPeer running in the system tray to stay reachable.")).
						FontSize(styles.TextXS).TextColor(tok.ColorTextMuted).Padding(0, 4, 4, 4)

					kit.KeycapButton(c, tok, act.Translate("Exit directly"), kit.ButtonOpts{
						Icon:         icons.Power,
						Height:       38,
						FullWidth:    true,
						ReduceMotion: reduceMotion,
					}, func() {
						act.ConfirmCloseBehavior(false)
					})
					ui.Text(c, act.Translate("Close DeskPeer and stop the background remote agent.")).
						FontSize(styles.TextXS).TextColor(tok.ColorTextMuted).Padding(0, 4, 0, 4)
				})

				ui.Row(c).WidthPercent(100).Justify(ui.End).Children(func() {
					kit.KeycapButton(c, tok, act.Translate("Cancel"), kit.ButtonOpts{
						Height:       32,
						ReduceMotion: reduceMotion,
					}, act.DismissClosePrompt)
				})
			})
		})
	})
}
