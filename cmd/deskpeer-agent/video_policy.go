package main

import (
	"strconv"

	"syngnat.top/deskpeer/internal/protocol"
)

const (
	defaultJPEGQuality  = 55
	minJPEGQuality      = 40
	maxJPEGQuality      = 65
	screenQueueLimitP2P = uint64(512 << 10)
	screenQueueRelay    = uint64(192 << 10)
)

func effectiveScreenFPS(requested, width, height int, relay bool) int {
	if requested <= 0 {
		requested = 30
	}
	maxFPS := 60
	switch {
	case relay:
		maxFPS = 15
	case width*height > 1920*1080:
		maxFPS = 20
	case width*height > 1280*720:
		maxFPS = 30
	}
	if requested > maxFPS {
		return maxFPS
	}
	return requested
}

func effectiveVideoFPS(codec protocol.VideoCodec, requested, width, height int, relay bool) int {
	if requested <= 0 {
		requested = 60
	}
	maxFPS := 60
	if relay || codec == protocol.VideoCodecAV1 || width*height > 1920*1080 {
		maxFPS = 30
	}
	if requested > maxFPS {
		return maxFPS
	}
	return requested
}

func scaledVideoBitrate(base, scale int) int {
	if scale <= 0 || scale > 100 {
		scale = 100
	}
	if scale < 40 {
		scale = 40
	}
	return base * scale / 100
}

func videoBitrate(width, height int, relay, fileActive bool) int {
	bitrate := 0
	if relay {
		bitrate = 5_000_000
	} else {
		switch {
		case width*height > 2560*1440:
			bitrate = 36_000_000
		case width*height > 1920*1080:
			bitrate = 24_000_000
		case width*height > 1280*720:
			bitrate = 16_000_000
		default:
			bitrate = 8_000_000
		}
	}
	if fileActive {
		if relay && bitrate > 3_000_000 {
			return 3_000_000
		}
		if !relay && bitrate > 4_000_000 {
			return 4_000_000
		}
	}
	return bitrate
}

func videoEncoderArgs(_ protocol.VideoCodec, encoder string, bitrate, fps int) []string {
	maxRate := bitrate * 6 / 5
	keyframe := max(fps, 1)
	args := []string{"-c:v", encoder}
	switch encoder {
	case "libvpx-vp9":
		args = append(args,
			"-profile:v", "0",
			"-pix_fmt", "yuv420p",
			"-deadline", "realtime",
			"-cpu-used", "8",
			"-row-mt", "1",
			"-lag-in-frames", "0",
			"-tune-content", "screen",
			"-error-resilient", "1",
		)
	case "libvpx":
		args = append(args,
			"-pix_fmt", "yuv420p",
			"-deadline", "realtime",
			"-cpu-used", "8",
			"-lag-in-frames", "0",
			"-error-resilient", "1",
		)
	case "libsvtav1":
		args = append(args,
			"-pix_fmt", "yuv420p",
			"-preset", "12",
			"-svtav1-params", "rc=1",
		)
	case "libaom-av1":
		args = append(args,
			"-pix_fmt", "yuv420p",
			"-cpu-used", "8",
			"-row-mt", "1",
			"-lag-in-frames", "0",
		)
	case "av1_mf":
		args = append(args,
			"-pix_fmt", "yuv420p",
			"-scenario", "display_remoting",
			"-quality", "80",
		)
	default:
		args = append(args, "-pix_fmt", "yuv420p")
	}
	if encoder == "libsvtav1" {
		return append(args,
			"-b:v", strconv.Itoa(bitrate),
			"-g", strconv.Itoa(keyframe),
			"-keyint_min", strconv.Itoa(keyframe),
			"-bf", "0",
			"-flush_packets", "1",
			"-f", "ivf",
			"pipe:1",
		)
	}
	args = append(args,
		"-b:v", strconv.Itoa(bitrate),
		"-maxrate", strconv.Itoa(maxRate),
		"-bufsize", strconv.Itoa(bitrate/2),
		"-g", strconv.Itoa(keyframe),
		"-keyint_min", strconv.Itoa(keyframe),
		"-bf", "0",
		"-flush_packets", "1",
		"-f", "ivf",
	)
	args = append(args, "pipe:1")
	return args
}

func screenQueueLimit(relay bool) uint64 {
	if relay {
		return screenQueueRelay
	}
	return screenQueueLimitP2P
}

func targetJPEGBytes(width, height int, relay bool) int {
	if width <= 0 || height <= 0 {
		return 32 << 10
	}
	target := width * height / 24
	if target < 32<<10 {
		target = 32 << 10
	}
	if target > 128<<10 {
		target = 128 << 10
	}
	if relay && target > 48<<10 {
		target = 48 << 10
	}
	return target
}

func nextJPEGQuality(current, frameBytes, targetBytes int) int {
	if current < minJPEGQuality {
		current = minJPEGQuality
	}
	if current > maxJPEGQuality {
		current = maxJPEGQuality
	}
	if targetBytes <= 0 {
		return current
	}
	switch {
	case frameBytes > targetBytes*5/4 && current > minJPEGQuality:
		current -= 3
	case frameBytes < targetBytes*3/4 && current < maxJPEGQuality:
		current++
	}
	if current < minJPEGQuality {
		return minJPEGQuality
	}
	if current > maxJPEGQuality {
		return maxJPEGQuality
	}
	return current
}
