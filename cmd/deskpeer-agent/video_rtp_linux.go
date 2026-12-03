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
	return videoCaptureArgsWithOptions(codec, encoder, monitor, width, height, fps, relay, fileActive, scale, 0, false)
}

func videoCaptureArgsWithCap(codec protocol.VideoCodec, encoder string, monitor capture.Monitor, width, height, fps int, relay, fileActive bool, scale, maxBitrateKbps int) []string {
	return videoCaptureArgsWithOptions(codec, encoder, monitor, width, height, fps, relay, fileActive, scale, maxBitrateKbps, false)
}

func videoCaptureArgsWithOptions(codec protocol.VideoCodec, encoder string, monitor capture.Monitor, width, height, fps int, relay, fileActive bool, scale, maxBitrateKbps int, hideCursor bool) []string {
	captureWidth := monitor.Bounds.Dx()
	captureHeight := monitor.Bounds.Dy()
	display := strings.TrimSpace(os.Getenv("DISPLAY"))
	if display == "" {
		display = ":0.0"
	}
	input := fmt.Sprintf("%s+%d,%d", display, monitor.Bounds.Min.X, monitor.Bounds.Min.Y)
	bitrate := effectiveVideoBitrate(width, height, relay, fileActive, scale, maxBitrateKbps)
	drawMouse := "1"
	if hideCursor {
		drawMouse = "0"
	}
	args := []string{
		"-hide_banner", "-loglevel", "warning", "-nostats", "-nostdin",
		"-fflags", "nobuffer",
		"-f", "x11grab",
		"-framerate", strconv.Itoa(fps),
		"-draw_mouse", drawMouse,
		"-video_size", fmt.Sprintf("%dx%d", captureWidth, captureHeight),
		"-i", input,
		"-an",
		"-vf", fmt.Sprintf("scale=%d:%d:flags=bilinear:out_color_matrix=bt709,format=%s", width, height, videoCapturePixelFormat(encoder)),
	}
	args = append(args, videoCaptureFPSArgs(encoder, fps)...)
	return append(args, videoEncoderArgs(codec, encoder, bitrate, fps)...)
}
