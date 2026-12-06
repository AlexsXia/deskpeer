package main

import (
	"image"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"syngnat.top/deskpeer/internal/capture"
	"syngnat.top/deskpeer/internal/protocol"
)

func TestEffectiveVideoFPSCapsSoftwareCodecs(t *testing.T) {
	cases := []struct {
		codec                    protocol.VideoCodec
		requested, width, height int
		relay                    bool
		want                     int
	}{
		{protocol.VideoCodecVP9, 120, 1920, 1080, false, 120},
		{protocol.VideoCodecAV1, 90, 2560, 1440, false, 90},
		{protocol.VideoCodecVP8, 60, 1920, 1080, false, 60},
		{protocol.VideoCodecVP8, 60, 2048, 1152, false, 60},
		{protocol.VideoCodecVP9, 60, 2048, 1152, false, 60},
		{protocol.VideoCodecAV1, 60, 2048, 1152, false, 60},
		{protocol.VideoCodecVP9, 120, 1280, 720, false, 120},
		{protocol.VideoCodecVP9, 144, 1920, 1080, false, 120},
		{protocol.VideoCodecVP9, 120, 1920, 1080, true, 30},
		{protocol.VideoCodecVP9, 144, 3840, 2160, false, 30},
		{protocol.VideoCodecVP9, 60, 2560, 1440, false, 60},
		{protocol.VideoCodecAV1, 60, 1920, 1080, false, 60},
	}
	for _, tc := range cases {
		if got := effectiveVideoFPS(tc.codec, tc.requested, tc.width, tc.height, tc.relay, 0); got != tc.want {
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
	if rw != 1600 || rh != 1200 {
		t.Fatalf("relay videoFrameSize = %dx%d, want 1600x1200", rw, rh)
	}
}

func TestVideoFrameSizeForCodecCaps4K(t *testing.T) {
	width, height := videoFrameSizeForCodec(protocol.VideoSettings{Width: 4096, Height: 2160}, false, protocol.VideoCodecVP9)
	if width > 2560 || height > 1440 || width%2 != 0 || height%2 != 0 {
		t.Fatalf("VP9 4K cap = %dx%d, want <= 2560x1440 and even", width, height)
	}
}

func TestLockedDarwinCapturePolicy(t *testing.T) {
	tests := []struct {
		name    string
		locked  bool
		backend string
		want    bool
	}{
		{"unlocked", false, "", false},
		{"locked auto", true, "", true},
		{"locked sck override", true, "sck", false},
		{"locked avfoundation override", true, "avfoundation", false},
		{"locked explicit locked", true, "locked", true},
	}
	for _, tt := range tests {
		if got := shouldUseLockedDarwinCapture(tt.locked, tt.backend); got != tt.want {
			t.Errorf("%s: shouldUseLockedDarwinCapture(%v, %q) = %v, want %v", tt.name, tt.locked, tt.backend, got, tt.want)
		}
	}
}

func TestLockedDarwinCaptureHonorsNativeDisable(t *testing.T) {
	if shouldTryLockedDarwinCapture(true, "", false) {
		t.Fatal("locked capture must not run after native capture was disabled")
	}
	if !shouldTryLockedDarwinCapture(true, "", true) {
		t.Fatal("locked capture should run when native capture is allowed")
	}
}

func TestLockedDarwinCaptureFPS(t *testing.T) {
	tests := []struct {
		requested int
		want      int
	}{
		{0, 30},
		{5, 5},
		{15, 15},
		{30, 30},
		{120, 30},
	}
	for _, tt := range tests {
		if got := lockedDarwinCaptureFPS(tt.requested); got != tt.want {
			t.Errorf("lockedDarwinCaptureFPS(%d) = %d, want %d", tt.requested, got, tt.want)
		}
	}
}

func TestVideoBitrateYieldsToFiles(t *testing.T) {
	if got := videoBitrate(1920, 1080, false, true); got != 4_000_000 {
		t.Fatalf("file transfer P2P bitrate = %d, want 4 Mbps", got)
	}
	if got := videoBitrate(1920, 1080, true, true); got != 1_800_000 {
		t.Fatalf("file transfer TURN bitrate = %d, want 1.8 Mbps", got)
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
	if got := scaledVideoBitrate(16_000_000, 1); got != 1_000_000 {
		t.Fatalf("minimum scale floor = %d, want 1000000", got)
	}
	if got := scaledVideoBitrate(100_000_000, 1); got != 2_000_000 {
		t.Fatalf("100 Mbps minimum scale = %d, want 2000000", got)
	}
}

func TestVideoEncoderArgsUseIVFAndAvoidAV1BitrateOverride(t *testing.T) {
	vp9 := strings.Join(videoEncoderArgs(protocol.VideoCodecVP9, "libvpx-vp9", 16_000_000, 60), " ")
	for _, want := range []string{
		"-f ivf",
		"libvpx-vp9",
		"-cpu-used 8",
		"-qmin 8",
		"-qmax 56",
		"-overshoot-pct 5",
		"-max-intra-rate 160",
		"-static-thresh 1",
		"-tile-columns 2",
		"-threads ",
		"-b:v 16000000",
		"-minrate 16000000",
		"-maxrate 16000000",
		"-bufsize 4000000",
		"-g 120",
	} {
		if !strings.Contains(vp9, want) {
			t.Fatalf("VP9 encoder args missing %q: %s", want, vp9)
		}
	}
	for _, unwanted := range []string{"-aq-mode 3", "-crf", "h264"} {
		if strings.Contains(vp9, unwanted) {
			t.Fatalf("VP9 encoder args should not contain %q: %s", unwanted, vp9)
		}
	}

	vp8 := strings.Join(videoEncoderArgs(protocol.VideoCodecVP8, "libvpx", 12_000_000, 60), " ")
	for _, want := range []string{
		"-cpu-used 10",
		"-slices 4",
		"-qmin 8",
		"-qmax 56",
		"-overshoot-pct 5",
		"-max-intra-rate 160",
		"-screen-content-mode 1",
		"-auto-alt-ref 0",
		"-threads ",
		"-static-thresh 1",
		"-b:v 12000000",
		"-minrate 12000000",
		"-maxrate 12000000",
		"-bufsize 3000000",
		"-g 120",
	} {
		if !strings.Contains(vp8, want) {
			t.Fatalf("VP8 encoder args missing %q: %s", want, vp8)
		}
	}
	for _, unwanted := range []string{"-crf"} {
		if strings.Contains(vp8, unwanted) {
			t.Fatalf("VP8 encoder args should not contain %q: %s", unwanted, vp8)
		}
	}

	vp8At30 := strings.Join(videoEncoderArgs(protocol.VideoCodecVP8, "libvpx", 2_800_000, 30), " ")
	for _, want := range []string{"-g 60", "-qmin 10", "-qmax 60", "-overshoot-pct 5", "-max-intra-rate 120", "-minrate 2800000", "-bufsize 700000"} {
		if !strings.Contains(vp8At30, want) {
			t.Fatalf("VP8 30fps TURN encoder args missing %q: %s", want, vp8At30)
		}
	}
	av1 := strings.Join(videoEncoderArgs(protocol.VideoCodecAV1, "libsvtav1", 16_000_000, 30), " ")
	if !strings.Contains(av1, "-b:v 16000000") || !strings.Contains(av1, "-g 60") || !strings.Contains(av1, "-preset 9") || !strings.Contains(av1, "-svtav1-params rtc=1:rc=2:pred-struct=1:fast-decode=1:tile-columns=1:tile-rows=1:lookahead=0:sharpness=2:buf-sz=500:buf-initial-sz=250:buf-optimal-sz=350:undershoot-pct=95:overshoot-pct=5:fps-num=30:fps-denom=1") || strings.Contains(av1, "-maxrate") {
		t.Fatalf("AV1 RTC CBR low-delay encoder args = %s", av1)
	}
	vp9At120 := strings.Join(videoEncoderArgs(protocol.VideoCodecVP9, "libvpx-vp9", 16_000_000, 120), " ")
	if !strings.Contains(vp9At120, "-g 180") || !strings.Contains(vp9At120, "-keyint_min 180") {
		t.Fatalf("VP9 120fps encoder args missing capped keyframe interval (-g 180): %s", vp9At120)
	}
	av1At120 := strings.Join(videoEncoderArgs(protocol.VideoCodecAV1, "libsvtav1", 16_000_000, 120), " ")
	if !strings.Contains(av1At120, "-g 180") || !strings.Contains(av1At120, "rtc=1:") || !strings.Contains(av1At120, "buf-sz=500:") || !strings.Contains(av1At120, "fps-num=120:fps-denom=1") {
		t.Fatalf("AV1 120fps encoder args mismatch: %s", av1At120)
	}
	av1Clamped := strings.Join(videoEncoderArgs(protocol.VideoCodecAV1, "libsvtav1", 200_000_000, 60), " ")
	if !strings.Contains(av1Clamped, "-b:v 100000000") {
		t.Fatalf("AV1 bitrate > 100 Mbps was not clamped to encoder max: %s", av1Clamped)
	}
	av1MF := strings.Join(videoEncoderArgs(protocol.VideoCodecAV1, "av1_mf", 24_000_000, 60), " ")
	if !strings.Contains(av1MF, "-quality 90") {
		t.Fatalf("av1_mf encoder args missing -quality 90: %s", av1MF)
	}
	nvenc := strings.Join(videoEncoderArgs(protocol.VideoCodecAV1, "av1_nvenc", 20_000_000, 60), " ")
	if !strings.Contains(nvenc, "-tune ull") || !strings.Contains(nvenc, "-zerolatency 1") || !strings.Contains(nvenc, "-maxrate 24000000") {
		t.Fatalf("av1_nvenc encoder args = %s", nvenc)
	}

	// High-bitrate VP9 (>= 24 Mbps) tightens qmin/qmax in true CBR mode while keeping keyframe spikes bounded and supports Profile 1 yuv444p.
	vp9444 := strings.Join(videoEncoderArgsWithChroma(protocol.VideoCodecVP9, "libvpx-vp9", 50_000_000, 60, true), " ")
	for _, want := range []string{"-profile:v 1", "-pix_fmt yuv444p", "-qmin 6", "-qmax 50", "-max-intra-rate 160", "-b:v 50000000", "-minrate 50000000", "-maxrate 50000000"} {
		if !strings.Contains(vp9444, want) {
			t.Fatalf("VP9 444 high-bitrate args missing %q: %s", want, vp9444)
		}
	}
	if strings.Contains(vp9444, "-crf") {
		t.Fatalf("VP9 444 args must use true CBR without -crf: %s", vp9444)
	}
	if got := videoScaleFilter(2560, 1440, 1920, 1080, "bgra", "yuv444p"); got != "scale=1920:1080:flags=lanczos+accurate_rnd+full_chroma_int:out_color_matrix=bt709,format=yuv444p" {
		t.Fatalf("videoScaleFilter = %q", got)
	}
	if !effectiveChroma444(protocol.VideoSettings{ChromaSubsampling: protocol.ChromaSubsampling444}, protocol.VideoCodecVP9, "libvpx-vp9", false) {
		t.Fatal("expected effectiveChroma444=true for P2P libvpx-vp9")
	}
	if effectiveChroma444(protocol.VideoSettings{ChromaSubsampling: protocol.ChromaSubsampling444}, protocol.VideoCodecVP9, "libvpx-vp9", true) {
		t.Fatal("expected effectiveChroma444=false on TURN relay")
	}
	if effectiveChroma444(protocol.VideoSettings{ChromaSubsampling: protocol.ChromaSubsampling444}, protocol.VideoCodecAV1, "libsvtav1", false) {
		t.Fatal("expected effectiveChroma444=false on libsvtav1")
	}
}

func TestEffectiveVideoBitrateHonorsMaxCapAndRelayBounds(t *testing.T) {
	// Upper cap below resolution default scales bitrate down.
	if got := effectiveVideoBitrate(1920, 1080, false, false, 100, 5_000); got != 5_000_000 {
		t.Fatalf("P2P capped bitrate = %d, want 5000000", got)
	}
	// Explicit P2P user cap above resolution default raises the target up to
	// the quality ceiling (~0.3 bpp: 1080p60 = 37.3 Mbps), never to the raw cap.
	if got := effectiveVideoBitrate(1920, 1080, false, false, 100, 24_000); got != 24_000_000 {
		t.Fatalf("P2P raised bitrate = %d, want 24000000", got)
	}
	if got := effectiveVideoBitrate(1920, 1080, false, false, 100, 50_000); got != 37_324_800 {
		t.Fatalf("P2P 50 Mbps cap = %d, want 1080p60 ceiling 37324800", got)
	}
	if got := effectiveVideoBitrate(1920, 1080, false, false, 100, 100_000); got != 37_324_800 {
		t.Fatalf("P2P 100 Mbps cap = %d, want 1080p60 ceiling 37324800", got)
	}
	if got := effectiveVideoBitrate(1920, 1080, false, false, 100, 250_000); got != 37_324_800 {
		t.Fatalf("P2P high-cap bitrate = %d, want 37324800", got)
	}
	// TURN defaults fit inside a 4 Mbps relay server (capped at 3.2 Mbps
	// even if the user's P2P cap is 20–100 Mbps) and scale down to 1 Mbps floor.
	if got := effectiveVideoBitrate(1920, 1080, true, false, 100, 20_000); got != 3_200_000 {
		t.Fatalf("TURN high-cap bitrate = %d, want 3200000", got)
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

func TestApplyVideoSettingsUsesRetinaPixelDimensions(t *testing.T) {
	ls := &liveSession{
		agent: &agent{log: slog.New(slog.NewTextHandler(io.Discard, nil))},
		monitors: []capture.Monitor{{
			ID:          0,
			Name:        "Display 1",
			Bounds:      image.Rect(0, 0, 1512, 982),
			PixelWidth:  3024,
			PixelHeight: 1964,
			RefreshRate: 60,
			Primary:     true,
		}},
		monitorsAt: time.Now(),
	}
	ls.monitorID.Store(0)

	// Selecting 1080p must NOT clamp down to logical DIP 1512x982.
	s1080 := ls.applyVideoSettings(&protocol.VideoSettings{FPS: 60, Width: 1920, Height: 1080, Codec: protocol.VideoCodecVP9})
	if s1080.Width != 1920 || s1080.Height != 1080 {
		t.Fatalf("1080p settings = %dx%d, want 1920x1080", s1080.Width, s1080.Height)
	}

	// Native settings must exceed logical 1512x982 and preserve retina aspect ratio within codec cap.
	native := ls.applyVideoSettings(&protocol.VideoSettings{FPS: 60, Width: 3024, Height: 1964, Codec: protocol.VideoCodecVP9})
	if native.Width <= 1512 || native.Height <= 982 {
		t.Fatalf("native retina settings = %dx%d, want > 1512x982", native.Width, native.Height)
	}
	cw, ch := videoFrameSizeForCodec(native, false, protocol.VideoCodecVP9)
	if cw <= 1512 || ch <= 982 || cw > 2560 || ch > 1440 {
		t.Fatalf("capped retina frame size = %dx%d, want (>1512x982, <=2560x1440)", cw, ch)
	}
}

func TestEffectiveVideoBitrateRespectsUserTargetAndBounds(t *testing.T) {
	// Auto (0) uses resolution baseline.
	if got := effectiveVideoBitrate(2560, 1440, false, false, 100, 0); got != 16_000_000 {
		t.Fatalf("auto 1440p P2P = %d, want 16000000", got)
	}
	if got := effectiveVideoBitrate(1920, 1080, false, false, 100, 0); got != 12_000_000 {
		t.Fatalf("auto 1080p P2P = %d, want 12000000", got)
	}
	if got := effectiveVideoBitrate(1920, 1080, true, false, 100, 0); got != 2_400_000 {
		t.Fatalf("auto TURN = %d, want 2400000", got)
	}

	// Lowering OR raising explicit P2P bitrate target takes effect up to the
	// resolution quality ceiling (1440p60 = 66.4 Mbps).
	if got := effectiveVideoBitrate(1920, 1080, false, false, 100, 8_000); got != 8_000_000 {
		t.Fatalf("explicit 8M P2P = %d, want 8000000", got)
	}
	if got := effectiveVideoBitrate(1920, 1080, false, false, 100, 24_000); got != 24_000_000 {
		t.Fatalf("explicit 24M P2P = %d, want 24000000", got)
	}
	if got := effectiveVideoBitrate(2560, 1440, false, false, 100, 50_000); got != 50_000_000 {
		t.Fatalf("explicit 50M P2P = %d, want 50000000", got)
	}
	if got := effectiveVideoBitrate(2560, 1440, false, false, 100, 100_000); got != 66_355_200 {
		t.Fatalf("explicit 100M P2P = %d, want 1440p60 ceiling 66355200", got)
	}
	if got := effectiveVideoBitrate(2560, 1440, false, false, 100, 261_000); got != 66_355_200 {
		t.Fatalf("clamped 261M P2P = %d, want 66355200", got)
	}

	// TURN caps at 3.2 Mbps (4 Mbps server with overhead headroom), and active
	// file transfer yields to 4M (P2P) / 1.8M (TURN).
	if got := effectiveVideoBitrate(1920, 1080, true, false, 100, 3_000); got != 3_000_000 {
		t.Fatalf("explicit 3M TURN = %d, want 3000000", got)
	}
	if got := effectiveVideoBitrate(1920, 1080, true, false, 100, 24_000); got != 3_200_000 {
		t.Fatalf("clamped 24M TURN = %d, want 3200000", got)
	}
	if got := effectiveVideoBitrate(2560, 1440, false, true, 100, 50_000); got != 4_000_000 {
		t.Fatalf("file transfer 50M P2P = %d, want 4000000", got)
	}
	if got := effectiveVideoBitrate(1920, 1080, true, true, 100, 8_000); got != 1_800_000 {
		t.Fatalf("file transfer 8M TURN = %d, want 1800000", got)
	}
	// DESKPEER_RELAY_MAX_BITRATE_KBPS lets faster self-hosted TURN servers raise the cap.
	t.Setenv("DESKPEER_RELAY_MAX_BITRATE_KBPS", "8000")
	if got := effectiveVideoBitrate(1920, 1080, true, false, 100, 24_000); got != 8_000_000 {
		t.Fatalf("env-raised TURN cap = %d, want 8000000", got)
	}
}

func TestPerNodeTURNBitrateCapScalesFrom3MbpsTo1Gbps(t *testing.T) {
	// 3 Mbps TURN (max_kbps=2400): 1.8M auto (75% headroom for coturn policer), 2.4M cap, 30 fps max.
	if got := effectiveVideoBitrateForFPSWithRelayCap(1920, 1080, 30, true, false, 100, 0, 2400); got != 1_800_000 {
		t.Fatalf("3M auto effective bitrate = %d, want 1800000", got)
	}
	if got := effectiveVideoBitrateForFPSWithRelayCap(1920, 1080, 30, true, false, 100, 100_000, 2400); got != 2_400_000 {
		t.Fatalf("3M 100M-clamped effective bitrate = %d, want 2400000", got)
	}
	if got := effectiveVideoFPSWithRelayCap(protocol.VideoCodecAV1, 120, 1920, 1080, true, 120, 2400); got != 30 {
		t.Fatalf("3M TURN fps = %d, want 30", got)
	}

	// 4 Mbps TURN (max_kbps=3200): 2.4M auto (75% headroom for 3.2M coturn policer), 3.2M cap, 1.8M file transfer, 30 fps max.
	if got := effectiveVideoBitrateForFPSWithRelayCap(1920, 1080, 30, true, false, 100, 0, 3200); got != 2_400_000 {
		t.Fatalf("4M auto effective bitrate = %d, want 2400000", got)
	}
	if got := effectiveVideoBitrateForFPSWithRelayCap(1920, 1080, 30, true, true, 100, 100_000, 3200); got != 1_800_000 {
		t.Fatalf("4M file transfer bitrate = %d, want 1800000", got)
	}

	// 20 Mbps TURN (max_kbps=16000): 12M 1080p60 auto, 16M cap, up to 120 fps.
	if got := effectiveVideoBitrateForFPSWithRelayCap(1920, 1080, 60, true, false, 100, 0, 16000); got != 12_000_000 {
		t.Fatalf("20M TURN 1080p60 auto = %d, want 12000000", got)
	}
	if got := effectiveVideoBitrateForFPSWithRelayCap(1920, 1080, 60, true, false, 100, 50_000, 16000); got != 16_000_000 {
		t.Fatalf("20M TURN 50M-clamped = %d, want 16000000", got)
	}
	if got := effectiveVideoFPSWithRelayCap(protocol.VideoCodecAV1, 60, 1920, 1080, true, 60, 16000); got != 60 {
		t.Fatalf("20M TURN fps = %d, want 60", got)
	}

	// 200 Mbps TURN (max_kbps=160000) & 1 Gbps TURN (max_kbps=800000): unlock P2P-grade bitrate & 120 fps!
	if got := effectiveVideoBitrateForFPSWithRelayCap(2560, 1440, 120, true, false, 100, 0, 160000); got != 20_800_000 {
		t.Fatalf("200M TURN 1440p120 auto = %d, want 20800000", got)
	}
	if got := effectiveVideoBitrateForFPSWithRelayCap(2560, 1440, 120, true, false, 100, 100_000, 800000); got != 100_000_000 {
		t.Fatalf("1G TURN 1440p120 100M manual = %d, want 100000000", got)
	}
	if got := effectiveVideoFPSWithRelayCap(protocol.VideoCodecAV1, 120, 2560, 1440, true, 120, 800000); got != 120 {
		t.Fatalf("1G TURN fps = %d, want 120", got)
	}
	// P2P mode ignores TURN node cap.
	if got := effectiveVideoBitrateForFPSWithRelayCap(2560, 1440, 60, false, false, 100, 50_000, 2400); got != 50_000_000 {
		t.Fatalf("P2P ignores TURN node cap = %d, want 50000000", got)
	}
}

func TestHighFPSAutoBitrateBumpRespectsCapsAndExplicitMaxBitrate(t *testing.T) {
	// 60 fps uses resolution baselines unchanged.
	if got := effectiveVideoBitrateForFPS(1920, 1080, 60, false, false, 100, 0); got != 12_000_000 {
		t.Fatalf("1080p60 P2P auto = %d, want 12000000", got)
	}
	if got := effectiveVideoBitrateForFPS(2560, 1440, 60, false, false, 100, 0); got != 16_000_000 {
		t.Fatalf("1440p60 P2P auto = %d, want 16000000", got)
	}

	// >= 90 fps P2P auto receives a 1.3x bump.
	if got := effectiveVideoBitrateForFPS(1920, 1080, 90, false, false, 100, 0); got != 15_600_000 {
		t.Fatalf("1080p90 P2P auto = %d, want 15600000", got)
	}
	if got := effectiveVideoBitrateForFPS(1920, 1080, 120, false, false, 100, 0); got != 15_600_000 {
		t.Fatalf("1080p120 P2P auto = %d, want 15600000", got)
	}
	if got := effectiveVideoBitrateForFPS(2560, 1440, 120, false, false, 100, 0); got != 20_800_000 {
		t.Fatalf("1440p120 P2P auto = %d, want 20800000", got)
	}
	if got := effectiveVideoBitrateForFPS(1280, 720, 90, false, false, 100, 0); got != 10_400_000 {
		t.Fatalf("720p90 P2P auto = %d, want 10400000", got)
	}

	// TURN relay, file transfers, and explicit maxBitrateKbps are never exceeded by the 90/120fps bump.
	if got := effectiveVideoBitrateForFPS(1920, 1080, 120, true, false, 100, 0); got != 2_400_000 {
		t.Fatalf("1080p120 TURN auto = %d, want 2400000", got)
	}
	if got := effectiveVideoBitrateForFPS(2560, 1440, 120, false, true, 100, 0); got != 4_000_000 {
		t.Fatalf("1440p120 P2P file transfer = %d, want 4000000", got)
	}
	if got := effectiveVideoBitrateForFPS(1920, 1080, 120, true, true, 100, 0); got != 1_800_000 {
		t.Fatalf("1080p120 TURN file transfer = %d, want 1800000", got)
	}
	if got := effectiveVideoBitrateForFPS(2560, 1440, 120, false, false, 100, 10_000); got != 10_000_000 {
		t.Fatalf("1440p120 explicit 10M cap = %d, want 10000000", got)
	}
}

// 90/120 fps used to be accepted verbatim even when the captured monitor only
// refreshes at 60 Hz (field log: "video settings fps=120 ... refresh_hz=60" ->
// "video encoder started ... fps=120"). DXGI / ScreenCaptureKit never deliver
// more than the refresh rate, so the encoder budgeted each real frame for 120
// fps (half the bits) without any extra motion.
func TestEffectiveVideoFPSClampsToMonitorRefresh(t *testing.T) {
	cases := []struct {
		requested, refresh int
		relay              bool
		want               int
	}{
		{120, 60, false, 60},
		{90, 60, false, 60},
		{120, 144, false, 120},
		{120, 120, false, 120},
		{90, 120, false, 90},
		{120, 75, false, 75},
		{60, 60, false, 60},
		{120, 0, false, 120}, // unknown refresh is not clamped
		{120, 60, true, 30},
		{30, 60, false, 30},
	}
	for _, tc := range cases {
		if got := effectiveVideoFPS(protocol.VideoCodecAV1, tc.requested, 1920, 1080, tc.relay, tc.refresh); got != tc.want {
			t.Errorf("effectiveVideoFPS(req=%d, refresh=%d, relay=%v) = %d, want %d", tc.requested, tc.refresh, tc.relay, got, tc.want)
		}
	}
}
