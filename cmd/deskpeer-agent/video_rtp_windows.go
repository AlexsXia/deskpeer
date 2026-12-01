//go:build windows

package main

import (
	"fmt"
	"strconv"

	"syngnat.top/deskpeer/internal/capture"
	"syngnat.top/deskpeer/internal/protocol"
)

func videoCaptureArgs(codec protocol.VideoCodec, encoder string, monitor capture.Monitor, width, height, fps int, relay, fileActive bool, scale int) []string {
	captureWidth := monitor.Bounds.Dx()
	captureHeight := monitor.Bounds.Dy()
	bitrate := scaledVideoBitrate(videoBitrate(width, height, relay, fileActive), scale)
	args := []string{
		"-hide_banner", "-loglevel", "warning", "-nostats", "-nostdin",
		"-fflags", "nobuffer",
		"-thread_queue_size", "64",
		"-f", "gdigrab",
		"-framerate", strconv.Itoa(fps),
		"-draw_mouse", "1",
		"-offset_x", strconv.Itoa(monitor.Bounds.Min.X),
		"-offset_y", strconv.Itoa(monitor.Bounds.Min.Y),
		"-video_size", fmt.Sprintf("%dx%d", captureWidth, captureHeight),
		"-i", "desktop",
		"-an",
		"-vf", fmt.Sprintf("scale=%d:%d:flags=fast_bilinear:out_color_matrix=bt709,format=yuv420p", width, height),
		"-r", strconv.Itoa(fps),
	}
	return append(args, videoEncoderArgs(codec, encoder, bitrate, fps)...)
}
