package theme

import (
	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/ui/desktop/icons"
	"syngnat.top/deskpeer/internal/ui/desktop/motion"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

// Field renders a themed recessed text input with focus and error states.
func Field(c *ui.Context, st styles.ThemeStyle, value string, opts TextFieldOpts) ui.Element {
	h := opts.Height
	if h <= 0 {
		h = 38
	}
	buf := value
	box := ui.Row(c).
		WidthPercent(100).
		Height(h).
		Padding(0, 10).
		Gap(8).
		Radius(st.Radius(styles.RadiusRoleSM)).
		AlignItems(ui.Center)
	focused := box.FocusWithin()
	motion.ApplySurfaceTransition(box, false)
	box = st.ApplySurface(box, styles.RoleGroove, styles.SurfaceState{Focused: focused})
	if opts.HasError && !focused {
		box.Border(2, st.Color(styles.ColorDanger))
	}
	box.Children(func() {
		if opts.Icon != 0 {
			icCol := st.Color(styles.ColorTextMuted)
			if focused {
				icCol = st.Color(styles.ColorFocusRing)
			}
			ui.Icon(c, icons.SVG(opts.Icon)).Size(float32(icons.SizeSM), float32(icons.SizeSM)).TextColor(icCol)
		}
		in := ui.TextInputBase(c, &buf).
			Grow(1).
			HeightPercent(100).
			FocusRing(false).
			FontSize(st.FontSize(styles.TextRoleBody)).
			TextColor(st.Color(styles.ColorTextPrimary)).
			PlaceholderColor(st.Color(styles.ColorTextMuted)).
			Disabled(opts.Disabled)
		if opts.Label != "" {
			in.Label(opts.Label)
		}
		if opts.Placeholder != "" {
			in.Placeholder(opts.Placeholder)
		}
		if opts.MaxLength > 0 {
			in.MaxLength(opts.MaxLength)
		}
		if opts.AutoFocus {
			in.AutoFocus()
		}
		if opts.Password && (opts.ShowSecret == nil || !*opts.ShowSecret) {
			in.Password()
		}
		if in.Changed() && opts.OnChange != nil {
			opts.OnChange(buf)
		}
		if in.Submitted() && opts.OnSubmit != nil {
			opts.OnSubmit()
		}
		if opts.Password && opts.ShowSecret != nil {
			eyeIc := icons.Eye
			if *opts.ShowSecret {
				eyeIc = icons.EyeOff
			}
			toggle := ui.ButtonBase(c).Label("Toggle visibility").Width(24).Height(24).Radius(st.Radius(styles.RadiusRoleXS)).Center().Shrink(0)
			motion.ApplyCompactPressPose(toggle, toggle.Pressed(), false)
			toggle.Children(func() {
				ui.Icon(c, icons.SVG(eyeIc)).Size(float32(icons.SizeSM), float32(icons.SizeSM)).TextColor(st.Color(styles.ColorTextMuted))
			})
			if toggle.Clicked() {
				*opts.ShowSecret = !*opts.ShowSecret
			}
		}
	})
	return box
}
