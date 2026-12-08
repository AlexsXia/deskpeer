//go:build darwin && cgo

package capture

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"
)

func TestNormalizeDarwinRefreshRate(t *testing.T) {
	cases := []struct {
		hz   float64
		want int
	}{
		{0, 60},
		{-1, 60},
		{math.NaN(), 60},
		{math.Inf(1), 60},
		{59.94, 60},
		{60.0, 60},
		{90.0, 90},
		{119.88, 120},
		{120.0, 120},
		{144.0, 144},
	}
	for _, tc := range cases {
		if got := normalizeDarwinRefreshRate(tc.hz); got != tc.want {
			t.Errorf("normalizeDarwinRefreshRate(%v) = %d, want %d", tc.hz, got, tc.want)
		}
	}
	rates := displayRefreshRates(1)
	if len(rates) != 1 || rates[0] <= 0 {
		t.Fatalf("displayRefreshRates(1) = %v, want positive refresh rate", rates)
	}
}

func TestStartDisplayStreamRespectsCanceledContext(t *testing.T) {
	if sckStartTimeout > 5*time.Second {
		t.Fatalf("sckStartTimeout = %s, want <= 5s", sckStartTimeout)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	stream, err := StartDisplayStreamWithFormat(ctx, 0, 1280, 720, 60, false, false)
	if stream != nil {
		_ = stream.Close()
		t.Fatal("expected nil stream for canceled context")
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("StartDisplayStreamWithFormat(canceled) err = %v, want context.Canceled", err)
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("canceled StartDisplayStreamWithFormat took %s, want prompt return", elapsed)
	}
}

func TestSCKMinimumFrameIntervalProvidesVSyncHeadroom(t *testing.T) {
	for _, tc := range []struct {
		fps     int
		wantFPS int
	}{
		{0, 60},
		{30, 30},
		{60, 60},
		{90, 90},
		{120, 120},
		{240, 120},
	} {
		val, scale := sckMinimumFrameInterval(tc.fps)
		if val != 1000 || scale != int32(tc.wantFPS*1050) {
			t.Fatalf("sckMinimumFrameInterval(%d) = (%d, %d), want (1000, %d)", tc.fps, val, scale, tc.wantFPS*1050)
		}
		// Must be strictly shorter than nominal 1/wantFPS by ~5% so VSync jitter never drops frames.
		interval := float64(val) / float64(scale)
		nominal := 1.0 / float64(tc.wantFPS)
		if interval >= nominal || interval < nominal*0.90 {
			t.Fatalf("fps=%d interval=%.6fs vs nominal=%.6fs, want ~5%% headroom", tc.fps, interval, nominal)
		}
	}
}
