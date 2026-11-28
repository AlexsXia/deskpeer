//go:build linux

package capture

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestCaptureWaylandUsesGrim(t *testing.T) {
	dir := t.TempDir()
	img := image.NewRGBA(image.Rect(0, 0, 4, 3))
	img.Set(1, 1, color.RGBA{R: 10, G: 20, B: 30, A: 255})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, img); err != nil {
		t.Fatal(err)
	}
	shotPath := filepath.Join(dir, "shot.png")
	if err := os.WriteFile(shotPath, encoded.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\n/bin/cat '" + shotPath + "'\n"
	if err := os.WriteFile(filepath.Join(dir, "grim"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	got, err := captureWayland(context.Background(), Monitor{Bounds: image.Rect(0, 0, 4, 3)}, []Monitor{{Bounds: image.Rect(0, 0, 4, 3)}})
	if err != nil {
		t.Fatal(err)
	}
	if got.Bounds().Dx() != 4 || got.Bounds().Dy() != 3 {
		t.Fatalf("bounds = %v", got.Bounds())
	}
}
func TestCaptureWaylandFallsBackToFullScreenTool(t *testing.T) {
	dir := t.TempDir()
	full := image.NewRGBA(image.Rect(0, 0, 3840, 1080))
	full.Set(2000, 500, color.RGBA{R: 1, G: 2, B: 3, A: 255})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, full); err != nil {
		t.Fatal(err)
	}
	shotPath := filepath.Join(dir, "full.png")
	if err := os.WriteFile(shotPath, encoded.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\n/bin/cp '" + shotPath + "' \"$2\"\n"
	if err := os.WriteFile(filepath.Join(dir, "gnome-screenshot"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	monitors := []Monitor{
		{ID: 0, Bounds: image.Rect(0, 0, 1920, 1080), Primary: true},
		{ID: 1, Bounds: image.Rect(1920, 0, 3840, 1080)},
	}
	got, err := captureWayland(context.Background(), monitors[1], monitors)
	if err != nil {
		t.Fatal(err)
	}
	if got.Bounds().Dx() != 1920 || got.Bounds().Dy() != 1080 {
		t.Fatalf("cropped bounds = %v", got.Bounds())
	}
}
