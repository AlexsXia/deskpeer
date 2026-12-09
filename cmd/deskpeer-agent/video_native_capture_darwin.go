//go:build darwin

package main

import (
	"context"
	"fmt"
	"time"

	"syngnat.top/deskpeer/internal/capture"
	"syngnat.top/deskpeer/internal/media"
)

type sckNativeCaptureSource struct {
	entry       *cachedDarwinStream
	chroma444   bool
	slotPool    cpuFrameSlotPool
	lockMonitor darwinLockMonitor
}

func (s *sckNativeCaptureSource) ReadSurface(ctx context.Context, timeoutMs uint32) (media.FrameSurface, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	now := time.Now()
	if s.lockMonitor.changed(now) {
		return nil, fmt.Errorf("%w: macOS screen lock state changed", errVideoCaptureTransient)
	}
	buf, releaseSlot := s.slotPool.acquire()
	got, err := s.entry.stream.ReadFrame(buf, int(timeoutMs))
	if err != nil {
		if releaseSlot != nil {
			releaseSlot()
		}
		if darwinNativeScreenLockedFn() {
			return nil, fmt.Errorf("%w: %v", errVideoCaptureTransient, err)
		}
		return nil, err
	}
	if !got {
		if releaseSlot != nil {
			releaseSlot()
		}
		return nil, nil
	}
	w, h := s.entry.width, s.entry.height
	pts := time.Duration(now.UnixNano())
	if s.chroma444 {
		return &media.CPUFrameSurface{
			Width:     w,
			Height:    h,
			PixelFmt:  media.PixelFormatBGRA,
			PTS:       pts,
			Planes:    [][]byte{buf},
			Strides:   []int{w * 4},
			ReleaseFn: releaseSlot,
		}, nil
	}
	yBytes := w * h
	return &media.CPUFrameSurface{
		Width:     w,
		Height:    h,
		PixelFmt:  media.PixelFormatNV12,
		PTS:       pts,
		Planes:    [][]byte{buf[:yBytes], buf[yBytes:]},
		Strides:   []int{w, w},
		ReleaseFn: releaseSlot,
	}, nil
}

func (s *sckNativeCaptureSource) DeviceHandle() uintptr { return 0 }
func (s *sckNativeCaptureSource) Backend() string       { return "sck" }
func (s *sckNativeCaptureSource) Desktop() string       { return "" }
func (s *sckNativeCaptureSource) Close() error          { return s.entry.stream.Close() }

type darwinLockedFrameStream interface {
	ReadFrame(buf []byte, timeoutMs int) (bool, error)
	FrameSize() int
	Close() error
}

var (
	darwinNativeScreenLockedFn = func() bool {
		return capture.ScreenLocked() || media.IsScreenLocked()
	}
	startLockedDarwinNativeStreamFn = func(ctx context.Context, displayIndex, width, height, fps int) (darwinLockedFrameStream, int, int, error) {
		stream, err := capture.StartLockedDisplayStreamBGRA(ctx, displayIndex, width, height, fps)
		if err != nil {
			return nil, 0, 0, err
		}
		return stream, stream.Width, stream.Height, nil
	}
)

type lockedDarwinNativeCaptureSource struct {
	stream      darwinLockedFrameStream
	width       int
	height      int
	slotPool    cpuFrameSlotPool
	lockMonitor darwinLockMonitor
	isLockedFn  func() bool
}

func (s *lockedDarwinNativeCaptureSource) ReadSurface(ctx context.Context, timeoutMs uint32) (media.FrameSurface, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	now := time.Now()
	if s.lockStateChanged(now) {
		return nil, fmt.Errorf("%w: macOS screen lock state changed", errVideoCaptureTransient)
	}
	buf, releaseSlot := s.slotPool.acquire()
	got, err := s.stream.ReadFrame(buf, int(timeoutMs))
	if err != nil {
		if releaseSlot != nil {
			releaseSlot()
		}
		return nil, fmt.Errorf("%w: %v", errVideoCaptureTransient, err)
	}
	if !got {
		if releaseSlot != nil {
			releaseSlot()
		}
		return nil, nil
	}
	return &media.CPUFrameSurface{
		Width:     s.width,
		Height:    s.height,
		PixelFmt:  media.PixelFormatBGRA,
		PTS:       time.Duration(now.UnixNano()),
		Planes:    [][]byte{buf},
		Strides:   []int{s.width * 4},
		ReleaseFn: releaseSlot,
	}, nil
}

func (s *lockedDarwinNativeCaptureSource) lockStateChanged(now time.Time) bool {
	if s.isLockedFn == nil {
		return s.lockMonitor.changed(now)
	}
	if s.lockMonitor.primed && now.Sub(s.lockMonitor.lastCheck) < 250*time.Millisecond {
		return false
	}
	locked := s.isLockedFn()
	changed := s.lockMonitor.primed && locked != s.lockMonitor.locked
	s.lockMonitor.locked = locked
	s.lockMonitor.primed = true
	s.lockMonitor.lastCheck = now
	return changed
}

func (s *lockedDarwinNativeCaptureSource) DeviceHandle() uintptr { return 0 }
func (s *lockedDarwinNativeCaptureSource) Backend() string       { return "cgdisplay" }
func (s *lockedDarwinNativeCaptureSource) Desktop() string       { return "" }
func (s *lockedDarwinNativeCaptureSource) Close() error          { return s.stream.Close() }

func openNativeVideoCaptureSource(ctx context.Context, monitor capture.Monitor, width, height, fps int, chroma444, hideCursor bool) (nativeVideoCaptureSource, error) {
	if darwinNativeScreenLockedFn() {
		freshFPS := lockedDarwinCaptureFPS(fps)
		stream, sw, sh, err := startLockedDarwinNativeStreamFn(ctx, monitor.ID, width, height, freshFPS)
		if err != nil {
			return nil, fmt.Errorf("%w: macOS locked-screen capture failed: %v", errVideoCaptureTransient, err)
		}
		frameSize := stream.FrameSize()
		if frameSize <= 0 || sw <= 0 || sh <= 0 {
			_ = stream.Close()
			return nil, fmt.Errorf("%w: macOS locked-screen capture returned empty frame", errVideoCaptureTransient)
		}
		return &lockedDarwinNativeCaptureSource{
			stream:   stream,
			width:    sw,
			height:   sh,
			slotPool: newCPUFrameSlotPool(3, frameSize),
			lockMonitor: darwinLockMonitor{
				lastCheck: time.Now(),
				locked:    true,
				primed:    true,
			},
			isLockedFn: darwinNativeScreenLockedFn,
		}, nil
	}
	if !shouldUseScreenCaptureKitStream() {
		return nil, media.ErrNativeUnavailable
	}
	entry, err := openDarwinSCKEntry(ctx, monitor.ID, width, height, fps, hideCursor, chroma444, false)
	if err != nil {
		if darwinNativeScreenLockedFn() {
			return nil, fmt.Errorf("%w: macOS screen locked during SCK open: %v", errVideoCaptureTransient, err)
		}
		return nil, fmt.Errorf("%w: %v", media.ErrNativeUnavailable, err)
	}
	frameSize := entry.stream.FrameSize()
	if frameSize <= 0 {
		_ = entry.stream.Close()
		return nil, media.ErrNativeUnavailable
	}
	return &sckNativeCaptureSource{
		entry:     entry,
		chroma444: chroma444,
		slotPool:  newCPUFrameSlotPool(3, frameSize),
		lockMonitor: darwinLockMonitor{
			lastCheck: time.Now(),
			locked:    false,
			primed:    true,
		},
	}, nil
}
