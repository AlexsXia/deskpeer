//go:build darwin

package main

import (
	"fmt"
	"strconv"

	"syngnat.top/deskpeer/internal/capture"
	"syngnat.top/deskpeer/internal/protocol"
)

var avfoundationScreenIndex = capture.AVFoundationScreenIndex

func videoCaptureArgs(codec protocol.VideoCodec, encoder string, monitor capture.Monitor, width, height, fps int, relay, fileActive bool, scale int) []string {
	bitrate := scaledVideoBitrate(videoBitrate(width, height, relay, fileActive), scale)
	screenIdx := avfoundationScreenIndex(monitor.ID)
	args := []string{
		"-hide_banner", "-loglevel", "warning", "-nostats", "-nostdin",
		"-fflags", "nobuffer",
		"-thread_queue_size", "4",
		"-f", "avfoundation",
		"-pixel_format", "nv12",
		"-framerate", strconv.Itoa(fps),
		"-capture_cursor", "1",
		"-drop_late_frames", "1",
		"-i", fmt.Sprintf("Capture screen %d:none", screenIdx),
		"-an",
		"-vf", fmt.Sprintf("scale=%d:%d:flags=bicubic:in_color_matrix=bt709:out_color_matrix=bt709,format=yuv420p", width, height),
		"-fps_mode", "vfr",
	}
	return append(args, videoEncoderArgs(codec, encoder, bitrate, fps)...)
}
