package main

import (
	"image"
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestComputeAspectFitWindowSizeTrimsBlackBars(t *testing.T) {
	// 1. Tall 12T window (1024x853) viewing 16:9 (2560x1440) -> trims height to eliminate top/bottom bars.
	w, h, changed := computeAspectFitWindowSize(1024, 853, 2560, 1440, sessionChrome12TW, sessionChrome12TH, 720, 480)
	if !changed {
		t.Fatal("expected tall window to trim excess vertical letterbox")
	}
	if w != 1024 || h != 652 {
		t.Fatalf("tall window snap = (%d,%d), want (1024,652)", w, h)
	}

	// 2. Wide 12T window (1800x850) viewing 16:9 (2560x1440) -> trims width to eliminate side pillarboxes.
	w2, h2, changed2 := computeAspectFitWindowSize(1800, 850, 2560, 1440, sessionChrome12TW, sessionChrome12TH, 720, 480)
	if !changed2 {
		t.Fatal("expected wide window to trim excess horizontal pillarbox")
	}
	if w2 != 1376 || h2 != 850 {
		t.Fatalf("wide window snap = (%d,%d), want (1376,850)", w2, h2)
	}

	// 3. N4 window (1800x900, chromeW=24, chromeH=97) viewing 16:9 -> trims width accounting for stage padding.
	w3, h3, changed3 := computeAspectFitWindowSize(1800, 900, 2560, 1440, sessionChromeN4W, sessionChromeN4H, 720, 480)
	if !changed3 {
		t.Fatal("expected wide N4 window to trim excess horizontal pillarbox")
	}
	if w3 != 1452 || h3 != 900 {
		t.Fatalf("wide N4 window snap = (%d,%d), want (1452,900)", w3, h3)
	}

	// 4. Already matching 16:9 within tolerance -> no-op.
	if _, _, changed4 := computeAspectFitWindowSize(1440, 886, 2560, 1440, sessionChrome12TW, sessionChrome12TH, 720, 480); changed4 {
		t.Fatal("expected already-matching 16:9 window not to resize")
	}
}

func TestSessionWindowBackgroundColorFollowsAppearance(t *testing.T) {
	a := &app{appearance: appearanceLight}
	if got := a.sessionWindowBackgroundColor(); got != "#F6F2F9" {
		t.Fatalf("light 12T bg = %q, want #F6F2F9", got)
	}
	a.appearance = appearanceDark
	if got := a.sessionWindowBackgroundColor(); got != "#141117" {
		t.Fatalf("dark 12T bg = %q, want #141117", got)
	}
	a.appearance = appearanceSystem
	if got := a.sessionWindowBackgroundColor(); got != "light-dark(#F6F2F9, #141117)" {
		t.Fatalf("system 12T bg = %q, want light-dark(#F6F2F9, #141117)", got)
	}
}

func TestNormalizedBoundsSupportsFillBoxPointerMapping(t *testing.T) {
	cs := &controllerSession{
		bitmap: ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 1920, 1080))),
	}
	var ctx *ui.Context
	ui.NewTester(func(c *ui.Context) {
		ctx = c
		ui.Image(c, cs.bitmap).Size(1000, 800).Fit(cs.videoImageFit()).Bind(&cs.screen)
	}, 1000, 800)

	// In Contain mode on a 1000x800 box, y=20 sits inside the top letterbox (outside=false).
	if _, _, inside, ok := cs.normalizedBounds(ctx, 500, 20); !ok || inside {
		t.Fatalf("contain mode expected top letterbox y=20 to be outside, got inside=%v ok=%v", inside, ok)
	}

	// In FillBox mode on the same 1000x800 box, y=20 is inside and maps linearly to 20/800 = 0.025.
	cs.fitMode = sessionFitFill
	nx, ny, inside, ok := cs.normalizedBounds(ctx, 500, 20)
	if !ok || !inside {
		t.Fatalf("fill mode expected y=20 to be inside, got inside=%v ok=%v", inside, ok)
	}
	if math.Abs(nx-0.5) > 0.001 || math.Abs(ny-0.025) > 0.001 {
		t.Fatalf("fill mode normalized = (%.4f, %.4f), want (0.5000, 0.0250)", nx, ny)
	}
}
