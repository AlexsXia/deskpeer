package privacycurtain

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestPrivacyCurtainLifecycleAndSupport(t *testing.T) {
	ctrl := New()
	if ctrl == nil {
		t.Fatal("New() returned nil")
	}
	ctrl.Disable()
	if ctrl.Active() {
		t.Fatal("expected inactive curtain before Enable")
	}
	if !Supported() {
		err := ctrl.Enable(nil)
		if !errors.Is(err, ErrUnsupported) {
			t.Fatalf("Enable() err = %v, want ErrUnsupported", err)
		}
	}
	ctrl.Close()
	if ctrl.Active() {
		t.Fatal("expected inactive curtain after Close")
	}
}

type fakeGammaBackend struct {
	mu           sync.Mutex
	applyErr     error
	applyCalls   atomic.Int32
	restoreCalls atomic.Int32
	watchStarted atomic.Int32
	watchStopped atomic.Int32
	onEscape     func()
}

func (f *fakeGammaBackend) ApplyBlackout() error {
	f.applyCalls.Add(1)
	f.mu.Lock()
	err := f.applyErr
	f.mu.Unlock()
	return err
}

func (f *fakeGammaBackend) Restore() {
	f.restoreCalls.Add(1)
}

func (f *fakeGammaBackend) StartEscapeWatch(onEscape func()) func() {
	f.watchStarted.Add(1)
	f.mu.Lock()
	f.onEscape = onEscape
	f.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			f.watchStopped.Add(1)
		})
	}
}

func (f *fakeGammaBackend) triggerEscape() {
	f.mu.Lock()
	fn := f.onEscape
	f.mu.Unlock()
	if fn != nil {
		fn()
	}
}

func TestGammaControllerEnableRefreshRestore(t *testing.T) {
	backend := &fakeGammaBackend{}
	ctrl := newGammaController(backend, 15*time.Millisecond)
	defer ctrl.Close()

	if err := ctrl.Enable(nil); err != nil {
		t.Fatalf("Enable() error = %v", err)
	}
	if !ctrl.Active() {
		t.Fatal("expected Active() == true after Enable")
	}
	// Idempotent Enable should not re-apply blackout or leak watchers.
	if err := ctrl.Enable(nil); err != nil {
		t.Fatalf("second Enable() error = %v", err)
	}
	if got := backend.watchStarted.Load(); got != 1 {
		t.Fatalf("watchStarted = %d, want 1", got)
	}

	deadline := time.Now().Add(500 * time.Millisecond)
	for backend.applyCalls.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if backend.applyCalls.Load() < 2 {
		t.Fatalf("expected periodic refresh calls, got %d", backend.applyCalls.Load())
	}

	ctrl.Disable()
	if ctrl.Active() {
		t.Fatal("expected Active() == false after Disable")
	}
	if got := backend.restoreCalls.Load(); got != 1 {
		t.Fatalf("restoreCalls = %d, want 1", got)
	}
	if got := backend.watchStopped.Load(); got != 1 {
		t.Fatalf("watchStopped = %d, want 1", got)
	}

	// Second Disable should be a no-op.
	ctrl.Disable()
	if got := backend.restoreCalls.Load(); got != 1 {
		t.Fatalf("expected second Disable to keep restoreCalls=1, got %d", got)
	}
}

func TestGammaControllerLocalEscape(t *testing.T) {
	backend := &fakeGammaBackend{}
	ctrl := newGammaController(backend, 50*time.Millisecond)
	defer ctrl.Close()

	var callbackCalls atomic.Int32
	done := make(chan struct{})
	if err := ctrl.Enable(func() {
		// Verify callback runs outside controller lock without deadlocking.
		if ctrl.Active() {
			t.Error("expected Active() == false inside local escape callback")
		}
		if callbackCalls.Add(1) == 1 {
			close(done)
		}
	}); err != nil {
		t.Fatalf("Enable() error = %v", err)
	}

	backend.triggerEscape()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for local escape callback")
	}

	if ctrl.Active() {
		t.Fatal("expected Active() == false after local escape")
	}
	if got := backend.restoreCalls.Load(); got != 1 {
		t.Fatalf("restoreCalls = %d, want 1", got)
	}
	// Triggering escape or Disable again should not invoke callback or Restore again.
	backend.triggerEscape()
	ctrl.Disable()
	if got := callbackCalls.Load(); got != 1 {
		t.Fatalf("callbackCalls = %d, want 1", got)
	}
	if got := backend.restoreCalls.Load(); got != 1 {
		t.Fatalf("restoreCalls = %d, want 1", got)
	}
}

func TestGammaControllerEnableFailureRollsBack(t *testing.T) {
	wantErr := errors.New("gamma apply failed")
	backend := &fakeGammaBackend{applyErr: wantErr}
	ctrl := newGammaController(backend, 50*time.Millisecond)
	defer ctrl.Close()

	err := ctrl.Enable(nil)
	if !errors.Is(err, wantErr) {
		t.Fatalf("Enable() err = %v, want %v", err, wantErr)
	}
	if ctrl.Active() {
		t.Fatal("expected Active() == false after Enable failure")
	}
	if got := backend.restoreCalls.Load(); got != 1 {
		t.Fatalf("restoreCalls = %d, want 1 rollback restore", got)
	}
	if got := backend.watchStarted.Load(); got != 0 {
		t.Fatalf("watchStarted = %d, want 0", got)
	}
}

func TestGammaControllerCloseIsIdempotent(t *testing.T) {
	backend := &fakeGammaBackend{}
	ctrl := newGammaController(backend, 50*time.Millisecond)

	if err := ctrl.Enable(nil); err != nil {
		t.Fatalf("Enable() error = %v", err)
	}
	ctrl.Close()
	ctrl.Close()
	if ctrl.Active() {
		t.Fatal("expected Active() == false after Close")
	}
	if got := backend.restoreCalls.Load(); got != 1 {
		t.Fatalf("restoreCalls = %d, want 1", got)
	}
	if err := ctrl.Enable(nil); err == nil {
		t.Fatal("expected error when calling Enable after Close")
	}
}
