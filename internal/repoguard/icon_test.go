package repoguard

import (
	"image/color"
	"image/png"
	"os"
	"testing"
)

func TestDesktopAppIconFullBleed(t *testing.T) {
	path := repoPath("resources", "icon.png")
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()

	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}

	b := img.Bounds()
	if b.Dx() != 1024 || b.Dy() != 1024 {
		t.Fatalf("icon dimensions = %dx%d, want 1024x1024", b.Dx(), b.Dy())
	}

	edges := [][2]int{
		{b.Min.X, b.Min.Y + 512},
		{b.Max.X - 1, b.Min.Y + 512},
		{b.Min.X + 512, b.Min.Y},
		{b.Min.X + 512, b.Max.Y - 1},
	}
	for _, pt := range edges {
		a := color.NRGBAModel.Convert(img.At(pt[0], pt[1])).(color.NRGBA).A
		if a < 240 {
			t.Errorf("edge midpoint (%d,%d) alpha = %d, want >= 240 for full-bleed taskbar sizing", pt[0], pt[1], a)
		}
	}

	corners := [][2]int{
		{b.Min.X, b.Min.Y},
		{b.Max.X - 1, b.Min.Y},
		{b.Min.X, b.Max.Y - 1},
		{b.Max.X - 1, b.Max.Y - 1},
	}
	for _, pt := range corners {
		a := color.NRGBAModel.Convert(img.At(pt[0], pt[1])).(color.NRGBA).A
		if a != 0 {
			t.Errorf("corner (%d,%d) alpha = %d, want 0 to preserve rounded corners", pt[0], pt[1], a)
		}
	}
}
