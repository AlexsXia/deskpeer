//go:build darwin

package main

import (
	"fmt"
	"strconv"

	"syngnat.top/deskpeer/internal/capture"
	"syngnat.top/deskpeer/internal/protocol"
)

func videoCaptureArgs(codec protocol.VideoCodec, encoder string, monitor capture.Monitor, width, height, fps int, relay, fileActive bool, scale int) []string {
	bitrate := scaledVideoBitrate(videoBitrate(width, height, relay, fileActive), scale)
	args := []string{
		"-hide_banner", "-loglevel", "warning", "-nostats", "-nostdin",
		"-fflags", "nobuffer",
		"-thread_queue_size", "64",
		"-f", "avfoundation",
		"-pixel_format", "nv12",
		"-framerate", strconv.Itoa(fps),
		"-capture_cursor", "1",
		"-drop_late_frames", "1",
		"-i", fmt.Sprintf("%d:none", monitor.ID),
		"-an",
		"-vf", fmt.Sprintf("scale=%d:%d:flags=fast_bilinear:out_color_matrix=bt709,format=yuv420p", width, height),
		"-r", strconv.Itoa(fps),
	}
	return append(args, videoEncoderArgs(codec, encoder, bitrate, fps)...)
}
