package main

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/protocol"
)

func desktopDecoderModeLabel(mode string) string {
	switch normalizeDesktopDecoderMode(mode) {
	case desktopDecoderModeHardware:
		return tr("Hardware")
	case desktopDecoderModeSoftware:
		return tr("Software")
	default:
		return tr("Auto")
	}
}

func (cs *controllerSession) decoderModeSnapshot() string {
	if cs == nil {
		return desktopDecoderModeAuto
	}
	cs.mu.Lock()
	mode := normalizeDesktopDecoderMode(cs.decoderMode)
	cs.mu.Unlock()
	return mode
}

func (cs *controllerSession) decoderHardwareForActiveCodec() (string, bool) {
	if cs == nil {
		return "", false
	}
	cs.mu.Lock()
	codec := cs.activeVideoCodec
	cs.mu.Unlock()
	return desktopHardwareDecodeDevice(codec)
}

func (cs *controllerSession) decoderModeChoicesForActiveCodec() []string {
	_, hasHardware := cs.decoderHardwareForActiveCodec()
	return desktopDecoderModeChoices(hasHardware)
}

func (cs *controllerSession) decoderModeDiagnostic() string {
	if cs == nil {
		return tr("Software (FFmpeg)")
	}
	cs.mu.Lock()
	hardware := strings.TrimSpace(cs.videoDecoderHardware)
	running := cs.videoDecoderStarted
	mode := normalizeDesktopDecoderMode(cs.decoderMode)
	codec := cs.activeVideoCodec
	blocked := cs.hardwareDecodeBlocked[codec]
	cs.mu.Unlock()
	if running && hardware != "" {
		return strings.ToUpper(hardware) + " " + tr("hardware")
	}
	if mode == desktopDecoderModeHardware && !running {
		if blocked {
			return tr("Hardware unavailable")
		}
		if _, ok := desktopHardwareDecodeDevice(codec); !ok {
			return tr("Hardware unavailable")
		}
	}
	return tr("Software (FFmpeg)")
}

func (cs *controllerSession) switchHardwareModeToAuto(reason string, keepHardwareBlocked bool) bool {
	if cs == nil {
		return false
	}
	cs.mu.Lock()
	if cs.closed.Load() || normalizeDesktopDecoderMode(cs.decoderMode) != desktopDecoderModeHardware {
		cs.mu.Unlock()
		return false
	}
	if keepHardwareBlocked {
		codec := cs.activeVideoCodec
		if codec != protocol.VideoCodecAuto {
			if cs.hardwareDecodeBlocked == nil {
				cs.hardwareDecodeBlocked = make(map[protocol.VideoCodec]bool)
			}
			cs.hardwareDecodeBlocked[codec] = true
		}
	} else {
		cs.hardwareDecodeBlocked = make(map[protocol.VideoCodec]bool)
	}
	cs.decoderMode = desktopDecoderModeAuto
	cs.mu.Unlock()

	cs.updateSessionUI(func() {
		if cs.app != nil {
			cs.app.localPrefs.DecoderMode = desktopDecoderModeAuto
			_ = saveLocalPrefs(cs.app.localPrefs)
		}
		if cs.app != nil && cs.app.session == cs {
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
	choices := cs.decoderModeChoicesForActiveCodec()
	if idx < 0 || idx >= len(choices) {
		return
	}
	chosen := choices[idx]
	cs.mu.Lock()
	if normalizeDesktopDecoderMode(cs.decoderMode) == chosen {
		cs.mu.Unlock()
		return
	}
	cs.decoderMode = chosen
	cs.hardwareDecodeBlocked = make(map[protocol.VideoCodec]bool)
	cs.mu.Unlock()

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
	choices := cs.decoderModeChoicesForActiveCodec()
	if len(choices) == 0 {
		return
	}
	ui.Column(c).WidthPercent(100).Gap(4).Children(func() {
		tText(c, "Decoder").FontSize(11).FontWeight(600).TextColor(p.TextMuted)
		labels := make([]string, len(choices))
		for index, choice := range choices {
			labels[index] = desktopDecoderModeLabel(choice)
		}
		selectedIdx := desktopDecoderModeChoiceIndex(cs.decoderModeSnapshot(), choices)
		seg := ui.Segmented(c, &selectedIdx, labels...).
			Label(tr("Decoder")).
			Tooltip(tr("Hardware appears only when FFmpeg reports a real hardware decoder for the active codec. Unsupported streams switch the session back to Auto."))
		if seg.Changed() {
			cs.applyDecoderModeChoice(selectedIdx)
		}
	})
}
