package session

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

func renderThinkingBlock(c *ui.Context, tok styles.Tokens, msg uibridge.AgentChatMessageState, act uibridge.SessionActions, reduceMotion bool) {
	ic := icons.ChevronRight
	if msg.ThinkingExpanded {
		ic = icons.ChevronDown
	}
	btn := ui.ButtonBase(c).
		Key("think-btn-"+msg.ID).
		Label(act.Translate("Thinking")).
		WidthPercent(100).
		Padding(7, 10).
		Gap(6).
		Radius(styles.RadiusSM).
		AlignItems(ui.Center)
	styles.ApplySurface(btn, tok, styles.SurfaceGroove, btn.Hovered(), btn.Focused()).Children(func() {
		ui.Icon(c, icons.SVG(ic)).Size(14, 14).TextColor(tok.ColorTextMuted)
		ui.Text(c, act.Translate("Thinking")).FontSize(styles.TextXS).FontWeight(600).TextColor(tok.ColorTextSecondary).Grow(1)
	})
	if btn.Clicked() {
		act.Agent.ToggleThinking(msg.ID)
	}
	if msg.ThinkingExpanded {
		wrap := ui.Box(c).WidthPercent(100)
		motion.ApplyCollapseTransition(wrap, "think-body-"+msg.ID, reduceMotion).Children(func() {
			kit.Groove(c, tok, 10, 12, 4, styles.RadiusSM, func() {
				ui.Text(c, msg.Thinking).FontSize(styles.TextXS).LineHeight(1.45).TextColor(tok.ColorTextSecondary).Selectable()
			})
		})
	}
}

func renderAgentToolCard(c *ui.Context, tok styles.Tokens, msgID string, tc uibridge.AgentToolCardState, act uibridge.SessionActions, reduceMotion bool) {
	tone := styles.ToneAccent
	statusLbl := act.Translate("Running")
	switch tc.Status {
	case "success":
		tone = styles.ToneSuccess
		statusLbl = act.Translate("Done")
	case "error":
		tone = styles.ToneDanger
		statusLbl = act.Translate("Error")
	}
	chev := icons.ChevronRight
	if tc.Expanded {
		chev = icons.ChevronDown
	}
	ui.Column(c).Key("tool-"+msgID+"-"+tc.ID).WidthPercent(100).Gap(6).Children(func() {
		hdr := ui.ButtonBase(c).
			Label(tc.Name).
			WidthPercent(100).
			Padding(8, 10).
			Gap(8).
			Radius(styles.RadiusSM).
			AlignItems(ui.Center)
		styles.ApplySurface(hdr, tok, styles.SurfaceGroove, hdr.Hovered(), hdr.Focused()).Children(func() {
			kit.StatusPill(c, tok, statusLbl, tone, tc.Status == "running")
			ui.Text(c, tc.Name).Font(styles.FontMono).FontSize(styles.TextXS).FontWeight(600).TextColor(tok.ColorTextPrimary).SingleLine()
			if tc.Summary != "" {
				ui.Text(c, tc.Summary).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted).Grow(1).SingleLine().TruncateMiddle()
			} else {
				ui.Box(c).Grow(1)
			}
			ui.Icon(c, icons.SVG(chev)).Size(14, 14).TextColor(tok.ColorTextMuted)
		})
		if hdr.Clicked() {
			act.Agent.ToggleToolCard(msgID, tc.ID)
		}
		if tc.Expanded {
			outWrap := ui.Box(c).WidthPercent(100)
			motion.ApplyCollapseTransition(outWrap, "tool-out-"+msgID+"-"+tc.ID, reduceMotion).Children(func() {
				if strings.TrimSpace(tc.Output) != "" {
					ui.Column(c).WidthPercent(100).Padding(10, 12).Gap(6).Radius(styles.RadiusSM).
						Background(tok.ColorStageSurface).Border(1, tok.ColorStageBorder).Children(func() {
						ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Children(func() {
							ui.Text(c, act.Translate("Tool output")).FontSize(styles.TextXS).FontWeight(600).TextColor(tok.ColorStageMuted).Grow(1)
							kit.KeycapButton(c, tok, act.Translate("Copy"), kit.ButtonOpts{Height: 22, ReduceMotion: reduceMotion}, func() {
								act.Agent.CopyText(tc.Output)
							})
						})
						ui.Text(c, tc.Output).Font(styles.FontMono).FontSize(styles.TextXS).LineHeight(1.4).TextColor(tok.ColorStageText).Selectable()
					})
				} else {
					kit.Groove(c, tok, 8, 10, 0, styles.RadiusSM, func() {
						ui.Text(c, act.Translate("No output")).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted)
					})
				}
			})
		}
	})
}

func renderAgentTextSegments(c *ui.Context, tok styles.Tokens, text string, act uibridge.SessionActions, reduceMotion bool) {
	segs := uibridge.SplitMarkdownCodeBlocks(text)
	ui.Column(c).WidthPercent(100).Gap(8).Children(func() {
		for _, seg := range segs {
			s := seg
			if !s.IsCode {
				ui.Text(c, s.Body).FontSize(styles.TextBase).LineHeight(1.5).TextColor(tok.ColorTextPrimary).Selectable()
				continue
			}
			ui.Column(c).WidthPercent(100).Padding(10, 12).Gap(6).Radius(styles.RadiusSM).
				Background(tok.ColorStageSurface).Border(1, tok.ColorStageBorder).Children(func() {
				ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Children(func() {
					lang := s.Lang
					if lang == "" {
						lang = "code"
					}
					ui.Text(c, lang).Font(styles.FontMono).FontSize(styles.TextXS).FontWeight(600).TextColor(tok.ColorStageMuted).Grow(1)
					kit.KeycapButton(c, tok, act.Translate("Copy"), kit.ButtonOpts{Height: 22, ReduceMotion: reduceMotion}, func() {
						act.Agent.CopyText(s.Body)
					})
				})
				ui.Text(c, s.Body).Font(styles.FontMono).FontSize(styles.TextSM).LineHeight(1.45).TextColor(tok.ColorStageText).Selectable()
			})
		}
	})
}

func formatAgentTurnFooter(msg uibridge.AgentChatMessageState, act uibridge.SessionActions) string {
	if msg.Streaming {
		return ""
	}
	var parts []string
	if msg.Model != "" {
		parts = append(parts, msg.Model)
	}
	if msg.DurationMs > 0 {
		parts = append(parts, fmt.Sprintf("%.1fs", float64(msg.DurationMs)/1000.0))
	}
	if msg.InputTokens > 0 || msg.OutputTokens > 0 {
		parts = append(parts, fmt.Sprintf("%d %s / %d %s", msg.InputTokens, act.Translate("in"), msg.OutputTokens, act.Translate("out")))
	}
	return strings.Join(parts, " · ")
}
