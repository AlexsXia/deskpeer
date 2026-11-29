package protocol

import (
	"fmt"
	"math"
)

var VideoFPSOptions = []int{30, 60, 120, 240}

type VideoSettings struct {
	FPS    int `json:"fps"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

type ResolutionPreset struct {
	Name   string
	Width  int
	Height int
}

func DefaultFPS(refreshRate int) int {
	if refreshRate <= 0 {
		return 60
	}
	fps := VideoFPSOptions[0]
	for _, option := range VideoFPSOptions {
		if option <= refreshRate {
			fps = option
		}
	}
	return fps
}

func FPSIndex(fps int) int {
	for index, option := range VideoFPSOptions {
		if option == fps {
			return index
		}
	}
	return -1
}

func ResolutionPresets(width, height int) []ResolutionPreset {
	if width <= 0 || height <= 0 {
		return nil
	}
	out := []ResolutionPreset{{Name: fmt.Sprintf("Native %dx%d", width, height), Width: width, Height: height}}
	for _, targetHeight := range []int{2160, 1440, 1080, 720} {
		if targetHeight >= height {
			continue
		}
		targetWidth := int(math.Round(float64(width) * float64(targetHeight) / float64(height)))
		if targetWidth < 1 {
			continue
		}
		out = append(out, ResolutionPreset{Name: fmt.Sprintf("%dp", targetHeight), Width: targetWidth, Height: targetHeight})
	}
	return out
}

func DefaultVideoSettings(width, height, refreshRate int) VideoSettings {
	return VideoSettings{FPS: DefaultFPS(refreshRate), Width: width, Height: height}
}

func NormalizeVideoSettings(settings *VideoSettings, nativeWidth, nativeHeight, refreshRate int) VideoSettings {
	out := DefaultVideoSettings(nativeWidth, nativeHeight, refreshRate)
	if settings == nil {
		return out
	}
	if FPSIndex(settings.FPS) >= 0 {
		out.FPS = settings.FPS
	}
	if settings.Width > 0 {
		out.Width = min(settings.Width, nativeWidth)
	}
	if settings.Height > 0 {
		out.Height = min(settings.Height, nativeHeight)
	}
	if out.Width <= 0 {
		out.Width = nativeWidth
	}
	if out.Height <= 0 {
		out.Height = nativeHeight
	}
	return out
}
