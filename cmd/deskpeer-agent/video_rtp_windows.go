//go:build windows

package main

import (
	"fmt"
	"strconv"

	"syngnat.top/deskpeer/internal/capture"
)

func h264CaptureArgs(monitor capture.Monitor, width, height, fps int, relay, fileActive bool, scale int) []string {
	captureWidth := monitor.Bounds.Dx()
	captureHeight := monitor.Bounds.Dy()
	bitrate := scaledH264Bitrate(h264Bitrate(width, height, relay, fileActive), scale)
	maxRate := bitrate * 6 / 5
	return []string{
		"-hide_banner", "-loglevel", "warning", "-nostats", "-nostdin",
		"-fflags", "nobuffer",
		"-f", "gdigrab",
		"-framerate", strconv.Itoa(fps),
		"-draw_mouse", "1",
		"-offset_x", strconv.Itoa(monitor.Bounds.Min.X),
		"-offset_y", strconv.Itoa(monitor.Bounds.Min.Y),
		"-video_size", fmt.Sprintf("%dx%d", captureWidth, captureHeight),
		"-i", "desktop",
		"-an",
		"-vf", fmt.Sprintf("scale=%d:%d:flags=bicubic,format=nv12", width, height),
		"-c:v", "h264_mf",
		"-profile:v", "baseline",
		"-hw_encoding", "1",
		"-scenario", "display_remoting",
		"-rate_control", "pc_vbr",
		"-quality", "80",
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
