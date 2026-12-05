//go:build windows

package main

import (
	"image"
	"strings"
	"testing"
	"time"

	"syngnat.top/deskpeer/internal/capture"
	"syngnat.top/deskpeer/internal/protocol"
)

func TestDXGIKeepaliveIntervalFeedsNominalRate(t *testing.T) {
	// SVT-AV1 budgets bits per nominal frame, so DXGI repeats the last frame
	// every frame interval instead of only every 100 ms.
	if got := dxgiKeepaliveInterval("libsvtav1", 60); got != time.Second/60 {
		t.Fatalf("dxgiKeepaliveInterval(libsvtav1, 60) = %s, want %s", got, time.Second/60)
	}
	if got := dxgiKeepaliveInterval("libvpx-vp9", 60); got != 500*time.Millisecond {
		t.Fatalf("dxgiKeepaliveInterval(libvpx-vp9) = %s, want 500ms", got)
	}
}

func TestVP9CaptureArgsUseLibvpxAndSelectedMonitor(t *testing.T) {
	monitor := capture.Monitor{Bounds: image.Rect(100, 200, 2020, 1280), RefreshRate: 60}
	args := videoCaptureArgs(protocol.VideoCodecVP9, "libvpx-vp9", monitor, 1920, 1080, 60, false, false, 100)
	joined := strings.Join(args, " ")
	for _, want := range []string{
		"libvpx-vp9",
		"-deadline realtime",
		"-cpu-used 8",
		"-qmin 4",
		"-qmax 38",
		"-crf 16",
		"-undershoot-pct 95",
		"-tile-columns 2",
		"-row-mt 1",
		"-tune-content screen",
		"-offset_x 100",
		"-offset_y 200",
		"-video_size 1920x1080",
		"-framerate 60",
		"-b:v 12000000",
		"-maxrate 12000000",
		"-threads",
		"-g 120",
		"scale=1920:1080:flags=lanczos+accurate_rnd+full_chroma_int:out_color_matrix=bt709,format=yuv420p",
		"-fps_mode vfr",
		"-f ivf",
		"pipe:1",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("VP9 args missing %q: %s", want, joined)
		}
	}
	if strings.Contains(joined, "h264") || strings.Contains(joined, "libx264") {
		t.Fatalf("VP9 args must not use H.264: %s", joined)
	}
	if strings.Contains(joined, "fps=") {
		t.Fatalf("minimal Windows FFmpeg has no fps filter: %s", joined)
	}
	// FFmpeg 9.0+ rejects muxer option -thread_queue_size when passed before an input.
	if strings.Contains(joined, "-thread_queue_size") {
		t.Fatalf("capture arguments must not pass -thread_queue_size as input option: %s", joined)
	}
}

func TestAV1CaptureArgsUsePassthroughAndExplicitSVTAV1Rate(t *testing.T) {
	monitor := capture.Monitor{Bounds: image.Rect(0, 0, 2048, 1152), RefreshRate: 60}
	args := videoCaptureArgs(protocol.VideoCodecAV1, "libsvtav1", monitor, 2048, 1152, 30, false, false, 100)
	joined := strings.Join(args, " ")
	for _, want := range []string{
		"-fps_mode passthrough",
		"-c:v libsvtav1",
		"-preset 9",
		"-svtav1-params rc=2:pred-struct=1:fast-decode=1:tile-columns=1:tile-rows=1:lookahead=0:sharpness=2:fps-num=30:fps-denom=1",
		"-f ivf",
		"pipe:1",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("AV1 args missing %q: %s", want, joined)
		}
	}
	for _, unwanted := range []string{"-fps_mode cfr", "-r 30", "-fps_mode vfr", "fps=", "-thread_queue_size"} {
		if strings.Contains(joined, unwanted) {
			t.Fatalf("AV1 args must not contain %q: %s", unwanted, joined)
		}
	}
}

func TestCaptureArgsHideRemoteCursorDisablesDrawMouse(t *testing.T) {
	monitor := capture.Monitor{Bounds: image.Rect(0, 0, 1920, 1080), RefreshRate: 60}

	shown := strings.Join(videoCaptureArgsWithOptions(protocol.VideoCodecVP9, "libvpx-vp9", monitor, 1920, 1080, 60, false, false, 100, 0, false), " ")
	if !strings.Contains(shown, "-draw_mouse 1") {
		t.Fatalf("hideCursor=false args missing -draw_mouse 1: %s", shown)
	}

	hidden := strings.Join(videoCaptureArgsWithOptions(protocol.VideoCodecVP9, "libvpx-vp9", monitor, 1920, 1080, 60, false, false, 100, 0, true), " ")
	if !strings.Contains(hidden, "-draw_mouse 0") {
		t.Fatalf("hideCursor=true args missing -draw_mouse 0: %s", hidden)
	}
}
