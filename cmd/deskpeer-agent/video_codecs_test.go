package main

import (
	"errors"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"syngnat.top/deskpeer/internal/protocol"
)

func resetVideoCodecSupportCacheForTest(t *testing.T) {
	t.Helper()
	origFind := findFFmpegCandidates
	origProbe := probeFFmpegEncodersFn
	reset := func() {
		videoCodecSupportMu.Lock()
		videoCodecSupportLoaded = false
		videoCodecSupportData = videoCodecSupport{}
		videoCodecSupportMu.Unlock()
	}
	reset()
	t.Cleanup(func() {
		findFFmpegCandidates = origFind
		probeFFmpegEncodersFn = origProbe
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

	recovered = true
	second := detectVideoCodecSupport()
	if !reflect.DeepEqual(second.codecs, []protocol.VideoCodec{protocol.VideoCodecVP8}) {
		t.Fatalf("second probe after recovery = %+v", second)
	}
}
