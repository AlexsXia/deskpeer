package kit

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/ui/desktop/icons"
	"syngnat.top/deskpeer/internal/ui/desktop/motion"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

// ButtonOpts customizes tactile button height, icon, disabled, and full-width behavior.
type ButtonOpts struct {
	Key          string
	Tooltip      string
	Icon         icons.Name
	TrailingIcon icons.Name
	Height       float32
	Radius       float32
	Disabled     bool
	FullWidth    bool
	ReduceMotion bool
}

// PrimaryButton renders the signature N4 obsidian-metallic primary CTA button with spring hover/press physics.
func PrimaryButton(c *ui.Context, tok styles.Tokens, label string, opts ButtonOpts, onClick func()) ui.Element {
	h := opts.Height
	if h <= 0 {
		h = 38
	}
	r := opts.Radius
	if r <= 0 {
		r = styles.RadiusSM
	}
	if opts.Key != "" {
		c.Key(opts.Key)
	}
	btn := ui.ButtonBase(c).
		Label(label).
		Height(h).
		Padding(0, 16).
		Gap(7).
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
	styles.ApplySurface(btn, tok, styles.SurfacePrimary, btn.Hovered() && !opts.Disabled, btn.Focused()).Children(func() {
		if opts.Icon != 0 {
			ui.Icon(c, icons.SVG(opts.Icon)).Size(float32(icons.SizeSM), float32(icons.SizeSM)).TextColor(tok.ColorTextOnPrimary)
		}
		ui.Text(c, label).FontSize(styles.TextBase).FontWeight(600).TextColor(tok.ColorTextOnPrimary).SingleLine()
		if opts.TrailingIcon != 0 {
			ui.Icon(c, icons.SVG(opts.TrailingIcon)).Size(float32(icons.SizeSM), float32(icons.SizeSM)).TextColor(tok.ColorTextOnPrimary)
		}
	})
	if btn.Clicked() && !opts.Disabled && onClick != nil {
		onClick()
	}
	return btn
}

// KeycapButton renders a sculpted light ceramic keycap button with tactile spring hover/press feedback.
func KeycapButton(c *ui.Context, tok styles.Tokens, label string, opts ButtonOpts, onClick func()) ui.Element {
	h := opts.Height
	if h <= 0 {
		h = 34
	}
	r := opts.Radius
	if r <= 0 {
		r = styles.RadiusSM
	}
	if opts.Key != "" {
		c.Key(opts.Key)
	}
	btn := ui.ButtonBase(c).
		Label(label).
		Height(h).
		Padding(0, 12).
		Gap(6).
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
	styles.ApplySurface(btn, tok, styles.SurfaceKeycap, btn.Hovered() && !opts.Disabled, btn.Focused()).Children(func() {
		if opts.Icon != 0 {
			ui.Icon(c, icons.SVG(opts.Icon)).Size(float32(icons.SizeSM), float32(icons.SizeSM)).TextColor(tok.ColorTextPrimary)
		}
		if label != "" {
			ui.Text(c, label).FontSize(styles.TextSM).FontWeight(500).TextColor(tok.ColorTextPrimary).SingleLine()
		}
		if opts.TrailingIcon != 0 {
			ui.Icon(c, icons.SVG(opts.TrailingIcon)).Size(float32(icons.SizeXS), float32(icons.SizeXS)).TextColor(tok.ColorTextMuted)
		}
	})
	if btn.Clicked() && !opts.Disabled && onClick != nil {
		onClick()
	}
	return btn
}

// DangerButton renders a semantic destructive/stop CTA button (solid or soft-outline ceramic).
func DangerButton(c *ui.Context, tok styles.Tokens, label string, solid bool, opts ButtonOpts, onClick func()) ui.Element {
	h := opts.Height
	if h <= 0 {
		h = 34
	}
	r := opts.Radius
	if r <= 0 {
		r = styles.RadiusSM
	}
	tp := styles.ResolveTone(tok, styles.ToneDanger)
	if opts.Key != "" {
		c.Key(opts.Key)
	}
	btn := ui.ButtonBase(c).
		Label(label).
		Height(h).
		Padding(0, 14).
		Gap(6).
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
	bg := tp.BG
	fg := tp.FG
	if solid {
		bg = tok.ColorDanger
		fg = tok.ColorStageText
	}
	if btn.Focused() {
		btn.Background(bg).Border(2, tok.ColorFocusRingSolid)
	} else {
		btn.Background(bg).Border(1, tp.Border)
	}
	btn.Children(func() {
		if opts.Icon != 0 {
			ui.Icon(c, icons.SVG(opts.Icon)).Size(float32(icons.SizeSM), float32(icons.SizeSM)).TextColor(fg)
		}
		ui.Text(c, label).FontSize(styles.TextSM).FontWeight(600).TextColor(fg).SingleLine()
	})
	if btn.Clicked() && !opts.Disabled && onClick != nil {
		onClick()
	}
	return btn
}

// IconKeycap renders a square or circular sculpted ceramic icon button with spring lift & press feedback.
func IconKeycap(c *ui.Context, tok styles.Tokens, ic icons.Name, label string, size float32, circular, active, reduceMotion bool, onClick func()) ui.Element {
	if size <= 0 {
		size = 34
	}
	r := styles.RadiusSM
	if circular {
		r = styles.RadiusPill
	}
	btn := ui.ButtonBase(c).
		Label(label).
		Width(size).
		Height(size).
		Radius(r).
		Center().
		Shrink(0)
	motion.ApplyCompactPressPose(btn, btn.Pressed(), reduceMotion)
	motion.ApplySurfaceTransition(btn, reduceMotion)
	kind := styles.SurfaceKeycap
	fg := tok.ColorTextSecondary
	if active {
		kind = styles.SurfacePrimary
		fg = tok.ColorTextOnPrimary
	}
	styles.ApplySurface(btn, tok, kind, btn.Hovered(), btn.Focused()).Children(func() {
		ui.Icon(c, icons.SVG(ic)).Size(float32(icons.SizeSM), float32(icons.SizeSM)).TextColor(fg)
	})
	if btn.Clicked() && onClick != nil {
		onClick()
	}
	return btn
}

// SegmentItem describes a single option inside a SegmentedGroove control.
type SegmentItem struct {
	Label    string
	Icon     icons.Name
	Badge    string
	Disabled bool
	Tooltip  string
}

func segmentGroupKey(items []SegmentItem, pill bool) string {
	var b strings.Builder
	if pill {
		b.WriteString("pill:")
	} else {
		b.WriteString("seg:")
	}
	for idx, it := range items {
		if idx > 0 {
			b.WriteByte('|')
		}
		b.WriteString(it.Label)
	}
	return b.String()
}

// SegmentedGroove renders the signature N4 recessed groove track with a spring-gliding
// matched-geometry porcelain thumb (SwiftUI matchedGeometryEffect style).
func SegmentedGroove(
	c *ui.Context,
	tok styles.Tokens,
	items []SegmentItem,
	activeIdx int,
	fullWidth bool,
	pill bool,
	reduceMotion bool,
	onSelect func(int),
) ui.Element {
	r := styles.RadiusMD
	itemR := styles.RadiusSM
	if pill {
		r = styles.RadiusPill
		itemR = styles.RadiusPill
	}
	groupKey := segmentGroupKey(items, pill)
	track := ui.Row(c).
		Height(36).
		Padding(3, 4).
		Gap(3).
		Radius(r).
		AlignItems(ui.Center)
	if fullWidth {
		track.WidthPercent(100)
	} else {
		track.Shrink(0)
	}
	styles.ApplySurface(track, tok, styles.SurfaceGroove, false, false).Children(func() {
		for idx, it := range items {
			i := idx
			selected := i == activeIdx
			seg := ui.ButtonBase(c).
				Key(i).
				Label(it.Label).
				Height(28).
				Padding(0, 12).
				Radius(itemR).
				Center()
			if selected {
				seg.ZIndex(1)
			} else {
				seg.ZIndex(2)
			}
			if fullWidth {
				seg.Grow(1)
			} else {
				seg.Shrink(0)
			}
			if it.Disabled {
				// Keep the option visible (never removed, per L-095) but stop drawing
				// attention to it. MyGo dims a disabled element to half opacity on its
				// own, so Opacity(0.72) alone rendered at 0.36 and looked broken;
				// DimDisabled(false) keeps our gentler 0.72 while muted text still
				// reads as "not applicable" instead of an invisible control.
				seg.Disabled(true).DimDisabled(false).Opacity(0.72)
			}
			if it.Tooltip != "" {
				seg.Tooltip(it.Tooltip)
			}
			motion.ApplyTactilePose(seg, false, !it.Disabled && seg.Pressed(), reduceMotion)
			// Keep one font weight for every state: a bolder selected label changes
			// segment widths and makes tabs shift sideways (LESSONS L-020).
			fg := tok.ColorTextSecondary
			const weight = 600
			if it.Disabled {
				fg = tok.ColorTextMuted
			} else if selected || seg.Hovered() {
				fg = tok.ColorTextPrimary
			}
			seg.Children(func() {
				if selected {
					thumb := ui.Box(c).
						Key("active-thumb").
						Absolute().Left(0).Top(0).Right(0).Bottom(0).
						Radius(itemR).
						PassThrough()
					styles.ApplySurface(thumb, tok, styles.SurfaceThumb, seg.Hovered(), false)
					motion.ApplyMatchedThumb(thumb, groupKey, reduceMotion)
				}
				ui.Row(c).Gap(6).AlignItems(ui.Center).ZIndex(1).Children(func() {
					if it.Icon != 0 {
						ui.Icon(c, icons.SVG(it.Icon)).Size(float32(icons.SizeSM), float32(icons.SizeSM)).TextColor(fg)
					}
					ui.Text(c, it.Label).FontSize(styles.TextSM).FontWeight(weight).TextColor(fg).SingleLine()
					if it.Badge != "" {
						badgeBG := tok.SurfaceKeycapLight.To
						badgeFG := tok.ColorTextSecondary
						if selected {
							badgeBG = tok.SurfacePrimaryObsidian.From
							badgeFG = tok.ColorTextOnPrimary
						}
						badgeEl := ui.Box(c).Padding(1, 6).Radius(styles.RadiusPill).Background(badgeBG)
						motion.ApplySurfaceTransition(badgeEl, reduceMotion)
						badgeEl.Children(func() {
							badgeTxt := ui.Text(c, it.Badge).FontSize(styles.TextXS).FontWeight(600).TextColor(badgeFG).SingleLine()
							motion.ApplyNumericTransition(badgeTxt, reduceMotion)
						})
					}
				})
			})
			if seg.Clicked() && !it.Disabled && onSelect != nil {
				onSelect(i)
			}
		}
	})
	return track
}
