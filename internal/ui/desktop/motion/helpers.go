package motion

import (
	"time"

	"github.com/egoist/mygo/ui"
)

type matchedThumbKey struct {
	group string
}

func FeedbackColorAnim() ui.Animation {
	return ui.Animation{
		Duration:  DurationFeedback,
		Ease:      ui.EaseOut,
		Oklab:     true,
		NonMotion: true,
	}
}

func PressTransformAnim() ui.Animation {
	return ui.Animation{
		Duration:  DurationFeedback,
		Ease:      ui.EaseOut,
		NonMotion: false,
	}
}

func PopInAnim() ui.Animation {
	return ui.Animation{
		Duration:  DurationPopIn,
		Ease:      ui.EaseOut,
		NonMotion: false,
	}
}

func PopOutAnim() ui.Animation {
	return ui.Animation{
		Duration:  DurationPopOut,
		Ease:      ui.EaseIn,
		NonMotion: false,
	}
}

func DialogAnim() ui.Animation {
	return ui.Animation{
		Duration:  DurationDialog,
		Ease:      ui.EaseOut,
		NonMotion: false,
	}
}

func DrawerSlideAnim() ui.Animation {
	return ui.Animation{
		Duration:  DrawerSlideDuration,
		Ease:      ui.EaseOut,
		NonMotion: false,
	}
}

func SnappySpring() ui.SpringOptions {
	return ui.SpringOptions{
		Duration: SnappyDuration,
		Bounce:   SnappyBounce,
	}
}

func SoftSpring() ui.SpringOptions {
	return ui.SpringOptions{
		Duration: SoftDuration,
		Bounce:   SoftBounce,
	}
}

func CarouselSpring() ui.SpringOptions {
	return ui.SpringOptions{
		Duration: CarouselSpringDuration,
		Bounce:   CarouselSpringBounce,
	}
}

func SnappyAnim() ui.Animation {
	return ui.Animation{Spring: SnappySpring(), Oklab: true}
}

func SoftAnim() ui.Animation {
	return ui.Animation{Spring: SoftSpring(), Oklab: true}
}

func CarouselAnim() ui.Animation {
	return ui.Animation{Spring: CarouselSpring(), Oklab: true}
}

// ApplyPressScale keeps backward compatibility while upgrading to GPU-composited spring pose.
func ApplyPressScale(el ui.Element, pressed, reduceMotion bool) ui.Element {
	return ApplyTactilePose(el, false, pressed, reduceMotion)
}

// ApplyTactilePose applies an integer press dip without hover zoom or subpixel shift (LESSONS L-029).
func ApplyTactilePose(el ui.Element, hovered, pressed, reduceMotion bool) ui.Element {
	_ = hovered
	if reduceMotion {
		return el
	}
	pose := ui.Pose{Scale: 1}
	if pressed {
		pose = ui.Pose{Y: 1, Scale: 1}
	}
	return el.AnimatePose(pose, SnappyAnim())
}

// ApplyCompactPressPose gives small icon-only keycaps a crisp scale feedback on press (never on hover).
func ApplyCompactPressPose(el ui.Element, pressed, reduceMotion bool) ui.Element {
	if reduceMotion {
		return el
	}
	pose := ui.Pose{Scale: 1}
	if pressed {
		pose = ui.Pose{Y: 1, Scale: PressScale}
	}
	return el.AnimatePose(pose, SnappyAnim())
}

// ApplyHoverLift applies a subtle integer vertical lift without blurry scale changes.
func ApplyHoverLift(el ui.Element, hovered, reduceMotion bool, liftPX, scale float32) ui.Element {
	_ = scale
	if reduceMotion {
		return el
	}
	pose := ui.Pose{Scale: 1}
	if hovered {
		y := float32(int(liftPX))
		if y == 0 && liftPX != 0 {
			y = 1
		}
		pose = ui.Pose{Y: -y, Scale: 1}
	}
	return el.AnimatePose(pose, SnappyAnim())
}

// ApplySurfaceTransition enables smooth color and shadow breathing on hover/selection changes.
func ApplySurfaceTransition(el ui.Element, reduceMotion bool) ui.Element {
	d := DurationFeedback
	if reduceMotion {
		d = DurationReducedFade
	}
	return el.Transition(ui.ElementTransition{
		Duration: d,
		Ease:     ui.EaseOut,
		Colors:   true,
		Shadows:  true,
	})
}

// ApplyMatchedThumb attaches MyGo's matched-geometry transition to an active groove thumb so it
// glides and morphs width elastically between segments/tabs/sidebar items.
func ApplyMatchedThumb(el ui.Element, groupKey string, reduceMotion bool) ui.Element {
	if groupKey == "" || reduceMotion {
		return el
	}
	anim := SnappyAnim()
	return el.Transition(ui.ElementTransition{
		Match:     matchedThumbKey{group: groupKey},
		Animation: &anim,
		Position:  true,
		Size:      true,
		Colors:    true,
		Shadows:   true,
	})
}

// ApplyPageTransition animates view/tab content entering with a subtle upward float and fade.
func ApplyPageTransition(el ui.Element, pageKey any, reduceMotion bool) ui.Element {
	el = el.Key(pageKey)
	if reduceMotion {
		return el.Transition(ui.ElementTransition{
			Duration:     DurationReducedFade,
			ExitDuration: DurationReducedFade,
			Enter:        &ui.Motion{Opacity: 0},
			Exit:         &ui.Motion{Opacity: 0},
		})
	}
	anim := SoftAnim()
	return el.Transition(ui.ElementTransition{
		Animation:    &anim,
		ExitDuration: DurationPopOut,
		ExitEase:     ui.EaseIn,
		Enter:        &ui.Motion{Y: 12, Opacity: 0},
		Exit:         &ui.Motion{Y: -6, Opacity: 0},
	})
}

// ApplyModalTransition animates dialog cards popping in softly with spring scale + rise.
func ApplyModalTransition(el ui.Element, key any, reduceMotion bool) ui.Element {
	el = el.Key(key)
	if reduceMotion {
		return el.Transition(ui.ElementTransition{
			Duration:     DurationReducedFade,
			ExitDuration: DurationReducedFade,
			Enter:        &ui.Motion{Opacity: 0},
			Exit:         &ui.Motion{Opacity: 0},
		})
	}
	anim := SoftAnim()
	return el.Transition(ui.ElementTransition{
		Animation:    &anim,
		ExitDuration: DurationPopOut,
		ExitEase:     ui.EaseIn,
		Enter:        &ui.Motion{Y: 16, Scale: 0.94, Opacity: 0},
		Exit:         &ui.Motion{Y: 10, Scale: 0.96, Opacity: 0},
	})
}

// ApplyBackdropTransition smoothly fades modal/drawer scrim backdrops.
func ApplyBackdropTransition(el ui.Element, key any) ui.Element {
	return el.Key(key).Transition(ui.ElementTransition{
		Duration:     DurationPopIn,
		ExitDuration: DurationPopOut,
		Ease:         ui.EaseOut,
		ExitEase:     ui.EaseIn,
		Enter:        &ui.Motion{Opacity: 0},
		Exit:         &ui.Motion{Opacity: 0},
	})
}

// ApplyDrawerTransition slides right-aligned drawers smoothly from the right edge.
func ApplyDrawerTransition(el ui.Element, key any, reduceMotion bool) ui.Element {
	el = el.Key(key)
	if reduceMotion {
		return el.Transition(ui.ElementTransition{
			Duration:     DurationReducedFade,
			ExitDuration: DurationReducedFade,
			Enter:        &ui.Motion{Opacity: 0},
			Exit:         &ui.Motion{Opacity: 0},
		})
	}
	anim := SoftAnim()
	return el.Transition(ui.ElementTransition{
		Animation:    &anim,
		ExitDuration: 160 * time.Millisecond,
		ExitEase:     ui.EaseIn,
		Enter:        &ui.Motion{X: 44, Opacity: 0},
		Exit:         &ui.Motion{X: 36, Opacity: 0},
	})
}

// ApplyPopoverTransition animates compact toolbar flyouts dropping gently from their anchor.
func ApplyPopoverTransition(el ui.Element, key any, reduceMotion bool) ui.Element {
	el = el.Key(key)
	if reduceMotion {
		return el.Transition(ui.ElementTransition{
			Duration:     DurationReducedFade,
			ExitDuration: DurationReducedFade,
			Enter:        &ui.Motion{Opacity: 0},
			Exit:         &ui.Motion{Opacity: 0},
		})
	}
	return el.Transition(ui.ElementTransition{
		Duration:     ToolbarPopoverEnter,
		Ease:         ui.EaseOut,
		ExitDuration: ToolbarPopoverExit,
		ExitEase:     ui.EaseIn,
		Enter:        &ui.Motion{Y: -ToolbarPopoverOffsetYPX, Scale: 0.96, Opacity: 0},
		Exit:         &ui.Motion{Y: -4, Scale: 0.97, Opacity: 0},
	})
}

// ApplyToastTransition drops floating toast notifications gently from under the top bar.
func ApplyToastTransition(el ui.Element, key any, reduceMotion bool) ui.Element {
	el = el.Key(key)
	if reduceMotion {
		return el.Transition(ui.ElementTransition{
			Duration:     DurationReducedFade,
			ExitDuration: DurationReducedFade,
			Enter:        &ui.Motion{Opacity: 0},
			Exit:         &ui.Motion{Opacity: 0},
		})
	}
	anim := SnappyAnim()
	return el.Transition(ui.ElementTransition{
		Animation:    &anim,
		ExitDuration: DurationPopOut,
		ExitEase:     ui.EaseIn,
		Enter:        &ui.Motion{Y: -14, Scale: 0.94, Opacity: 0},
		Exit:         &ui.Motion{Y: -10, Scale: 0.96, Opacity: 0},
	})
}

// ApplyWidthTransition smoothly morphs horizontal indicator bars, dots, and progress fills.
func ApplyWidthTransition(el ui.Element, reduceMotion bool) ui.Element {
	if reduceMotion {
		return el
	}
	anim := SnappyAnim()
	return el.Transition(ui.ElementTransition{
		Animation: &anim,
		Width:     true,
		Colors:    true,
	})
}

// ApplyNumericTransition animates changing metric digits with an odometer roll (like SwiftUI numericText).
func ApplyNumericTransition(el ui.Element, reduceMotion bool) ui.Element {
	if reduceMotion {
		return el
	}
	anim := SnappyAnim()
	return el.ContentTransition(ui.ContentTransition{
		Numeric:   true,
		Animation: &anim,
	})
}

// ApplyCollapseTransition smoothly expands and collapses conditional rows (banners, inline PIN fields).
// It shares SoftAnim with ApplyHeightFollow / ApplyLayoutFollow so an expanding row, the
// container growing around it and the siblings sliding below it stay in lockstep (LESSONS L-020).
func ApplyCollapseTransition(el ui.Element, key any, reduceMotion bool) ui.Element {
	el = el.Key(key)
	if reduceMotion {
		return el.Transition(ui.ElementTransition{
			Duration:     DurationReducedFade,
			ExitDuration: DurationReducedFade,
			Enter:        &ui.Motion{Opacity: 0},
			Exit:         &ui.Motion{Opacity: 0},
		})
	}
	anim := SoftAnim()
	return el.Transition(ui.ElementTransition{
		Animation:    &anim,
		ExitDuration: DurationPopOut,
		ExitEase:     ui.EaseIn,
		Enter:        &ui.Motion{Collapse: true, Opacity: 0},
		Exit:         &ui.Motion{Collapse: true, Opacity: 0},
	})
}
