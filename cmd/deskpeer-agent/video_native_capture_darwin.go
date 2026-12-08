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
	slots       [2][]byte
	slotIdx     int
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
	buf := s.slots[s.slotIdx]
	got, err := s.entry.stream.ReadFrame(buf, int(timeoutMs))
	if err != nil {
		if capture.ScreenLocked() {
			return nil, fmt.Errorf("%w: %v", errVideoCaptureTransient, err)
		}
		return nil, err
	}
	if !got {
		return nil, nil
	}
	s.slotIdx ^= 1
	w, h := s.entry.width, s.entry.height
	pts := time.Duration(now.UnixNano())
	if s.chroma444 {
		return &media.CPUFrameSurface{
			Width:    w,
			Height:   h,
			PixelFmt: media.PixelFormatBGRA,
			PTS:      pts,
			Planes:   [][]byte{buf},
			Strides:  []int{w * 4},
		}, nil
	}
	yBytes := w * h
	return &media.CPUFrameSurface{
		Width:    w,
		Height:   h,
		PixelFmt: media.PixelFormatNV12,
		PTS:      pts,
		Planes:   [][]byte{buf[:yBytes], buf[yBytes:]},
		Strides:  []int{w, w},
	}, nil
}

func (s *sckNativeCaptureSource) DeviceHandle() uintptr { return 0 }
func (s *sckNativeCaptureSource) Backend() string       { return "sck" }
func (s *sckNativeCaptureSource) Desktop() string       { return "" }
func (s *sckNativeCaptureSource) Close() error          { return s.entry.stream.Close() }

func openNativeVideoCaptureSource(ctx context.Context, monitor capture.Monitor, width, height, fps int, chroma444, hideCursor bool) (nativeVideoCaptureSource, error) {
	if capture.ScreenLocked() || media.IsScreenLocked() {
		return nil, fmt.Errorf("%w: macOS screen is locked", errVideoCaptureTransient)
	}
	if !shouldUseScreenCaptureKitStream() {
		return nil, media.ErrNativeUnavailable
	}
	entry, err := openDarwinSCKEntry(ctx, monitor.ID, width, height, fps, hideCursor, chroma444, false)
	if err != nil {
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
		slots:     [2][]byte{make([]byte, frameSize), make([]byte, frameSize)},
		lockMonitor: darwinLockMonitor{
			lastCheck: time.Now(),
			locked:    false,
			primed:    true,
		},
	}, nil
}
