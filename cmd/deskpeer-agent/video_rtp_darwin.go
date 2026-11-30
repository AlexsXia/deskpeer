//go:build darwin

package main

import (
	"fmt"
	"strconv"

	"syngnat.top/deskpeer/internal/capture"
)

func h264CaptureArgs(monitor capture.Monitor, width, height, fps int, relay, fileActive bool, scale int) []string {
	bitrate := scaledH264Bitrate(h264Bitrate(width, height, relay, fileActive), scale)
	maxRate := bitrate * 6 / 5
	return []string{
		"-hide_banner", "-loglevel", "warning", "-nostats", "-nostdin",
		"-fflags", "nobuffer",
		"-f", "avfoundation",
		"-pixel_format", "nv12",
		"-framerate", strconv.Itoa(fps),
		"-capture_cursor", "1",
		"-drop_late_frames", "1",
		"-i", fmt.Sprintf("%d:none", monitor.ID),
		"-an",
		"-vf", fmt.Sprintf("scale=%d:%d:flags=bicubic,format=nv12", width, height),
		"-c:v", "h264_videotoolbox",
		"-realtime", "1",
		"-allow_sw", "1",
		"-profile:v", "constrained_baseline",
		"-b:v", strconv.Itoa(bitrate),
		"-maxrate", strconv.Itoa(maxRate),
		"-bufsize", strconv.Itoa(bitrate / 2),
		"-g", strconv.Itoa(max(fps, 1)),
		"-keyint_min", strconv.Itoa(max(fps, 1)),
		"-bf", "0",
		"-pix_fmt", "nv12",
		"-flush_packets", "1",
		"-f", "h264",
		"pipe:1",
	}
}
