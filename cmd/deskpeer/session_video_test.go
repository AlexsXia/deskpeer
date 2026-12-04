package main

import (
	"testing"

	"syngnat.top/deskpeer/internal/protocol"
)

func TestMonitorDefaultsUseNativeResolutionAndLowLatencyFPS(t *testing.T) {
	cs := &controllerSession{
		monitors:        []protocol.MonitorInfo{{ID: 0, Width: 2560, Height: 1440, RefreshRate: 240, Primary: true}},
		selectedMonitor: 0,
		videoFPSIndex:   -1,
	}
	cs.applyMonitorDefaults(cs.monitors[0])
	settings, ok := cs.currentVideoSettings()
	if !ok {
		t.Fatal("no video settings")
	}
	if settings.FPS != 60 || settings.Width != 2560 || settings.Height != 1440 {
		t.Fatalf("default settings = %#v", settings)
	}
	if len(cs.resolutionPresets) != 3 || cs.videoResolutionIndex != 0 {
		t.Fatalf("presets = %#v index=%d", cs.resolutionPresets, cs.videoResolutionIndex)
	}
}

func TestMonitorDefaultsIgnoreUnsupportedRefreshRate(t *testing.T) {
	monitor := protocol.MonitorInfo{ID: 0, Width: 1920, Height: 1080, RefreshRate: 165}
	cs := &controllerSession{videoFPSIndex: -1}
	cs.applyMonitorDefaults(monitor)
	settings, ok := cs.currentVideoSettings()
	if !ok || settings.FPS != 60 {
		t.Fatalf("settings = %#v ok=%t", settings, ok)
	}
}

func TestMonitorDefaultsPreservesUserSelectedFPS(t *testing.T) {
	for _, chosenFPS := range []int{30, 90, 120} {
		cs := &controllerSession{
			monitors: []protocol.MonitorInfo{
				{ID: 0, Width: 2560, Height: 1440, RefreshRate: 120, Primary: true},
				{ID: 1, Width: 1920, Height: 1080, RefreshRate: 60},
			},
			selectedMonitor: 0,
			videoFPSIndex:   -1,
		}
		cs.applyMonitorDefaults(cs.monitors[0])
		cs.videoFPSIndex = protocol.FPSIndex(chosenFPS)

		// Switching monitors or re-receiving ControlMonitors must preserve user-selected FPS.
		cs.applyMonitorDefaults(cs.monitors[1])
		settings, ok := cs.currentVideoSettings()
		if !ok {
			t.Fatalf("fps=%d: currentVideoSettings returned ok=false", chosenFPS)
		}
		if settings.FPS != chosenFPS {
			t.Fatalf("fps=%d: applyMonitorDefaults reset FPS to %d", chosenFPS, settings.FPS)
		}
		if settings.Width != 1920 || settings.Height != 1080 {
			t.Fatalf("fps=%d: resolution = %dx%d, want 1920x1080", chosenFPS, settings.Width, settings.Height)
		}
	}
}
