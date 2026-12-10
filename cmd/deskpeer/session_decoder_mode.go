package main

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/protocol"
)

func desktopDecoderModeLabel(mode string) string {
	switch normalizeDesktopDecoderMode(mode) {
	case desktopDecoderModeSoftware:
		return tr("Software")
	default:
		return tr("Hardware")
	}
}

type desktopDecoderEval struct {
	EffectiveMode     string
	HardwareDevice    string
	HardwareAvailable bool
	SoftwareAvailable bool
	HardwareReason    string
	SoftwareReason    string
	Hint              string
	AllowStart        bool
}

func evaluateDesktopDecoderForCodec(userMode string, codec protocol.VideoCodec, chroma444, hwBlocked bool, hwDevice string, hasHW bool) desktopDecoderEval {
	pref := normalizeDesktopDecoderMode(userMode)
	normCodec := normalizePreferredVideoCodec(codec)
	label := codecDisplayLabel(normCodec)
	isNativeOnly := normCodec == protocol.VideoCodecHEVC || normCodec == protocol.VideoCodecH264
	hwDevice = strings.TrimSpace(hwDevice)

	var eval desktopDecoderEval
	eval.SoftwareAvailable = !isNativeOnly
	if isNativeOnly {
		eval.SoftwareReason = trf("%s uses system native hardware decoding only (software decoding is not available).", label)
	}

	switch {
	case hwBlocked:
		eval.HardwareAvailable = false
		eval.HardwareReason = trf("%s hardware decoding failed in this session; using software decoding.", label)
	case chroma444 && normCodec != protocol.VideoCodecHEVC:
		eval.HardwareAvailable = false
		eval.HardwareReason = trf("%s 4:4:4 full-chroma does not support GPU hardware decoding; using software decoding.", label)
	case normCodec == protocol.VideoCodecHEVC && chroma444 && (!hasHW || hwDevice == ""):
		eval.HardwareAvailable = false
		eval.HardwareReason = tr("This GPU does not support HEVC 4:4:4 hardware decoding.")
	case !hasHW || hwDevice == "":
		eval.HardwareAvailable = false
		eval.HardwareReason = trf("This GPU does not support %s hardware decoding; using software decoding.", label)
	default:
		eval.HardwareAvailable = true
	}

	if pref == desktopDecoderModeSoftware {
		if eval.SoftwareAvailable {
			eval.EffectiveMode = desktopDecoderModeSoftware
			eval.AllowStart = true
			if !eval.HardwareAvailable {
				eval.Hint = eval.HardwareReason
			}
			return eval
		}
		eval.EffectiveMode = desktopDecoderModeHardware
		eval.HardwareDevice = hwDevice
		eval.AllowStart = eval.HardwareAvailable
		eval.Hint = eval.SoftwareReason
		if !eval.HardwareAvailable && eval.HardwareReason != "" {
			eval.Hint = eval.HardwareReason
		}
		return eval
	}

	// Default / preferred Hardware mode: use GPU hardware whenever supported for
	// this codec/stream, and transparently run software decode (while keeping the
	// user's Hardware preference intact and graying out Hardware with a reason)
	// when the current stream has no GPU hardware decoder on this machine.
	if eval.HardwareAvailable {
		eval.EffectiveMode = desktopDecoderModeHardware
		eval.HardwareDevice = hwDevice
		eval.AllowStart = true
		// No hint here: the selected mode is available and running. The
		// native-only software reason stays on the disabled option's tooltip,
		// so the popover does not print a wall of grey text (L-028/L-095).
		return eval
	}
	if eval.SoftwareAvailable {
		eval.EffectiveMode = desktopDecoderModeSoftware
		eval.HardwareDevice = ""
		eval.AllowStart = true
		eval.Hint = eval.HardwareReason
		return eval
	}
	eval.EffectiveMode = desktopDecoderModeHardware
	eval.AllowStart = false
	eval.Hint = eval.HardwareReason
	return eval
}

func (cs *controllerSession) decoderModeSnapshot() string {
	if cs == nil {
		return desktopDecoderModeHardware
	}
	cs.mu.Lock()
	mode := normalizeDesktopDecoderMode(cs.decoderMode)
	cs.mu.Unlock()
	return mode
}

func (cs *controllerSession) evaluateActiveDecoderState() desktopDecoderEval {
	if cs == nil {
		return desktopDecoderEval{
			EffectiveMode:     desktopDecoderModeHardware,
			HardwareAvailable: true,
			SoftwareAvailable: true,
			AllowStart:        true,
		}
	}
	codec := cs.effectiveSelectedOrActiveCodec()
	cs.mu.Lock()
	mode := normalizeDesktopDecoderMode(cs.decoderMode)
	blocked := cs.hardwareDecodeBlocked[codec] || cs.isNativeDecodeBlocked(codec)
	cs.mu.Unlock()
	chroma444 := cs.videoChroma444Active.Load()
	if !cs.firstFrameReady.Load() && cs.effectiveSharpText444() {
		chroma444 = true
	}
	var hwDev string
	var hasHW bool
	if codec == protocol.VideoCodecHEVC && chroma444 {
		hwDev, hasHW = desktopHEVC444DecodeDevice()
	} else {
		hwDev, hasHW = desktopHardwareDecodeDevice(codec)
	}
	return evaluateDesktopDecoderForCodec(mode, codec, chroma444, blocked, hwDev, hasHW)
}

func (cs *controllerSession) effectiveDecoderModeForActiveStream() string {
	return cs.evaluateActiveDecoderState().EffectiveMode
}

func (cs *controllerSession) decoderUIState() (options []sessionChoiceOption, selectedIdx int, hint string) {
	eval := cs.evaluateActiveDecoderState()
	hwTip := eval.HardwareReason
	if hwTip == "" {
		hwTip = tr("Decode video on the local GPU for lowest latency and CPU usage.")
	}
	swTip := eval.SoftwareReason
	if swTip == "" {
		swTip = tr("Decode video on the CPU via FFmpeg.")
	}
	options = []sessionChoiceOption{
		{
			Label:    desktopDecoderModeLabel(desktopDecoderModeHardware),
			Disabled: !eval.HardwareAvailable,
			Tooltip:  hwTip,
		},
		{
			Label:    desktopDecoderModeLabel(desktopDecoderModeSoftware),
			Disabled: !eval.SoftwareAvailable,
			Tooltip:  swTip,
		},
	}
	if eval.EffectiveMode == desktopDecoderModeSoftware {
		selectedIdx = 1
	} else {
		selectedIdx = 0
	}
	return options, selectedIdx, eval.Hint
}

func (cs *controllerSession) decoderModeChoicesForActiveCodec() []string {
	return desktopDecoderModeChoices(true)
}

func (cs *controllerSession) decoderModeDiagnostic() string {
	if cs == nil {
		return tr("Software (FFmpeg)")
	}
	cs.mu.Lock()
	hardware := strings.TrimSpace(cs.videoDecoderHardware)
	running := cs.videoDecoderStarted
	cs.mu.Unlock()
	if nativeBackend := strings.TrimSpace(cs.nativeMediaBackendSnapshot()); nativeBackend != "" {
		return strings.ToUpper(nativeBackend) + " " + tr("hardware")
	}
	if running && hardware != "" {
		return strings.ToUpper(hardware) + " " + tr("hardware")
	}
	eval := cs.evaluateActiveDecoderState()
	if !running && !eval.AllowStart {
		return tr("Hardware unavailable")
	}
	return tr("Software (FFmpeg)")
}

// markCodecHardwareDecodeBlocked records a runtime hardware decoder failure for
// the active codec and restarts onto software decoding without overwriting the
// user's saved Hardware preference for other codecs.
func (cs *controllerSession) switchHardwareModeToAuto(reason string, keepHardwareBlocked bool) bool {
	if cs == nil {
		return false
	}
	cs.mu.Lock()
	if cs.closed.Load() {
		cs.mu.Unlock()
		return false
	}
	if keepHardwareBlocked {
		codec := cs.activeVideoCodec
		if codec != "" && codec != protocol.VideoCodecAuto {
			if cs.hardwareDecodeBlocked == nil {
				cs.hardwareDecodeBlocked = make(map[protocol.VideoCodec]bool)
			}
			cs.hardwareDecodeBlocked[codec] = true
		}
	}
	cs.mu.Unlock()

	cs.updateSessionUI(func() {
		if cs.app != nil && cs.app.hasSession(cs) && strings.TrimSpace(reason) != "" {
			cs.status = reason
		}
	})
	time.AfterFunc(80*time.Millisecond, cs.maybeStartVideoDecoder)
	return true
}

func (cs *controllerSession) applyDecoderModeChoice(idx int) {
	if cs == nil {
		return
	}
	opts, _, _ := cs.decoderUIState()
	if idx < 0 || idx >= len(opts) || opts[idx].Disabled {
		return
	}
	choices := cs.decoderModeChoicesForActiveCodec()
	if idx >= len(choices) {
		return
	}
	chosen := choices[idx]
	cs.mu.Lock()
	prev := normalizeDesktopDecoderMode(cs.decoderMode)
	cs.decoderMode = chosen
	if chosen == desktopDecoderModeHardware {
		cs.hardwareDecodeBlocked = make(map[protocol.VideoCodec]bool)
	}
	cs.mu.Unlock()
	if prev == chosen && cs.effectiveDecoderModeForActiveStream() == chosen {
		return
	}

	if cs.app != nil {
		cs.app.localPrefs.DecoderMode = chosen
		_ = saveLocalPrefs(cs.app.localPrefs)
	}
	cs.setVideoStatus(tr("Decoder: ") + desktopDecoderModeLabel(chosen))
	cs.stopVideoDecoder()
	time.AfterFunc(80*time.Millisecond, cs.maybeStartVideoDecoder)
}

func (cs *controllerSession) renderSessionDecoderSection(c *ui.Context, p palette) {
	if cs == nil {
		return
	}
	options, selectedIdx, hint := cs.decoderUIState()
	sessionSettingInlineRow(c, p, "Decoder", func() {
		sessionChoiceBarOptions(
			c, p, options, selectedIdx,
			hint,
			cs.applyDecoderModeChoice,
		)
	})
	if hint != "" {
		ui.Text(c, hint).FontSize(10).LineHeight(1.3).TextColor(p.TextMuted)
	}
}
