package main

import (
	"fmt"
	"runtime"
	"strconv"
	"time"

	"syngnat.top/deskpeer/internal/protocol"
)

func rtpPacingPlan(packetCount, fps int) (int, time.Duration) {
	if packetCount <= 16 {
		return 0, 0
	}
	chunkSize := max(12, (packetCount+7)/8)
	frameInterval := time.Second / time.Duration(max(fps, 1))
	maxPacing := min(frameInterval/2, 10*time.Millisecond)
	return chunkSize, maxPacing
}

func effectiveVideoFPS(codec protocol.VideoCodec, requested, width, height int, relay bool) int {
	if requested <= 0 {
		requested = 60
	}
	maxFPS := 120
	if relay || width*height > 2560*1440 {
		maxFPS = 30
	}
	if requested > maxFPS {
		return maxFPS
	}
	return requested
}

const (
	minVideoBitrateScale   = 2
	minVideoBitrateBps     = 1_000_000
	maxP2PVideoBitrateBps  = 100_000_000
	maxRelayVideoBitrateBps = 8_000_000
)

func scaledVideoBitrate(base, scale int) int {
	if scale <= 0 || scale > 100 {
		scale = 100
	}
	if scale < minVideoBitrateScale {
		scale = minVideoBitrateScale
	}
	scaled := base * scale / 100
	if base >= minVideoBitrateBps && scaled < minVideoBitrateBps {
		return minVideoBitrateBps
	}
	return scaled
}

func effectiveVideoBitrate(width, height int, relay, fileActive bool, scale, maxBitrateKbps int) int {
	return effectiveVideoBitrateForFPS(width, height, 60, relay, fileActive, scale, maxBitrateKbps)
}

func effectiveVideoBitrateForFPS(width, height, fps int, relay, fileActive bool, scale, maxBitrateKbps int) int {
	if maxBitrateKbps <= 0 {
		return scaledVideoBitrate(videoBitrateForFPS(width, height, fps, relay, fileActive), scale)
	}
	targetBps := maxBitrateKbps * 1000
	if relay {
		targetBps = max(minVideoBitrateBps, min(targetBps, maxRelayVideoBitrateBps))
		if fileActive && targetBps > 3_000_000 {
			targetBps = 3_000_000
		}
	} else {
		targetBps = max(minVideoBitrateBps, min(targetBps, maxP2PVideoBitrateBps))
		if fileActive && targetBps > 4_000_000 {
			targetBps = 4_000_000
		}
	}
	return scaledVideoBitrate(targetBps, scale)
}

func videoCapturePixelFormat(encoder string) string {
	return videoCapturePixelFormatWithChroma(encoder, false)
}

func videoCapturePixelFormatWithChroma(encoder string, chroma444 bool) string {
	if chroma444 && encoder == "libvpx-vp9" {
		return "yuv444p"
	}
	if encoder == "av1_qsv" {
		return "nv12"
	}
	return "yuv420p"
}

func effectiveChroma444(settings protocol.VideoSettings, codec protocol.VideoCodec, encoder string, relay bool) bool {
	return settings.ChromaSubsampling == protocol.ChromaSubsampling444 &&
		!relay &&
		codec == protocol.VideoCodecVP9 &&
		encoder == "libvpx-vp9"
}

func vpxQualityParams(_ string, bitrate int) (crf, qmax int) {
	switch {
	case bitrate >= 24_000_000:
		return 12, 32
	case bitrate >= 12_000_000:
		return 16, 38
	default:
		return 20, 48
	}
}

func videoScaleFilter(srcWidth, srcHeight, width, height int, inputPixelFormat, targetPixFmt string) string {
	if srcWidth == width && srcHeight == height {
		if inputPixelFormat == targetPixFmt {
			return "format=" + targetPixFmt
		}
		if inputPixelFormat == "nv12" {
			return fmt.Sprintf("scale=flags=accurate_rnd+full_chroma_int:in_color_matrix=bt709:out_color_matrix=bt709,format=%s", targetPixFmt)
		}
		return fmt.Sprintf("scale=flags=accurate_rnd+full_chroma_int:out_color_matrix=bt709,format=%s", targetPixFmt)
	}
	if inputPixelFormat == "nv12" {
		return fmt.Sprintf("scale=%d:%d:flags=lanczos+accurate_rnd+full_chroma_int:in_color_matrix=bt709:out_color_matrix=bt709,format=%s", width, height, targetPixFmt)
	}
	return fmt.Sprintf("scale=%d:%d:flags=lanczos+accurate_rnd+full_chroma_int:out_color_matrix=bt709,format=%s", width, height, targetPixFmt)
}

func videoBitrate(width, height int, relay, fileActive bool) int {
	return videoBitrateForFPS(width, height, 60, relay, fileActive)
}

func videoBitrateForFPS(width, height, fps int, relay, fileActive bool) int {
	bitrate := 0
	if relay {
		bitrate = 4_000_000
	} else {
		pixels := width * height
		switch {
		case pixels >= 2560*1440:
			bitrate = 16_000_000
		case pixels >= 1920*1080:
			bitrate = 12_000_000
		case pixels >= 1280*720:
			bitrate = 8_000_000
		default:
			bitrate = 5_000_000
		}
		if fps >= 90 {
			bitrate = min(bitrate*13/10, maxP2PVideoBitrateBps)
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

func encoderThreads() int {
	cpus := runtime.NumCPU()
	threads := cpus - 1
	if cpus >= 12 {
		threads = cpus * 3 / 4
	}
	if threads < 2 {
		return 2
	}
	if threads > 12 {
		return 12
	}
	return threads
}

func videoCaptureFPSArgs(encoder string, fps int) []string {
	_ = fps
	if encoder == "libsvtav1" {
		// Pass captured frames through 1:1 without CFR frame duplication while
		// SVT-AV1 receives its explicit nominal rate via fps-num/fps-denom in
		// -svtav1-params. Using -fps_mode cfr -r <fps> on capture backends
		// (gdigrab/avfoundation/x11grab or raw pipes) causes FFmpeg to synthesize
		// exponential duplicate frames whenever capture or CPU encoding is slower
		// than <fps>, collapsing effective FPS and inflating frame size spikes.
		return []string{"-fps_mode", "passthrough"}
	}
	return []string{"-fps_mode", "vfr"}
}

func videoEncoderArgs(codec protocol.VideoCodec, encoder string, bitrate, fps int) []string {
	return videoEncoderArgsWithChroma(codec, encoder, bitrate, fps, false)
}

func videoEncoderArgsWithChroma(_ protocol.VideoCodec, encoder string, bitrate, fps int, chroma444 bool) []string {
	keyframe := min(max(fps*2, 30), 240)
	threads := strconv.Itoa(encoderThreads())
	args := []string{"-c:v", encoder}
	vpxCQ := false
	switch encoder {
	case "libvpx-vp9":
		vpxCQ = true
		crf, qmax := vpxQualityParams(encoder, bitrate)
		profile := "0"
		pixFmt := "yuv420p"
		if chroma444 {
			profile = "1"
			pixFmt = "yuv444p"
		}
		args = append(args,
			"-profile:v", profile,
			"-pix_fmt", pixFmt,
			"-deadline", "realtime",
			"-cpu-used", "8",
			"-qmin", "4",
			"-qmax", strconv.Itoa(qmax),
			"-crf", strconv.Itoa(crf),
			"-undershoot-pct", "95",
			"-tile-columns", "2",
			"-threads", threads,
			"-row-mt", "1",
			"-lag-in-frames", "0",
			"-tune-content", "screen",
			"-error-resilient", "1",
		)
	case "libvpx":
		vpxCQ = true
		crf, qmax := vpxQualityParams(encoder, bitrate)
		args = append(args,
			"-pix_fmt", "yuv420p",
			"-deadline", "realtime",
			"-cpu-used", "10",
			"-slices", "4",
			"-qmin", "4",
			"-qmax", strconv.Itoa(qmax),
			"-crf", strconv.Itoa(crf),
			"-undershoot-pct", "95",
			"-screen-content-mode", "1",
			"-threads", threads,
			"-lag-in-frames", "0",
			"-auto-alt-ref", "0",
			"-static-thresh", "0",
			"-error-resilient", "1",
		)
	case "libsvtav1":
		args = append(args,
			"-pix_fmt", "yuv420p",
			"-preset", "9",
			"-svtav1-params", fmt.Sprintf("rc=2:pred-struct=1:fast-decode=1:tile-columns=1:tile-rows=1:lookahead=0:sharpness=2:fps-num=%d:fps-denom=1", max(fps, 1)),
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
			"-quality", "90",
		)
	case "av1_nvenc":
		args = append(args,
			"-pix_fmt", "yuv420p",
			"-preset", "p1",
			"-tune", "ull",
			"-rc", "cbr",
			"-zerolatency", "1",
		)
	case "av1_qsv":
		args = append(args,
			"-pix_fmt", "nv12",
			"-preset", "veryfast",
			"-low_power", "1",
		)
	default:
		args = append(args, "-pix_fmt", "yuv420p")
	}
	if encoder == "libsvtav1" {
		svtBitrate := min(bitrate, maxP2PVideoBitrateBps)
		return append(args,
			"-b:v", strconv.Itoa(svtBitrate),
			"-g", strconv.Itoa(keyframe),
			"-keyint_min", strconv.Itoa(keyframe),
			"-bf", "0",
			"-flush_packets", "1",
			"-f", "ivf",
			"pipe:1",
		)
	}
	rateStr := strconv.Itoa(bitrate)
	if vpxCQ {
		args = append(args,
			"-b:v", rateStr,
			"-maxrate", rateStr,
			"-bufsize", rateStr,
		)
	} else {
		maxRate := bitrate * 6 / 5
		args = append(args,
			"-b:v", rateStr,
			"-maxrate", strconv.Itoa(maxRate),
			"-bufsize", rateStr,
		)
	}
	args = append(args,
		"-g", strconv.Itoa(keyframe),
		"-keyint_min", strconv.Itoa(keyframe),
		"-bf", "0",
		"-flush_packets", "1",
		"-f", "ivf",
	)
	args = append(args, "pipe:1")
	return args
}
