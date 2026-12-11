package theme

import (
	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/ui/desktop/icons"
	"syngnat.top/deskpeer/internal/ui/desktop/motion"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

// Button renders a semantic button. The theme decides the material; the
// component only describes hierarchy (primary, secondary, danger).
func Button(c *ui.Context, st styles.ThemeStyle, label string, variant ButtonVariant, opts ButtonOpts, onClick func()) ui.Element {
	h := float32(38)
	padX := float32(16)
	gap := float32(7)
	textRole := styles.TextRoleBody
	weight := 600
	fgRole := styles.ColorTextOnPrimary
	surfaceRole := styles.RolePrimary
	trailingSize := float32(icons.SizeSM)
	trailingRole := styles.ColorTextOnPrimary

	switch variant {
	case ButtonSecondary:
		h, padX, gap = 34, 12, 6
		textRole, weight = styles.TextRoleLabel, 500
		fgRole = styles.ColorTextPrimary
		surfaceRole = styles.RoleKeycap
		trailingSize = float32(icons.SizeXS)
		trailingRole = styles.ColorTextMuted
	case ButtonDanger:
		h, padX, gap = 34, 14, 6
		textRole, weight = styles.TextRoleLabel, 600
		surfaceRole = styles.RoleDanger
	case ButtonDangerSolid:
		h, padX, gap = 34, 14, 6
		textRole, weight = styles.TextRoleLabel, 600
		fgRole = styles.ColorStageText
		surfaceRole = styles.RoleDangerSolid
	}

	if opts.Height > 0 {
		h = opts.Height
	}
	r := opts.Radius
	if r <= 0 {
		r = st.Radius(styles.RadiusRoleSM)
	}
	if opts.Key != "" {
		c.Key(opts.Key)
	}
	btn := ui.ButtonBase(c).
		Label(label).
		Height(h).
		Padding(0, padX).
		Gap(gap).
		Radius(r).
		Center().
		Disabled(opts.Disabled)
	if opts.Tooltip != "" {
		btn.Tooltip(opts.Tooltip)
	}
	if opts.FullWidth {
		btn.WidthPercent(100)
	} else {
		btn.Shrink(0)
	}
	if opts.Disabled {
		btn.Opacity(motion.DisabledOpacity)
	} else {
		motion.ApplyTactilePose(btn, btn.Hovered(), btn.Pressed(), opts.ReduceMotion)
		motion.ApplySurfaceTransition(btn, opts.ReduceMotion)
	}

	fg := st.Color(fgRole)
	if variant == ButtonDanger {
		fg = st.Tone(styles.ToneDanger).FG
	}
	btn = st.ApplySurface(btn, surfaceRole, styles.SurfaceState{
		Hovered: btn.Hovered() && !opts.Disabled,
		Focused: btn.Focused(),
	})
	btn.Children(func() {
		if opts.Icon != 0 {
			ui.Icon(c, icons.SVG(opts.Icon)).Size(float32(icons.SizeSM), float32(icons.SizeSM)).TextColor(fg)
		}
		// Primary/danger always keep their label slot, matching the legacy
		// buttons even when the label is empty; keycaps only add text when set.
		if label != "" || variant == ButtonPrimary || variant == ButtonDanger || variant == ButtonDangerSolid {
			ui.Text(c, label).FontSize(st.FontSize(textRole)).FontWeight(weight).TextColor(fg).SingleLine()
		}
		if opts.TrailingIcon != 0 && (variant == ButtonPrimary || variant == ButtonSecondary) {
			ui.Icon(c, icons.SVG(opts.TrailingIcon)).Size(trailingSize, trailingSize).TextColor(st.Color(trailingRole))
		}
	})
	if btn.Clicked() && !opts.Disabled && onClick != nil {
		onClick()
	}
	return btn
}
