package main

import (
	"strings"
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

func TestEffectiveVideoFPSCapsSoftwareCodecs(t *testing.T) {
	cases := []struct {
		codec                    protocol.VideoCodec
		requested, width, height int
		relay                    bool
		want                     int
	}{
		{protocol.VideoCodecVP9, 120, 1920, 1080, false, 60},
		{protocol.VideoCodecVP8, 60, 1920, 1080, false, 60},
		{protocol.VideoCodecVP9, 120, 1280, 720, false, 60},
		{protocol.VideoCodecVP9, 120, 1920, 1080, true, 30},
		{protocol.VideoCodecVP9, 144, 3840, 2160, false, 30},
		{protocol.VideoCodecVP9, 60, 2560, 1440, false, 30},
		{protocol.VideoCodecAV1, 60, 1920, 1080, false, 30},
	}
	for _, tc := range cases {
		if got := effectiveVideoFPS(tc.codec, tc.requested, tc.width, tc.height, tc.relay); got != tc.want {
			t.Errorf("effectiveVideoFPS(%s,%d,%dx%d,relay=%v)=%d, want %d", tc.codec, tc.requested, tc.width, tc.height, tc.relay, got, tc.want)
		}
	}
	if videoBitrate(1920, 1080, false, false) <= 8_000_000 {
		t.Fatal("1080p bitrate is too low")
	}
	if videoBitrate(1920, 1080, true, false) > 5_000_000 {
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

func TestVideoFrameSizeForCodecCaps4K(t *testing.T) {
	width, height := videoFrameSizeForCodec(protocol.VideoSettings{Width: 4096, Height: 2160}, false, protocol.VideoCodecVP9)
	if width > 2560 || height > 1440 || width%2 != 0 || height%2 != 0 {
		t.Fatalf("VP9 4K cap = %dx%d, want <= 2560x1440 and even", width, height)
	}
}

func TestVideoBitrateYieldsToFiles(t *testing.T) {
	if got := videoBitrate(1920, 1080, false, true); got != 4_000_000 {
		t.Fatalf("file transfer P2P bitrate = %d, want 4 Mbps", got)
	}
	if got := videoBitrate(1920, 1080, true, true); got != 3_000_000 {
		t.Fatalf("file transfer TURN bitrate = %d, want 3 Mbps", got)
	}
}

func TestScaledVideoBitrateClampsAndScales(t *testing.T) {
	if got := scaledVideoBitrate(16_000_000, 100); got != 16_000_000 {
		t.Fatalf("100%% scale = %d", got)
	}
	if got := scaledVideoBitrate(16_000_000, 50); got != 8_000_000 {
		t.Fatalf("50%% scale = %d", got)
	}
	if got := scaledVideoBitrate(16_000_000, 1); got != 6_400_000 {
		t.Fatalf("minimum scale = %d", got)
	}
}

func TestVideoEncoderArgsUseIVFAndAvoidAV1BitrateOverride(t *testing.T) {
	vp9 := strings.Join(videoEncoderArgs(protocol.VideoCodecVP9, "libvpx-vp9", 16_000_000, 60), " ")
	if !strings.Contains(vp9, "-f ivf") || !strings.Contains(vp9, "libvpx-vp9") || strings.Contains(vp9, "h264") {
		t.Fatalf("VP9 encoder args = %s", vp9)
	}
	av1 := strings.Join(videoEncoderArgs(protocol.VideoCodecAV1, "libsvtav1", 16_000_000, 30), " ")
	if !strings.Contains(av1, "-b:v 16000000") || !strings.Contains(av1, "-svtav1-params rc=1") || strings.Contains(av1, "-maxrate") {
		t.Fatalf("AV1 VBR encoder args = %s", av1)
	}
}
