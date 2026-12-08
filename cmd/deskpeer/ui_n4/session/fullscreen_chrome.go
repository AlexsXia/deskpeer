package session

import (
	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/ui/desktop/icons"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

func renderFullscreenGrabHandle(c *ui.Context, tok styles.Tokens, act uibridge.SessionActions) {
	ui.Column(c).Absolute().Top(0).Left(0).Right(0).AlignItems(ui.Center).PassThrough().Children(func() {
		btn := ui.ButtonBase(c).
			Key("n4-fs-chrome-handle").
			Label(act.Translate("Show top bar")).
			Width(108).
			Height(20).
			Radius(styles.RadiusMD).
			Gap(4).
			AlignItems(ui.Center).
			Justify(ui.Center)
		bg := tok.ColorStageSurface
		border := tok.ColorStageBorder
		fg := tok.ColorStageText
		if btn.Hovered() || btn.Pressed() {
			bg = tok.ColorStageAccent
			border = tok.ColorStageAccent
			fg = tok.ColorTextOnPrimary
		}
		btn.Background(bg).Border(1, border).Children(func() {
			ui.Icon(c, icons.SVG(icons.ChevronDown)).Size(12, 12).TextColor(fg)
			ui.Text(c, act.Translate("Show top bar")).FontSize(styles.TextXS).FontWeight(500).TextColor(fg).SingleLine()
		})
		if btn.Clicked() || btn.Hovered() {
			act.SetFullscreenChromePeek(true)
		}
	})
}

func renderFullscreenFloatingChrome(
	c *ui.Context,
	tok styles.Tokens,
	st uibridge.SessionState,
	act uibridge.SessionActions,
	reduceMotion bool,
) {
	ui.Column(c).Absolute().Top(0).Left(0).Right(0).Background(tok.ColorCanvasBG).Children(func() {
		renderSessionTabBar(c, tok, st, act, reduceMotion)
		if st.Agent.Active {
			renderAgentTopBar(c, tok, st, act, reduceMotion)
		} else if st.Files.Standalone {
			renderFilesTopBar(c, tok, st, act, reduceMotion)
		} else {
			renderSessionToolbar(c, tok, st, act, reduceMotion)
		}
		renderAlertBanners(c, tok, st, act, reduceMotion)
		ui.Box(c).WidthPercent(100).Height(1).Shrink(0).Background(tok.ColorDivider)
	})
}
