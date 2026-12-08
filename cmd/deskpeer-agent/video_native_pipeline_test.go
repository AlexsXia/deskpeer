package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"syngnat.top/deskpeer/internal/capture"
	"syngnat.top/deskpeer/internal/media"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/videostream"
)

type fakeNativeCurtainCapture struct {
	maskedOut   atomic.Bool
	isBlack     atomic.Bool
	sampleOK    atomic.Bool
	sampleCalls atomic.Int32
	readErr     error
	closed      atomic.Bool
}

func (f *fakeNativeCurtainCapture) ReadSurface(context.Context, uint32) (media.FrameSurface, error) {
	if f.readErr != nil {
		return nil, f.readErr
	}
	return nil, nil
}
func (f *fakeNativeCurtainCapture) DeviceHandle() uintptr { return 0 }
func (f *fakeNativeCurtainCapture) Backend() string       { return "dxgi" }
func (f *fakeNativeCurtainCapture) Desktop() string       { return "" }
func (f *fakeNativeCurtainCapture) Close() error {
	f.closed.Store(true)
	return nil
}
func (f *fakeNativeCurtainCapture) ProtectedContentMaskedOut() bool { return f.maskedOut.Load() }
func (f *fakeNativeCurtainCapture) SampleFrameMostlyBlack(context.Context) (bool, bool) {
	f.sampleCalls.Add(1)
	return f.isBlack.Load(), f.sampleOK.Load()
}

func TestNativePipelineCurtainGuardObservesProtectedContentAndBlackFrames(t *testing.T) {
	a := &agent{log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	s := &liveSession{
		agent: a,
		id:    "sess-route-b-curtain",
		done:  make(chan struct{}),
	}
	a.mu.Lock()
	a.sessions = map[string]*liveSession{s.id: s}
	a.mu.Unlock()

	src := &fakeNativeCurtainCapture{}
	src.sampleOK.Store(true)
	src.isBlack.Store(false)
	src.maskedOut.Store(false)

	t0 := time.Now()
	var lastSample time.Time

	// 1. Non-black frame with curtain off seeds seenNonBlack and stops sampling.
	s.observeNativeCurtainFrame(context.Background(), src, nil, t0, &lastSample)
	if !s.curtainGuard.seenNonBlack.Load() {
		t.Fatal("expected initial non-black frame to mark seenNonBlack")
	}
	s.observeNativeCurtainFrame(context.Background(), src, nil, t0.Add(time.Second), &lastSample)
	if got := src.sampleCalls.Load(); got != 1 {
		t.Fatalf("sample calls after seenNonBlack with curtain off = %d, want 1", got)
	}

	// 2. Enable privacy curtain + ProtectedContentMaskedOut + black frames on Route B:
	// guard must trip after >= 300ms (2 samples) and auto-disable privacy curtain.
	s.privacyCurtain.Store(true)
	s.curtainGuard.resetForEnable()
	src.isBlack.Store(true)
	src.maskedOut.Store(true)

	s.observeNativeCurtainFrame(context.Background(), src, nil, t0.Add(2*time.Second), &lastSample)
	if !s.privacyCurtain.Load() {
		t.Fatal("curtain should not trip on the very first black sample")
	}
	// Sample inside throttle window (< 150ms) is skipped.
	beforeCalls := src.sampleCalls.Load()
	s.observeNativeCurtainFrame(context.Background(), src, nil, t0.Add(2*time.Second+50*time.Millisecond), &lastSample)
	if src.sampleCalls.Load() != beforeCalls {
		t.Fatal("expected sample within nativeCurtainSampleInterval to be throttled")
	}
	// Second sample at +350ms trips dxgi_protected_content_masked_out and aborts curtain.
	s.observeNativeCurtainFrame(context.Background(), src, nil, t0.Add(2*time.Second+350*time.Millisecond), &lastSample)

	deadline := time.Now().Add(2 * time.Second)
	for s.privacyCurtain.Load() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if s.privacyCurtain.Load() {
		t.Fatal("expected Route B curtain guard to auto-disable privacy curtain on ProtectedContentMaskedOut black frames")
	}

	// 3. Fallback CPU NV12 surface sampling when source does not implement observer.
	s2 := &liveSession{}
	s2.privacyCurtain.Store(true)
	s2.curtainGuard.resetForEnable()
	blackNV12 := &media.CPUFrameSurface{
		Width:    32,
		Height:   32,
		PixelFmt: media.PixelFormatNV12,
		Planes:   [][]byte{bytes.Repeat([]byte{16}, 32*32), bytes.Repeat([]byte{128}, 32*16)},
		Strides:  []int{32, 32},
	}
	var last2 time.Time
	s2.observeNativeCurtainFrame(context.Background(), nil, blackNV12, t0, &last2)
	s2.curtainGuard.mu.Lock()
	bc := s2.curtainGuard.blackCount
	s2.curtainGuard.mu.Unlock()
	if bc != 1 {
		t.Fatalf("CPU NV12 fallback blackCount = %d, want 1", bc)
	}
}

func TestRunNativeMediaVideoRunFallsBackOnReadSurfaceNativeUnavailable(t *testing.T) {
	origProbe := probeNativeVideoEncoderFn
	origOpen := openNativeVideoCaptureSourceFn
	t.Cleanup(func() {
		probeNativeVideoEncoderFn = origProbe
		openNativeVideoCaptureSourceFn = origOpen
	})

	probeNativeVideoEncoderFn = func(media.Codec, bool) (string, bool) {
		return "fake-native", true
	}
	fakeSrc := &fakeNativeCurtainCapture{
		readErr: errors.Join(media.ErrNativeUnavailable, errors.New("unsupported DXGI desktop pixel format 10")),
	}
	openNativeVideoCaptureSourceFn = func(context.Context, capture.Monitor, int, int, int, bool, bool) (nativeVideoCaptureSource, error) {
		return fakeSrc, nil
	}

	s := &liveSession{
		agent:        &agent{log: slog.New(slog.NewTextHandler(io.Discard, nil))},
		videoChanged: make(chan struct{}, 2),
	}
	enc := &fakeNativePLIEncoder{}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	var firstSeen atomic.Bool
	var lastAt atomic.Int64
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()

	err := s.runNativeEncodeLoop(
		ctx,
		fakeSrc,
		enc,
		protocol.VideoCodecH264,
		60,
		60,
		nil,
		nil,
		make(chan pooledFrameBatch, 1),
		make(chan []*videostream.PooledPacket, 1),
		&firstSeen,
		&lastAt,
		timer,
	)
	if !errors.Is(err, media.ErrNativeUnavailable) {
		t.Fatalf("runNativeEncodeLoop err = %v, want ErrNativeUnavailable", err)
	}
	if !s.disableNativeCapture.Load() {
		t.Fatal("expected ReadSurface ErrNativeUnavailable to set disableNativeCapture so FFmpeg falls back cleanly")
	}
}
