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

	oddPresets := ResolutionPresets(1000, 1500)
	for _, preset := range oddPresets {
		if preset.Width%2 != 0 || preset.Height%2 != 0 {
			t.Fatalf("preset %#v has odd dimensions", preset)
		}
	}
}

func TestNormalizeVideoSettings(t *testing.T) {
	got := NormalizeVideoSettings(&VideoSettings{FPS: 60, Width: 1920, Height: 1080, Codec: VideoCodecVP9}, 2560, 1440, 240)
	if got.FPS != 60 || got.Width != 1920 || got.Height != 1080 {
		t.Fatalf("normalized = %#v", got)
	}
	if got.Codec != VideoCodecVP9 {
		t.Fatalf("codec = %q, want vp9", got.Codec)
	}

	got = NormalizeVideoSettings(&VideoSettings{FPS: 144, Width: 9999, Height: 9999}, 2560, 1440, 240)
	if got.FPS != 60 || got.Width != 2560 || got.Height != 1440 {
		t.Fatalf("clamped = %#v", got)
	}
	if got.Codec != VideoCodecAuto {
		t.Fatalf("default codec = %q, want auto", got.Codec)
	}

	got = NormalizeVideoSettings(nil, 2560, 1440, 120)
	if got.FPS != 60 || got.Width != 2560 || got.Height != 1440 {
		t.Fatalf("default = %#v", got)
	}
}

func TestNegotiateVideoCodecsUsesVP9ThenVP8(t *testing.T) {
	controller := []VideoCodec{VideoCodecAV1, VideoCodecVP9, VideoCodecVP8}
	agent := []VideoCodec{VideoCodecVP9, VideoCodecVP8}

	if got := NegotiateVideoCodecs(VideoCodecAuto, controller, agent); len(got) != 2 || got[0] != VideoCodecVP9 || got[1] != VideoCodecVP8 {
		t.Fatalf("auto negotiation = %v", got)
	}
	if got := NegotiateVideoCodecs(VideoCodecVP8, controller, agent); len(got) != 1 || got[0] != VideoCodecVP8 {
		t.Fatalf("VP8 negotiation = %v", got)
	}
	if got := NegotiateVideoCodecs(VideoCodecAV1, controller, agent); len(got) != 1 || got[0] != VideoCodecVP8 {
		t.Fatalf("AV1 without agent support = %v", got)
	}

	agent = append(agent, VideoCodecAV1)
	if got := NegotiateVideoCodecs(VideoCodecAV1, controller, agent); len(got) != 2 || got[0] != VideoCodecAV1 || got[1] != VideoCodecVP8 {
		t.Fatalf("AV1 negotiation = %v", got)
	}
}

func TestVideoFallbackNeverUsesAV1(t *testing.T) {
	available := []VideoCodec{VideoCodecVP9, VideoCodecVP8, VideoCodecAV1}
	if got := NextVideoFallback(VideoCodecVP9, available); got != VideoCodecVP8 {
		t.Fatalf("VP9 fallback = %q, want vp8", got)
	}
	if got := NextVideoFallback(VideoCodecAV1, available); got != VideoCodecVP8 {
		t.Fatalf("AV1 fallback = %q, want vp8", got)
	}
	if got := NextVideoFallback(VideoCodecVP8, available); got != VideoCodecAuto {
		t.Fatalf("VP8 fallback = %q, want no fallback", got)
	}
}

func TestAutoVideoCodecPrefersVP8(t *testing.T) {
	if got := AutoVideoCodec([]VideoCodec{VideoCodecVP9, VideoCodecVP8, VideoCodecAV1}); got != VideoCodecVP8 {
		t.Fatalf("auto codec = %q, want vp8", got)
	}
	if got := AutoVideoCodec([]VideoCodec{VideoCodecVP9}); got != VideoCodecVP9 {
		t.Fatalf("auto codec without vp8 = %q, want vp9", got)
	}
	if got := AutoVideoCodec(nil); got != VideoCodecAuto {
		t.Fatalf("auto codec without video = %q, want auto", got)
	}
}

func TestVideoCodecNegotiationAdvertisesAV1WithoutAutoFallback(t *testing.T) {
	controller := []VideoCodec{VideoCodecVP9, VideoCodecVP8, VideoCodecAV1}
	agent := []VideoCodec{VideoCodecVP9, VideoCodecVP8, VideoCodecAV1}
	advertised := VideoCodecNegotiationOrder(controller, agent)
	if len(advertised) != 3 || advertised[0] != VideoCodecVP9 || advertised[1] != VideoCodecVP8 || advertised[2] != VideoCodecAV1 {
		t.Fatalf("negotiation order = %v", advertised)
	}
	if got := NegotiateVideoCodecs(VideoCodecAuto, controller, agent); len(got) != 2 || got[0] != VideoCodecVP9 || got[1] != VideoCodecVP8 {
		t.Fatalf("auto active order = %v", got)
	}
}

func TestVideoCodecNegotiationDoesNotOfferAV1AsTheOnlyCodec(t *testing.T) {
	if got := VideoCodecNegotiationOrder([]VideoCodec{VideoCodecAV1}, []VideoCodec{VideoCodecAV1}); len(got) != 0 {
		t.Fatalf("AV1-only negotiation = %v, want no automatic RTP codec", got)
	}
}
