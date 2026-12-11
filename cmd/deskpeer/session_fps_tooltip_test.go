package main

import (
	"strings"
	"testing"
)

func TestVideoIVFFrameQueueHasHeadroomFor120FPS(t *testing.T) {
	if videoIVFFrameQueueCap < 60 {
		t.Fatalf("videoIVFFrameQueueCap = %d, want >= 60 to absorb 120 fps bursts", videoIVFFrameQueueCap)
	}
}

func TestClampFPSForLocalDisplay(t *testing.T) {
	cases := []struct {
		fps, hz, want int
	}{
		{120, 100, 100},
		{120, 120, 120},
		{120, 0, 120},
		{60, 120, 60},
		{90, 60, 60},
		{120, 24, 120},
	}
	for _, tc := range cases {
		if got := clampFPSForLocalDisplay(tc.fps, tc.hz); got != tc.want {
			t.Errorf("clampFPSForLocalDisplay(%d, %d) = %d, want %d", tc.fps, tc.hz, got, tc.want)
		}
	}
}

func TestFormatFPSControlTooltipExplainsNodeAndDecodeLimit(t *testing.T) {
	origLocale := appLocale
	appLocale = func() string { return "en" }
	t.Cleanup(func() { appLocale = origLocale })

	got := formatFPSControlTooltip(200000, "Shenzhen (200M)", true)
	for _, want := range []string{"200 Mbps", "120 fps", "display refresh"} {
		if !strings.Contains(got, want) {
			t.Errorf("high-bandwidth hardware-decode tooltip %q missing %q", got, want)
		}
	}
	if strings.Contains(got, "no hardware decoder") {
		t.Errorf("hardware-decode tooltip %q should not carry the software caveat", got)
	}

	got = formatFPSControlTooltip(200000, "Shenzhen (200M)", false)
	if !strings.Contains(got, "no hardware decoder") {
		t.Errorf("software-decode tooltip %q missing the software caveat", got)
	}

	got = formatFPSControlTooltip(3200, "Guangzhou (4M)", true)
	for _, want := range []string{"3.2 Mbps", "60 fps"} {
		if !strings.Contains(got, want) {
			t.Errorf("low-bandwidth relay tooltip %q missing %q", got, want)
		}
	}
	if strings.Contains(got, "no hardware decoder") {
		t.Errorf("hardware-decode tooltip %q should not carry the software caveat", got)
	}

	got = formatFPSControlTooltip(0, "", true)
	if !strings.Contains(got, "P2P") || !strings.Contains(got, "120 fps") {
		t.Errorf("P2P tooltip %q missing P2P/120 fps", got)
	}
}
