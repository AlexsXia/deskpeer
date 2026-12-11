package theme

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/ui/desktop/icons"
	"syngnat.top/deskpeer/internal/ui/desktop/motion"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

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

// Segmented renders a themed segmented control with a matched-geometry thumb.
// The groove/track material comes from the theme; sizing and motion are shared.
func Segmented(c *ui.Context, st styles.ThemeStyle, items []SegmentItem, activeIdx int, opts SegmentedOpts) ui.Element {
	r := st.Radius(styles.RadiusRoleMD)
	itemR := st.Radius(styles.RadiusRoleSM)
	if opts.Pill {
		r = st.Radius(styles.RadiusRolePill)
		itemR = st.Radius(styles.RadiusRolePill)
	}
	groupKey := segmentGroupKey(items, opts.Pill)
	track := ui.Row(c).
		Height(36).
		Padding(3, 4).
		Gap(3).
		Radius(r).
		AlignItems(ui.Center)
	if opts.FullWidth {
		track.WidthPercent(100)
	} else {
		track.Shrink(0)
	}
	track = st.ApplySurface(track, styles.RoleGroove, styles.SurfaceState{})
	track.Children(func() {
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
			if opts.FullWidth {
				seg.Grow(1)
			} else {
				seg.Shrink(0)
			}
			if it.Disabled {
				// Keep disabled options in place (L-095) at a gentler opacity.
				seg.Disabled(true).DimDisabled(false).Opacity(0.72)
			}
			if it.Tooltip != "" {
				seg.Tooltip(it.Tooltip)
			}
			motion.ApplyTactilePose(seg, false, !it.Disabled && seg.Pressed(), opts.ReduceMotion)
			fg := st.Color(styles.ColorTextSecondary)
			const weight = 600
			if it.Disabled {
				fg = st.Color(styles.ColorTextMuted)
			} else if selected || seg.Hovered() {
				fg = st.Color(styles.ColorTextPrimary)
			}
			seg.Children(func() {
				if selected {
					thumb := ui.Box(c).
						Key("active-thumb").
						Absolute().Left(0).Top(0).Right(0).Bottom(0).
						Radius(itemR).
						PassThrough()
					st.ApplySurface(thumb, styles.RoleThumb, styles.SurfaceState{Hovered: seg.Hovered()})
					motion.ApplyMatchedThumb(thumb, groupKey, opts.ReduceMotion)
				}
				ui.Row(c).Gap(6).AlignItems(ui.Center).ZIndex(1).Children(func() {
					if it.Icon != 0 {
						ui.Icon(c, icons.SVG(it.Icon)).Size(float32(icons.SizeSM), float32(icons.SizeSM)).TextColor(fg)
					}
					ui.Text(c, it.Label).FontSize(st.FontSize(styles.TextRoleLabel)).FontWeight(weight).TextColor(fg).SingleLine()
					if it.Badge != "" {
						badgeBG := st.Color(styles.ColorKeycap)
						badgeFG := st.Color(styles.ColorTextSecondary)
						if selected {
							badgeBG = st.Color(styles.ColorPrimaryFill)
							badgeFG = st.Color(styles.ColorTextOnPrimary)
						}
						badgeEl := ui.Box(c).Padding(1, 6).Radius(st.Radius(styles.RadiusRolePill)).Background(badgeBG)
						motion.ApplySurfaceTransition(badgeEl, opts.ReduceMotion)
						badgeEl.Children(func() {
							badgeTxt := ui.Text(c, it.Badge).FontSize(st.FontSize(styles.TextRoleCaption)).FontWeight(600).TextColor(badgeFG).SingleLine()
							motion.ApplyNumericTransition(badgeTxt, opts.ReduceMotion)
						})
					}
				})
			})
			if seg.Clicked() && !it.Disabled && opts.OnSelect != nil {
				opts.OnSelect(i)
			}
		}
	})
	return track
}
