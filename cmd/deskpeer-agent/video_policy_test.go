package main

import (
	"testing"

	"syngnat.top/deskpeer/internal/protocol"
)

func TestEffectiveScreenFPSCapsJPEGDataChannel(t *testing.T) {
	cases := []struct {
		requested, width, height int
		relay                    bool
		want                     int
	}{
		{120, 1920, 1080, false, 30},
		{240, 2560, 1440, false, 20},
		{120, 1280, 720, false, 60},
		{240, 1920, 1080, true, 15},
		{30, 1920, 1080, false, 30},
		{0, 1920, 1080, false, 30},
	}
	for _, tc := range cases {
		if got := effectiveScreenFPS(tc.requested, tc.width, tc.height, tc.relay); got != tc.want {
			t.Errorf("effectiveScreenFPS(%d,%dx%d,relay=%v)=%d, want %d", tc.requested, tc.width, tc.height, tc.relay, got, tc.want)
		}
	}
}

func TestEffectiveH264FPSKeepsHardwareRateHigh(t *testing.T) {
	cases := []struct {
		requested, width, height int
		relay                    bool
		want                     int
	}{
		{120, 1920, 1080, false, 60},
		{60, 1920, 1080, false, 60},
		{120, 1280, 720, false, 60},
		{120, 1920, 1080, true, 30},
		{144, 3840, 2160, false, 30},
	}
	for _, tc := range cases {
		if got := effectiveH264FPS(tc.requested, tc.width, tc.height, tc.relay); got != tc.want {
			t.Errorf("effectiveH264FPS(%d,%dx%d,relay=%v)=%d, want %d", tc.requested, tc.width, tc.height, tc.relay, got, tc.want)
		}
	}
	if h264Bitrate(1920, 1080, false, false) <= 8_000_000 {
		t.Fatal("1080p hardware bitrate is too low")
	}
	if h264Bitrate(1920, 1080, true, false) > 5_000_000 {
		t.Fatal("TURN bitrate is too high")
	}
}
func TestScreenQueueLimitKeepsLatencyBounded(t *testing.T) {
	if got := screenQueueLimit(false); got != 512<<10 {
		t.Fatalf("P2P queue limit = %d", got)
	}
	if got := screenQueueLimit(true); got != 192<<10 {
		t.Fatalf("relay queue limit = %d", got)
	}
}

func TestTargetJPEGBytesAndQuality(t *testing.T) {
	p2p := targetJPEGBytes(1920, 1080, false)
	relay := targetJPEGBytes(1920, 1080, true)
	if p2p <= relay || p2p < 64<<10 || relay > 48<<10 {
		t.Fatalf("targets p2p=%d relay=%d", p2p, relay)
	}
	if got := nextJPEGQuality(55, p2p*2, p2p); got >= 55 {
		t.Fatalf("oversized frame quality = %d, want lower", got)
	}
	if got := nextJPEGQuality(55, p2p/3, p2p); got <= 55 {
		t.Fatalf("small frame quality = %d, want higher", got)
	}
	if got := nextJPEGQuality(1, 1, 1); got != minJPEGQuality {
		t.Fatalf("minimum quality = %d", got)
	}
	if got := nextJPEGQuality(100, 1, p2p); got != maxJPEGQuality {
		t.Fatalf("maximum quality = %d", got)
	}
}

func TestVideoFrameSizeRoundsForYUV420(t *testing.T) {
	width, height := videoFrameSize(protocol.VideoSettings{Width: 1365, Height: 769}, false)
	if width != 1364 || height != 768 {
		t.Fatalf("videoFrameSize = %dx%d, want 1364x768", width, height)
	}
}

func TestH264BitrateYieldsToFiles(t *testing.T) {
	if got := h264Bitrate(1920, 1080, false, true); got != 4_000_000 {
		t.Fatalf("file transfer P2P bitrate = %d, want 4 Mbps", got)
	}
	if got := h264Bitrate(1920, 1080, true, true); got != 3_000_000 {
		t.Fatalf("file transfer TURN bitrate = %d, want 3 Mbps", got)
	}
}

func TestScaledH264BitrateClampsAndScales(t *testing.T) {
	if got := scaledH264Bitrate(16_000_000, 100); got != 16_000_000 {
		t.Fatalf("100%% scale = %d", got)
	}
	if got := scaledH264Bitrate(16_000_000, 50); got != 8_000_000 {
		t.Fatalf("50%% scale = %d", got)
	}
	if got := scaledH264Bitrate(16_000_000, 1); got != 6_400_000 {
		t.Fatalf("minimum scale = %d", got)
	}
}
