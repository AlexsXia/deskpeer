package session

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/ui/desktop/kit"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

func renderGamingControlsSection(c *ui.Context, tok styles.Tokens, st uibridge.SessionState, act uibridge.SessionActions, reduceMotion bool) {
	inputDisabled := !st.Connected || st.ViewOnly
	kit.Divider(c, tok)
	ui.Text(c, act.Translate("Gaming & low latency")).FontSize(styles.TextSM).FontWeight(700).TextColor(tok.ColorTextPrimary)
	kit.ToggleRow(
		c, tok,
		act.Translate("Relative mouse lock"),
		act.Translate("Capture raw cursor deltas (Ctrl+Alt+G, ESC to release)"),
		st.RelativeMouseLocked, inputDisabled, reduceMotion,
		act.ToggleRelativeMouse,
	)
	kit.ToggleRow(
		c, tok,
		act.Translate("Gamepad passthrough"),
		act.Translate("Forward local controller input at 125 Hz"),
		st.GamepadPassthrough, inputDisabled, reduceMotion,
		act.ToggleGamepad,
	)
	renderMediaPipelineReadout(c, tok, st, act)
}

func renderMediaPipelineReadout(c *ui.Context, tok styles.Tokens, st uibridge.SessionState, act uibridge.SessionActions) {
	directLabel := act.Translate("Shader")
	directTone := styles.ToneNeutral
	if st.DirectDisplayActive {
		directLabel = act.Translate("Direct display")
		directTone = styles.ToneSuccess
	}
	fecLabel := act.Translate("Off")
	fecTone := styles.ToneNeutral
	if st.FECEnabled {
		fecLabel = act.Translate("On")
		fecTone = styles.ToneAccent
	}
	decodeLabel := strings.TrimSpace(st.NativeMediaBackend)
	decodeTone := styles.ToneSuccess
	if decodeLabel == "" {
		decodeLabel = act.Translate("Software")
		decodeTone = styles.ToneNeutral
	}
	kit.Groove(c, tok, 8, 10, 6, styles.RadiusMD, func() {
		renderStatusRow(c, tok, act.Translate("Display path"), directLabel, directTone, st.DirectDisplayActive)
		renderStatusRow(c, tok, act.Translate("Decode backend"), decodeLabel, decodeTone, st.NativeMediaBackend != "")
		renderStatusRow(c, tok, act.Translate("Packet FEC"), fecLabel, fecTone, st.FECEnabled)
	})
}

func renderStatusRow(c *ui.Context, tok styles.Tokens, label, pillText string, tone styles.Tone, withDot bool) {
	ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, label).FontSize(styles.TextXS).FontWeight(600).TextColor(tok.ColorTextSecondary)
		ui.Spacer(c)
		kit.StatusPill(c, tok, pillText, tone, withDot)
	})
}
