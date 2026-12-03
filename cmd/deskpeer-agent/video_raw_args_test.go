//go:build windows || darwin || linux

package main

import (
	"slices"
	"strings"
	"testing"

	"syngnat.top/deskpeer/internal/protocol"
)

func TestVideoRawStdinArgsBuildPipeCommand(t *testing.T) {
	args := videoRawStdinArgs("nv12", 1920, 1080, protocol.VideoCodecVP9, "libvpx-vp9", 1920, 1080, 60, false, false, 100, 0)
	joined := strings.Join(args, " ")
	for _, want := range []string{
		"-use_wallclock_as_timestamps 1",
		"-f rawvideo",
		"-pixel_format nv12",
		"-video_size 1920x1080",
		"-framerate 60",
		"-i pipe:0",
		"-c:v libvpx-vp9",
		"-crf 24",
		"-b:v 12000000",
		"-maxrate 12000000",
		"-g 120",
		"pipe:1",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("raw stdin args missing %q: %s", want, joined)
		}
	}
	if slices.Contains(args, "-nostdin") {
		t.Fatalf("raw stdin args must not pass -nostdin: %s", joined)
	}

	scaled := strings.Join(videoRawStdinArgs("bgra", 2560, 1440, protocol.VideoCodecVP8, "libvpx", 1280, 720, 60, false, false, 100, 0), " ")
	if !strings.Contains(scaled, "scale=1280:720:flags=bilinear:out_color_matrix=bt709,format=yuv420p") {
		t.Fatalf("scaled raw args missing expected scale filter: %s", scaled)
	}
	if !strings.Contains(scaled, "-slices 4") {
		t.Fatalf("scaled VP8 raw args missing -slices 4: %s", scaled)
	}

	y4m := strings.Join(videoY4MStdinArgs(protocol.VideoCodecVP9, "libvpx-vp9", 1920, 1080, 60, false, false, 100, 0), " ")
	for _, want := range []string{"-f yuv4mpegpipe", "-i pipe:0", "scale=1920:1080", "format=yuv420p"} {
		if !strings.Contains(y4m, want) {
			t.Fatalf("y4m stdin args missing %q: %s", want, y4m)
		}
	}
}
