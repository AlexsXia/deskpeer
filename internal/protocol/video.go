package protocol

import (
	"fmt"
	"math"
)

var VideoFPSOptions = []int{30, 60}

type VideoCodec string

const (
	VideoCodecAuto VideoCodec = "auto"
	VideoCodecVP9  VideoCodec = "vp9"
	VideoCodecVP8  VideoCodec = "vp8"
	VideoCodecAV1  VideoCodec = "av1"
)

type VideoSettings struct {
	FPS    int        `json:"fps"`
	Width  int        `json:"width"`
	Height int        `json:"height"`
	Codec  VideoCodec `json:"codec,omitempty"`
}

type ResolutionPreset struct {
	Name   string
	Width  int
	Height int
}

// DefaultFPS keeps RTP video responsive. Higher frame rates remain explicit
// opt-ins instead of following monitor refresh.
func DefaultFPS(int) int { return 60 }

func NormalizeVideoCodec(codec VideoCodec) VideoCodec {
	switch codec {
	case VideoCodecVP9, VideoCodecVP8, VideoCodecAV1:
		return codec
	default:
		return VideoCodecAuto
	}
}

func VideoTransport(codec VideoCodec) string {
	switch codec {
	case VideoCodecVP9:
		return "vp9-rtp"
	case VideoCodecVP8:
		return "vp8-rtp"
	case VideoCodecAV1:
		return "av1-rtp"
	default:
		return ""
	}
}

func VideoCodecFromTransport(transport string) VideoCodec {
	switch transport {
	case "vp9-rtp":
		return VideoCodecVP9
	case "vp8-rtp":
		return VideoCodecVP8
	case "av1-rtp":
		return VideoCodecAV1
	default:
		return VideoCodecAuto
	}
}

func VideoCodecFallbackOrder(requested VideoCodec) []VideoCodec {
	switch NormalizeVideoCodec(requested) {
	case VideoCodecVP8:
		return []VideoCodec{VideoCodecVP8}
	case VideoCodecAV1:
		return []VideoCodec{VideoCodecAV1, VideoCodecVP8}
	case VideoCodecVP9:
		return []VideoCodec{VideoCodecVP9, VideoCodecVP8}
	default:
		return []VideoCodec{VideoCodecVP9, VideoCodecVP8}
	}
}

func VideoCodecSupported(codec VideoCodec, available []VideoCodec) bool {
	for _, candidate := range available {
		if candidate == codec {
			return true
		}
	}
	return false
}

// AutoVideoCodec keeps automatic mode on the cheaper, more widely decodable
// VP8 path. VP9 remains available when the controller explicitly selects it.
func AutoVideoCodec(available []VideoCodec) VideoCodec {
	if VideoCodecSupported(VideoCodecVP8, available) {
		return VideoCodecVP8
	}
	if VideoCodecSupported(VideoCodecVP9, available) {
		return VideoCodecVP9
	}
	return VideoCodecAuto
}

func NegotiateVideoCodecs(requested VideoCodec, controller, agent []VideoCodec) []VideoCodec {
	available := make(map[VideoCodec]bool)
	for _, codec := range controller {
		if VideoCodecSupported(codec, agent) {
			available[codec] = true
		}
	}
	out := make([]VideoCodec, 0, 2)
	for _, codec := range VideoCodecFallbackOrder(requested) {
		if available[codec] {
			out = append(out, codec)
		}
	}
	return out
}

// VideoCodecNegotiationOrder advertises every codec both peers can handle.
// The active codec is still selected separately, so AV1 remains opt-in.
func VideoCodecNegotiationOrder(controller, agent []VideoCodec) []VideoCodec {
	out := make([]VideoCodec, 0, 3)
	for _, codec := range []VideoCodec{VideoCodecVP9, VideoCodecVP8} {
		if VideoCodecSupported(codec, controller) && VideoCodecSupported(codec, agent) {
			out = append(out, codec)
		}
	}
	if len(out) > 0 && VideoCodecSupported(VideoCodecAV1, controller) && VideoCodecSupported(VideoCodecAV1, agent) {
		out = append(out, VideoCodecAV1)
	}
	return out
}

func NextVideoFallback(codec VideoCodec, available []VideoCodec) VideoCodec {
	switch codec {
	case VideoCodecVP9, VideoCodecAV1:
		if VideoCodecSupported(VideoCodecVP8, available) {
			return VideoCodecVP8
		}
		return VideoCodecAuto
	default:
		return VideoCodecAuto
	}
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
		targetWidth &^= 1
		if targetWidth < 2 {
			targetWidth = 2
		}
		out = append(out, ResolutionPreset{Name: fmt.Sprintf("%dp", targetHeight), Width: targetWidth, Height: targetHeight})
	}
	return out
}

func DefaultVideoSettings(width, height, refreshRate int) VideoSettings {
	return VideoSettings{FPS: DefaultFPS(refreshRate), Width: width, Height: height, Codec: VideoCodecAuto}
}

func NormalizeVideoSettings(settings *VideoSettings, nativeWidth, nativeHeight, refreshRate int) VideoSettings {
	out := DefaultVideoSettings(nativeWidth, nativeHeight, refreshRate)
	if settings == nil {
		return out
	}
	out.Codec = NormalizeVideoCodec(settings.Codec)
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
