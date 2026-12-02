//go:build windows

package main

import (
	"fmt"
	"strconv"

	"syngnat.top/deskpeer/internal/capture"
	"syngnat.top/deskpeer/internal/protocol"
)

func videoCaptureArgs(codec protocol.VideoCodec, encoder string, monitor capture.Monitor, width, height, fps int, relay, fileActive bool, scale int) []string {
	return videoCaptureArgsWithCap(codec, encoder, monitor, width, height, fps, relay, fileActive, scale, 0)
}

func videoCaptureArgsWithCap(codec protocol.VideoCodec, encoder string, monitor capture.Monitor, width, height, fps int, relay, fileActive bool, scale, maxBitrateKbps int) []string {
	captureWidth := monitor.Bounds.Dx()
	captureHeight := monitor.Bounds.Dy()
	bitrate := effectiveVideoBitrate(width, height, relay, fileActive, scale, maxBitrateKbps)
	args := []string{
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
		"-vf", fmt.Sprintf("scale=%d:%d:flags=bilinear:out_color_matrix=bt709,format=%s", width, height, videoCapturePixelFormat(encoder)),
	}
	args = append(args, videoCaptureFPSArgs(encoder, fps)...)
	return append(args, videoEncoderArgs(codec, encoder, bitrate, fps)...)
}
