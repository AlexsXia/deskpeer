package protocol

import "testing"

func TestDefaultFPSFollowsRefreshRate(t *testing.T) {
	cases := map[int]int{
		0:   60,
		30:  30,
		59:  30,
		60:  60,
		75:  60,
		120: 120,
		144: 120,
		165: 120,
		240: 240,
		360: 240,
	}
	for refresh, want := range cases {
		if got := DefaultFPS(refresh); got != want {
			t.Errorf("DefaultFPS(%d) = %d, want %d", refresh, got, want)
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
	if got.FPS != 240 || got.Width != 2560 || got.Height != 1440 {
		t.Fatalf("clamped = %#v", got)
	}

	got = NormalizeVideoSettings(nil, 2560, 1440, 120)
	if got.FPS != 120 || got.Width != 2560 || got.Height != 1440 {
		t.Fatalf("default = %#v", got)
	}
}
