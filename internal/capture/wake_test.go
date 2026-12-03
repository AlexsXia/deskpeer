package capture

import (
	"context"
	"image"
	"sync/atomic"
	"testing"
	"time"
)

type fakeWakeBackend struct {
	calls    atomic.Int32
	appearAt int32
}

func (f *fakeWakeBackend) Monitors() []Monitor {
	n := f.calls.Add(1)
	if f.appearAt > 0 && n >= f.appearAt {
		return []Monitor{{
			ID:          0,
			Name:        "Display 1",
			Bounds:      image.Rect(0, 0, 1920, 1080),
			RefreshRate: 60,
			Primary:     true,
		}}
	}
	return nil
}

func (f *fakeWakeBackend) Capture(context.Context, int) (Frame, error) {
	return Frame{}, nil
}

func TestEnsureMonitorsImmediateWithoutWake(t *testing.T) {
	origWake := wakeDisplayFn
	t.Cleanup(func() { wakeDisplayFn = origWake })

	var wakeCalled atomic.Bool
	wakeDisplayFn = func() bool {
		wakeCalled.Store(true)
		return true
	}

	b := &fakeWakeBackend{appearAt: 1}
	got := EnsureMonitors(context.Background(), b, time.Second)
	if len(got) != 1 {
		t.Fatalf("EnsureMonitors len = %d, want 1", len(got))
	}
	if wakeCalled.Load() {
		t.Fatal("wakeDisplayFn should not be called when monitors are already active")
	}
}

func TestEnsureMonitorsWakesAndPollsUntilAvailable(t *testing.T) {
	origWake, origPoll := wakeDisplayFn, wakePollInterval
	t.Cleanup(func() {
		wakeDisplayFn = origWake
		wakePollInterval = origPoll
	})

	var wakeCalls atomic.Int32
	wakeDisplayFn = func() bool {
		wakeCalls.Add(1)
		return true
	}
	wakePollInterval = 5 * time.Millisecond

	b := &fakeWakeBackend{appearAt: 4}
	got := EnsureMonitors(context.Background(), b, time.Second)
	if len(got) != 1 {
		t.Fatalf("EnsureMonitors len = %d, want 1", len(got))
	}
	if wakeCalls.Load() != 1 {
		t.Fatalf("wakeCalls = %d, want 1", wakeCalls.Load())
	}
}

func TestEnsureMonitorsReturnsImmediatelyWhenWakeUnsupported(t *testing.T) {
	origWake, origPoll := wakeDisplayFn, wakePollInterval
	t.Cleanup(func() {
		wakeDisplayFn = origWake
		wakePollInterval = origPoll
	})

	wakeDisplayFn = func() bool { return false }
	wakePollInterval = 50 * time.Millisecond

	b := &fakeWakeBackend{appearAt: 0}
	start := time.Now()
	got := EnsureMonitors(context.Background(), b, time.Second)
	if len(got) != 0 {
		t.Fatalf("EnsureMonitors len = %d, want 0", len(got))
	}
	if elapsed := time.Since(start); elapsed >= 150*time.Millisecond {
		t.Fatalf("EnsureMonitors took %s despite unsupported wake", elapsed)
	}
}

func TestEnsureMonitorsRespectsContextCancel(t *testing.T) {
	origWake, origPoll := wakeDisplayFn, wakePollInterval
	t.Cleanup(func() {
		wakeDisplayFn = origWake
		wakePollInterval = origPoll
	})

	wakeDisplayFn = func() bool { return true }
	wakePollInterval = 10 * time.Millisecond

	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(25*time.Millisecond, cancel)

	b := &fakeWakeBackend{appearAt: 0}
	got := EnsureMonitors(ctx, b, 2*time.Second)
	if len(got) != 0 {
		t.Fatalf("EnsureMonitors len = %d, want 0 on cancel", len(got))
	}
}
