package main

import (
	"testing"

	"syngnat.top/deskpeer/internal/protocol"
)

func TestMonitorDefaultsFollowNativeResolutionAndRefreshRate(t *testing.T) {
	cs := &controllerSession{
		monitors:        []protocol.MonitorInfo{{ID: 0, Width: 2560, Height: 1440, RefreshRate: 240, Primary: true}},
		selectedMonitor: 0,
	}
	cs.applyMonitorDefaults(cs.monitors[0])
	settings, ok := cs.currentVideoSettings()
	if !ok {
		t.Fatal("no video settings")
	}
	if settings.FPS != 240 || settings.Width != 2560 || settings.Height != 1440 {
		t.Fatalf("default settings = %#v", settings)
	}
	if len(cs.resolutionPresets) != 3 || cs.videoResolutionIndex != 0 {
		t.Fatalf("presets = %#v index=%d", cs.resolutionPresets, cs.videoResolutionIndex)
	}
}

func TestMonitorDefaultsClampUnsupportedRefreshRate(t *testing.T) {
	monitor := protocol.MonitorInfo{ID: 0, Width: 1920, Height: 1080, RefreshRate: 165}
	cs := &controllerSession{}
	cs.applyMonitorDefaults(monitor)
	settings, ok := cs.currentVideoSettings()
	if !ok || settings.FPS != 120 {
		t.Fatalf("settings = %#v ok=%t", settings, ok)
	}
}
