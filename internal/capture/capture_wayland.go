package capture

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func captureWayland(ctx context.Context, monitor Monitor, monitors []Monitor) (image.Image, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var failures []string
	if path, err := exec.LookPath("grim"); err == nil {
		img, err := captureGrim(ctx, path, monitor)
		if err == nil {
			return img, nil
		}
		failures = append(failures, err.Error())
	}
	if path, err := exec.LookPath("gnome-screenshot"); err == nil {
		img, err := captureFullScreen(ctx, path, []string{"-f"}, monitor, monitors)
		if err == nil {
			return img, nil
		}
		failures = append(failures, err.Error())
	}
	if path, err := exec.LookPath("spectacle"); err == nil {
		img, err := captureFullScreen(ctx, path, []string{"-b", "-n", "-o"}, monitor, monitors)
		if err == nil {
			return img, nil
		}
		failures = append(failures, err.Error())
	}
	if len(failures) == 0 {
		return nil, errors.New("no Wayland screenshot tool found; install grim, gnome-screenshot, or spectacle")
	}
	return nil, errors.New(strings.Join(failures, "; "))
}

func captureGrim(ctx context.Context, path string, monitor Monitor) (image.Image, error) {
	geometry := fmt.Sprintf("%d,%d %dx%d", monitor.Bounds.Min.X, monitor.Bounds.Min.Y, monitor.Bounds.Dx(), monitor.Bounds.Dy())
	cmd := exec.CommandContext(ctx, path, "-g", geometry, "-")
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("grim: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return decodeCapture(stdout.Bytes(), "grim")
}

func captureFullScreen(ctx context.Context, path string, args []string, monitor Monitor, monitors []Monitor) (image.Image, error) {
	file, err := os.CreateTemp("", "deskpeer-wayland-*.png")
	if err != nil {
		return nil, err
	}
	name := file.Name()
	if err := file.Close(); err != nil {
		_ = os.Remove(name)
		return nil, err
	}
	defer os.Remove(name)
	fullArgs := append(append([]string{}, args...), name)
	cmd := exec.CommandContext(ctx, path, fullArgs...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("%s: %w: %s", filepath.Base(path), err, strings.TrimSpace(stderr.String()))
	}
	data, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	img, err := decodeCapture(data, filepath.Base(path))
	if err != nil {
		return nil, err
	}
	return cropToMonitor(img, monitor, monitors), nil
}

func decodeCapture(data []byte, source string) (image.Image, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%s returned invalid image: %w", source, err)
	}
	return img, nil
}

func cropToMonitor(img image.Image, monitor Monitor, monitors []Monitor) image.Image {
	bounds := img.Bounds()
	virtual := VirtualBounds(monitors)
	if virtual.Dx() <= 0 || virtual.Dy() <= 0 {
		return img
	}
	if bounds.Dx() == monitor.Bounds.Dx() && bounds.Dy() == monitor.Bounds.Dy() {
		return img
	}
	scaleX := float64(bounds.Dx()) / float64(virtual.Dx())
	scaleY := float64(bounds.Dy()) / float64(virtual.Dy())
	x0 := int(math.Round(float64(monitor.Bounds.Min.X-virtual.Min.X) * scaleX))
	y0 := int(math.Round(float64(monitor.Bounds.Min.Y-virtual.Min.Y) * scaleY))
	x1 := int(math.Round(float64(monitor.Bounds.Max.X-virtual.Min.X) * scaleX))
	y1 := int(math.Round(float64(monitor.Bounds.Max.Y-virtual.Min.Y) * scaleY))
	rect := image.Rect(bounds.Min.X+x0, bounds.Min.Y+y0, bounds.Min.X+x1, bounds.Min.Y+y1).Intersect(bounds)
	if rect.Empty() {
		return img
	}
	type subImager interface {
		SubImage(image.Rectangle) image.Image
	}
	if sub, ok := img.(subImager); ok {
		return sub.SubImage(rect)
	}
	dst := image.NewRGBA(image.Rect(0, 0, rect.Dx(), rect.Dy()))
	for y := 0; y < rect.Dy(); y++ {
		for x := 0; x < rect.Dx(); x++ {
			dst.Set(x, y, img.At(rect.Min.X+x, rect.Min.Y+y))
		}
	}
	return dst
}
