package protocol

import (
	"fmt"
	"math"
	"strings"
)

var VideoFPSOptions = []int{30, 60, 90, 120}

type VideoCodec string

const (
	VideoCodecAuto VideoCodec = "auto"
	VideoCodecVP9  VideoCodec = "vp9"
	VideoCodecVP8  VideoCodec = "vp8"
	VideoCodecAV1  VideoCodec = "av1"
)

const (
	ChromaSubsampling420 = "420"
	ChromaSubsampling444 = "444"
)

type VideoSettings struct {
	FPS               int        `json:"fps"`
	Width             int        `json:"width"`
	Height            int        `json:"height"`
	Codec             VideoCodec `json:"codec,omitempty"`
	MaxBitrateKbps    int        `json:"max_bitrate_kbps,omitempty"`
	ChromaSubsampling string     `json:"chroma_subsampling,omitempty"`
	HideRemoteCursor  bool       `json:"hide_remote_cursor,omitempty"`
	// EncoderSpeed is the controller's requested software-encoder speed level
	// ("" / "auto", "quality", "balanced", "fast"). Omitted means auto.
	EncoderSpeed string `json:"encoder_speed,omitempty"`
	// EncoderSpeedActive is reported by the agent in video.status: the level
	// actually used ("quality", "balanced", "fast"); omitted for encoders
	// without speed levels.
	EncoderSpeedActive string `json:"encoder_speed_active,omitempty"`
}

const (
	EncoderSpeedAuto     = "auto"
	EncoderSpeedQuality  = "quality"
	EncoderSpeedBalanced = "balanced"
	EncoderSpeedFast     = "fast"
)

// NormalizeEncoderSpeed maps the optional wire value to a known level; auto
// (and anything unknown) is returned as "" so it stays omitted on the wire.
func NormalizeEncoderSpeed(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case EncoderSpeedQuality:
		return EncoderSpeedQuality
	case EncoderSpeedBalanced:
		return EncoderSpeedBalanced
	case EncoderSpeedFast:
		return EncoderSpeedFast
	default:
		return ""
	}
}

// NormalizeChromaSubsampling normalizes the optional chroma subsampling wire
// value. Default 4:2:0 is omitted on the wire so older peers stay compatible.
func NormalizeChromaSubsampling(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case ChromaSubsampling444:
		return ChromaSubsampling444
	default:
		return ""
	}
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
	case VideoCodecVP9:
		return []VideoCodec{VideoCodecVP9, VideoCodecVP8}
	case VideoCodecAV1:
		return []VideoCodec{VideoCodecAV1, VideoCodecVP9, VideoCodecVP8}
	default:
		return []VideoCodec{VideoCodecAV1, VideoCodecVP9, VideoCodecVP8}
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

// AutoVideoCodec selects the highest-priority mutually supported codec in
// AV1 -> VP9 -> VP8 order.
func AutoVideoCodec(available []VideoCodec) VideoCodec {
	for _, codec := range []VideoCodec{VideoCodecAV1, VideoCodecVP9, VideoCodecVP8} {
		if VideoCodecSupported(codec, available) {
			return codec
		}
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
	out := make([]VideoCodec, 0, 3)
	for _, codec := range VideoCodecFallbackOrder(requested) {
		if available[codec] {
			out = append(out, codec)
		}
	}
	return out
}

// VideoCodecNegotiationOrder advertises every codec both peers can handle in
// AV1 -> VP9 -> VP8 order.
func VideoCodecNegotiationOrder(controller, agent []VideoCodec) []VideoCodec {
	out := make([]VideoCodec, 0, 3)
	for _, codec := range []VideoCodec{VideoCodecAV1, VideoCodecVP9, VideoCodecVP8} {
		if VideoCodecSupported(codec, controller) && VideoCodecSupported(codec, agent) {
			out = append(out, codec)
		}
	}
	return out
}

func NextVideoFallback(codec VideoCodec, available []VideoCodec) VideoCodec {
	switch codec {
	case VideoCodecAV1:
		if VideoCodecSupported(VideoCodecVP9, available) {
			return VideoCodecVP9
		}
		if VideoCodecSupported(VideoCodecVP8, available) {
			return VideoCodecVP8
		}
		return VideoCodecAuto
	case VideoCodecVP9:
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

func roundEvenDim(v float64) int {
	n := int(math.Round(v))
	n &^= 1
	if n < 2 {
		n = 2
	}
	return n
}

func ResolutionPresets(width, height int) []ResolutionPreset {
	if width <= 0 || height <= 0 {
		return nil
	}
	out := []ResolutionPreset{{Name: fmt.Sprintf("Native %dx%d", width, height), Width: width, Height: height}}
	shortSide := min(width, height)
	portrait := height > width
	for _, tier := range []int{2160, 1440, 1080, 720} {
		if tier >= shortSide {
			continue
		}
		var targetWidth, targetHeight int
		if portrait {
			targetWidth = roundEvenDim(float64(tier))
			targetHeight = roundEvenDim(float64(height) * float64(targetWidth) / float64(width))
		} else {
			targetHeight = roundEvenDim(float64(tier))
			targetWidth = roundEvenDim(float64(width) * float64(targetHeight) / float64(height))
		}
		out = append(out, ResolutionPreset{Name: fmt.Sprintf("%dp", tier), Width: targetWidth, Height: targetHeight})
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
	out.ChromaSubsampling = NormalizeChromaSubsampling(settings.ChromaSubsampling)
	out.HideRemoteCursor = settings.HideRemoteCursor
	out.EncoderSpeed = NormalizeEncoderSpeed(settings.EncoderSpeed)
	if FPSIndex(settings.FPS) >= 0 {
		out.FPS = settings.FPS
	}
	if settings.Width > 0 && settings.Height > 0 && nativeWidth > 0 && nativeHeight > 0 {
		reqPortrait := settings.Height > settings.Width
		reqLandscape := settings.Width > settings.Height
		nativePortrait := nativeHeight > nativeWidth
		nativeLandscape := nativeWidth > nativeHeight
		if (reqPortrait && nativeLandscape) || (reqLandscape && nativePortrait) {
			reqShort := min(settings.Width, settings.Height)
			nativeShort := min(nativeWidth, nativeHeight)
			if reqShort >= nativeShort {
				out.Width = nativeWidth
				out.Height = nativeHeight
			} else {
				targetShort := min(roundEvenDim(float64(reqShort)), nativeShort)
				if nativePortrait {
					out.Width = targetShort
					out.Height = min(roundEvenDim(float64(nativeHeight)*float64(targetShort)/float64(nativeWidth)), nativeHeight)
				} else {
					out.Height = targetShort
					out.Width = min(roundEvenDim(float64(nativeWidth)*float64(targetShort)/float64(nativeHeight)), nativeWidth)
				}
			}
		} else {
			out.Width = min(settings.Width, nativeWidth)
			out.Height = min(settings.Height, nativeHeight)
		}
	} else {
		if settings.Width > 0 {
			out.Width = min(settings.Width, nativeWidth)
		}
		if settings.Height > 0 {
			out.Height = min(settings.Height, nativeHeight)
		}
	}
	if out.Width <= 0 {
		out.Width = nativeWidth
	}
	if out.Height <= 0 {
		out.Height = nativeHeight
	}
	if settings.MaxBitrateKbps > 0 {
		out.MaxBitrateKbps = min(settings.MaxBitrateKbps, 100_000)
	}
	return out
}
