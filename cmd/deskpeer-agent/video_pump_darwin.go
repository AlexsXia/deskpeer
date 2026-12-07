//go:build darwin

package main

import (
	"context"
	"fmt"
	"io"
	"time"

	"syngnat.top/deskpeer/internal/capture"
)

type darwinFrameStream interface {
	ReadFrame(buf []byte, timeoutMs int) (bool, error)
	FrameSize() int
}

type darwinLockMonitor struct {
	lastCheck time.Time
	locked    bool
	primed    bool
}

func (m *darwinLockMonitor) changed(now time.Time) bool {
	if m.primed && now.Sub(m.lastCheck) < 250*time.Millisecond {
		return false
	}
	locked := capture.ScreenLocked()
	changed := m.primed && locked != m.locked
	m.locked = locked
	m.primed = true
	m.lastCheck = now
	return changed
}

// pumpDarwinFrames feeds ScreenCaptureKit or lock-screen CGDisplay frames to
// the encoder through a triple-buffered async pipe writer so multi-megabyte
// raw stdin writes never stall capture timing or lock-state polling. The lock
// monitor forces a capture rebuild when the secure session changes, because
// macOS invalidates display capture streams on lock and unlock.
func pumpDarwinFrames(ctx context.Context, stream darwinFrameStream, keepaliveInterval time.Duration, stdin io.WriteCloser, expectedLocked bool) error {
	return pumpDarwinFramesWithRefresh(ctx, stream, keepaliveInterval, 0, 0, stdin, expectedLocked)
}

func pumpDarwinFramesWithRefresh(ctx context.Context, stream darwinFrameStream, keepaliveInterval time.Duration, refreshHz, targetFPS int, stdin io.WriteCloser, expectedLocked bool) error {
	if keepaliveInterval <= 0 {
		keepaliveInterval = time.Second / 60
	}
	if capture.ScreenLocked() != expectedLocked {
		return fmt.Errorf("%w: macOS screen lock state changed before capture started", errVideoCaptureTransient)
	}
	pacer := newRawFramePacerForRefresh(keepaliveInterval, refreshHz, targetFPS)
	maxReadTimeoutMs := pacer.maxReadTimeoutMs(100)
	lockMonitor := darwinLockMonitor{lastCheck: time.Now(), locked: expectedLocked, primed: true}

	writer := newAsyncRawPipeWriter(ctx, stream.FrameSize(), stdin)
	defer func() { _ = writer.close() }()

	pendingSlot := -1
	for ctx.Err() == nil {
		now := time.Now()
		if lockMonitor.changed(now) {
			return fmt.Errorf("%w: macOS screen lock state changed", errVideoCaptureTransient)
		}
		if pendingSlot >= 0 {
			// Wake promptly at minReady rather than sleeping until nextTick in ReadFrame.
			if wait := pacer.waitUntilReady(now); wait > 0 {
				if !sleepContext(ctx, wait) {
					return nil
				}
			}
			// Non-blocking 0ms peek right at minReady to pick up any newer frame.
			if _, err := stream.ReadFrame(writer.slots[pendingSlot], 0); err != nil {
				if ctx.Err() != nil {
					return nil
				}
				if expectedLocked || capture.ScreenLocked() {
					return fmt.Errorf("%w: %v", errVideoCaptureTransient, err)
				}
				return err
			}
		} else {
			slot, buf, werr := writer.captureBuffer()
			if werr != nil {
				if ctx.Err() != nil {
					return nil
				}
				return werr
			}
			readTimeoutMs := pacer.readTimeoutMs(now, maxReadTimeoutMs)
			got, err := stream.ReadFrame(buf, readTimeoutMs)
			if err != nil {
				if ctx.Err() != nil {
					return nil
				}
				if expectedLocked || capture.ScreenLocked() {
					return fmt.Errorf("%w: %v", errVideoCaptureTransient, err)
				}
				return err
			}
			if got {
				pendingSlot = slot
			}
		}
		emitNow := time.Now()
		if !pacer.shouldEmit(emitNow, pendingSlot >= 0) {
			continue
		}
		if pendingSlot >= 0 {
			if err := writer.submitFresh(pendingSlot); err != nil {
				if ctx.Err() != nil {
					return nil
				}
				return err
			}
			pendingSlot = -1
			pacer.markEmitted(emitNow)
			continue
		}
		lastBuf, err := writer.repeatLatest()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		if lastBuf != nil {
			pacer.markEmittedRepeat(emitNow)
		}
	}
	return nil
}
