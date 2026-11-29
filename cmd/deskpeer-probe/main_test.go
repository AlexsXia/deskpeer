package main

import (
	"math"
	"testing"
	"time"
)

func TestMeasureScreenFPS(t *testing.T) {
	start := time.Now()
	last := start.Add(2 * time.Second).UnixNano()
	if got := measureScreenFPS(61, start.UnixNano(), last); math.Abs(got-30) > 0.001 {
		t.Fatalf("measured fps = %.3f, want 30", got)
	}
	if got := measureScreenFPS(1, start.UnixNano(), last); got != 0 {
		t.Fatalf("single-frame fps = %.3f, want 0", got)
	}
	if got := measureScreenFPS(10, 0, last); got != 0 {
		t.Fatalf("missing-start fps = %.3f, want 0", got)
	}
}
