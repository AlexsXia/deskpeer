package session

import (
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/ui/desktop/icons"
	"syngnat.top/deskpeer/internal/ui/desktop/kit"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

func renderTerminalStage(c *ui.Context, tok styles.Tokens, st uibridge.SessionState, act uibridge.SessionActions, reduceMotion bool) {
	term := st.Terminal
	tAct := act.Terminal

	ui.Column(c).Fill().Padding(14).Gap(10).Background(tok.ColorStageBG).Children(func() {
		ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
			badge := act.Translate("CLI Terminal")
			if term.Shell != "" {
				badge += " · " + filepath.Base(term.Shell)
			}
			kit.StatusPill(c, tok, badge, styles.ToneSuccess, true)
			if term.Title != "" {
				ui.Text(c, term.Title).FontSize(styles.TextXS).TextColor(tok.ColorStageMuted).SingleLine().Grow(1)
			} else {
				ui.Box(c).Grow(1)
			}
			for _, item := range []struct{ label, key string }{
				{"Esc", "esc"}, {"Tab", "tab"}, {"Ctrl+C", "ctrl+c"}, {"Ctrl+D", "ctrl+d"},
				{"↑", "up"}, {"↓", "down"}, {"←", "left"}, {"→", "right"},
			} {
				k := item.key
				kit.KeycapButton(c, tok, item.label, kit.ButtonOpts{Height: 26, ReduceMotion: reduceMotion}, func() {
					tAct.SendKey(k)
				})
			}
			kit.KeycapButton(c, tok, act.Translate("Paste"), kit.ButtonOpts{Height: 26, ReduceMotion: reduceMotion}, tAct.Paste)
			kit.KeycapButton(c, tok, act.Translate("Clear"), kit.ButtonOpts{Height: 26, ReduceMotion: reduceMotion}, tAct.Clear)
			if term.Exited {
				kit.PrimaryButton(c, tok, act.Translate("Restart shell"), kit.ButtonOpts{Height: 26, ReduceMotion: reduceMotion}, tAct.Restart)
			}
		})

		if term.ErrorText != "" {
			kit.Banner(c, tok, icons.ShieldAlert, term.ErrorText, "", styles.ToneDanger, nil)
		}

		ui.Scroll(c).WidthPercent(100).Grow(1).MinHeight(0).Padding(12).Radius(styles.RadiusMD).
			Background(tok.ColorStageSurface).Border(1, tok.ColorStageBorder).Children(func() {
			output := strings.Join(term.Lines, "\n")
			if output == "" {
				output = act.Translate("Waiting for remote shell…")
			}
			ui.Text(c, output).Font(styles.FontMono).FontSize(styles.TextSM).LineHeight(1.45).TextColor(tok.ColorStageText).Selectable()
		})

		ui.Row(c).WidthPercent(100).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
			ui.Box(c).Grow(1).MinWidth(0).Children(func() {
				kit.TextField(c, tok, term.Draft, kit.TextFieldOpts{
					Placeholder: act.Translate("Type command and press Enter…"),
					Height:      36,
					AutoFocus:   true,
					OnChange:    tAct.ChangeDraft,
					OnSubmit:    tAct.SubmitDraft,
				})
			})
			kit.PrimaryButton(c, tok, act.Translate("Send"), kit.ButtonOpts{
				Height:       36,
				ReduceMotion: reduceMotion,
			}, tAct.SubmitDraft)
		})
	})
}
