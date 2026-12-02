package main

import (
	"path/filepath"
	"testing"
)

func TestThemePresetResolution(t *testing.T) {
	presets := RegisteredThemePresets()
	if len(presets) == 0 {
		t.Fatal("expected at least one registered preset")
	}
	if presets[0].ID != PresetID12T {
		t.Fatalf("first preset ID = %q, want %q", presets[0].ID, PresetID12T)
	}
	for _, input := range []string{"", "12t", "12T", "unknown-future-preset"} {
		got := ResolveThemePreset(input)
		if got.ID != PresetID12T {
			t.Fatalf("ResolveThemePreset(%q).ID = %q, want %q", input, got.ID, PresetID12T)
		}
	}
	if got := ResolveThemePreset("classic"); got.ID != PresetIDClassic {
		t.Fatalf("ResolveThemePreset(classic).ID = %q, want %q", got.ID, PresetIDClassic)
	}
	if name := ResolveThemePreset(PresetID12T).DisplayName("zh-Hans"); name == "" {
		t.Fatal("expected non-empty zh-Hans display name")
	}
	if name := ResolveThemePreset(PresetID12T).DisplayName("en"); name == "" {
		t.Fatal("expected non-empty en display name")
	}
}

func TestLocalUIPrefsRoundTripAndRecentDial(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "ui-prefs.json")

	p := defaultLocalUIPrefs()
	p.ServerURL = "https://custom.example:8443"
	p.AccountPrefs.ThemePreset = "future-unknown"
	p.AccountPrefs.BitrateCapMbps = 99
	p.ReleaseChannel = "Canary"
	p.RecentDialCodes = recordRecentDial(p.RecentDialCodes, "123 456 789", "Lab Mac", "full")
	p.RecentDialCodes = recordRecentDial(p.RecentDialCodes, "987654321", "Studio PC", "view")
	p.RecentDialCodes = recordRecentDial(p.RecentDialCodes, "123456789", "Lab Mac Updated", "full")

	if err := saveLocalPrefsToPath(path, p); err != nil {
		t.Fatalf("saveLocalPrefsToPath: %v", err)
	}
	loaded := loadLocalPrefsFromPath(path)
	if loaded.ServerURL != "https://custom.example:8443" {
		t.Fatalf("ServerURL = %q", loaded.ServerURL)
	}
	if loaded.AccountPrefs.ThemePreset != PresetID12T {
		t.Fatalf("normalized ThemePreset = %q, want %q", loaded.AccountPrefs.ThemePreset, PresetID12T)
	}
	if loaded.AccountPrefs.BitrateCapMbps != 50 {
		t.Fatalf("clamped BitrateCapMbps = %d, want 50", loaded.AccountPrefs.BitrateCapMbps)
	}
	if loaded.ReleaseChannel != "canary" {
		t.Fatalf("ReleaseChannel = %q, want canary", loaded.ReleaseChannel)
	}
	if len(loaded.RecentDialCodes) != 2 {
		t.Fatalf("len(RecentDialCodes) = %d, want 2 (deduplicated)", len(loaded.RecentDialCodes))
	}
	if loaded.RecentDialCodes[0].Code != "123456789" || loaded.RecentDialCodes[0].TargetName != "Lab Mac Updated" {
		t.Fatalf("unexpected head entry: %+v", loaded.RecentDialCodes[0])
	}
}

func TestQRMatrixEncodingFinderPatterns(t *testing.T) {
	mat := encodeQRMatrix("deskpeer://qr-approve?id=test-qr-id-123456")
	if mat.Size != 29 {
		t.Fatalf("QR size = %d, want 29 for v3", mat.Size)
	}
	// Top-left finder corner (0,0) and center (3,3) must be dark, (1,1) must be light
	if !mat.At(0, 0) || !mat.At(3, 3) || mat.At(1, 1) {
		t.Fatalf("top-left finder pattern malformed: (0,0)=%v (3,3)=%v (1,1)=%v", mat.At(0, 0), mat.At(3, 3), mat.At(1, 1))
	}
	// Dark module always set at (size-8, 8)
	if !mat.At(mat.Size-8, 8) {
		t.Fatal("dark module missing")
	}
}
