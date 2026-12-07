package main

import (
	"runtime"
	"strconv"
	"time"

	"syngnat.top/deskpeer/internal/protocol"
)

// Encoder speed levels trade CPU for quality on the software encoders.
// Measured with the bundled FFmpeg (SVT-AV1 v4.3.0) on 1080p desktop content
// at 12 Mbps CBR on an Apple M4: preset 8 = 56.3 dB PSNR / 166 fps, preset 9 =
// 54.2 dB / 286 fps, preset 10 = 51.2 dB / 466 fps. SVT-AV1 also disables its
// screen-content tools at preset >= 9, so "quality" is worth it whenever the
// host CPU can sustain it.
var encoderSpeedOrder = []string{protocol.EncoderSpeedQuality, protocol.EncoderSpeedBalanced, protocol.EncoderSpeedFast}

func encoderHasSpeedLevels(encoder string) bool {
	switch encoder {
	case "libsvtav1", "libvpx-vp9", "libvpx":
		return true
	default:
		return false
	}
}

func encoderSpeedIndex(speed string) int {
	for i, level := range encoderSpeedOrder {
		if level == speed {
			return i
		}
	}
	return 1
}

// autoEncoderSpeed picks the starting level from the host CPU and the pixel
// rate. Runtime throughput monitoring (encoderThroughputTracker) steps the
// level down when the guess was too optimistic for a thermal-throttled or
// older CPU.
func autoEncoderSpeed(width, height, fps, cpus int, arch string) string {
	return autoEncoderSpeedForChroma(width, height, fps, cpus, arch, false)
}

func autoEncoderSpeedForChroma(width, height, fps, cpus int, arch string, chroma444 bool) string {
	if fps <= 0 {
		fps = 60
	}
	pixelRate := width * height * fps
	if chroma444 {
		// 4:4:4 doubles chroma plane samples (3 bytes/px vs 1.5 bytes/px) and
		// pushes libvpx-vp9 cpu-used=7 near 100% CPU at 1080p60 even on M4.
		pixelRate *= 2
	}
	const ref1080p60 = 1920 * 1080 * 60
	strongCPU := cpus >= 12 || (arch == "arm64" && cpus >= 8)
	switch {
	case cpus >= 6 && pixelRate <= ref1080p60/2:
		// 1080p30 (e.g. TURN) or 720p60 has half the pixel load of 1080p60,
		// and preset 8 also saves ~28% bitrate with screen-content tools on.
		return protocol.EncoderSpeedQuality
	case strongCPU && pixelRate <= ref1080p60:
		return protocol.EncoderSpeedQuality
	case strongCPU && pixelRate <= 2*ref1080p60:
		return protocol.EncoderSpeedBalanced
	case cpus >= 4 && pixelRate <= ref1080p60:
		return protocol.EncoderSpeedBalanced
	default:
		return protocol.EncoderSpeedFast
	}
}

// resolveEncoderSpeed returns the level to run: an explicit controller choice
// wins; auto starts from autoEncoderSpeed and is stepped down by downgrades.
func resolveEncoderSpeed(requested string, width, height, fps, downgrades int) string {
	return resolveEncoderSpeedForHostWithChroma(requested, width, height, fps, downgrades, runtime.NumCPU(), runtime.GOARCH, false)
}

func resolveEncoderSpeedForHost(requested string, width, height, fps, downgrades, cpus int, arch string) string {
	return resolveEncoderSpeedForHostWithChroma(requested, width, height, fps, downgrades, cpus, arch, false)
}

func resolveEncoderSpeedForHostWithChroma(requested string, width, height, fps, downgrades, cpus int, arch string, chroma444 bool) string {
	if speed := protocol.NormalizeEncoderSpeed(requested); speed != "" {
		return speed
	}
	start := encoderSpeedIndex(autoEncoderSpeedForChroma(width, height, fps, cpus, arch, chroma444))
	return encoderSpeedOrder[min(len(encoderSpeedOrder)-1, start+max(downgrades, 0))]
}

// autoVideoCodecForHost selects the best codec when the controller requests
// "auto". Hardware AV1 (av1_nvenc / av1_qsv / av1_mf) always keeps #1 priority.
// On software-only hosts (libsvtav1 / libaom-av1), if auto speed would fall to
// SVT-AV1 preset >= 9 (which disables screen-content tools, losing ~8.2 dB) or
// pixel rate exceeds 1080p60 (where SVT-AV1's multi-frame thread pipeline
// queues 65–184 ms), prefer low-latency libvpx-vp9 when available.
func autoVideoCodecForHost(
	codecs []protocol.VideoCodec,
	av1Encoder string,
	width, height, fps, cpus int,
	arch string,
) protocol.VideoCodec {
	chosen := protocol.AutoVideoCodec(codecs)
	if chosen != protocol.VideoCodecAV1 {
		return chosen
	}
	if !protocol.VideoCodecSupported(protocol.VideoCodecVP9, codecs) {
		return chosen
	}
	if av1Encoder == "" || !isSoftwareVideoEncoder(av1Encoder) {
		return chosen
	}
	if av1Encoder == "libaom-av1" {
		return protocol.VideoCodecVP9
	}
	if width <= 0 || height <= 0 {
		return chosen
	}
	if fps <= 0 {
		fps = 60
	}
	const ref1080p60 = 1920 * 1080 * 60
	if int64(width)*int64(height)*int64(fps) > ref1080p60 {
		return protocol.VideoCodecVP9
	}
	if svtAV1PresetForSpeed(autoEncoderSpeed(width, height, fps, cpus, arch)) >= 9 {
		return protocol.VideoCodecVP9
	}
	return chosen
}

func svtAV1PresetForSpeed(speed string) int {
	return 8 + encoderSpeedIndex(speed)
}

// shouldSwitchSVTAV1ToVP9OnStepDown reports whether stepping libsvtav1 down to
// nextSpeed would cross into preset >= 9 (which disables SVT-AV1 screen-content
// tools, losing ~8 dB of desktop text clarity) and should instead fall back to
// low-latency libvpx-vp9 when the controller requested auto codec selection.
func shouldSwitchSVTAV1ToVP9OnStepDown(
	requestedCodec protocol.VideoCodec,
	encoder, nextSpeed string,
	codecs []protocol.VideoCodec,
) bool {
	if requestedCodec != protocol.VideoCodecAuto && requestedCodec != "" {
		return false
	}
	if encoder != "libsvtav1" {
		return false
	}
	if svtAV1PresetForSpeed(nextSpeed) < 9 {
		return false
	}
	return protocol.VideoCodecSupported(protocol.VideoCodecVP9, codecs)
}

// vp9CPUUsedForSpeed: FFmpeg's libvpx-vp9 accepts cpu-used -8..8 and the
// balanced default is already the fastest realtime level, so "fast" == 8.
func vp9CPUUsedForSpeed(speed string) int {
	return min(8, 7+encoderSpeedIndex(speed))
}

func vp8CPUUsedForSpeed(speed string) int {
	return 8 + 2*encoderSpeedIndex(speed)
}

// applyEncoderSpeed rewrites the speed knob in already-built FFmpeg encoder
// arguments (built at the "balanced" defaults: SVT-AV1 -preset 9, libvpx-vp9
// -cpu-used 8, libvpx -cpu-used 10). Other encoders are returned unchanged.
func applyEncoderSpeed(args []string, encoder, speed string) []string {
	if !encoderHasSpeedLevels(encoder) || speed == "" {
		return args
	}
	flag, value := "", 0
	switch encoder {
	case "libsvtav1":
		flag, value = "-preset", svtAV1PresetForSpeed(speed)
	case "libvpx-vp9":
		flag, value = "-cpu-used", vp9CPUUsedForSpeed(speed)
	case "libvpx":
		flag, value = "-cpu-used", vp8CPUUsedForSpeed(speed)
	}
	out := append([]string(nil), args...)
	for i := 0; i+1 < len(out); i++ {
		if out[i] == flag {
			out[i+1] = strconv.Itoa(value)
		}
	}
	return out
}

func (s *liveSession) activeEncoderSpeed(encoder string, settings protocol.VideoSettings, width, height, fps int) string {
	return s.activeEncoderSpeedWithChroma(encoder, settings, width, height, fps, false)
}

func (s *liveSession) activeEncoderSpeedWithChroma(encoder string, settings protocol.VideoSettings, width, height, fps int, chroma444 bool) string {
	if !encoderHasSpeedLevels(encoder) {
		return ""
	}
	downgrades := 0
	if s != nil {
		downgrades = int(s.encoderSpeedDowngrades.Load())
	}
	return resolveEncoderSpeedForHostWithChroma(settings.EncoderSpeed, width, height, fps, downgrades, runtime.NumCPU(), runtime.GOARCH, chroma444)
}

// canAutoStepDownEncoderSpeed reports whether runtime FPS monitoring is valid
// and has a faster level available to step down to. Sparse/wallclock encoders
// (libvpx) intentionally deliver fewer frames on static screens unless fed by
// a steady nominal-FPS native raw-pipe backend.
func canAutoStepDownEncoderSpeed(requested, encoder, activeSpeed string) bool {
	return canAutoStepDownEncoderSpeedForBackend(requested, encoder, activeSpeed, "")
}

func encoderSpeedParamValue(encoder, speed string) (int, bool) {
	switch encoder {
	case "libsvtav1":
		return svtAV1PresetForSpeed(speed), true
	case "libvpx-vp9":
		return vp9CPUUsedForSpeed(speed), true
	case "libvpx":
		return vp8CPUUsedForSpeed(speed), true
	default:
		return 0, false
	}
}

func canAutoStepDownEncoderSpeedForBackend(requested, encoder, activeSpeed, captureBackend string) bool {
	if protocol.NormalizeEncoderSpeed(requested) != "" {
		return false
	}
	if !encoderHasSpeedLevels(encoder) {
		return false
	}
	// Wayland PipeWire keepalive-time=500 delivers sparse (~2fps) idle frames,
	// so FPS-based throughput monitoring would falsely kill software AV1/VP9.
	if captureBackend == "wayland-pipewire" {
		return false
	}
	steadyNativePipe := captureBackend == "dxgi" || captureBackend == "sck" || captureBackend == "cgdisplay"
	if encoderRateControlUsesWallclock(encoder) && !steadyNativePipe {
		return false
	}
	if activeSpeed == "" || activeSpeed == protocol.EncoderSpeedFast {
		return false
	}
	idx := encoderSpeedIndex(activeSpeed)
	if idx+1 >= len(encoderSpeedOrder) {
		return false
	}
	// Only step down when the next speed level actually changes the effective
	// encoder knob (e.g. libvpx-vp9 balanced=8 and fast=8 are identical).
	curParam, okCur := encoderSpeedParamValue(encoder, activeSpeed)
	nextParam, okNext := encoderSpeedParamValue(encoder, encoderSpeedOrder[idx+1])
	return okCur && okNext && nextParam != curParam
}

const (
	encoderThroughputWarmup     = 3 * time.Second
	encoderThroughputWindow     = 3 * time.Second
	encoderThroughputStrikeStep = 2
	encoderThroughputStrikes    = 4
	encoderThroughputMinPct     = 88
	maxEncoderSpeedDowngrades   = 2
)

// encoderThroughputTracker watches the encoded frame count of a constant-rate
// software encoder run and signals a step-down when sustained or recurring
// slow windows accumulate enough strikes (+2 per slow window, -1 decay per
// healthy window, threshold 4: 2 consecutive slow windows still trigger, while
// a brief idle pause between mouse-move bursts decays instead of wiping).
type encoderThroughputTracker struct {
	targetFPS         int
	firstAt           time.Time
	windowStart       time.Time
	windowBase        uint64
	windowBaseBlocked time.Duration
	slowStrikes       int
}

func newEncoderThroughputTracker(targetFPS int) *encoderThroughputTracker {
	return &encoderThroughputTracker{targetFPS: max(targetFPS, 1)}
}

func (t *encoderThroughputTracker) observe(now time.Time, totalFrames uint64) bool {
	return t.observeWithBackpressure(now, totalFrames, 0)
}

// observeWithBackpressure adjusts the window measurement for cumulative time
// spent blocked on rtpSendQueue <- packets so narrow-TURN pacer backpressure
// does not masquerade as CPU encoder starvation and falsely downgrade AV1.
func (t *encoderThroughputTracker) observeWithBackpressure(now time.Time, totalFrames uint64, totalBlocked time.Duration) bool {
	if totalFrames == 0 {
		return false
	}
	if t.firstAt.IsZero() {
		t.firstAt = now
		return false
	}
	if now.Sub(t.firstAt) < encoderThroughputWarmup {
		return false
	}
	if t.windowStart.IsZero() {
		t.windowStart = now
		t.windowBase = totalFrames
		t.windowBaseBlocked = totalBlocked
		return false
	}
	elapsed := now.Sub(t.windowStart)
	if elapsed < encoderThroughputWindow {
		return false
	}
	produced := float64(totalFrames - t.windowBase)
	windowBlocked := totalBlocked - t.windowBaseBlocked
	if windowBlocked < 0 {
		windowBlocked = 0
	}
	t.windowStart = now
	t.windowBase = totalFrames
	t.windowBaseBlocked = totalBlocked

	unblocked := elapsed - windowBlocked
	if unblocked < time.Second {
		// Reader was mostly blocked waiting on downstream RTP pacing; suppress
		// slow-encoder strikes for this window.
		return false
	}
	actualFPS := produced / unblocked.Seconds()
	minFPS := float64(t.targetFPS*encoderThroughputMinPct) / 100.0
	if actualFPS < minFPS {
		t.slowStrikes += encoderThroughputStrikeStep
		if t.slowStrikes >= encoderThroughputStrikes {
			t.slowStrikes = 0
			return true
		}
		return false
	}
	if t.slowStrikes > 0 {
		t.slowStrikes--
	}
	return false
}
