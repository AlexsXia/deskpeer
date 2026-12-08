package media

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"
)

// IsNativeDisabled reports whether native media backends are explicitly disabled
// via the DESKPEER_MEDIA_NATIVE=0 environment override.
func IsNativeDisabled() bool {
	v := strings.TrimSpace(os.Getenv("DESKPEER_MEDIA_NATIVE"))
	return v == "0" || strings.EqualFold(v, "false")
}

func isBackendDisabled(preferBackend string) bool {
	if IsNativeDisabled() {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(preferBackend), "ffmpeg-fallback")
}

func isNativeCodecSupported(codec Codec) bool {
	switch codec {
	case CodecH264, CodecHEVC, CodecAV1:
		return true
	case CodecVP8, CodecVP9:
		return false
	default:
		return false
	}
}

func normalizeEncoderConfig(cfg EncoderConfig) (EncoderConfig, error) {
	if isBackendDisabled(cfg.PreferBackend) {
		return cfg, ErrNativeUnavailable
	}
	if !isNativeCodecSupported(cfg.Codec) {
		return cfg, fmt.Errorf("%w: codec %q uses software/ffmpeg fallback", ErrNativeUnavailable, cfg.Codec)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return cfg, fmt.Errorf("invalid encoder dimensions %dx%d", cfg.Width, cfg.Height)
	}
	if cfg.FPS <= 0 {
		cfg.FPS = 60
	}
	if cfg.BitrateBps <= 0 {
		cfg.BitrateBps = 8_000_000
	}
	if cfg.MaxBitrateBps < cfg.BitrateBps {
		cfg.MaxBitrateBps = cfg.BitrateBps * 3 / 2
	}
	cfg.PreferBackend = strings.ToLower(strings.TrimSpace(cfg.PreferBackend))
	return cfg, nil
}

func normalizeDecoderConfig(cfg DecoderConfig) (DecoderConfig, error) {
	if isBackendDisabled(cfg.PreferBackend) {
		return cfg, ErrNativeUnavailable
	}
	if !isNativeCodecSupported(cfg.Codec) {
		return cfg, fmt.Errorf("%w: codec %q uses software/ffmpeg fallback", ErrNativeUnavailable, cfg.Codec)
	}
	if cfg.Width < 0 || cfg.Height < 0 {
		return cfg, fmt.Errorf("invalid decoder dimensions %dx%d", cfg.Width, cfg.Height)
	}
	cfg.PreferBackend = strings.ToLower(strings.TrimSpace(cfg.PreferBackend))
	return cfg, nil
}

// NewVideoEncoder constructs a native hardware-accelerated VideoEncoder when
// supported by the current host, or returns ErrNativeUnavailable cleanly.
func NewVideoEncoder(cfg EncoderConfig) (VideoEncoder, error) {
	norm, err := normalizeEncoderConfig(cfg)
	if err != nil {
		return nil, err
	}
	return newPlatformVideoEncoder(norm)
}

// NewVideoDecoder constructs a native hardware-accelerated VideoDecoder when
// supported by the current host, or returns ErrNativeUnavailable cleanly.
func NewVideoDecoder(cfg DecoderConfig) (VideoDecoder, error) {
	norm, err := normalizeDecoderConfig(cfg)
	if err != nil {
		return nil, err
	}
	return newPlatformVideoDecoder(norm)
}

type probeKey struct {
	codec     Codec
	chroma444 bool
}

type probeResult struct {
	backend string
	ok      bool
}

var (
	probeMu          sync.Mutex
	encProbeCache    = make(map[probeKey]probeResult)
	decProbeCache    = make(map[probeKey]probeResult)
)

// ProbeNativeEncoder probes whether an OS/GPU native hardware VideoEncoder is
// available for (codec, chroma444) without falling back to FFmpeg.
func ProbeNativeEncoder(codec Codec, chroma444 bool) (backend string, ok bool) {
	if IsNativeDisabled() || !isNativeCodecSupported(codec) {
		return "", false
	}
	key := probeKey{codec: codec, chroma444: chroma444}
	probeMu.Lock()
	if res, cached := encProbeCache[key]; cached {
		probeMu.Unlock()
		return res.backend, res.ok
	}
	probeMu.Unlock()

	enc, err := NewVideoEncoder(EncoderConfig{
		Codec:      codec,
		Width:      256,
		Height:     256,
		FPS:        60,
		BitrateBps: 2_000_000,
		Chroma444:  chroma444,
		LowLatency: true,
	})
	var res probeResult
	if err == nil && enc != nil {
		res = probeResult{backend: enc.Backend(), ok: true}
		_ = enc.Close()
		slog.Info("native video encoder probe succeeded", "codec", codec, "chroma444", chroma444, "backend", res.backend)
	} else {
		slog.Info("native video encoder probe unavailable", "codec", codec, "chroma444", chroma444, "err", err)
	}

	probeMu.Lock()
	encProbeCache[key] = res
	probeMu.Unlock()
	return res.backend, res.ok
}

// ProbeNativeDecoder probes whether an OS/GPU native hardware VideoDecoder is
// available for (codec, chroma444) without falling back to FFmpeg.
func ProbeNativeDecoder(codec Codec, chroma444 bool) (backend string, ok bool) {
	if IsNativeDisabled() || !isNativeCodecSupported(codec) {
		return "", false
	}
	key := probeKey{codec: codec, chroma444: chroma444}
	probeMu.Lock()
	if res, cached := decProbeCache[key]; cached {
		probeMu.Unlock()
		return res.backend, res.ok
	}
	probeMu.Unlock()

	dec, err := NewVideoDecoder(DecoderConfig{
		Codec:      codec,
		Width:      256,
		Height:     256,
		Chroma444:  chroma444,
		LowLatency: true,
	})
	var res probeResult
	if err == nil && dec != nil {
		res = probeResult{backend: dec.Backend(), ok: true}
		_ = dec.Close()
		slog.Info("native video decoder probe succeeded", "codec", codec, "chroma444", chroma444, "backend", res.backend)
	} else {
		slog.Info("native video decoder probe unavailable", "codec", codec, "chroma444", chroma444, "err", err)
	}

	probeMu.Lock()
	decProbeCache[key] = res
	probeMu.Unlock()
	return res.backend, res.ok
}

// QueryDisplayPixelSize returns the physical backing pixel dimensions and DPI
// scale factor for displayIndex when exposed by the platform display server.
func QueryDisplayPixelSize(displayIndex int) (width, height int, scale float64, ok bool) {
	return queryPlatformDisplayPixelSize(displayIndex)
}

// IsScreenLocked reports whether the local GUI session is currently locked.
func IsScreenLocked() bool {
	return isPlatformScreenLocked()
}

// CPUFrameSurface wraps CPU plane slices into a FrameSurface with optional
// dirty rectangle metadata and custom release hook.
type CPUFrameSurface struct {
	Width      int
	Height     int
	PixelFmt   PixelFormat
	PTS        time.Duration
	Rects      []DirtyRect
	Planes     [][]byte
	Strides    []int
	ReleaseFn  func()
	releaseOne sync.Once
}

func (f *CPUFrameSurface) Size() (int, int) {
	if f == nil {
		return 0, 0
	}
	return f.Width, f.Height
}

func (f *CPUFrameSurface) Format() PixelFormat {
	if f == nil {
		return PixelFormatUnknown
	}
	return f.PixelFmt
}

func (f *CPUFrameSurface) Timestamp() time.Duration {
	if f == nil {
		return 0
	}
	return f.PTS
}

func (f *CPUFrameSurface) DirtyRects() []DirtyRect {
	if f == nil || len(f.Rects) == 0 {
		return nil
	}
	return f.Rects
}

func (f *CPUFrameSurface) NativeHandle() uintptr { return 0 }

func (f *CPUFrameSurface) CPUPlanes() ([][]byte, []int, bool) {
	if f == nil || len(f.Planes) == 0 || len(f.Planes) != len(f.Strides) {
		return nil, nil, false
	}
	return f.Planes, f.Strides, true
}

func (f *CPUFrameSurface) Release() {
	if f == nil {
		return
	}
	f.releaseOne.Do(func() {
		if f.ReleaseFn != nil {
			f.ReleaseFn()
		}
	})
}

var (
	errEncoderClosed = errors.New("video encoder closed")
	errDecoderClosed = errors.New("video decoder closed")
)
