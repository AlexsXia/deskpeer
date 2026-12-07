package main

import (
	"context"
	"strings"
	"time"
)

// shouldUseDXGICaptureForEnv decides whether Windows DXGI Desktop Duplication
// should be attempted first (for both user-mode and LocalSystem service agents)
// unless DESKPEER_CAPTURE_BACKEND explicitly forces "gdigrab".
func shouldUseDXGICaptureForEnv(backendEnv string) bool {
	return !strings.EqualFold(strings.TrimSpace(backendEnv), "gdigrab")
}

// encoderRateControlUsesWallclock reports whether the encoder's rate control
// follows real frame timestamps when fed from an event-driven external stream
// (such as Linux Wayland PipeWire yuv4mpegpipe) where the agent does not run
// its own raw-pipe frame pacer.
func encoderRateControlUsesWallclock(encoder string) bool {
	switch encoder {
	case "libvpx", "libvpx-vp9":
		return true
	default:
		return false
	}
}

// rawPipeKeepaliveInterval is the longest gap between two frames written to
// the encoder's raw stdin pipe. All raw-pipe encoders (SVT-AV1, hardware AV1,
// libvpx-vp9, and libvpx) now receive a steady nominal frame cadence so
// ScreenCaptureKit and DXGI (which only deliver frames on screen damage) never
// cause the remote FPS counter to collapse to 2 fps on idle screens or jump
// wildly between 5 and 60 fps. Repeated static frames encode to tiny skip
// frames (~30–100 bytes on VP9 with -static-thresh 1) while refining sharp text.
func rawPipeKeepaliveInterval(_ string, fps int) time.Duration {
	if fps <= 0 {
		fps = 60
	}
	return time.Second / time.Duration(fps)
}

// keepaliveDue reports whether the last frame must be repeated now. A small
// slack absorbs timer jitter so frame-interval keepalives do not slip a whole
// interval when the wake-up lands a few microseconds early.
func keepaliveDue(lastWrite time.Time, interval time.Duration, now time.Time) bool {
	slack := min(2*time.Millisecond, interval/8)
	return now.Sub(lastWrite) >= interval-slack
}

// rawFramePacer schedules steady nominal-FPS frame emission on top of
// damage-driven native capture streams (macOS ScreenCaptureKit and Windows
// DXGI) without cumulative timer drift or ReadFrame/sleep double-waits.
type rawFramePacer struct {
	interval      time.Duration
	nextTick      time.Time
	hasFrame      bool
	lastWasRepeat bool
}

func newRawFramePacer(interval time.Duration) *rawFramePacer {
	if interval <= 0 {
		interval = time.Second / 60
	}
	return &rawFramePacer{interval: interval}
}

func (p *rawFramePacer) minReadyAt() time.Time {
	return p.nextTick.Add(-p.interval * 3 / 10)
}

// waitUntilReady returns how long a pump holding an already-captured fresh
// frame should sleep before emitting it at minReady (0 when ready now or when
// the previous emission was a repeatLatest duplicate).
func (p *rawFramePacer) waitUntilReady(now time.Time) time.Duration {
	if !p.hasFrame || p.lastWasRepeat {
		return 0
	}
	rem := p.minReadyAt().Sub(now)
	if rem <= 0 {
		return 0
	}
	return rem
}

func sleepContext(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// readTimeoutMs returns how long the capture backend should wait for a new
// damaged frame before waking up to emit the scheduled keepalive frame.
func (p *rawFramePacer) readTimeoutMs(now time.Time, maxTimeoutMs int) int {
	if maxTimeoutMs <= 0 {
		maxTimeoutMs = 33
	}
	if !p.hasFrame {
		return maxTimeoutMs
	}
	rem := p.nextTick.Sub(now)
	if rem <= 0 {
		return 0
	}
	ms := int((rem + time.Millisecond - 1) / time.Millisecond)
	if ms < 1 {
		ms = 1
	}
	if ms > maxTimeoutMs {
		ms = maxTimeoutMs
	}
	return ms
}

// shouldEmit reports whether a frame should be written to the encoder now.
// Fresh damaged frames emit immediately with zero added latency whenever the
// previous frame was a keepalive repeat (eliminating 59.94 Hz / jitter holds)
// or once at least 70% of a frame interval has elapsed (preventing 120/144 Hz
// displays from over-feeding a 60 fps encoder), while static frames emit on
// the exact monotonic nextTick deadline.
func (p *rawFramePacer) shouldEmit(now time.Time, gotNewFrame bool) bool {
	if !p.hasFrame {
		return gotNewFrame
	}
	if gotNewFrame && p.lastWasRepeat {
		return true
	}
	slack := min(2*time.Millisecond, p.interval/8)
	if !now.Before(p.nextTick.Add(-slack)) {
		return true
	}
	if gotNewFrame {
		return !now.Before(p.minReadyAt())
	}
	return false
}

// markEmitted advances the monotonic deadline after emitting a fresh frame.
func (p *rawFramePacer) markEmitted(now time.Time) {
	p.markEmittedFrame(now, false)
}

// markEmittedRepeat advances the monotonic deadline after repeating the last
// frame so the very next fresh frame can emit immediately without waiting.
func (p *rawFramePacer) markEmittedRepeat(now time.Time) {
	p.markEmittedFrame(now, true)
}

func (p *rawFramePacer) markEmittedFrame(now time.Time, isRepeat bool) {
	if !p.hasFrame {
		p.hasFrame = true
		p.nextTick = now.Add(p.interval)
		p.lastWasRepeat = isRepeat
		return
	}
	if !isRepeat && p.lastWasRepeat {
		// Fresh frame emitted immediately after a duplicate keepalive:
		// re-anchor the schedule to now + interval to prevent bursting.
		p.nextTick = now.Add(p.interval)
		p.lastWasRepeat = false
		return
	}
	next := p.nextTick.Add(p.interval)
	if now.Sub(next) > p.interval {
		next = now.Add(p.interval)
	}
	p.nextTick = next
	p.lastWasRepeat = isRepeat
}
