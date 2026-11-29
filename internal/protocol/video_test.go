package protocol

import "testing"

func TestDefaultFPSUsesLowLatencyDefault(t *testing.T) {
	for _, refresh := range []int{0, 30, 60, 120, 144, 240, 360} {
		if got := DefaultFPS(refresh); got != 60 {
			t.Errorf("DefaultFPS(%d) = %d, want 60", refresh, got)
		}
	}
}

func TestResolutionPresetsPreserveAspectRatio(t *testing.T) {
	presets := ResolutionPresets(2560, 1440)
	if len(presets) != 3 {
		t.Fatalf("presets = %#v", presets)
	}
	if presets[0].Width != 2560 || presets[0].Height != 1440 {
		t.Fatalf("native = %#v", presets[0])
	}
	if presets[1].Width != 1920 || presets[1].Height != 1080 {
		t.Fatalf("1080p = %#v", presets[1])
	}
	if presets[2].Width != 1280 || presets[2].Height != 720 {
		t.Fatalf("720p = %#v", presets[2])
	}

	presets = ResolutionPresets(3840, 2160)
	if len(presets) != 4 || presets[0].Height == presets[1].Height {
		t.Fatalf("4K presets = %#v", presets)
	}
}

func TestNormalizeVideoSettings(t *testing.T) {
	got := NormalizeVideoSettings(&VideoSettings{FPS: 60, Width: 1920, Height: 1080}, 2560, 1440, 240)
	if got.FPS != 60 || got.Width != 1920 || got.Height != 1080 {
		t.Fatalf("normalized = %#v", got)
	}

	got = NormalizeVideoSettings(&VideoSettings{FPS: 144, Width: 9999, Height: 9999}, 2560, 1440, 240)
	if got.FPS != 60 || got.Width != 2560 || got.Height != 1440 {
		t.Fatalf("clamped = %#v", got)
	}

	got = NormalizeVideoSettings(nil, 2560, 1440, 120)
	if got.FPS != 60 || got.Width != 2560 || got.Height != 1440 {
		t.Fatalf("default = %#v", got)
	}
}
