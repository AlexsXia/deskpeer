package main

import (
	"strings"
	"testing"
	"time"

	"syngnat.top/deskpeer/internal/protocol"
)

func TestEffectiveVideoFPSCapsSoftwareCodecs(t *testing.T) {
	cases := []struct {
		codec                    protocol.VideoCodec
		requested, width, height int
		relay                    bool
		want                     int
	}{
		{protocol.VideoCodecVP9, 120, 1920, 1080, false, 60},
		{protocol.VideoCodecVP8, 60, 1920, 1080, false, 60},
		{protocol.VideoCodecVP8, 60, 2048, 1152, false, 60},
		{protocol.VideoCodecVP9, 60, 2048, 1152, false, 60},
		{protocol.VideoCodecAV1, 60, 2048, 1152, false, 60},
		{protocol.VideoCodecVP9, 120, 1280, 720, false, 60},
		{protocol.VideoCodecVP9, 120, 1920, 1080, true, 30},
		{protocol.VideoCodecVP9, 144, 3840, 2160, false, 30},
		{protocol.VideoCodecVP9, 60, 2560, 1440, false, 60},
		{protocol.VideoCodecAV1, 60, 1920, 1080, false, 60},
	}
	for _, tc := range cases {
		if got := effectiveVideoFPS(tc.codec, tc.requested, tc.width, tc.height, tc.relay); got != tc.want {
			t.Errorf("effectiveVideoFPS(%s,%d,%dx%d,relay=%v)=%d, want %d", tc.codec, tc.requested, tc.width, tc.height, tc.relay, got, tc.want)
		}
	}
	if got := videoBitrate(1920, 1080, false, false); got != 12_000_000 {
		t.Fatalf("1080p bitrate = %d, want 12000000", got)
	}
	if got := videoBitrate(2560, 1440, false, false); got != 16_000_000 {
		t.Fatalf("1440p bitrate = %d, want 16000000", got)
	}
	if videoBitrate(1920, 1080, true, false) > 5_000_000 {
		t.Fatal("TURN bitrate is too high")
	}
}

func TestVideoFrameSizeRoundsForYUV420(t *testing.T) {
	width, height := videoFrameSize(protocol.VideoSettings{Width: 1365, Height: 769}, false)
	if width != 1364 || height != 768 {
		t.Fatalf("videoFrameSize = %dx%d, want 1364x768", width, height)
	}
	rw, rh := videoFrameSize(protocol.VideoSettings{Width: 1600, Height: 1200}, true)
	if rw != 960 || rh != 720 {
		t.Fatalf("relay aspect-preserving videoFrameSize = %dx%d, want 960x720", rw, rh)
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
	if got := scaledVideoBitrate(16_000_000, 20); got != 3_200_000 {
		t.Fatalf("20%% scale = %d, want 3200000", got)
	}
	if got := scaledVideoBitrate(16_000_000, 1); got != 2_400_000 {
		t.Fatalf("minimum scale = %d, want 2400000", got)
	}
}

func TestVideoEncoderArgsUseIVFAndAvoidAV1BitrateOverride(t *testing.T) {
	vp9 := strings.Join(videoEncoderArgs(protocol.VideoCodecVP9, "libvpx-vp9", 16_000_000, 60), " ")
	for _, want := range []string{
		"-f ivf",
		"libvpx-vp9",
		"-cpu-used 8",
		"-qmin 4",
		"-qmax 52",
		"-crf 24",
		"-tile-columns 2",
		"-threads ",
		"-b:v 16000000",
		"-maxrate 16000000",
		"-bufsize 16000000",
		"-g 120",
	} {
		if !strings.Contains(vp9, want) {
			t.Fatalf("VP9 encoder args missing %q: %s", want, vp9)
		}
	}
	for _, unwanted := range []string{"-aq-mode 3", "-max-intra-rate 200", "-minrate", "h264"} {
		if strings.Contains(vp9, unwanted) {
			t.Fatalf("VP9 encoder args should not contain %q: %s", unwanted, vp9)
		}
	}

	vp8 := strings.Join(videoEncoderArgs(protocol.VideoCodecVP8, "libvpx", 12_000_000, 60), " ")
	for _, want := range []string{
		"-cpu-used 10",
		"-slices 4",
		"-qmin 4",
		"-qmax 52",
		"-crf 22",
		"-screen-content-mode 1",
		"-auto-alt-ref 0",
		"-threads ",
		"-static-thresh 0",
		"-b:v 12000000",
		"-maxrate 12000000",
		"-bufsize 12000000",
		"-g 120",
	} {
		if !strings.Contains(vp8, want) {
			t.Fatalf("VP8 encoder args missing %q: %s", want, vp8)
		}
	}
	for _, unwanted := range []string{"-max-intra-rate 200", "-minrate"} {
		if strings.Contains(vp8, unwanted) {
			t.Fatalf("VP8 encoder args should not contain %q: %s", unwanted, vp8)
		}
	}

	vp8At30 := strings.Join(videoEncoderArgs(protocol.VideoCodecVP8, "libvpx", 5_000_000, 30), " ")
	if !strings.Contains(vp8At30, "-g 60") {
		t.Fatalf("VP8 30fps encoder args = %s", vp8At30)
	}
	av1 := strings.Join(videoEncoderArgs(protocol.VideoCodecAV1, "libsvtav1", 16_000_000, 30), " ")
	if !strings.Contains(av1, "-b:v 16000000") || !strings.Contains(av1, "-g 60") || !strings.Contains(av1, "-preset 9") || !strings.Contains(av1, "-svtav1-params rc=2:pred-struct=1:fast-decode=1:tile-columns=1:tile-rows=1:lookahead=0:fps-num=30:fps-denom=1") || strings.Contains(av1, "-maxrate") {
		t.Fatalf("AV1 CBR low-delay encoder args = %s", av1)
	}
	nvenc := strings.Join(videoEncoderArgs(protocol.VideoCodecAV1, "av1_nvenc", 20_000_000, 60), " ")
	if !strings.Contains(nvenc, "-tune ull") || !strings.Contains(nvenc, "-zerolatency 1") || !strings.Contains(nvenc, "-maxrate 24000000") {
		t.Fatalf("av1_nvenc encoder args = %s", nvenc)
	}
}

func TestEffectiveVideoBitrateHonorsMaxCapAndRelayBounds(t *testing.T) {
	// Upper cap below resolution default caps bitrate down.
	if got := effectiveVideoBitrate(1920, 1080, false, false, 100, 5_000); got != 5_000_000 {
		t.Fatalf("P2P capped bitrate = %d, want 5000000", got)
	}
	// High link-speed cap does NOT force 1080p above its resolution default (12 Mbps).
	if got := effectiveVideoBitrate(1920, 1080, false, false, 100, 250_000); got != 12_000_000 {
		t.Fatalf("P2P high-cap bitrate = %d, want 12000000", got)
	}
	// TURN high-cap does NOT inflate above relay default (4 Mbps), while lower cap caps down.
	if got := effectiveVideoBitrate(1920, 1080, true, false, 100, 20_000); got != 4_000_000 {
		t.Fatalf("TURN high-cap bitrate = %d, want 4000000", got)
	}
	if got := effectiveVideoBitrate(1920, 1080, true, false, 100, 2_000); got != 2_000_000 {
		t.Fatalf("TURN lower-cap bitrate = %d, want 2000000", got)
	}
	if got := effectiveVideoBitrate(1920, 1080, false, true, 100, 35_000); got != 4_000_000 {
		t.Fatalf("file-active bitrate = %d, want 4000000", got)
	}
	if got := videoCapturePixelFormat("av1_qsv"); got != "nv12" {
		t.Fatalf("av1_qsv capture pixel format = %q, want nv12", got)
	}
}

func TestVideoCaptureFPSArgsUsePassthroughForSVTAV1(t *testing.T) {
	if got := strings.Join(videoCaptureFPSArgs("libsvtav1", 30), " "); got != "-fps_mode passthrough" {
		t.Fatalf("libsvtav1 capture fps args = %q, want %q", got, "-fps_mode passthrough")
	}
	if got := strings.Join(videoCaptureFPSArgs("libvpx-vp9", 60), " "); got != "-fps_mode vfr" {
		t.Fatalf("libvpx-vp9 capture fps args = %q, want %q", got, "-fps_mode vfr")
	}
	if got := strings.Join(videoCaptureFPSArgs("libvpx", 30), " "); got != "-fps_mode vfr" {
		t.Fatalf("libvpx capture fps args = %q, want %q", got, "-fps_mode vfr")
	}
}

func TestRTPPacingPlanBoundsWindowsSleeps(t *testing.T) {
	if chunk, maxPacing := rtpPacingPlan(16, 60); chunk != 0 || maxPacing != 0 {
		t.Fatalf("small frame plan = (%d, %s), want (0, 0)", chunk, maxPacing)
	}
	for _, tc := range []struct {
		packets int
		fps     int
	}{
		{packets: 80, fps: 30},
		{packets: 160, fps: 60},
		{packets: 240, fps: 30},
	} {
		chunk, maxPacing := rtpPacingPlan(tc.packets, tc.fps)
		if chunk < 12 {
			t.Fatalf("chunk(%d, %d) = %d, want >= 12", tc.packets, tc.fps, chunk)
		}
		if chunks := (tc.packets + chunk - 1) / chunk; chunks > 8 {
			t.Fatalf("chunks(%d, %d) = %d, want <= 8", tc.packets, tc.fps, chunks)
		}
		if maxPacing <= 0 || maxPacing > 10*time.Millisecond {
			t.Fatalf("maxPacing(%d, %d) = %s, want (0, 10ms]", tc.packets, tc.fps, maxPacing)
		}
	}
}
