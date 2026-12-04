package motion

import "github.com/egoist/mygo/ui"

// Layout-stability helpers (LESSONS L-020).
//
// MyGo's ElementTransition interpolates boxes after layout (FLIP): a parent
// whose content grows does not follow by itself, and siblings below a row
// that expands jump unless they declare their own transition. These helpers
// give pages a named, token-driven way to keep mode switches calm.

// ApplyHeightFollow lets a container's height spring to its new layout height
// instead of snapping, clipping children while it is shorter than its content.
func ApplyHeightFollow(el ui.Element, reduceMotion bool) ui.Element {
	if reduceMotion {
		return el
	}
	anim := SoftAnim()
	return el.Clip().Transition(ui.ElementTransition{
		Animation: &anim,
		Height:    true,
	})
}

// ApplyLayoutFollow lets an element glide to its new position in its parent
// when siblings above it expand, collapse, or a sibling container resizes.
func ApplyLayoutFollow(el ui.Element, reduceMotion bool) ui.Element {
	if reduceMotion {
		return el
	}
	anim := SoftAnim()
	return el.Transition(ui.ElementTransition{
		Animation: &anim,
		Position:  true,
	})
}

// ApplyContentSwap swaps two different kinds of content in place (for example a
// password form and a QR panel): the old content fades out first, then the new
// one fades in, without any vertical offset that would cross the two copies.
func ApplyContentSwap(el ui.Element, key any, reduceMotion bool) ui.Element {
	enter, exit := DurationPopIn, DurationPopOut
	if reduceMotion {
		enter, exit = DurationReducedFade, DurationReducedFade
	}
	return el.Key(key).Transition(ui.ElementTransition{
		Duration:     enter,
		Ease:         ui.EaseOut,
		ExitDuration: exit,
		ExitEase:     ui.EaseIn,
		Colors:       true,
		Enter:        &ui.Motion{Opacity: 0},
		Exit:         &ui.Motion{Opacity: 0},
		AfterExits:   true,
	})
}

// ApplyTextSwap cross-fades a text whose wording changes with the mode
// (titles, subtitles) instead of hard-cutting it. Opacity only, so it is kept
// under ReduceMotion with the shorter reduced fade.
func ApplyTextSwap(el ui.Element, reduceMotion bool) ui.Element {
	anim := ui.Animation{Duration: DurationPopIn, Ease: ui.EaseOut, NonMotion: true}
	if reduceMotion {
		anim.Duration = DurationReducedFade
	}
	return el.ContentTransition(ui.ContentTransition{Animation: &anim})
}
