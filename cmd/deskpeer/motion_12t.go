package main

import (
	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/ui/desktop/motion"
)

func reduceMotion12T(c *ui.Context) bool {
	return c != nil && c.Preferences().ReduceMotion
}

// apply12TButtonMotion attaches smooth Oklab color/shadow breathing and tactile
// 1px press dip (never hover zoom, per LESSONS L-029) to 12T interactive buttons.
func apply12TButtonMotion(c *ui.Context, el ui.Element, disabled bool) ui.Element {
	rm := reduceMotion12T(c)
	if !disabled {
		motion.ApplyTactilePose(el, false, el.Pressed(), rm)
	}
	return motion.ApplySurfaceTransition(el, rm)
}

// apply12TCompactButtonMotion attaches crisp compact press pose + smooth surface
// breathing to small icon-only 12T buttons (close, clear, eye toggle, header icons).
func apply12TCompactButtonMotion(c *ui.Context, el ui.Element, disabled bool) ui.Element {
	rm := reduceMotion12T(c)
	if !disabled {
		motion.ApplyCompactPressPose(el, el.Pressed(), rm)
	}
	return motion.ApplySurfaceTransition(el, rm)
}

// apply12TSurfaceMotion attaches smooth background/border/shadow breathing to
// 12T cards, inputs, badges, and status pills.
func apply12TSurfaceMotion(c *ui.Context, el ui.Element) ui.Element {
	return motion.ApplySurfaceTransition(el, reduceMotion12T(c))
}

// apply12TMatchedItemZ orders an active item beneath inactive siblings (1 vs 2)
// so a matched thumb gliding across siblings never paints over neighboring labels
// (LESSONS L-083).
func apply12TMatchedItemZ(el ui.Element, active bool) ui.Element {
	if active {
		return el.ZIndex(1)
	}
	return el.ZIndex(2)
}

// render12TMatchedThumb paints an absolute fill layer inside an active segment
// or tab with MyGo matched-geometry spring glide between sibling options.
// Callers must place foreground content inside a ZIndex(1) wrapper (LESSONS L-082).
func render12TMatchedThumb(c *ui.Context, groupKey string, radius float32, bg, border ui.Color, hasBorder bool) {
	thumb := ui.Box(c).
		Key("12t-thumb:" + groupKey).
		Absolute().
		Left(0).Top(0).Right(0).Bottom(0).
		Radius(radius).
		Background(bg).
		PassThrough()
	if hasBorder {
		thumb.Border(1, border)
	}
	motion.ApplyMatchedThumb(thumb, groupKey, reduceMotion12T(c))
}

// render12TMatchedAccentRail paints a vertical matched-geometry accent indicator
// bar that glides smoothly between active sidebar or device rail rows.
func render12TMatchedAccentRail(c *ui.Context, groupKey string, width, height, radius float32, color ui.Color, fullHeight bool) {
	rail := ui.Box(c).Width(width).Radius(radius).Background(color).Shrink(0)
	if fullHeight {
		rail.HeightPercent(100)
	} else {
		rail.Height(height)
	}
	motion.ApplyMatchedThumb(rail, groupKey, reduceMotion12T(c))
}

// render12TAnimatedTogglePill renders the 38x22 12T capsule switch with a
// GPU-composited spring-gliding thumb and smooth track color transition.
func render12TAnimatedTogglePill(c *ui.Context, p palette, on, disabled bool) {
	rm := reduceMotion12T(c)
	pillBG := p.Border
	pillBorder := p.ControlBorder
	knobCol := p.CardBG
	if p.Dark {
		knobCol = p.TextMuted
	}
	if on && !disabled {
		pillBG = p.Accent
		pillBorder = p.AccentBorder
		knobCol = p.AccentText
	}
	pill := ui.Row(c).
		Width(40).
		Height(22).
		Radius(999).
		Padding(3).
		Background(pillBG).
		Border(1, pillBorder).
		AlignItems(ui.Center).
		Shrink(0)
	motion.ApplySurfaceTransition(pill, rm)
	pill.Children(func() {
		knob := ui.Box(c).Width(16).Height(16).Radius(8).Background(knobCol).Shrink(0)
		motion.ApplySurfaceTransition(knob, rm)
		targetX := float32(0)
		if on {
			targetX = 18
		}
		if rm {
			knob.Translate(targetX, 0)
		} else {
			knob.AnimatePose(ui.Pose{X: targetX, Scale: 1}, motion.SnappyAnim())
		}
	})
}

// apply12TDialogMotion attaches backdrop scrim fade and modal pop-in spring
// transition to ui.DialogBase / overlay modals in 12T.
func apply12TDialogMotion(c *ui.Context, key string, backdrop, panel ui.Element) {
	motion.ApplyBackdropTransition(backdrop, "12t-bg:"+key)
	motion.ApplyModalTransition(panel, "12t-modal:"+key, reduceMotion12T(c))
}

// apply12TDrawerBackdropMotion fades a drawer dialog's backdrop smoothly.
func apply12TDrawerBackdropMotion(backdrop ui.Element, key string) {
	motion.ApplyBackdropTransition(backdrop, "12t-drawer-bg:"+key)
}
