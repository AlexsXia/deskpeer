//go:build darwin

package main

import (
	"image"
	"strings"
	"testing"

	"syngnat.top/deskpeer/internal/capture"
)

func TestH264CaptureArgsUseVideoToolboxAndSelectedScreen(t *testing.T) {
	monitor := capture.Monitor{ID: 1, Bounds: image.Rect(0, 0, 2048, 1152), RefreshRate: 60}
	args := h264CaptureArgs(monitor, 1920, 1080, 60, false, false, 100)
	joined := strings.Join(args, " ")
	for _, want := range []string{
		"-f avfoundation",
		"-pixel_format nv12",
		"-i 1:none",
		"h264_videotoolbox",
		"-realtime 1",
		"-profile:v constrained_baseline",
		"-capture_cursor 1",
		"-framerate 60",
		"-b:v 16000000",
		"scale=1920:1080",
		"pipe:1",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("H264 args missing %q: %s", want, joined)
		}
	}
	if strings.Contains(joined, "libx264") {
		t.Fatalf("H264 args should use VideoToolbox hardware encoding: %s", joined)
	}
}
