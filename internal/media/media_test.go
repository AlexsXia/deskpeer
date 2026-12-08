package media

import (
	"bytes"
	"context"
	"errors"
	"runtime"
	"testing"
	"time"
)

func TestFallbackBoundaries(t *testing.T) {
	for _, codec := range []Codec{CodecVP8, CodecVP9} {
		if _, err := NewVideoEncoder(EncoderConfig{Codec: codec, Width: 1280, Height: 720, FPS: 60}); !errors.Is(err, ErrNativeUnavailable) {
			t.Fatalf("NewVideoEncoder(%s) err = %v, want ErrNativeUnavailable", codec, err)
		}
		if _, err := NewVideoDecoder(DecoderConfig{Codec: codec, Width: 1280, Height: 720}); !errors.Is(err, ErrNativeUnavailable) {
			t.Fatalf("NewVideoDecoder(%s) err = %v, want ErrNativeUnavailable", codec, err)
		}
	}

	if _, err := NewVideoEncoder(EncoderConfig{
		Codec:         CodecH264,
		Width:         1280,
		Height:        720,
		FPS:           60,
		PreferBackend: "ffmpeg-fallback",
	}); !errors.Is(err, ErrNativeUnavailable) {
		t.Fatalf("PreferBackend=ffmpeg-fallback err = %v, want ErrNativeUnavailable", err)
	}

	if _, err := NewVideoDecoder(DecoderConfig{
		Codec:         CodecHEVC,
		Width:         1280,
		Height:        720,
		PreferBackend: "ffmpeg-fallback",
	}); !errors.Is(err, ErrNativeUnavailable) {
		t.Fatalf("Decoder PreferBackend=ffmpeg-fallback err = %v, want ErrNativeUnavailable", err)
	}

	t.Setenv("DESKPEER_MEDIA_NATIVE", "0")
	if !IsNativeDisabled() {
		t.Fatal("expected IsNativeDisabled() == true when DESKPEER_MEDIA_NATIVE=0")
	}
	if _, err := NewVideoEncoder(EncoderConfig{Codec: CodecH264, Width: 1280, Height: 720}); !errors.Is(err, ErrNativeUnavailable) {
		t.Fatalf("DESKPEER_MEDIA_NATIVE=0 encoder err = %v, want ErrNativeUnavailable", err)
	}
	if _, err := NewVideoDecoder(DecoderConfig{Codec: CodecH264, Width: 1280, Height: 720}); !errors.Is(err, ErrNativeUnavailable) {
		t.Fatalf("DESKPEER_MEDIA_NATIVE=0 decoder err = %v, want ErrNativeUnavailable", err)
	}
}

func TestCPUFrameSurfaceLifecycle(t *testing.T) {
	released := 0
	y := make([]byte, 64*64)
	uv := make([]byte, 64*32)
	rects := []DirtyRect{{X: 4, Y: 8, Width: 16, Height: 16}}
	surf := &CPUFrameSurface{
		Width:     64,
		Height:    64,
		PixelFmt:  PixelFormatNV12,
		PTS:       16 * time.Millisecond,
		Rects:     rects,
		Planes:    [][]byte{y, uv},
		Strides:   []int{64, 64},
		ReleaseFn: func() { released++ },
	}
	w, h := surf.Size()
	if w != 64 || h != 64 {
		t.Fatalf("Size = %dx%d, want 64x64", w, h)
	}
	if surf.Format() != PixelFormatNV12 {
		t.Fatalf("Format = %v, want nv12", surf.Format())
	}
	if surf.Timestamp() != 16*time.Millisecond {
		t.Fatalf("Timestamp = %v, want 16ms", surf.Timestamp())
	}
	if len(surf.DirtyRects()) != 1 || surf.DirtyRects()[0] != rects[0] {
		t.Fatalf("DirtyRects = %+v, want %+v", surf.DirtyRects(), rects)
	}
	if surf.NativeHandle() != 0 {
		t.Fatalf("NativeHandle = %d, want 0", surf.NativeHandle())
	}
	planes, strides, ok := surf.CPUPlanes()
	if !ok || len(planes) != 2 || strides[0] != 64 {
		t.Fatalf("CPUPlanes = (%d, %v, %v), want 2 planes", len(planes), strides, ok)
	}
	surf.Release()
	surf.Release()
	if released != 1 {
		t.Fatalf("ReleaseFn called %d times, want 1", released)
	}
}

func makeTestNV12Frame(w, h int, frameIdx int) *CPUFrameSurface {
	y := make([]byte, w*h)
	uv := make([]byte, w*(h/2))
	luma := byte((40 + frameIdx*25) & 0xff)
	for i := range y {
		y[i] = luma
	}
	for i := range uv {
		uv[i] = 128
	}
	return &CPUFrameSurface{
		Width:    w,
		Height:   h,
		PixelFmt: PixelFormatNV12,
		PTS:      time.Duration(frameIdx) * 16666 * time.Microsecond,
		Rects:    []DirtyRect{{X: 0, Y: 0, Width: int32(w / 2), Height: int32(h / 2)}},
		Planes:   [][]byte{y, uv},
		Strides:  []int{w, w},
	}
}

func TestNativeEncodeDecodeRoundtrip(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("host-specific VideoToolbox roundtrip runs on darwin")
	}
	for _, codec := range []Codec{CodecH264, CodecHEVC} {
		t.Run(string(codec), func(t *testing.T) {
			enc, err := NewVideoEncoder(EncoderConfig{
				Codec:              codec,
				Width:              640,
				Height:             360,
				FPS:                60,
				BitrateBps:         2_500_000,
				LowLatency:         true,
				IntraRefreshFrames: 60,
			})
			if errors.Is(err, ErrNativeUnavailable) {
				t.Skipf("native encoder unavailable for %s: %v", codec, err)
			}
			if err != nil {
				t.Fatalf("NewVideoEncoder(%s) failed: %v", codec, err)
			}
			defer enc.Close()

			dec, err := NewVideoDecoder(DecoderConfig{
				Codec:      codec,
				Width:      640,
				Height:     360,
				LowLatency: true,
			})
			if errors.Is(err, ErrNativeUnavailable) {
				t.Skipf("native decoder unavailable for %s: %v", codec, err)
			}
			if err != nil {
				t.Fatalf("NewVideoDecoder(%s) failed: %v", codec, err)
			}
			defer dec.Close()

			ctx := context.Background()
			startCode := []byte{0x00, 0x00, 0x00, 0x01}

			var decodedCount int
			for i := 0; i < 6; i++ {
				if i == 2 {
					if err := enc.SetBitrate(4_000_000); err != nil {
						t.Fatalf("SetBitrate failed: %v", err)
					}
					if err := enc.SetIntraRefresh(30); err != nil {
						t.Fatalf("SetIntraRefresh(30) failed: %v", err)
					}
					if err := enc.SetIntraRefresh(0); err != nil {
						t.Fatalf("SetIntraRefresh(0) failed: %v", err)
					}
				}
				if i == 4 {
					if err := enc.ForceIDR(); err != nil {
						t.Fatalf("ForceIDR failed: %v", err)
					}
				}
				f := makeTestNV12Frame(640, 360, i)
				pkt, err := enc.Encode(ctx, f)
				f.Release()
				if err != nil {
					t.Fatalf("Encode(%d) failed: %v", i, err)
				}
				if len(pkt.Data) == 0 {
					t.Fatalf("Encode(%d) returned empty packet", i)
				}
				if !bytes.HasPrefix(pkt.Data, startCode) {
					t.Fatalf("Encode(%d) output does not start with Annex-B start code: %x", i, pkt.Data[:min(8, len(pkt.Data))])
				}
				if (i == 0 || i == 4) && !pkt.IsKeyframe {
					t.Fatalf("Encode(%d) expected keyframe", i)
				}

				surfaces, err := dec.Decode(ctx, pkt.Data, pkt.PTS, pkt.IsKeyframe)
				if pkt.Release != nil {
					pkt.Release()
				}
				if err != nil {
					t.Fatalf("Decode(%d) failed: %v", i, err)
				}
				for _, s := range surfaces {
					decodedCount++
					w, h := s.Size()
					if w != 640 || h != 360 {
						t.Fatalf("decoded size = %dx%d, want 640x360", w, h)
					}
					if s.TextureHandle() == 0 {
						t.Fatalf("decoded TextureHandle() == 0, expected IOSurface-backed CVPixelBufferRef")
					}
					if planes, strides, ok := s.CPUPlanes(); !ok || len(planes) < 2 || strides[0] < 640 {
						t.Fatalf("decoded CPUPlanes failed: ok=%v planes=%d strides=%v", ok, len(planes), strides)
					}
					s.Release()
				}
			}
			if decodedCount == 0 {
				t.Fatalf("expected decoded frames > 0 for %s", codec)
			}
			if err := dec.Reset(); err != nil {
				t.Fatalf("Decoder Reset failed: %v", err)
			}
		})
	}
}

func TestHEVCMain444CleanSupportOrFallback(t *testing.T) {
	enc, err := NewVideoEncoder(EncoderConfig{
		Codec:      CodecHEVC,
		Width:      640,
		Height:     360,
		FPS:        60,
		Chroma444:  true,
		LowLatency: true,
	})
	if err != nil {
		if !errors.Is(err, ErrNativeUnavailable) {
			t.Fatalf("unexpected error for HEVC 444: %v", err)
		}
		return
	}
	_ = enc.Close()
}

func TestDisplayAndLockHelpersDoNotPanic(t *testing.T) {
	_, _, _, _ = QueryDisplayPixelSize(0)
	_ = IsScreenLocked()
}

func TestProbeNativeEncoderAndDecoder(t *testing.T) {
	if b, ok := ProbeNativeEncoder(CodecVP8, false); ok || b != "" {
		t.Fatalf("ProbeNativeEncoder(vp8) = (%q, %v), want (\"\", false)", b, ok)
	}
	if b, ok := ProbeNativeDecoder(CodecVP9, false); ok || b != "" {
		t.Fatalf("ProbeNativeDecoder(vp9) = (%q, %v), want (\"\", false)", b, ok)
	}

	if runtime.GOOS == "darwin" {
		if b444, ok444 := ProbeNativeDecoder(CodecH264, true); ok444 || b444 != "" {
			t.Fatalf("ProbeNativeDecoder(h264, 444) = (%q, %v), want (\"\", false)", b444, ok444)
		}
		if av1b, av1ok := ProbeNativeDecoder(CodecAV1, false); av1ok || av1b != "" {
			t.Fatalf("ProbeNativeDecoder(av1) = (%q, %v), want (\"\", false)", av1b, av1ok)
		}
		// HEVC 4:4:4 decoder probe must either report real hardware support or fail cleanly.
		_, _ = ProbeNativeDecoder(CodecHEVC, true)

		b, ok := ProbeNativeEncoder(CodecH264, false)
		if !ok {
			t.Logf("skipping VideoToolbox HW encoder/decoder presence assertions: no hardware VideoToolbox GPU on this macOS host/VM")
		} else {
			if b != "videotoolbox" {
				t.Fatalf("ProbeNativeEncoder(h264) = (%q, %v), want (\"videotoolbox\", true)", b, ok)
			}
			db, dok := ProbeNativeDecoder(CodecH264, false)
			if !dok || db != "videotoolbox" {
				t.Fatalf("ProbeNativeDecoder(h264) = (%q, %v), want (\"videotoolbox\", true)", db, dok)
			}
			eb, eok := ProbeNativeEncoder(CodecHEVC, false)
			if !eok || eb != "videotoolbox" {
				t.Fatalf("ProbeNativeEncoder(hevc) = (%q, %v), want (\"videotoolbox\", true)", eb, eok)
			}
			deb, deok := ProbeNativeDecoder(CodecHEVC, false)
			if !deok || deb != "videotoolbox" {
				t.Fatalf("ProbeNativeDecoder(hevc) = (%q, %v), want (\"videotoolbox\", true)", deb, deok)
			}
		}
	}

	t.Setenv("DESKPEER_MEDIA_NATIVE", "0")
	if b, ok := ProbeNativeEncoder(CodecH264, false); ok || b != "" {
		t.Fatalf("ProbeNativeEncoder(h264) with DESKPEER_MEDIA_NATIVE=0 = (%q, %v), want (\"\", false)", b, ok)
	}
	if b, ok := ProbeNativeDecoder(CodecH264, false); ok || b != "" {
		t.Fatalf("ProbeNativeDecoder(h264) with DESKPEER_MEDIA_NATIVE=0 = (%q, %v), want (\"\", false)", b, ok)
	}
}

func TestDarwinEncoderRejectsInvalidStridesAndConcurrentSurfaceRelease(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("VideoToolbox test runs on darwin")
	}
	enc, err := NewVideoEncoder(EncoderConfig{
		Codec:      CodecH264,
		Width:      64,
		Height:     64,
		FPS:        30,
		BitrateBps: 500_000,
		LowLatency: true,
	})
	if errors.Is(err, ErrNativeUnavailable) {
		t.Skipf("native encoder unavailable: %v", err)
	}
	if err != nil {
		t.Fatalf("NewVideoEncoder: %v", err)
	}
	defer enc.Close()

	bad := &CPUFrameSurface{
		Width:    64,
		Height:   64,
		PixelFmt: PixelFormatBGRA,
		Planes:   [][]byte{make([]byte, 64*64*2)},
		Strides:  []int{64 * 2}, // < 64*4
	}
	if _, err := enc.Encode(context.Background(), bad); err == nil {
		t.Fatal("expected Encode to reject stride < width*4")
	}

	dec, err := NewVideoDecoder(DecoderConfig{Codec: CodecH264, Width: 64, Height: 64, LowLatency: true})
	if errors.Is(err, ErrNativeUnavailable) {
		return
	}
	if err != nil {
		t.Fatalf("NewVideoDecoder: %v", err)
	}
	defer dec.Close()

	good := makeTestNV12Frame(64, 64, 0)
	pkt, err := enc.Encode(context.Background(), good)
	good.Release()
	if err != nil {
		t.Fatalf("Encode good frame: %v", err)
	}
	surfaces, err := dec.Decode(context.Background(), pkt.Data, pkt.PTS, pkt.IsKeyframe)
	if pkt.Release != nil {
		pkt.Release()
	}
	if err != nil || len(surfaces) == 0 {
		t.Fatalf("Decode good frame: len=%d err=%v", len(surfaces), err)
	}
	surf := surfaces[0]
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 20; i++ {
			_ = surf.NativeHandle()
			_ = surf.TextureHandle()
			_, _, _ = surf.CPUPlanes()
		}
	}()
	surf.Release()
	<-done
	surf.Release()
}
