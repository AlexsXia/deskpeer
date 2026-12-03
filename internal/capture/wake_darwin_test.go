//go:build darwin && cgo

package capture

import (
	"context"
	"testing"
	"time"
)

func TestWakeAndHoldDisplayAwakeDarwin(t *testing.T) {
	if !WakeDisplay() {
		t.Fatal("WakeDisplay() = false on macOS, want true")
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		HoldDisplayAwake(ctx)
	}()

	time.Sleep(20 * time.Millisecond)
	cancel()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("HoldDisplayAwake did not exit after context cancellation")
	}
}
