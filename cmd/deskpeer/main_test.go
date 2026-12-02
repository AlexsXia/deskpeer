package main

import (
	"testing"

	"syngnat.top/deskpeer/internal/client"
)

func TestVisibleDevicesForIncludesOnlineMobileControllers(t *testing.T) {
	devices := []client.Device{
		{ID: "win-1", Name: "Workstation", Platform: "windows", Role: "target", Online: false},
		{ID: "mac-local", Name: "LocalMac", Platform: "darwin", Role: "target", Online: true},
		{ID: "ctrl-self", Name: "ThisApp", Platform: "ios", Role: "controller", Online: true},
		{ID: "ctrl-desk", Name: "OtherDesktopCtrl", Platform: "windows", Role: "controller", Online: true},
		{ID: "ctrl-android-on", Name: "Pixel 9", Platform: "android", Role: "controller", Online: true},
		{ID: "ctrl-ios-on", Name: "iPhone 16", Platform: "ios", Role: "controller", Online: true},
		{ID: "ctrl-ios-off", Name: "Old iPhone", Platform: "ios", Role: "controller", Online: false},
	}

	got := visibleDevicesFor(devices, "ctrl-self", "mac-local")
	wantIDs := map[string]bool{
		"win-1":           true,
		"mac-local":       true, // localAgentID target stays visible here and is split by splitRemoteAndLocal
		"ctrl-android-on": true,
		"ctrl-ios-on":     true,
	}
	if len(got) != len(wantIDs) {
		t.Fatalf("visibleDevicesFor returned %d devices (%+v), want %d", len(got), got, len(wantIDs))
	}
	for _, d := range got {
		if !wantIDs[d.ID] {
			t.Fatalf("unexpected device included: %+v", d)
		}
		delete(wantIDs, d.ID)
	}
	if len(wantIDs) != 0 {
		t.Fatalf("missing expected devices: %+v", wantIDs)
	}
}

func TestIsRemoteControllableDevice(t *testing.T) {
	cases := []struct {
		name   string
		device client.Device
		want   bool
	}{
		{name: "windows target", device: client.Device{Platform: "windows", Role: "target"}, want: true},
		{name: "macos target", device: client.Device{Platform: "darwin", Role: "target"}, want: true},
		{name: "android controller", device: client.Device{Platform: "android", Role: "controller", Online: true}, want: false},
		{name: "ios controller", device: client.Device{Platform: "ios", Role: "controller", Online: true}, want: false},
		{name: "mobile platform even if target role", device: client.Device{Platform: "ios", Role: "target", Online: true}, want: false},
	}
	for _, tc := range cases {
		if got := isRemoteControllableDevice(tc.device); got != tc.want {
			t.Errorf("%s: isRemoteControllableDevice() = %v, want %v", tc.name, got, tc.want)
		}
	}
}
