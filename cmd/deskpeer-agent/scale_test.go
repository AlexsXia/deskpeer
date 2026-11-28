package main

import (
	"image"
	"testing"
)

func TestScaleRelayFrameFitsWithin720p(t *testing.T) {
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
		got := scaleRelayFrame(src).Bounds()
		if got.Dx() != tc.wantW || got.Dy() != tc.wantH {
			t.Errorf("%dx%d scaled to %dx%d, want %dx%d", tc.width, tc.height, got.Dx(), got.Dy(), tc.wantW, tc.wantH)
		}
	}
}
