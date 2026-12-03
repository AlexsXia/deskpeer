package capture

import (
	"context"
	"time"
)

var (
	wakeDisplayFn    = wakeDisplayPlatform
	wakePollInterval = 100 * time.Millisecond
)

// WakeDisplay requests the OS to wake any sleeping displays if supported on
// this platform, returning true when a wake request was issued.
func WakeDisplay() bool {
	return wakeDisplayFn()
}

// HoldDisplayAwake keeps the display from going idle-asleep while ctx remains
// active, if supported on this platform.
func HoldDisplayAwake(ctx context.Context) {
	if ctx == nil {
		return
	}
	holdDisplayAwakePlatform(ctx)
}

// EnsureMonitors returns active monitors immediately when available. If none
// are active (for example when macOS displays are asleep), it requests a display
// wake and polls up to wait until monitors come back online or ctx ends.
func EnsureMonitors(ctx context.Context, b Backend, wait time.Duration) []Monitor {
	if b == nil {
		return nil
	}
	if monitors := b.Monitors(); len(monitors) > 0 {
		return monitors
	}
	if ctx != nil && ctx.Err() != nil {
		return nil
	}
	if !wakeDisplayFn() {
		return nil
	}
	if wait <= 0 {
		wait = 2 * time.Second
	}
	interval := wakePollInterval
	if interval <= 0 {
		interval = 100 * time.Millisecond
	}

	var ctxDone <-chan struct{}
	if ctx != nil {
		ctxDone = ctx.Done()
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	deadline := time.NewTimer(wait)
	defer deadline.Stop()

	for {
		select {
		case <-ctxDone:
			return nil
		case <-deadline.C:
			if monitors := b.Monitors(); len(monitors) > 0 {
				return monitors
			}
			return nil
		case <-ticker.C:
			if monitors := b.Monitors(); len(monitors) > 0 {
				return monitors
			}
		}
	}
}
