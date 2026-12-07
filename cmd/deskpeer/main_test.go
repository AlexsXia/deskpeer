package main

import (
	"testing"

	"syngnat.top/deskpeer/internal/client"
)

func TestValidateRegistrationPasswordAndReadableError(t *testing.T) {
	setupSettingsTestLocale(t, "en")

	for _, valid := range []string{"123456", "abcdef", "!@#$%^", "密码测试12"} {
		if got := validateRegistrationPassword(valid); got != "" {
			t.Fatalf("validateRegistrationPassword(%q) = %q, want empty", valid, got)
		}
	}
	if got := validateRegistrationPassword("12345"); got != "Password must be at least 6 characters." {
		t.Fatalf("5-char error = %q", got)
	}
	for _, withSpace := range []string{"abc 123", " 123456", "123456 ", "abc\t123"} {
		if got := validateRegistrationPassword(withSpace); got != "Password cannot contain spaces." {
			t.Fatalf("validateRegistrationPassword(%q) = %q", withSpace, got)
		}
	}

	if got := readableError(&client.HTTPError{Code: "weak_password", Message: "password cannot contain spaces"}); got != "Password cannot contain spaces." {
		t.Fatalf("readableError(space) = %q", got)
	}
	if got := readableError(&client.HTTPError{Code: "weak_password", Message: "password must be at least 6 characters"}); got != "Password must be at least 6 characters, with no spaces." {
		t.Fatalf("readableError(short) = %q", got)
	}

	setupSettingsTestLocale(t, "zh-Hans")
	if got := validateRegistrationPassword("abc 123"); got != "密码不能包含空格。" {
		t.Fatalf("zh space error = %q", got)
	}
	if got := validateRegistrationPassword("12345"); got != "密码至少需要 6 个字符。" {
		t.Fatalf("zh short error = %q", got)
	}
}

func TestVisibleDevicesForIncludesOnlineAndOfflineMobileControllers(t *testing.T) {
	devices := []client.Device{
		{ID: "win-1", Name: "Workstation", Platform: "windows", Role: "target", Online: false},
		{ID: "mac-local", Name: "LocalMac", Platform: "darwin", Role: "target", Online: true},
		{ID: "ctrl-self", Name: "ThisApp", Platform: "ios", Role: "controller", Online: true},
		{ID: "ctrl-desk", Name: "OtherDesktopCtrl", Platform: "windows", Role: "controller", Online: true},
		{ID: "ctrl-android-dup1", Name: "OPPO PME110 (controller)", Platform: "android", Role: "controller", Online: false, LastSeenAt: "2026-11-30T17:11:00Z"},
		{ID: "ctrl-android-dup2", Name: "OPPO PME110 (controller)", Platform: "android", Role: "controller", Online: false, LastSeenAt: "2026-12-07T15:18:00Z"},
		{ID: "ctrl-android-on", Name: "Pixel 9", Platform: "android", Role: "controller", Online: true},
		{ID: "ctrl-ios-on", Name: "iPhone 16", Platform: "ios", Role: "controller", Online: true},
		{ID: "ctrl-ios-off", Name: "Old iPhone", Platform: "ios", Role: "controller", Online: false},
	}

	got := visibleDevicesFor(devices, "ctrl-self", "mac-local")
	wantIDs := map[string]bool{
		"win-1":             true,
		"mac-local":         true, // localAgentID target stays visible here and is split by splitRemoteAndLocal
		"ctrl-android-dup2": true,
		"ctrl-android-on":   true,
		"ctrl-ios-on":       true,
		"ctrl-ios-off":      true,
	}
	if len(got) != len(wantIDs) {
		t.Fatalf("visibleDevicesFor returned %d devices (%+v), want %d", len(got), got, len(wantIDs))
	}
	for _, d := range got {
		if !wantIDs[d.ID] {
			t.Fatalf("unexpected device included: %+v", d)
		}
		if d.ID == "ctrl-android-dup2" && d.Name != "OPPO PME110" {
			t.Fatalf("expected stripped mobile controller name OPPO PME110, got %q", d.Name)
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
		{name: "android target", device: client.Device{Platform: "android", Role: "target", Online: true}, want: true},
		{name: "android host default role", device: client.Device{Platform: "android", Online: true}, want: true},
		{name: "android controller", device: client.Device{Platform: "android", Role: "controller", Online: true}, want: false},
		{name: "ios controller", device: client.Device{Platform: "ios", Role: "controller", Online: true}, want: false},
		{name: "ios target blocked", device: client.Device{Platform: "ios", Role: "target", Online: true}, want: false},
	}
	for _, tc := range cases {
		if got := isRemoteControllableDevice(tc.device); got != tc.want {
			t.Errorf("%s: isRemoteControllableDevice() = %v, want %v", tc.name, got, tc.want)
		}
	}
}
