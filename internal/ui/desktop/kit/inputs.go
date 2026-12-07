package kit

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/ui/desktop/icons"
	"syngnat.top/deskpeer/internal/ui/desktop/motion"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

// TextFieldOpts configures an N4 recessed-groove text input.
type TextFieldOpts struct {
	Label       string
	Placeholder string
	Icon        icons.Name
	Height      float32
	Password    bool
	ShowSecret  *bool
	MaxLength   int
	Disabled    bool
	HasError    bool
	AutoFocus   bool
	OnChange    func(string)
	OnSubmit    func()
}

// TextField renders a tactile N4 recessed ceramic input well with smooth focus chamfer ring.
func TextField(c *ui.Context, tok styles.Tokens, value string, opts TextFieldOpts) ui.Element {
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
		Radius(styles.RadiusSM).
		AlignItems(ui.Center)
	focused := box.FocusWithin()
	motion.ApplySurfaceTransition(box, false)
	styles.ApplySurface(box, tok, styles.SurfaceGroove, false, focused)
	if opts.HasError && !focused {
		box.Border(2, tok.ColorDanger)
	}
	box.Children(func() {
		if opts.Icon != 0 {
			icCol := tok.ColorTextMuted
			if focused {
				icCol = tok.ColorFocusRingSolid
			}
			ui.Icon(c, icons.SVG(opts.Icon)).Size(float32(icons.SizeSM), float32(icons.SizeSM)).TextColor(icCol)
		}
		in := ui.TextInputBase(c, &buf).
			Grow(1).
			HeightPercent(100).
			FocusRing(false).
			FontSize(styles.TextBase).
			TextColor(tok.ColorTextPrimary).
			PlaceholderColor(tok.ColorTextMuted).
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
			toggle := ui.ButtonBase(c).Label("Toggle visibility").Width(24).Height(24).Radius(styles.RadiusXS).Center().Shrink(0)
			motion.ApplyCompactPressPose(toggle, toggle.Pressed(), false)
			toggle.Children(func() {
				ui.Icon(c, icons.SVG(eyeIc)).Size(float32(icons.SizeSM), float32(icons.SizeSM)).TextColor(tok.ColorTextMuted)
			})
			if toggle.Clicked() {
				*opts.ShowSecret = !*opts.ShowSecret
			}
		}
	})
	return box
}

// SearchPill renders a compact recessed pill search input with smooth focus ring transition.
func SearchPill(c *ui.Context, tok styles.Tokens, value, placeholder string, width float32, onChange func(string)) ui.Element {
	if width <= 0 {
		width = 210
	}
	buf := value
	box := ui.Row(c).
		Width(width).
		Height(32).
		Padding(0, 10).
		Gap(6).
		Radius(styles.RadiusPill).
		AlignItems(ui.Center).
		Shrink(0)
	motion.ApplySurfaceTransition(box, false)
	styles.ApplySurface(box, tok, styles.SurfaceGroove, false, box.FocusWithin()).Children(func() {
		ui.Icon(c, icons.SVG(icons.Search)).Size(float32(icons.SizeXS), float32(icons.SizeXS)).TextColor(tok.ColorTextMuted)
		in := ui.TextInputBase(c, &buf).
			Grow(1).
			HeightPercent(100).
			FocusRing(false).
			FontSize(styles.TextSM).
			TextColor(tok.ColorTextPrimary).
			Placeholder(placeholder).
			PlaceholderColor(tok.ColorTextMuted).
			Label(placeholder)
		if in.Changed() && onChange != nil {
			onChange(buf)
		}
		if value != "" {
			clr := ui.ButtonBase(c).Label("Clear").Width(18).Height(18).Radius(styles.RadiusPill).Center().Shrink(0)
			motion.ApplyCompactPressPose(clr, clr.Pressed(), false)
			clr.Children(func() {
				ui.Icon(c, icons.SVG(icons.Close)).Size(12, 12).TextColor(tok.ColorTextMuted)
			})
			if clr.Clicked() && onChange != nil {
				onChange("")
			}
		}
	})
	return box
}

func switchKnobOffColor(tok styles.Tokens) ui.Color {
	if tok.Dark {
		return tok.ColorTextMuted
	}
	return tok.SurfaceActiveThumb.From
}

func renderSwitchPillVisual(c *ui.Context, tok styles.Tokens, on, hovered, pressed, reduceMotion bool) {
	pill := ui.Row(c).Width(40).Height(22).Radius(styles.RadiusPill).Padding(3).AlignItems(ui.Center).Shrink(0)
	motion.ApplySurfaceTransition(pill, reduceMotion)
	if on {
		styles.ApplySurface(pill, tok, styles.SurfacePrimary, false, false)
	} else {
		styles.ApplySurface(pill, tok, styles.SurfaceGroove, hovered, false)
	}
	pill.Children(func() {
		knob := ui.Box(c).Width(16).Height(16).Radius(styles.RadiusPill)
		if on {
			knob.Background(tok.ColorTextOnPrimary)
		} else {
			knob.Background(switchKnobOffColor(tok)).Border(1, tok.ColorDivider)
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

// ToggleSwitch renders a spring-animated tactile N4 obsidian/ceramic pill switch.
func ToggleSwitch(c *ui.Context, tok styles.Tokens, label string, on, disabled, reduceMotion bool, onToggle func(bool)) ui.Element {
	btn := ui.ButtonBase(c).
		Label(label).
		Width(40).
		Height(22).
		Radius(styles.RadiusPill).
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
		styles.ApplySurface(btn, tok, styles.SurfacePrimary, false, false)
	} else {
		styles.ApplySurface(btn, tok, styles.SurfaceGroove, btn.Hovered() && !disabled, false)
	}
	btn.Children(func() {
		knob := ui.Box(c).Width(16).Height(16).Radius(styles.RadiusPill)
		if on {
			knob.Background(tok.ColorTextOnPrimary)
		} else {
			knob.Background(switchKnobOffColor(tok)).Border(1, tok.ColorDivider)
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

// ToggleRow renders a recessed ceramic row with spring-animated pill switch and hover breathing.
func ToggleRow(c *ui.Context, tok styles.Tokens, title, subtitle string, on, disabled, reduceMotion bool, onToggle func(bool)) {
	row := ui.ButtonBase(c).
		Label(title).
		WidthPercent(100).
		Padding(10, 12).
		Gap(10).
		Radius(styles.RadiusSM).
		AlignItems(ui.Center).
		Disabled(disabled)
	if disabled {
		row.Opacity(motion.DisabledOpacity)
	} else {
		motion.ApplySurfaceTransition(row, reduceMotion)
		motion.ApplyTactilePose(row, false, row.Pressed(), reduceMotion)
	}
	hovered := row.Hovered() && !disabled
	surf := styles.SurfaceListRow
	if on && !disabled {
		surf = styles.SurfaceThumb
	}
	styles.ApplySurface(row, tok, surf, hovered, row.Focused()).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, title).FontSize(styles.TextSM).FontWeight(500).TextColor(tok.ColorTextPrimary).SingleLine()
			if subtitle != "" {
				ui.Text(c, subtitle).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted).LineHeight(1.35)
			}
		})
		renderSwitchPillVisual(c, tok, on, hovered, row.Pressed() && !disabled, reduceMotion)
	})
	if row.Clicked() && !disabled && onToggle != nil {
		onToggle(!on)
	}
}

// BitrateSlider renders the D04 ceramic bitrate slider with midpoint notch and custom N4 thumb.
func BitrateSlider(
	c *ui.Context,
	tok styles.Tokens,
	label string,
	value, minVal, maxVal, midVal int,
	onChange func(int),
	onCommit func(int),
) {
	if maxVal <= minVal {
		maxVal = minVal + 1
	}
	valF := float64(value)
	el := ui.SliderBase(c, &valF, float64(minVal), float64(maxVal)).
		Step(1).WidthPercent(100).Height(28).PaddingX(10).Label(label)
	// Capture element state as plain values before Draw; MyGo may re-invoke Draw
	// on paint-only animation frames after el's build pass has expired.
	activeThumb := el.Hovered() || el.Pressed()
	drawnVal := valF
	el.Draw(func(painter *ui.Painter, rect ui.Rect) {
		trackX := rect.X + 10
		trackW := max(rect.W-20, 1)
		trackY := rect.Y + rect.H*0.5 - 3
		span := max(float64(maxVal-minVal), 1)
		ratio := clampF32(float32((drawnVal-float64(minVal))/span), 0, 1)
		midRatio := clampF32(float32((float64(midVal)-float64(minVal))/span), 0, 1)
		thumbX := trackX + trackW*ratio
		midX := trackX + trackW*midRatio

		painter.Fill(ui.Rect{X: trackX, Y: trackY, W: trackW, H: 6}, tok.SurfaceGrooveRecessed.From, 3)
		painter.Stroke(ui.Rect{X: trackX, Y: trackY, W: trackW, H: 6}, tok.ColorDivider, 3, 1)
		if fillW := thumbX - trackX; fillW > 0 {
			painter.Fill(ui.Rect{X: trackX, Y: trackY, W: fillW, H: 6}, tok.SurfacePrimaryObsidian.From, 3)
		}
		painter.Fill(ui.Rect{X: midX - 1, Y: trackY - 3, W: 2, H: 12}, tok.ColorTextMuted, 1)
		thumbR := float32(8)
		if activeThumb {
			thumbR = 9
		}
		painter.Fill(ui.Rect{X: thumbX - thumbR, Y: rect.Y + rect.H*0.5 - thumbR, W: thumbR * 2, H: thumbR * 2}, tok.SurfaceActiveThumb.From, thumbR)
		painter.Stroke(ui.Rect{X: thumbX - thumbR, Y: rect.Y + rect.H*0.5 - thumbR, W: thumbR * 2, H: thumbR * 2}, tok.ColorFocusRingSolid, thumbR, 2)
	})
	if el.Changed() && onChange != nil {
		onChange(int(math.Round(valF)))
	}
	if !el.Pressed() && el.Changed() && onCommit != nil {
		onCommit(int(math.Round(valF)))
	}
	ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Children(func() {
		ui.Text(c, fmt.Sprintf("%d Mbps", minVal)).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted)
		ui.Box(c).Grow(1)
		ui.Text(c, fmt.Sprintf("%d Mbps", midVal)).FontSize(styles.TextXS).FontWeight(500).TextColor(tok.ColorTextSecondary)
		ui.Box(c).Grow(1)
		ui.Text(c, fmt.Sprintf("%d Mbps", maxVal)).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted)
	})
}

func clampF32(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
