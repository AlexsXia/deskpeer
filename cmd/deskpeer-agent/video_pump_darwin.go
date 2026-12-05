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
// the encoder. The lock monitor forces a capture rebuild when the secure
// session changes, because macOS invalidates display capture streams on lock
// and unlock.
func pumpDarwinFrames(ctx context.Context, stream darwinFrameStream, keepaliveInterval time.Duration, stdin io.WriteCloser, expectedLocked bool) error {
	buf := make([]byte, stream.FrameSize())
	if keepaliveInterval <= 0 {
		keepaliveInterval = time.Second / 60
	}
	if capture.ScreenLocked() != expectedLocked {
		return fmt.Errorf("%w: macOS screen lock state changed before capture started", errVideoCaptureTransient)
	}
	pacer := newRawFramePacer(keepaliveInterval)
	maxReadTimeoutMs := min(100, max(int(keepaliveInterval/time.Millisecond), 16))
	pendingFresh := false
	lockMonitor := darwinLockMonitor{lastCheck: time.Now(), locked: expectedLocked, primed: true}

	for ctx.Err() == nil {
		now := time.Now()
		if lockMonitor.changed(now) {
			return fmt.Errorf("%w: macOS screen lock state changed", errVideoCaptureTransient)
		}
		readTimeoutMs := pacer.readTimeoutMs(now, maxReadTimeoutMs)
		if readTimeoutMs < 1 {
			readTimeoutMs = 1
		}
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
			pendingFresh = true
		}
		emitNow := time.Now()
		if !pacer.shouldEmit(emitNow, pendingFresh) {
			continue
		}
		if _, werr := stdin.Write(buf); werr != nil {
			if ctx.Err() != nil {
				return nil
			}
			return werr
		}
		pendingFresh = false
		pacer.markEmitted(emitNow)
	}
	return nil
}
