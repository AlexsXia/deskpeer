package theme

import (
	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/ui/desktop/motion"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

// Toast renders a floating top-center status pill with a leading tone dot.
// Call inside kit.OverlayHost so enter and exit transitions play smoothly.
func Toast(c *ui.Context, st styles.ThemeStyle, text string, opts ToastOpts) {
	if text == "" {
		return
	}
	reduceMotion := c.Preferences().ReduceMotion
	tp := st.Tone(opts.Tone)
	wrap := ui.Row(c).Absolute().Left(0).Right(0).Top(64).Justify(ui.Center).ZIndex(40).PassThrough()
	motion.ApplyToastTransition(wrap, "toast:"+text, reduceMotion).Children(func() {
		pill := ui.Row(c).Padding(8, 16).Gap(8).Radius(st.Radius(styles.RadiusRolePill)).AlignItems(ui.Center).PassThrough()
		st.ApplySurface(pill, styles.RoleModal, styles.SurfaceState{}).Children(func() {
			ui.Box(c).Width(7).Height(7).Radius(st.Radius(styles.RadiusRolePill)).Background(tp.Dot)
			ui.Text(c, text).FontSize(st.FontSize(styles.TextRoleLabel)).FontWeight(500).TextColor(st.Color(styles.ColorTextPrimary)).SingleLine()
		})
	})
}
