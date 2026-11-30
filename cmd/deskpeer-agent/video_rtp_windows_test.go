//go:build windows

package main

import (
	"image"
	"strings"
	"testing"

	"syngnat.top/deskpeer/internal/capture"
)

func TestH264CaptureArgsUseHardwareAndSelectedMonitor(t *testing.T) {
	monitor := capture.Monitor{Bounds: image.Rect(100, 200, 2020, 1280), RefreshRate: 60}
	args := h264CaptureArgs(monitor, 1920, 1080, 60, false, false, 100)
	joined := strings.Join(args, " ")
	for _, want := range []string{
		"h264_mf",
		"-profile:v baseline",
		"-hw_encoding 1",
		"-scenario display_remoting",
		"-offset_x 100",
		"-offset_y 200",
		"-video_size 1920x1080",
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
		t.Fatalf("H264 args should prefer Media Foundation hardware encoding: %s", joined)
	}
}
