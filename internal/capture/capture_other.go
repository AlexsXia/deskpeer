//go:build !darwin || !cgo

package capture

import (
	"context"
	"image"
)

func capturePlatformDisplay(context.Context, Monitor) (image.Image, bool, error) {
	return nil, false, nil
}

func displayPixelSize(int) (int, int) {
	return 0, 0
}

// AVFoundationScreenIndex returns the input index unchanged when CGO/macOS is unavailable.
func AVFoundationScreenIndex(displayIndex int) int {
	return displayIndex
}
