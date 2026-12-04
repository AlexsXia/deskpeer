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
