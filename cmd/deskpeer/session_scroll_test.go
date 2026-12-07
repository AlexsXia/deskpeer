package main

import (
	"math"
	"testing"
	"time"
)

func TestScrollRatchetedCrossOSCalibration(t *testing.T) {
	cases := []struct {
		name      string
		goos      string
		dx, dy    float64
		wantDX    int32
		wantDY    int32
	}{
		// Windows: mygo sends 99 DIPs per 3-line wheel notch -> exact ±120 WHEEL_DELTA.
		{name: "windows down 1 click", goos: "windows", dy: 99, wantDY: -120},
		{name: "windows up 1 click", goos: "windows", dy: -99, wantDY: 120},
		{name: "windows horizontal right", goos: "windows", dx: 99, wantDX: 120},
		// Linux: mygo sends 50 DIPs per notch -> exact ±120 WHEEL_DELTA.
		{name: "linux down 1 click", goos: "linux", dy: 50, wantDY: -120},
		{name: "linux up 1 click", goos: "linux", dy: -50, wantDY: 120},
		// macOS: mygo already multiplies scrollingDelta * 40 DIPs (4..120 DIPs/notch).
		{name: "darwin ultra-slow 0.1 tick floor", goos: "darwin", dy: 4, wantDY: -40},
		{name: "darwin ultra-slow up floor", goos: "darwin", dy: -4, wantDY: 40},
		{name: "darwin 1-line click (40 DIPs)", goos: "darwin", dy: 40, wantDY: -48},
		{name: "darwin normal click (100 DIPs)", goos: "darwin", dy: 100, wantDY: -120},
		{name: "darwin 3-line click (120 DIPs)", goos: "darwin", dy: 120, wantDY: -144},
		{name: "darwin horizontal fling clamped", goos: "darwin", dx: 5000, wantDX: 1200},
		{name: "darwin vertical fling clamped", goos: "darwin", dy: 5000, wantDY: -1200},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotDX, gotDY, remX, remY := scaleInputScrollDelta(tc.goos, false, tc.dx, tc.dy, 0.7, -0.4)
			if gotDX != tc.wantDX || gotDY != tc.wantDY {
				t.Fatalf("scaleInputScrollDelta(%s, false, %.1f, %.1f) = (%d, %d), want (%d, %d)",
					tc.goos, tc.dx, tc.dy, gotDX, gotDY, tc.wantDX, tc.wantDY)
			}
			if remX != 0 || remY != 0 {
				t.Fatalf("ratcheted scroll must clear remainders, got (%.2f, %.2f)", remX, remY)
			}
		})
	}
}

func TestScrollPreciseSubPixelAccumulationAndCoalesceInterval(t *testing.T) {
	if scrollCoalesceInterval != 8*time.Millisecond {
		t.Fatalf("scrollCoalesceInterval = %s, want 8ms", scrollCoalesceInterval)
	}
	// Sub-pixel trackpad gesture: 0.5 DIP * 1.2 = 0.6 -> no integer delta yet, preserved in remainder.
	dx, dy, remX, remY := scaleInputScrollDelta("darwin", true, 0, 0.5, 0, 0)
	if dx != 0 || dy != 0 || math.Abs(remY+0.6) > 1e-6 {
		t.Fatalf("step 1 = dx:%d dy:%d rem:(%.3f,%.3f), want dy=0 remY=-0.6", dx, dy, remX, remY)
	}
	// Second 0.5 DIP pushes remainder to -1.2 -> emits -1 and keeps -0.2.
	dx, dy, remX, remY = scaleInputScrollDelta("darwin", true, 0, 0.5, remX, remY)
	if dx != 0 || dy != -1 || math.Abs(remY+0.2) > 1e-6 {
		t.Fatalf("step 2 = dx:%d dy:%d rem:(%.3f,%.3f), want dy=-1 remY=-0.2", dx, dy, remX, remY)
	}
	// 100 DIP precise swipe -> exact -120 WHEEL_DELTA.
	dx, dy, _, _ = scaleInputScrollDelta("darwin", true, 10, 100, 0, 0)
	if dx != 12 || dy != -120 {
		t.Fatalf("100 DIP precise = (%d, %d), want (12, -120)", dx, dy)
	}
	// Clamp bounds enforced at ±1200.
	if got := clampScrollDelta(99999); got != 1200 {
		t.Fatalf("clampScrollDelta(99999) = %d, want 1200", got)
	}
	if got := clampScrollDelta(-99999); got != -1200 {
		t.Fatalf("clampScrollDelta(-99999) = %d, want -1200", got)
	}
}
