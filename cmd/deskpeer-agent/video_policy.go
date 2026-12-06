package main

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"

	"syngnat.top/deskpeer/internal/protocol"
)

// effectiveVideoFPS returns the frame rate the encoder is configured for.
// refreshHz is the captured monitor's refresh rate: DXGI desktop duplication
// and ScreenCaptureKit never deliver more distinct frames than the display
// composites, so requesting 90/120 fps on a 60 Hz monitor only made the
// encoder budget each frame for 120 fps (halving per-frame quality) without
// any extra motion. Unknown (< 30) refresh rates are not clamped.
func effectiveVideoFPS(codec protocol.VideoCodec, requested, width, height int, relay bool, refreshHz int) int {
	return effectiveVideoFPSWithRelayCap(codec, requested, width, height, relay, refreshHz, 0)
}

func effectiveVideoFPSWithRelayCap(codec protocol.VideoCodec, requested, width, height int, relay bool, refreshHz, relayNodeMaxKbps int) int {
	if requested <= 0 {
		requested = 60
	}
	maxFPS := 120
	if width*height > 2560*1440 {
		maxFPS = 30
	}
	if relay {
		capBps := effectiveRelayCapBps(relayNodeMaxKbps)
		switch {
		case capBps < 8_000_000:
			maxFPS = min(maxFPS, 30)
		case capBps < 16_000_000:
			maxFPS = min(maxFPS, 60)
		}
	}
	if refreshHz >= 30 && refreshHz < maxFPS {
		maxFPS = refreshHz
	}
	if requested > maxFPS {
		return maxFPS
	}
	return requested
}

const lockedDarwinCaptureMaxFPS = 30

// lockedDarwinCaptureFPS caps fresh lock-screen frames. Because
// LockedDisplayStream captures and converts to YUV420P asynchronously on a
// dedicated goroutine, fast Macs sustain 30 fresh fps while slower Macs never
// stall the encoder pump's nominal-FPS cadence.
func lockedDarwinCaptureFPS(requested int) int {
	if requested <= 0 {
		return lockedDarwinCaptureMaxFPS
	}
	return min(requested, lockedDarwinCaptureMaxFPS)
}

// shouldUseLockedDarwinCapture selects the lock-screen-safe capture path unless
// the operator explicitly forced ScreenCaptureKit or AVFoundation.
func shouldUseLockedDarwinCapture(screenLocked bool, backendEnv string) bool {
	if !screenLocked {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(backendEnv)) {
	case "avfoundation", "sck":
		return false
	default:
		return true
	}
}

func shouldTryLockedDarwinCapture(screenLocked bool, backendEnv string, allowNativeCapture bool) bool {
	return allowNativeCapture && shouldUseLockedDarwinCapture(screenLocked, backendEnv)
}

const (
	minVideoBitrateScale  = 2
	minVideoBitrateBps    = 1_000_000
	maxP2PVideoBitrateBps = 100_000_000
	// Default TURN server capacity is 4 Mbps (coturn max-bps=400000 = 3.2 Mbps
	// per session); keep auto video at 2.4 Mbps (75% of 3.2 Mbps) so ~12%
	// RTP/SRTP/TURN/UDP framing plus control/audio/NACK headroom stay cleanly
	// below the 3.2 Mbps session ceiling instead of triggering 37–45% loss.
	relayDefaultVideoBitrateBps = 2_400_000
	maxRelayVideoBitrateBps     = 3_200_000
	relayFileVideoBitrateBps    = 1_800_000
)

func relayMaxVideoBitrateBps() int {
	raw := strings.TrimSpace(os.Getenv("DESKPEER_RELAY_MAX_BITRATE_KBPS"))
	if raw == "" {
		return maxRelayVideoBitrateBps
	}
	kbps, err := strconv.Atoi(raw)
	if err != nil || kbps < 1_000 || kbps > 1_000_000 {
		return maxRelayVideoBitrateBps
	}
	return min(kbps*1000, maxP2PVideoBitrateBps)
}

// effectiveRelayCapBps returns the usable video bitrate ceiling for the active
// TURN node. High-bandwidth TURN nodes (e.g. 200 Mbps or 1 Gbps) scale smoothly
// up to maxP2PVideoBitrateBps (100 Mbps), while low-bandwidth nodes (e.g. 3 Mbps
// or 4 Mbps) stay tightly bounded to avoid policer tail drops.
func effectiveRelayCapBps(relayNodeMaxKbps int) int {
	envRaw := strings.TrimSpace(os.Getenv("DESKPEER_RELAY_MAX_BITRATE_KBPS"))
	envCap := relayMaxVideoBitrateBps()
	if relayNodeMaxKbps >= 1_000 && relayNodeMaxKbps <= 1_000_000 {
		nodeCap := min(relayNodeMaxKbps*1000, maxP2PVideoBitrateBps)
		if envRaw != "" && envCap < nodeCap {
			return envCap
		}
		return nodeCap
	}
	return envCap
}

func relayFileTransferCapBps(relayCapBps int) int {
	return min(4_000_000, max(minVideoBitrateBps, relayCapBps*9/16))
}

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

// videoQualityCeilingBps is the highest useful target for a stream: roughly
// 0.3 bit per pixel per frame, which is already visually lossless for desktop
// content with AV1/VP9. A user "bitrate cap" above this used to be treated as
// the CBR target (e.g. 100 Mbps for 1080p60), which saturated home uplinks,
// produced 75–89% RTCP loss, PLI storms and repeated encoder restarts, and
// the adaptive controller then crushed the stream to ~2% of the cap.
func videoQualityCeilingBps(width, height, fps int) int {
	ceiling := width * height * max(fps, 1) * 3 / 10
	return min(maxP2PVideoBitrateBps, max(ceiling, videoBitrateForFPS(width, height, fps, false, false)))
}

func effectiveVideoBitrateForFPS(width, height, fps int, relay, fileActive bool, scale, maxBitrateKbps int) int {
	return effectiveVideoBitrateForFPSWithRelayCap(width, height, fps, relay, fileActive, scale, maxBitrateKbps, 0)
}

func effectiveVideoBitrateForFPSWithRelayCap(width, height, fps int, relay, fileActive bool, scale, maxBitrateKbps, relayNodeMaxKbps int) int {
	if relay {
		relayCapBps := effectiveRelayCapBps(relayNodeMaxKbps)
		fileCapBps := relayFileTransferCapBps(relayCapBps)
		var targetBps int
		if maxBitrateKbps <= 0 {
			p2pAutoBps := videoBitrateForFPS(width, height, fps, false, false)
			var nodeAutoBps int
			if relayCapBps <= 4_000_000 {
				nodeAutoBps = max(minVideoBitrateBps, relayCapBps*3/4)
			} else {
				nodeAutoBps = max(minVideoBitrateBps, relayCapBps*7/8)
			}
			targetBps = min(p2pAutoBps, nodeAutoBps)
		} else {
			targetBps = min(maxBitrateKbps*1000, relayCapBps)
			if width > 0 && height > 0 {
				targetBps = min(targetBps, videoQualityCeilingBps(width, height, fps))
			}
			targetBps = max(minVideoBitrateBps, targetBps)
		}
		if fileActive && targetBps > fileCapBps {
			targetBps = fileCapBps
		}
		return scaledVideoBitrate(targetBps, scale)
	}
	if maxBitrateKbps <= 0 {
		return scaledVideoBitrate(videoBitrateForFPS(width, height, fps, false, fileActive), scale)
	}
	targetBps := maxBitrateKbps * 1000
	if width > 0 && height > 0 {
		targetBps = min(targetBps, videoQualityCeilingBps(width, height, fps))
	}
	targetBps = max(minVideoBitrateBps, min(targetBps, maxP2PVideoBitrateBps))
	if fileActive && targetBps > 4_000_000 {
		targetBps = 4_000_000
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
	return effectiveChroma444WithRelayCap(settings, codec, encoder, relay, 0)
}

func effectiveChroma444WithRelayCap(settings protocol.VideoSettings, codec protocol.VideoCodec, encoder string, relay bool, relayNodeMaxKbps int) bool {
	if relay && effectiveRelayCapBps(relayNodeMaxKbps) < 12_000_000 {
		return false
	}
	return settings.ChromaSubsampling == protocol.ChromaSubsampling444 &&
		codec == protocol.VideoCodecVP9 &&
		encoder == "libvpx-vp9"
}

func vpxQualityParams(_ string, bitrate int) (qmin, qmax int) {
	switch {
	case bitrate >= 24_000_000:
		return 6, 50
	case bitrate >= 12_000_000:
		return 8, 56
	case bitrate <= 4_000_000:
		return 10, 60
	default:
		return 8, 58
	}
}

func vpxMaxIntraRatePct(bitrate int) int {
	if bitrate <= 4_000_000 {
		return 120
	}
	return 160
}

func vpxBufsize(bitrate int) int {
	return max(bitrate/4, 250_000)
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
		bitrate = min(relayDefaultVideoBitrateBps, relayMaxVideoBitrateBps())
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
		if relay && bitrate > relayFileVideoBitrateBps {
			return relayFileVideoBitrateBps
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
	keyframe := min(max(fps*2, 40), 180)
	threads := strconv.Itoa(encoderThreads())
	args := []string{"-c:v", encoder}
	vpxCBR := false
	switch encoder {
	case "libvpx-vp9":
		vpxCBR = true
		qmin, qmax := vpxQualityParams(encoder, bitrate)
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
			"-qmin", strconv.Itoa(qmin),
			"-qmax", strconv.Itoa(qmax),
			"-undershoot-pct", "95",
			"-overshoot-pct", "5",
			"-max-intra-rate", strconv.Itoa(vpxMaxIntraRatePct(bitrate)),
			"-static-thresh", "1",
			"-tile-columns", "2",
			"-threads", threads,
			"-row-mt", "1",
			"-lag-in-frames", "0",
			"-tune-content", "screen",
			"-error-resilient", "1",
		)
	case "libvpx":
		vpxCBR = true
		qmin, qmax := vpxQualityParams(encoder, bitrate)
		args = append(args,
			"-pix_fmt", "yuv420p",
			"-deadline", "realtime",
			"-cpu-used", "10",
			"-slices", "4",
			"-qmin", strconv.Itoa(qmin),
			"-qmax", strconv.Itoa(qmax),
			"-undershoot-pct", "95",
			"-overshoot-pct", "5",
			"-max-intra-rate", strconv.Itoa(vpxMaxIntraRatePct(bitrate)),
			"-screen-content-mode", "1",
			"-threads", threads,
			"-lag-in-frames", "0",
			"-auto-alt-ref", "0",
			"-static-thresh", "1",
			"-error-resilient", "1",
		)
	case "libsvtav1":
		args = append(args,
			"-pix_fmt", "yuv420p",
			"-preset", "9",
			"-svtav1-params", fmt.Sprintf("rtc=1:rc=2:pred-struct=1:fast-decode=1:tile-columns=1:tile-rows=1:lookahead=0:sharpness=2:buf-sz=500:buf-initial-sz=250:buf-optimal-sz=350:undershoot-pct=95:overshoot-pct=5:fps-num=%d:fps-denom=1", max(fps, 1)),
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
	if vpxCBR {
		args = append(args,
			"-b:v", rateStr,
			"-minrate", rateStr,
			"-maxrate", rateStr,
			"-bufsize", strconv.Itoa(vpxBufsize(bitrate)),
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
