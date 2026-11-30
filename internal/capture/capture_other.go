//go:build !darwin || !cgo

package capture

import (
	"context"
	"image"
)

func capturePlatformDisplay(context.Context, Monitor) (image.Image, bool, error) {
	return nil, false, nil
}
