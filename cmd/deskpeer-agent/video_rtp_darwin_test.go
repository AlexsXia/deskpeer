//go:build darwin

package main

import (
	"image"
	"strings"
	"testing"

	"syngnat.top/deskpeer/internal/capture"
	"syngnat.top/deskpeer/internal/protocol"
)

func TestVP9CaptureArgsUseLibvpxAndSelectedScreen(t *testing.T) {
	monitor := capture.Monitor{ID: 1, Bounds: image.Rect(0, 0, 2048, 1152), RefreshRate: 60}
	args := videoCaptureArgs(protocol.VideoCodecVP9, "libvpx-vp9", monitor, 1920, 1080, 60, false, false, 100)
	joined := strings.Join(args, " ")
	for _, want := range []string{
		"-thread_queue_size 64",
		"-f avfoundation",
		"-pixel_format nv12",
		"-i 1:none",
		"libvpx-vp9",
		"-deadline realtime",
		"-cpu-used 8",
		"-row-mt 1",
		"-tune-content screen",
		"-capture_cursor 1",
		"-framerate 60",
		"-b:v 9000000",
		"-threads",
		"-max-intra-rate 200",
		"-g 60",
		"scale=1920:1080:flags=fast_bilinear:out_color_matrix=bt709,format=yuv420p",
		"-r 60",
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
		t.Fatalf("capture arguments must use output -r instead of the fps filter: %s", joined)
	}
}

func TestVP8CaptureArgsUseLibvpx(t *testing.T) {
	monitor := capture.Monitor{ID: 0, Bounds: image.Rect(0, 0, 1280, 720), RefreshRate: 60}
	args := videoCaptureArgs(protocol.VideoCodecVP8, "libvpx", monitor, 1280, 720, 30, false, false, 100)
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "-thread_queue_size 64") || !strings.Contains(joined, "-c:v libvpx") || !strings.Contains(joined, "-cpu-used 10") || !strings.Contains(joined, "-auto-alt-ref 0") || !strings.Contains(joined, "scale=1280:720:flags=fast_bilinear:out_color_matrix=bt709") || !strings.Contains(joined, "-r 30") || !strings.Contains(joined, "-f ivf") {
		t.Fatalf("VP8 args = %s", joined)
	}
}
