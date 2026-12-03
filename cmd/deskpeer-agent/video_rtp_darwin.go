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
	return videoCaptureArgsWithOptions(codec, encoder, monitor, width, height, fps, relay, fileActive, scale, 0, false)
}

func videoCaptureArgsWithCap(codec protocol.VideoCodec, encoder string, monitor capture.Monitor, width, height, fps int, relay, fileActive bool, scale, maxBitrateKbps int) []string {
	return videoCaptureArgsWithOptions(codec, encoder, monitor, width, height, fps, relay, fileActive, scale, maxBitrateKbps, false)
}

func videoCaptureArgsWithOptions(codec protocol.VideoCodec, encoder string, monitor capture.Monitor, width, height, fps int, relay, fileActive bool, scale, maxBitrateKbps int, hideCursor bool) []string {
	bitrate := effectiveVideoBitrate(width, height, relay, fileActive, scale, maxBitrateKbps)
	screenIdx := avfoundationScreenIndex(monitor.ID)
	captureCursor := "1"
	if hideCursor {
		captureCursor = "0"
	}
	args := []string{
		"-hide_banner", "-loglevel", "warning", "-nostats", "-nostdin",
		"-fflags", "nobuffer",
		"-f", "avfoundation",
		"-pixel_format", "nv12",
		"-framerate", strconv.Itoa(fps),
		"-capture_cursor", captureCursor,
		"-drop_late_frames", "1",
		"-i", fmt.Sprintf("Capture screen %d:none", screenIdx),
		"-an",
		"-vf", fmt.Sprintf("scale=%d:%d:flags=bilinear:in_color_matrix=bt709:out_color_matrix=bt709,format=%s", width, height, videoCapturePixelFormat(encoder)),
	}
	args = append(args, videoCaptureFPSArgs(encoder, fps)...)
	return append(args, videoEncoderArgs(codec, encoder, bitrate, fps)...)
}
