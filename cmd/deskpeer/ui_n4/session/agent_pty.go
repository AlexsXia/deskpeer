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
	ptyInputDisabled := ag.PtyExited || !ag.PtyReady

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
				kit.KeycapButton(c, tok, item.label, kit.ButtonOpts{
					Height:       26,
					Disabled:     ptyInputDisabled,
					ReduceMotion: reduceMotion,
				}, func() {
					aAct.SendPtyKey(k)
				})
			}
			kit.KeycapButton(c, tok, act.Translate("Paste"), kit.ButtonOpts{
				Height:       26,
				Disabled:     ptyInputDisabled,
				ReduceMotion: reduceMotion,
			}, aAct.PastePty)
			kit.KeycapButton(c, tok, act.Translate("Clear"), kit.ButtonOpts{Height: 26, ReduceMotion: reduceMotion}, aAct.ClearPty)
			kit.KeycapButton(c, tok, act.Translate("Restart Agent"), kit.ButtonOpts{Height: 26, ReduceMotion: reduceMotion}, aAct.RestartPty)
			if !hasOpt || opt.SupportsStream {
				kit.PrimaryButton(c, tok, act.Translate("Back to Chat"), kit.ButtonOpts{Height: 26, ReduceMotion: reduceMotion}, func() {
					aAct.SwitchViewMode(0)
				})
			}
		})

		if ag.CatalogLoaded && !hasSelectableAgent(ag.Agents) {
			kit.Banner(c, tok, icons.Alert,
				act.Translate("No enabled Agent CLIs available"),
				formatUnavailableAgentsSummary(ag.Agents, act.Translate),
				styles.ToneWarning,
				func() {
					kit.KeycapButton(c, tok, act.Translate("Refresh"), kit.ButtonOpts{
						Icon:         icons.Refresh,
						Height:       28,
						ReduceMotion: reduceMotion,
					}, aAct.RefreshCatalog)
				},
			)
		}

		if ag.CatalogLoaded && len(ag.AllowedRoots) == 0 {
			emptyDesc := act.Translate("Add at least one workspace directory in DeskPeer Settings on the remote host.")
			emptyBtn := act.Translate("Select workspace")
			if ag.CanManageRoots {
				emptyDesc = act.Translate("Authorize a discovered workspace or add one in DeskPeer Settings on the remote host.")
				emptyBtn = act.Translate("Authorize workspace")
			}
			kit.Banner(c, tok, icons.Alert,
				act.Translate("No allowed directories on host"),
				emptyDesc,
				styles.ToneWarning,
				func() {
					kit.KeycapButton(c, tok, emptyBtn, kit.ButtonOpts{
						Icon:         icons.Folder,
						Height:       28,
						ReduceMotion: reduceMotion,
					}, aAct.ToggleDirPicker)
				},
			)
		}

		errBanner := ag.PtyError
		if errBanner == "" && !ag.DirPickerOpen && !ag.HistoryOpen {
			errBanner = ag.ErrorText
		}
		if errBanner != "" {
			kit.Banner(c, tok, icons.ShieldAlert, errBanner, "", styles.ToneDanger, nil)
		}

		uibridge.ApplyAutoScroll(ag.PtyScroll, ag.PtyScrollFollow, false)
		ptyScroll := ui.Scroll(c).WidthPercent(100).Grow(1).MinHeight(0).Padding(12).Radius(styles.RadiusMD).
			Background(tok.ColorStageSurface).Border(1, tok.ColorStageBorder).
			Focusable().
			TextCaret(ui.Rect{X: 0, Y: 0, W: 1, H: 16}).
			HandleInput(aAct.HandlePtyInput)
		if ag.PtyScroll != nil {
			ptyScroll.TrackScroll(ag.PtyScroll)
		}
		if cols, rows, ok := uibridge.EstimateAgentPtySize(ptyScroll.Bounds(), 12, 12, styles.TextSM, 1.45); ok {
			aAct.ResizePty(cols, rows)
		}
		ptyScroll.Children(func() {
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
					Disabled:    ptyInputDisabled,
					AutoFocus:   !ptyInputDisabled,
					OnChange:    aAct.ChangePtyDraft,
					OnSubmit:    aAct.SubmitPtyDraft,
				})
			})
			kit.PrimaryButton(c, tok, act.Translate("Send"), kit.ButtonOpts{
				Height:       36,
				Disabled:     ptyInputDisabled,
				ReduceMotion: reduceMotion,
			}, aAct.SubmitPtyDraft)
		})
	})
}
