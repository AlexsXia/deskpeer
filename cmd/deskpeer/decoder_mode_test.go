package main

import (
	"strings"
	"testing"

	"syngnat.top/deskpeer/internal/protocol"
)

func TestDesktopDecoderModeChoicesOnlyExposeHardwareWhenAvailable(t *testing.T) {
	withoutHardware := strings.Join(desktopDecoderModeChoices(false), ",")
	if withoutHardware != "auto,software" {
		t.Fatalf("choices without hardware = %q, want auto,software", withoutHardware)
	}
	withHardware := strings.Join(desktopDecoderModeChoices(true), ",")
	if withHardware != "auto,hardware,software" {
		t.Fatalf("choices with hardware = %q, want auto,hardware,software", withHardware)
	}
	if got := desktopDecoderModeChoiceIndex(desktopDecoderModeHardware, desktopDecoderModeChoices(false)); got != 0 {
		t.Fatalf("unavailable hardware selection index = %d, want 0", got)
	}
}

func TestResolveDesktopDecoderBackendNeverSilentlyFallsBackFromHardware(t *testing.T) {
	device, start := resolveDesktopDecoderBackend(desktopDecoderModeHardware, false, "d3d11va", true)
	if !start || device != "d3d11va" {
		t.Fatalf("hardware backend = %q start=%v, want d3d11va start=true", device, start)
	}
	if device, start = resolveDesktopDecoderBackend(desktopDecoderModeHardware, false, "", false); start || device != "" {
		t.Fatalf("hardware without decoder fell back: device=%q start=%v", device, start)
	}
	if device, start = resolveDesktopDecoderBackend(desktopDecoderModeHardware, true, "d3d11va", true); start || device != "" {
		t.Fatalf("blocked hardware fell back: device=%q start=%v", device, start)
	}
	if device, start = resolveDesktopDecoderBackend(desktopDecoderModeAuto, true, "", false); !start || device != "" {
		t.Fatalf("auto software fallback = %q start=%v, want empty start=true", device, start)
	}
	if device, start = resolveDesktopDecoderBackend(desktopDecoderModeSoftware, false, "d3d11va", true); !start || device != "" {
		t.Fatalf("software backend = %q start=%v, want empty start=true", device, start)
	}
}
func TestSwitchHardwareModeToAutoUpdatesStateAndBlock(t *testing.T) {
	cs := &controllerSession{
		activeVideoCodec:      protocol.VideoCodecVP8,
		decoderMode:           desktopDecoderModeHardware,
		hardwareDecodeBlocked: make(map[protocol.VideoCodec]bool),
	}
	if !cs.switchHardwareModeToAuto("test fallback", true) {
		t.Fatal("expected hardware mode to switch to auto")
	}
	cs.mu.Lock()
	mode := cs.decoderMode
	blocked := cs.hardwareDecodeBlocked[protocol.VideoCodecVP8]
	cs.mu.Unlock()
	cs.closed.Store(true)
	if mode != desktopDecoderModeAuto || !blocked {
		t.Fatalf("fallback state mode=%q blocked=%v, want auto and blocked", mode, blocked)
	}

	cs = &controllerSession{
		activeVideoCodec:      protocol.VideoCodecVP8,
		decoderMode:           desktopDecoderModeHardware,
		hardwareDecodeBlocked: map[protocol.VideoCodec]bool{protocol.VideoCodecVP8: true},
	}
	if !cs.switchHardwareModeToAuto("test unavailable", false) {
		t.Fatal("expected unavailable hardware mode to switch to auto")
	}
	cs.mu.Lock()
	mode = cs.decoderMode
	blocked = cs.hardwareDecodeBlocked[protocol.VideoCodecVP8]
	cs.mu.Unlock()
	cs.closed.Store(true)
	if mode != desktopDecoderModeAuto || blocked {
		t.Fatalf("unavailable state mode=%q blocked=%v, want auto and unblocked", mode, blocked)
	}
}
