package main

import (
	"image"
	"testing"

	"syngnat.top/deskpeer/internal/protocol"
)

func TestScaleFrameToFit(t *testing.T) {
	cases := []struct {
		width, height int
		wantW, wantH  int
	}{
		{2560, 1440, 1280, 720},
		{1920, 1080, 1280, 720},
		{1024, 768, 960, 720},
		{3000, 1000, 1280, 426},
		{800, 600, 800, 600},
	}
	for _, tc := range cases {
		src := image.NewRGBA(image.Rect(0, 0, tc.width, tc.height))
		got := scaleFrameToFit(src, 1280, 720).Bounds()
		if got.Dx() != tc.wantW || got.Dy() != tc.wantH {
			t.Errorf("%dx%d scaled to %dx%d, want %dx%d", tc.width, tc.height, got.Dx(), got.Dy(), tc.wantW, tc.wantH)
		}
	}
}

func TestVideoFrameSizeCapsRelayTo720p(t *testing.T) {
	width, height := videoFrameSize(protocol.VideoSettings{Width: 2560, Height: 1440}, true)
	if width != 1280 || height != 720 {
		t.Fatalf("relay native size = %dx%d, want 1280x720", width, height)
	}

	width, height = videoFrameSize(protocol.VideoSettings{Width: 1920, Height: 1080}, false)
	if width != 1920 || height != 1080 {
		t.Fatalf("p2p size = %dx%d, want 1920x1080", width, height)
	}

	width, height = videoFrameSize(protocol.VideoSettings{Width: 1024, Height: 600}, true)
	if width != 1024 || height != 600 {
		t.Fatalf("small relay size = %dx%d, want 1024x600", width, height)
	}
}
