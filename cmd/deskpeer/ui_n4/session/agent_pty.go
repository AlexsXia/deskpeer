package session

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/ui/desktop/icons"
	"syngnat.top/deskpeer/internal/ui/desktop/kit"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

func renderAgentPTYStage(c *ui.Context, tok styles.Tokens, st uibridge.SessionState, act uibridge.SessionActions, reduceMotion bool) {
	ag := st.Agent
	aAct := act.Agent
	opt, hasOpt := activeAgentOption(ag)

	ui.Column(c).Fill().Padding(14).Gap(10).Background(tok.ColorStageBG).Children(func() {
		ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
			badge := act.Translate("Agent PTY")
			if hasOpt && opt.Name != "" {
				badge += " · " + opt.Name
			} else if ag.SelectedAgentID != "" {
				badge += " · " + ag.SelectedAgentID
			}
			tone := styles.ToneSuccess
			if ag.PtyExited {
				tone = styles.ToneWarning
			}
			kit.StatusPill(c, tok, badge, tone, ag.PtyReady && !ag.PtyExited)

			if ag.PtyTitle != "" {
				ui.Text(c, ag.PtyTitle).FontSize(styles.TextXS).TextColor(tok.ColorStageMuted).SingleLine().TruncateMiddle().Grow(1)
			} else if ag.CurrentCwd != "" {
				ui.Text(c, ag.CurrentCwd).Font(styles.FontMono).FontSize(styles.TextXS).TextColor(tok.ColorStageMuted).SingleLine().TruncateMiddle().Grow(1)
			} else {
				ui.Box(c).Grow(1)
			}

			for _, item := range []struct{ label, key string }{
				{"Esc", "esc"}, {"Tab", "tab"}, {"Ctrl+C", "ctrl+c"}, {"Ctrl+D", "ctrl+d"},
				{"↑", "up"}, {"↓", "down"}, {"←", "left"}, {"→", "right"},
			} {
				k := item.key
				kit.KeycapButton(c, tok, item.label, kit.ButtonOpts{Height: 26, ReduceMotion: reduceMotion}, func() {
					aAct.SendPtyKey(k)
				})
			}
			kit.KeycapButton(c, tok, act.Translate("Paste"), kit.ButtonOpts{Height: 26, ReduceMotion: reduceMotion}, aAct.PastePty)
			kit.KeycapButton(c, tok, act.Translate("Clear"), kit.ButtonOpts{Height: 26, ReduceMotion: reduceMotion}, aAct.ClearPty)
			kit.KeycapButton(c, tok, act.Translate("Restart Agent"), kit.ButtonOpts{Height: 26, ReduceMotion: reduceMotion}, aAct.RestartPty)
			if !hasOpt || opt.SupportsStream {
				kit.PrimaryButton(c, tok, act.Translate("Back to Chat"), kit.ButtonOpts{Height: 26, ReduceMotion: reduceMotion}, func() {
					aAct.SwitchViewMode(0)
				})
			}
		})

		if ag.PtyError != "" {
			kit.Banner(c, tok, icons.ShieldAlert, ag.PtyError, "", styles.ToneDanger, nil)
		}

		ui.Scroll(c).WidthPercent(100).Grow(1).MinHeight(0).Padding(12).Radius(styles.RadiusMD).
			Background(tok.ColorStageSurface).Border(1, tok.ColorStageBorder).Children(func() {
			output := strings.Join(ag.PtyLines, "\n")
			if output == "" {
				output = act.Translate("Waiting for Agent CLI terminal…")
			}
			ui.Text(c, output).Font(styles.FontMono).FontSize(styles.TextSM).LineHeight(1.45).TextColor(tok.ColorStageText).Selectable()
		})

		ui.Row(c).WidthPercent(100).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
			ui.Box(c).Grow(1).MinWidth(0).Children(func() {
				kit.TextField(c, tok, ag.PtyDraft, kit.TextFieldOpts{
					Placeholder: act.Translate("Send input to Agent CLI…"),
					Height:      36,
					AutoFocus:   true,
					OnChange:    aAct.ChangePtyDraft,
					OnSubmit:    aAct.SubmitPtyDraft,
				})
			})
			kit.PrimaryButton(c, tok, act.Translate("Send"), kit.ButtonOpts{
				Height:       36,
				ReduceMotion: reduceMotion,
			}, aAct.SubmitPtyDraft)
		})
	})
}
