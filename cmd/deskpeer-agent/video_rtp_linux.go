//go:build linux

package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"syngnat.top/deskpeer/internal/capture"
	"syngnat.top/deskpeer/internal/protocol"
)

func videoCaptureArgs(codec protocol.VideoCodec, encoder string, monitor capture.Monitor, width, height, fps int, relay, fileActive bool, scale int) []string {
	captureWidth := monitor.Bounds.Dx()
	captureHeight := monitor.Bounds.Dy()
	display := strings.TrimSpace(os.Getenv("DISPLAY"))
	if display == "" {
		display = ":0.0"
	}
	input := fmt.Sprintf("%s+%d,%d", display, monitor.Bounds.Min.X, monitor.Bounds.Min.Y)
	bitrate := scaledVideoBitrate(videoBitrate(width, height, relay, fileActive), scale)
	args := []string{
		"-hide_banner", "-loglevel", "warning", "-nostats", "-nostdin",
		"-fflags", "nobuffer",
		"-f", "x11grab",
		"-framerate", strconv.Itoa(fps),
		"-draw_mouse", "1",
		"-video_size", fmt.Sprintf("%dx%d", captureWidth, captureHeight),
		"-i", input,
		"-an",
		"-vf", fmt.Sprintf("scale=%d:%d:flags=bilinear:out_color_matrix=bt709,format=yuv420p", width, height),
	}
	args = append(args, videoCaptureFPSArgs(encoder, fps)...)
	return append(args, videoEncoderArgs(codec, encoder, bitrate, fps)...)
}
