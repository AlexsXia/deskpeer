package capture

import (
	"image"
	"testing"
)

func TestCropToMonitor(t *testing.T) {
	monitors := []Monitor{
		{ID: 0, Bounds: image.Rect(0, 0, 1920, 1080), Primary: true},
		{ID: 1, Bounds: image.Rect(1920, 0, 3840, 1080)},
	}
	full := image.NewRGBA(image.Rect(0, 0, 3840, 1080))
	cropped := cropToMonitor(full, monitors[1], monitors)
	if cropped.Bounds().Dx() != 1920 || cropped.Bounds().Dy() != 1080 {
		t.Fatalf("cropped bounds = %v", cropped.Bounds())
	}
	scaled := image.NewRGBA(image.Rect(0, 0, 7680, 2160))
	cropped = cropToMonitor(scaled, monitors[1], monitors)
	if cropped.Bounds().Dx() != 3840 || cropped.Bounds().Dy() != 2160 {
		t.Fatalf("scaled cropped bounds = %v", cropped.Bounds())
	}
	single := image.NewRGBA(image.Rect(0, 0, 1920, 1080))
	cropped = cropToMonitor(single, monitors[0], monitors[:1])
	if cropped.Bounds().Dx() != 1920 || cropped.Bounds().Dy() != 1080 {
		t.Fatalf("single monitor bounds = %v", cropped.Bounds())
	}
}
