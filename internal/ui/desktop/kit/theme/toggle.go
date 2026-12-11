package theme

import (
	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/ui/desktop/motion"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

// ToggleSwitch renders a spring-animated pill switch. The theme decides the
// on/off surfaces; the component only owns the geometry and motion.
func ToggleSwitch(c *ui.Context, st styles.ThemeStyle, label string, on, disabled, reduceMotion bool, onToggle func(bool)) ui.Element {
	btn := ui.ButtonBase(c).
		Label(label).
		Width(40).
		Height(22).
		Radius(st.Radius(styles.RadiusRolePill)).
		Padding(3).
		AlignItems(ui.Center).
		Disabled(disabled).
		Shrink(0)
	if disabled {
		btn.Opacity(motion.DisabledOpacity)
	} else {
		motion.ApplySurfaceTransition(btn, reduceMotion)
	}
	if on {
		st.ApplySurface(btn, styles.RolePrimary, styles.SurfaceState{})
	} else {
		st.ApplySurface(btn, styles.RoleGroove, styles.SurfaceState{Hovered: btn.Hovered() && !disabled})
	}
	btn.Children(func() {
		knob := ui.Box(c).Width(16).Height(16).Radius(st.Radius(styles.RadiusRolePill))
		if on {
			knob.Background(st.Color(styles.ColorTextOnPrimary))
		} else {
			knob.Background(st.Color(styles.ColorSwitchKnob)).Border(1, st.Color(styles.ColorDivider))
		}
		targetX := float32(0)
		if on {
			targetX = 18
		}
		if reduceMotion {
			knob.Translate(targetX, 0)
		} else {
			knob.AnimatePose(ui.Pose{X: targetX, Scale: 1}, motion.SnappyAnim())
		}
	})
	if btn.Clicked() && !disabled && onToggle != nil {
		onToggle(!on)
	}
	return btn
}

// ToggleRow renders a recessed row with a switch and optional description.
func ToggleRow(c *ui.Context, st styles.ThemeStyle, opts ToggleRowOpts) {
	row := ui.ButtonBase(c).
		Label(opts.Title).
		WidthPercent(100).
		Padding(10, 12).
		Gap(10).
		Radius(st.Radius(styles.RadiusRoleSM)).
		AlignItems(ui.Center).
		Disabled(opts.Disabled)
	if opts.Disabled {
		row.Opacity(motion.DisabledOpacity)
	} else {
		motion.ApplySurfaceTransition(row, opts.ReduceMotion)
		motion.ApplyTactilePose(row, false, row.Pressed(), opts.ReduceMotion)
	}
	hovered := row.Hovered() && !opts.Disabled
	st.ApplySurface(row, styles.RoleListRow, styles.SurfaceState{
		Hovered:  hovered,
		Focused:  row.Focused(),
		Selected: opts.On && !opts.Disabled,
	}).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, opts.Title).FontSize(st.FontSize(styles.TextRoleLabel)).FontWeight(500).TextColor(st.Color(styles.ColorTextPrimary)).SingleLine()
			if opts.Subtitle != "" {
				ui.Text(c, opts.Subtitle).FontSize(st.FontSize(styles.TextRoleCaption)).TextColor(st.Color(styles.ColorTextMuted)).LineHeight(1.35)
			}
		})
		switchPillVisual(c, st, opts.On, hovered, row.Pressed() && !opts.Disabled, opts.ReduceMotion)
	})
	if row.Clicked() && !opts.Disabled && opts.OnToggle != nil {
		opts.OnToggle(!opts.On)
	}
}

func switchPillVisual(c *ui.Context, st styles.ThemeStyle, on, hovered, pressed, reduceMotion bool) {
	pill := ui.Row(c).Width(40).Height(22).Radius(st.Radius(styles.RadiusRolePill)).Padding(3).AlignItems(ui.Center).Shrink(0)
	motion.ApplySurfaceTransition(pill, reduceMotion)
	if on {
		st.ApplySurface(pill, styles.RolePrimary, styles.SurfaceState{})
	} else {
		st.ApplySurface(pill, styles.RoleGroove, styles.SurfaceState{Hovered: hovered})
	}
	pill.Children(func() {
		knob := ui.Box(c).Width(16).Height(16).Radius(st.Radius(styles.RadiusRolePill))
		if on {
			knob.Background(st.Color(styles.ColorTextOnPrimary))
		} else {
			knob.Background(st.Color(styles.ColorSwitchKnob)).Border(1, st.Color(styles.ColorDivider))
		}
		targetX := float32(0)
		if on {
			targetX = 18
		}
		if reduceMotion {
			knob.Translate(targetX, 0)
		} else {
			knob.AnimatePose(ui.Pose{X: targetX, Scale: 1}, motion.SnappyAnim())
		}
	})
}
