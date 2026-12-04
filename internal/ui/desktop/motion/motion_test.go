package motion

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSpringOptionsNeverPanicAndSettle(t *testing.T) {
	springs := []struct {
		name string
		sp   func() int64
	}{
		{"SnappySpring", func() int64 { return SnappySpring().SettleTime().Milliseconds() }},
		{"SoftSpring", func() int64 { return SoftSpring().SettleTime().Milliseconds() }},
		{"CarouselSpring", func() int64 { return CarouselSpring().SettleTime().Milliseconds() }},
	}
	for _, tc := range springs {
		ms := tc.sp()
		if ms <= 0 || ms > 2000 {
			t.Fatalf("%s settle time = %dms, out of sane range (0, 2000]", tc.name, ms)
		}
	}
	if SnappySpring().Bounce != 0 || SoftSpring().Bounce != 0 || CarouselSpring().Bounce != 0 {
		t.Fatalf("N4 springs must default bounce to 0 (L-026): snappy=%v soft=%v carousel=%v",
			SnappySpring().Bounce, SoftSpring().Bounce, CarouselSpring().Bounce)
	}
	if PressScale < 0.97 {
		t.Fatalf("PressScale = %v, want >= 0.97 (L-026)", PressScale)
	}
}

func TestAccessibilityNonMotionFlags(t *testing.T) {
	if !FeedbackColorAnim().NonMotion {
		t.Fatal("FeedbackColorAnim must set NonMotion=true so color transitions survive ReduceMotion")
	}
	if PressTransformAnim().NonMotion || PopInAnim().NonMotion || DialogAnim().NonMotion {
		t.Fatal("spatial transform animations must leave NonMotion=false so ReduceMotion snaps immediately")
	}
}

func TestComputeCarouselSlotFiveCardSymmetry(t *testing.T) {
	const total = 5
	active := 1 // e.g. card #2 focused in center

	center := ComputeCarouselSlot(1, active, total)
	leftWing := ComputeCarouselSlot(0, active, total)
	rightWing := ComputeCarouselSlot(2, active, total)
	leftRear := ComputeCarouselSlot(4, active, total)
	rightRear := ComputeCarouselSlot(3, active, total)

	if !center.Visible || center.Role != SlotCenterHero || center.OffsetX != 0 || center.ZOrder != 30 {
		t.Fatalf("unexpected center slot: %+v", center)
	}
	if !leftWing.Visible || !rightWing.Visible || leftWing.OffsetX != -rightWing.OffsetX {
		t.Fatalf("wings not symmetric: left=%+v right=%+v", leftWing, rightWing)
	}
	if !leftRear.Visible || !rightRear.Visible || leftRear.OffsetX != -rightRear.OffsetX {
		t.Fatalf("rears not symmetric: left=%+v right=%+v", leftRear, rightRear)
	}
	if !(center.Scale > leftWing.Scale && leftWing.Scale > leftRear.Scale) {
		t.Fatalf("invalid scale hierarchy: center=%v wing=%v rear=%v", center.Scale, leftWing.Scale, leftRear.Scale)
	}
}

func TestMotionHelpersApplyCleanlyWithAndWithoutReduceMotion(t *testing.T) {
	for _, reduce := range []bool{false, true} {
		tt := ui.NewTester(func(c *ui.Context) {
			ui.Column(c).Fill().Children(func() {
				ApplyTactilePose(ui.Box(c).Size(40, 20), true, false, reduce)
				ApplyHoverLift(ui.Box(c).Size(40, 20), true, reduce, 4, 1.02)
				ApplySurfaceTransition(ui.Box(c).Size(40, 20), reduce)
				ApplyMatchedThumb(ui.Box(c).Size(40, 20), "seg:test", reduce)
				ApplyPageTransition(ui.Box(c).Size(40, 20), "page-1", reduce)
				ApplyModalTransition(ui.Box(c).Size(40, 20), "modal-1", reduce)
				ApplyBackdropTransition(ui.Box(c).Size(40, 20), "bg-1")
				ApplyDrawerTransition(ui.Box(c).Size(40, 20), "drawer-1", reduce)
				ApplyPopoverTransition(ui.Box(c).Size(40, 20), "pop-1", reduce)
				ApplyToastTransition(ui.Box(c).Size(40, 20), "toast-1", reduce)
				ApplyWidthTransition(ui.Box(c).Size(40, 20), reduce)
				ApplyNumericTransition(ui.Text(c, "12 ms"), reduce)
				ApplyCollapseTransition(ui.Box(c).Size(40, 20), "collapse-1", reduce)
				ApplyHeightFollow(ui.Column(c).Size(40, 20), reduce)
				ApplyLayoutFollow(ui.Box(c).Size(40, 20), reduce)
				ApplyContentSwap(ui.Box(c).Size(40, 20), "swap-1", reduce)
				ApplyTextSwap(ui.Text(c, "Sign in"), reduce)
			})
		}, 320, 240)
		_ = tt
	}
}
