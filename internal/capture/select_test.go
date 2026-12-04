package capture

import (
	"image"
	"testing"
)

func TestSelectMonitorByID(t *testing.T) {
	monitors := []Monitor{
		{ID: 0, Name: "Primary", Primary: true},
		{ID: 1, Name: "Secondary"},
	}
	monitor, err := SelectMonitor(monitors, 1)
	if err != nil || monitor.Name != "Secondary" {
		t.Fatalf("monitor=%#v err=%v", monitor, err)
	}
	if _, err := SelectMonitor(monitors, 9); err == nil {
		t.Fatal("invalid monitor ID was accepted")
	}
}

func TestMonitorCaptureDimensionsPreferPhysicalPixels(t *testing.T) {
	logicalOnly := Monitor{
		ID:     0,
		Bounds: image.Rect(0, 0, 1920, 1080),
	}
	if logicalOnly.CaptureWidth() != 1920 || logicalOnly.CaptureHeight() != 1080 {
		t.Fatalf("fallback capture size = %dx%d, want 1920x1080", logicalOnly.CaptureWidth(), logicalOnly.CaptureHeight())
	}

	retina := Monitor{
		ID:          0,
		Bounds:      image.Rect(0, 0, 1512, 982),
		PixelWidth:  3024,
		PixelHeight: 1964,
	}
	if retina.CaptureWidth() != 3024 || retina.CaptureHeight() != 1964 {
		t.Fatalf("retina capture size = %dx%d, want 3024x1964", retina.CaptureWidth(), retina.CaptureHeight())
	}
	if retina.Bounds.Dx() != 1512 || retina.Bounds.Dy() != 982 {
		t.Fatalf("retina logical bounds changed = %v, want 1512x982", retina.Bounds)
	}
}
