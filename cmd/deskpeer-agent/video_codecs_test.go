package main

import (
	"context"
	"errors"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"syngnat.top/deskpeer/internal/protocol"
)

func resetVideoCodecSupportCacheForTest(t *testing.T) {
	t.Helper()
	origFind := findFFmpegCandidates
	origProbe := probeFFmpegEncodersFn
	origProbeHW := probeHardwareEncoderFn
	origNow := videoCodecNow
	reset := func() {
		videoCodecSupportMu.Lock()
		videoCodecSupportLoaded = false
		videoCodecSupportData = videoCodecSupport{}
		videoCodecSupportNegUntil = time.Time{}
		videoCodecSupportMu.Unlock()
	}
	reset()
	t.Cleanup(func() {
		findFFmpegCandidates = origFind
		probeFFmpegEncodersFn = origProbe
		probeHardwareEncoderFn = origProbeHW
		videoCodecNow = origNow
		reset()
	})
}

func TestVideoCodecSupportFallsBackAcrossFFmpegCandidates(t *testing.T) {
	if runtime.GOOS != "windows" && runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("desktop-only video codec detection")
	}
	resetVideoCodecSupportCacheForTest(t)

	findFFmpegCandidates = func() []string {
		return []string{"/bad/ffmpeg", "/no-codecs/ffmpeg", "/good/ffmpeg"}
	}
	probeFFmpegEncodersFn = func(path string) (string, error) {
		switch path {
		case "/bad/ffmpeg":
			return "", errors.New("broken dll")
		case "/no-codecs/ffmpeg":
			return " V..... libx264 libx264 H.264\n", nil
		case "/good/ffmpeg":
			return " V..... libsvtav1 SVT-AV1\n V..... libvpx-vp9 libvpx VP9\n V..... libvpx libvpx VP8\n", nil
		default:
			return "", errors.New("unexpected candidate")
		}
	}

	got := detectVideoCodecSupport()
	wantCodecs := []protocol.VideoCodec{protocol.VideoCodecAV1, protocol.VideoCodecVP9, protocol.VideoCodecVP8}
	if !reflect.DeepEqual(got.codecs, wantCodecs) {
		t.Fatalf("codecs = %v, want %v", got.codecs, wantCodecs)
	}
	if got.ffmpegPath != "/good/ffmpeg" {
		t.Fatalf("ffmpegPath = %q, want /good/ffmpeg", got.ffmpegPath)
	}
}

func TestVideoCodecSupportRetriesTransientProbeFailure(t *testing.T) {
	if runtime.GOOS != "windows" && runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("desktop-only video codec detection")
	}
	resetVideoCodecSupportCacheForTest(t)

	attempts := 0
	findFFmpegCandidates = func() []string { return []string{"/slow-av/ffmpeg"} }
	probeFFmpegEncodersFn = func(path string) (string, error) {
		attempts++
		if attempts == 1 {
			return "", errors.New("context deadline exceeded")
		}
		return " V..... libvpx-vp9 libvpx VP9\n V..... libvpx libvpx VP8\n", nil
	}

	got := detectVideoCodecSupport()
	if attempts != 2 {
		t.Fatalf("attempts = %d, want 2", attempts)
	}
	if got.ffmpegPath != "/slow-av/ffmpeg" || len(got.codecs) != 2 {
		t.Fatalf("got = %+v", got)
	}
}

func TestVideoCodecSupportDoesNotCacheAllFailedProbe(t *testing.T) {
	if runtime.GOOS != "windows" && runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("desktop-only video codec detection")
	}
	resetVideoCodecSupportCacheForTest(t)

	recovered := false
	findFFmpegCandidates = func() []string { return []string{"/flaky/ffmpeg"} }
	probeFFmpegEncodersFn = func(path string) (string, error) {
		if !recovered {
			return "", errors.New("antivirus lock")
		}
		return " V..... libvpx libvpx VP8\n", nil
	}

	first := detectVideoCodecSupport()
	if len(first.codecs) != 0 || !strings.Contains(first.probeErr, "antivirus lock") {
		t.Fatalf("first probe = %+v", first)
	}

	now := videoCodecNegativeTTL
	base := time.Now()
	videoCodecNow = func() time.Time { return base.Add(now + time.Second) }

	recovered = true
	second := detectVideoCodecSupport()
	if !reflect.DeepEqual(second.codecs, []protocol.VideoCodec{protocol.VideoCodecVP8}) {
		t.Fatalf("second probe after recovery = %+v", second)
	}
}

func TestVideoCodecSupportSkipsRetryOnDeadlineExceededAndUsesNegativeTTL(t *testing.T) {
	if runtime.GOOS != "windows" && runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("desktop-only video codec detection")
	}
	resetVideoCodecSupportCacheForTest(t)

	currentTime := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	videoCodecNow = func() time.Time { return currentTime }

	attempts := 0
	findFFmpegCandidates = func() []string { return []string{"/hung/ffmpeg"} }
	probeFFmpegEncodersFn = func(path string) (string, error) {
		attempts++
		if attempts == 1 {
			return "", context.DeadlineExceeded
		}
		return " V..... libvpx libvpx VP8\n", nil
	}

	first := detectVideoCodecSupport()
	if attempts != 1 {
		t.Fatalf("attempts on DeadlineExceeded = %d, want 1", attempts)
	}
	if len(first.codecs) != 0 {
		t.Fatalf("expected empty codecs on first timed-out probe, got %+v", first)
	}

	// Within negative TTL window, detectVideoCodecSupport should return cached failure without probing.
	currentTime = currentTime.Add(5 * time.Second)
	cached := detectVideoCodecSupport()
	if attempts != 1 {
		t.Fatalf("attempts inside negative TTL = %d, want 1", attempts)
	}
	if len(cached.codecs) != 0 {
		t.Fatalf("expected cached empty codecs inside TTL, got %+v", cached)
	}

	// Once TTL expires, it should re-probe and recover cleanly.
	currentTime = currentTime.Add(videoCodecNegativeTTL)
	recovered := detectVideoCodecSupport()
	if attempts != 2 {
		t.Fatalf("attempts after negative TTL = %d, want 2", attempts)
	}
	if !reflect.DeepEqual(recovered.codecs, []protocol.VideoCodec{protocol.VideoCodecVP8}) {
		t.Fatalf("recovered codecs = %+v, want [vp8]", recovered.codecs)
	}
}

func TestParseVideoEncoderSupportPrefersHardwareAV1OverSoftware(t *testing.T) {
	parsed := parseVideoEncoderSupport(" V..... libaom-av1 AOMedia AV1\n V..... libsvtav1 SVT-AV1\n V..... av1_nvenc NVIDIA NVENC AV1\n V..... libvpx-vp9 VP9\n")
	if got := parsed.encoders[protocol.VideoCodecAV1]; got != "av1_nvenc" {
		t.Fatalf("AV1 encoder = %q, want av1_nvenc", got)
	}
	parsedQSV := parseVideoEncoderSupport(" V..... libsvtav1 SVT-AV1\n V..... av1_qsv Intel QSV AV1\n")
	if got := parsedQSV.encoders[protocol.VideoCodecAV1]; got != "av1_qsv" {
		t.Fatalf("AV1 encoder = %q, want av1_qsv", got)
	}
	parsedMF := parseVideoEncoderSupport(" V..... libsvtav1 SVT-AV1\n V..... av1_mf MediaFoundation AV1\n")
	if got := parsedMF.encoders[protocol.VideoCodecAV1]; got != "av1_mf" {
		t.Fatalf("AV1 encoder = %q, want av1_mf", got)
	}
	parsedSW := parseVideoEncoderSupport(" V..... libaom-av1 AOMedia AV1\n V..... libsvtav1 SVT-AV1\n")
	if got := parsedSW.encoders[protocol.VideoCodecAV1]; got != "libsvtav1" {
		t.Fatalf("software AV1 encoder = %q, want libsvtav1", got)
	}
}

func TestVideoCodecSupportFallsBackToSoftwareAV1WhenHardwareProbeFails(t *testing.T) {
	if runtime.GOOS != "windows" && runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("desktop-only video codec detection")
	}
	resetVideoCodecSupportCacheForTest(t)

	findFFmpegCandidates = func() []string { return []string{"/mixed/ffmpeg"} }
	probeFFmpegEncodersFn = func(path string) (string, error) {
		return " V..... av1_nvenc NVIDIA NVENC AV1\n V..... av1_mf MediaFoundation AV1\n V..... libsvtav1 SVT-AV1\n V..... libvpx-vp9 VP9\n V..... libvpx VP8\n", nil
	}
	probeHardwareEncoderFn = func(_, enc string) error {
		return errors.New("no hardware AV1 encoder: " + enc)
	}

	got := detectVideoCodecSupport()
	if got.encoders[protocol.VideoCodecAV1] != "libsvtav1" {
		t.Fatalf("AV1 encoder = %q, want libsvtav1 fallback when HW AV1 fails runtime probe", got.encoders[protocol.VideoCodecAV1])
	}
	wantCodecs := []protocol.VideoCodec{protocol.VideoCodecAV1, protocol.VideoCodecVP9, protocol.VideoCodecVP8}
	if !reflect.DeepEqual(got.codecs, wantCodecs) {
		t.Fatalf("codecs = %v, want %v", got.codecs, wantCodecs)
	}
}

func TestVideoCodecSupportDropsAV1WhenOnlyFailingHardwareAV1Exists(t *testing.T) {
	if runtime.GOOS != "windows" && runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("desktop-only video codec detection")
	}
	resetVideoCodecSupportCacheForTest(t)

	findFFmpegCandidates = func() []string { return []string{"/hw-only/ffmpeg"} }
	probeFFmpegEncodersFn = func(path string) (string, error) {
		return " V..... av1_nvenc NVIDIA NVENC AV1\n V..... libvpx-vp9 VP9\n", nil
	}
	probeHardwareEncoderFn = func(_, enc string) error {
		return errors.New("driver lacks AV1")
	}

	got := detectVideoCodecSupport()
	if got.encoders[protocol.VideoCodecAV1] != "" {
		t.Fatalf("AV1 encoder = %q, want empty when HW probe fails and no SW AV1 exists", got.encoders[protocol.VideoCodecAV1])
	}
	if !reflect.DeepEqual(got.codecs, []protocol.VideoCodec{protocol.VideoCodecVP9}) {
		t.Fatalf("codecs = %v, want [vp9]", got.codecs)
	}
}

func TestHardwareProbeArgsUseRealisticRuntimeFlagsAndSupportAMF(t *testing.T) {
	parsedAMF := parseVideoEncoderSupport(" V..... libsvtav1 SVT-AV1\n V..... av1_amf AMD AMF AV1\n")
	if got := parsedAMF.encoders[protocol.VideoCodecAV1]; got != "av1_amf" {
		t.Fatalf("AV1 encoder = %q, want av1_amf", got)
	}
	if !isHardwareAV1Encoder("av1_amf") {
		t.Fatal("av1_amf must be treated as hardware AV1 encoder")
	}

	cases := []struct {
		encoder string
		wants   []string
	}{
		{"av1_nvenc", []string{"-pixel_format yuv420p", "-preset p4", "-tune ll", "-rc cbr", "-rc-lookahead 0", "-no-scenecut 1"}},
		{"av1_qsv", []string{"-pixel_format nv12", "-pix_fmt nv12", "-low_power 1", "-async_depth 1"}},
		{"av1_amf", []string{"-pixel_format nv12", "-pix_fmt nv12", "-usage ultralowlatency", "-rc cbr"}},
		{"av1_mf", []string{"-pixel_format nv12", "-pix_fmt nv12", "-scenario display_remoting", "-rate_control cbr"}},
	}
	for _, tc := range cases {
		joined := strings.Join(hardwareProbeArgs(tc.encoder), " ")
		for _, want := range tc.wants {
			if !strings.Contains(joined, want) {
				t.Errorf("hardwareProbeArgs(%s) missing %q: %s", tc.encoder, want, joined)
			}
		}
	}
}
