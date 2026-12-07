package protocol

import (
	"encoding/json"
	"strings"
	"testing"
)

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

	got = NormalizeVideoSettings(&VideoSettings{FPS: 90, Width: 1920, Height: 1080, Codec: VideoCodecAV1}, 2560, 1440, 240)
	if got.FPS != 90 || got.Codec != VideoCodecAV1 {
		t.Fatalf("90fps normalized = %#v", got)
	}

	got = NormalizeVideoSettings(&VideoSettings{FPS: 120, Width: 2560, Height: 1440, Codec: VideoCodecVP9}, 2560, 1440, 240)
	if got.FPS != 120 || got.Codec != VideoCodecVP9 {
		t.Fatalf("120fps normalized = %#v", got)
	}

	got = NormalizeVideoSettings(&VideoSettings{FPS: 144, Width: 9999, Height: 9999}, 2560, 1440, 240)
	if got.FPS != 60 || got.Width != 2560 || got.Height != 1440 {
		t.Fatalf("clamped = %#v", got)
	}
	if got.Codec != VideoCodecAuto {
		t.Fatalf("default codec = %q, want auto", got.Codec)
	}

	got = NormalizeVideoSettings(nil, 2560, 1440, 120)
	if got.FPS != 60 || got.Width != 2560 || got.Height != 1440 || got.HideRemoteCursor {
		t.Fatalf("default = %#v", got)
	}

	got = NormalizeVideoSettings(&VideoSettings{FPS: 60, Width: 1920, Height: 1080, HideRemoteCursor: true}, 2560, 1440, 120)
	if !got.HideRemoteCursor {
		t.Fatalf("expected HideRemoteCursor=true to be preserved, got %#v", got)
	}

	got444 := NormalizeVideoSettings(&VideoSettings{FPS: 60, Width: 1920, Height: 1080, Codec: VideoCodecVP9, ChromaSubsampling: " 444 "}, 2560, 1440, 120)
	if got444.ChromaSubsampling != ChromaSubsampling444 {
		t.Fatalf("ChromaSubsampling = %q, want %q", got444.ChromaSubsampling, ChromaSubsampling444)
	}
	raw444, err := json.Marshal(got444)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw444), `"chroma_subsampling":"444"`) {
		t.Fatalf("444 json missing chroma_subsampling: %s", raw444)
	}
	got420 := NormalizeVideoSettings(&VideoSettings{FPS: 60, Width: 1920, Height: 1080, ChromaSubsampling: "420"}, 2560, 1440, 120)
	if got420.ChromaSubsampling != "" {
		t.Fatalf("420 ChromaSubsampling = %q, want omitted empty string", got420.ChromaSubsampling)
	}
	raw420, err := json.Marshal(got420)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw420), "chroma_subsampling") {
		t.Fatalf("default 420 json should omit chroma_subsampling: %s", raw420)
	}
}

func TestNegotiateVideoCodecsUsesAV1ThenVP9ThenVP8(t *testing.T) {
	controller := []VideoCodec{VideoCodecAV1, VideoCodecVP9, VideoCodecVP8}
	agent := []VideoCodec{VideoCodecVP9, VideoCodecVP8}

	if got := NegotiateVideoCodecs(VideoCodecAuto, controller, agent); len(got) != 2 || got[0] != VideoCodecVP9 || got[1] != VideoCodecVP8 {
		t.Fatalf("auto negotiation without av1 = %v", got)
	}
	if got := NegotiateVideoCodecs(VideoCodecVP8, controller, agent); len(got) != 1 || got[0] != VideoCodecVP8 {
		t.Fatalf("VP8 negotiation = %v", got)
	}
	if got := NegotiateVideoCodecs(VideoCodecAV1, controller, agent); len(got) != 2 || got[0] != VideoCodecVP9 || got[1] != VideoCodecVP8 {
		t.Fatalf("AV1 without agent support = %v", got)
	}

	agent = append(agent, VideoCodecAV1)
	if got := NegotiateVideoCodecs(VideoCodecAuto, controller, agent); len(got) != 3 || got[0] != VideoCodecAV1 || got[1] != VideoCodecVP9 || got[2] != VideoCodecVP8 {
		t.Fatalf("auto negotiation = %v", got)
	}
	if got := NegotiateVideoCodecs(VideoCodecAV1, controller, agent); len(got) != 3 || got[0] != VideoCodecAV1 || got[1] != VideoCodecVP9 || got[2] != VideoCodecVP8 {
		t.Fatalf("AV1 negotiation = %v", got)
	}
}

func TestVideoFallbackFollowsAV1ToVP9ToVP8(t *testing.T) {
	available := []VideoCodec{VideoCodecAV1, VideoCodecVP9, VideoCodecVP8}
	if got := NextVideoFallback(VideoCodecAV1, available); got != VideoCodecVP9 {
		t.Fatalf("AV1 fallback = %q, want vp9", got)
	}
	if got := NextVideoFallback(VideoCodecAV1, []VideoCodec{VideoCodecAV1, VideoCodecVP8}); got != VideoCodecVP8 {
		t.Fatalf("AV1 fallback without vp9 = %q, want vp8", got)
	}
	if got := NextVideoFallback(VideoCodecVP9, available); got != VideoCodecVP8 {
		t.Fatalf("VP9 fallback = %q, want vp8", got)
	}
	if got := NextVideoFallback(VideoCodecVP8, available); got != VideoCodecAuto {
		t.Fatalf("VP8 fallback = %q, want no fallback", got)
	}
}

func TestAutoVideoCodecPrefersAV1ThenVP9ThenVP8(t *testing.T) {
	if got := AutoVideoCodec([]VideoCodec{VideoCodecVP9, VideoCodecVP8, VideoCodecAV1}); got != VideoCodecAV1 {
		t.Fatalf("auto codec = %q, want av1", got)
	}
	if got := AutoVideoCodec([]VideoCodec{VideoCodecVP9, VideoCodecVP8}); got != VideoCodecVP9 {
		t.Fatalf("auto codec without av1 = %q, want vp9", got)
	}
	if got := AutoVideoCodec([]VideoCodec{VideoCodecVP8}); got != VideoCodecVP8 {
		t.Fatalf("auto codec with vp8 only = %q, want vp8", got)
	}
	if got := AutoVideoCodec(nil); got != VideoCodecAuto {
		t.Fatalf("auto codec without video = %q, want auto", got)
	}
}

func TestVideoCodecNegotiationOrderUsesAV1VP9VP8(t *testing.T) {
	controller := []VideoCodec{VideoCodecVP9, VideoCodecVP8, VideoCodecAV1}
	agent := []VideoCodec{VideoCodecVP9, VideoCodecVP8, VideoCodecAV1}
	advertised := VideoCodecNegotiationOrder(controller, agent)
	if len(advertised) != 3 || advertised[0] != VideoCodecAV1 || advertised[1] != VideoCodecVP9 || advertised[2] != VideoCodecVP8 {
		t.Fatalf("negotiation order = %v", advertised)
	}
	if got := VideoCodecNegotiationOrder(controller, []VideoCodec{VideoCodecVP9, VideoCodecVP8}); len(got) != 2 || got[0] != VideoCodecVP9 || got[1] != VideoCodecVP8 {
		t.Fatalf("negotiation order without av1 = %v", got)
	}
	if got := VideoCodecNegotiationOrder([]VideoCodec{VideoCodecAV1}, []VideoCodec{VideoCodecAV1}); len(got) != 1 || got[0] != VideoCodecAV1 {
		t.Fatalf("AV1-only negotiation = %v, want [av1]", got)
	}
}

func TestNormalizeEncoderSpeedAndJSONOmitEmpty(t *testing.T) {
	if got := NormalizeEncoderSpeed(""); got != "" {
		t.Fatalf("empty = %q, want empty", got)
	}
	if got := NormalizeEncoderSpeed("auto"); got != "" {
		t.Fatalf("auto = %q, want empty", got)
	}
	if got := NormalizeEncoderSpeed("bogus"); got != "" {
		t.Fatalf("bogus = %q, want empty", got)
	}
	for _, want := range []string{EncoderSpeedQuality, EncoderSpeedBalanced, EncoderSpeedFast} {
		if got := NormalizeEncoderSpeed(" " + want + " "); got != want {
			t.Fatalf("NormalizeEncoderSpeed(%q) = %q, want %q", want, got, want)
		}
	}
	norm := NormalizeVideoSettings(&VideoSettings{FPS: 60, Width: 1920, Height: 1080, EncoderSpeed: "quality"}, 1920, 1080, 60)
	if norm.EncoderSpeed != EncoderSpeedQuality {
		t.Fatalf("normalized EncoderSpeed = %q, want quality", norm.EncoderSpeed)
	}
	normAuto := NormalizeVideoSettings(&VideoSettings{FPS: 60, Width: 1920, Height: 1080, EncoderSpeed: "auto"}, 1920, 1080, 60)
	if normAuto.EncoderSpeed != "" {
		t.Fatalf("normalized auto EncoderSpeed = %q, want empty", normAuto.EncoderSpeed)
	}
}

func TestResolutionPresetsUsesShortSideForPortraitMonitors(t *testing.T) {
	// Landscape 1920x1080 remains unchanged.
	land1080 := ResolutionPresets(1920, 1080)
	if len(land1080) != 2 || land1080[0].Width != 1920 || land1080[0].Height != 1080 || land1080[1].Name != "720p" || land1080[1].Width != 1280 || land1080[1].Height != 720 {
		t.Fatalf("landscape 1080p presets = %#v", land1080)
	}

	// Portrait 1080x2400 scales by short side (1080): Native 1080x2400 + 720p (720x1600).
	port1080 := ResolutionPresets(1080, 2400)
	if len(port1080) != 2 {
		t.Fatalf("portrait 1080x2400 presets = %#v, want 2 entries", port1080)
	}
	if port1080[0].Width != 1080 || port1080[0].Height != 2400 {
		t.Fatalf("portrait native = %#v", port1080[0])
	}
	if port1080[1].Name != "720p" || port1080[1].Width != 720 || port1080[1].Height != 1600 {
		t.Fatalf("portrait 720p = %#v, want 720p (720x1600)", port1080[1])
	}

	// Portrait 1440x3200: Native + 1080p (1080x2400) + 720p (720x1600).
	port1440 := ResolutionPresets(1440, 3200)
	if len(port1440) != 3 {
		t.Fatalf("portrait 1440x3200 presets = %#v, want 3 entries", port1440)
	}
	if port1440[1].Name != "1080p" || port1440[1].Width != 1080 || port1440[1].Height != 2400 {
		t.Fatalf("portrait 1080p = %#v, want 1080x2400", port1440[1])
	}
	if port1440[2].Name != "720p" || port1440[2].Width != 720 || port1440[2].Height != 1600 {
		t.Fatalf("portrait 720p = %#v, want 720x1600", port1440[2])
	}
}

func TestNormalizeVideoSettingsPreservesAspectOnOrientationFlip(t *testing.T) {
	// Stale portrait native (1080x2400) arriving after phone rotates to landscape (2400x1080).
	got := NormalizeVideoSettings(&VideoSettings{FPS: 60, Width: 1080, Height: 2400}, 2400, 1080, 60)
	if got.Width != 2400 || got.Height != 1080 {
		t.Fatalf("portrait->landscape native = %dx%d, want 2400x1080", got.Width, got.Height)
	}

	// Stale portrait 720p tier (720x1600) arriving after phone rotates to landscape (2400x1080).
	got = NormalizeVideoSettings(&VideoSettings{FPS: 60, Width: 720, Height: 1600}, 2400, 1080, 60)
	if got.Width != 1600 || got.Height != 720 {
		t.Fatalf("portrait 720p->landscape = %dx%d, want 1600x720", got.Width, got.Height)
	}

	// Stale landscape 720p tier (1600x720) arriving after phone rotates back to portrait (1080x2400).
	got = NormalizeVideoSettings(&VideoSettings{FPS: 60, Width: 1600, Height: 720}, 1080, 2400, 60)
	if got.Width != 720 || got.Height != 1600 {
		t.Fatalf("landscape 720p->portrait = %dx%d, want 720x1600", got.Width, got.Height)
	}

	// Stale landscape native (2400x1080) arriving after phone rotates to portrait (1080x2400).
	got = NormalizeVideoSettings(&VideoSettings{FPS: 60, Width: 2400, Height: 1080}, 1080, 2400, 60)
	if got.Width != 1080 || got.Height != 2400 {
		t.Fatalf("landscape->portrait native = %dx%d, want 1080x2400", got.Width, got.Height)
	}
}
