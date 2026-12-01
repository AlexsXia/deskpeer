//go:build windows

package main

import (
	"image"
	"strings"
	"testing"

	"syngnat.top/deskpeer/internal/capture"
	"syngnat.top/deskpeer/internal/protocol"
)

func TestVP9CaptureArgsUseLibvpxAndSelectedMonitor(t *testing.T) {
	monitor := capture.Monitor{Bounds: image.Rect(100, 200, 2020, 1280), RefreshRate: 60}
	args := videoCaptureArgs(protocol.VideoCodecVP9, "libvpx-vp9", monitor, 1920, 1080, 60, false, false, 100)
	joined := strings.Join(args, " ")
	for _, want := range []string{
		"-thread_queue_size 64",
		"libvpx-vp9",
		"-deadline realtime",
		"-cpu-used 8",
		"-row-mt 1",
		"-tune-content screen",
		"-offset_x 100",
		"-offset_y 200",
		"-video_size 1920x1080",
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
		t.Fatalf("minimal Windows FFmpeg has no fps filter: %s", joined)
	}
}
