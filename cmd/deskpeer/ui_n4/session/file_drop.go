package session

import (
	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/ui/desktop/icons"
	"syngnat.top/deskpeer/internal/ui/desktop/kit"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

// renderVideoFileDropOverlay renders a non-focus-stealing N4 Ceramic drop hint
// over the remote desktop video stage while external OS files are dragged over it.
func renderVideoFileDropOverlay(c *ui.Context, tok styles.Tokens, allowed bool, act uibridge.SessionActions) {
	tone := styles.ToneAccent
	title := act.Translate("Drop files or folders to send to remote device")
	subtitle := act.Translate("Saved to the remote DeskPeer Downloads folder")
	if !allowed {
		tone = styles.ToneWarning
		title = act.Translate("File transfer is disabled for this session")
		subtitle = act.Translate("Enable file transfer permission on the remote device first")
	}
	resolved := styles.ResolveTone(tok, tone)
	ui.Column(c).
		Absolute().
		Top(14).Right(14).Bottom(14).Left(14).
		Radius(styles.RadiusLG).
		Background(styles.BackdropColor(tok)).
		Border(2, resolved.Border).
		Center().
		PassThrough().
		Children(func() {
			card := ui.Column(c).Padding(18, 26).Radius(styles.RadiusLG).Gap(8).AlignItems(ui.Center).PassThrough()
			styles.ApplySurface(card, tok, styles.SurfaceModal, false, false).Children(func() {
				ui.Column(c).Width(42).Height(42).Radius(styles.RadiusPill).Background(resolved.BG).Border(1, resolved.Border).Center().PassThrough().Children(func() {
					ui.Icon(c, icons.SVG(icons.FileUpload)).Size(20, 20).TextColor(resolved.FG).PassThrough()
				})
				ui.Text(c, title).FontSize(styles.TextMD).FontWeight(700).TextColor(tok.ColorTextPrimary).PassThrough()
				ui.Text(c, subtitle).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted).PassThrough()
			})
		})
}

// renderFileTransferCardAction renders the optional action button (e.g. Cancel
// or Copy to clipboard) inside the persistent N4 file transfer card.
func renderFileTransferCardAction(c *ui.Context, tok styles.Tokens, ft uibridge.FileTransferCardState, act uibridge.SessionActions, reduceMotion bool) {
	if !ft.HasAction || ft.ActionLabel == "" {
		return
	}
	ui.Row(c).WidthPercent(100).Justify(ui.End).Children(func() {
		kit.PrimaryButton(c, tok, ft.ActionLabel, kit.ButtonOpts{
			Height:       28,
			ReduceMotion: reduceMotion,
		}, act.TriggerFileTransferAction)
	})
}
