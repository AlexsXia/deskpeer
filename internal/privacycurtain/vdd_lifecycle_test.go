package privacycurtain

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
)

type fakeVDDSession struct {
	stops atomic.Int32
}

func (f *fakeVDDSession) Stop() {
	f.stops.Add(1)
}

func TestVDDLifecycleDisableDuringInFlightStartNeverLeavesCurtainActive(t *testing.T) {
	var lc vddLifecycle
	started := make(chan struct{})
	release := make(chan struct{})
	sess := &fakeVDDSession{}

	errCh := make(chan error, 1)
	go func() {
		errCh <- lc.Enable(func() (stoppableSession, error) {
			close(started)
			<-release
			return sess, nil
		}, nil, nil)
	}()

	<-started
	// Remote peer disconnects while StartPrivacySession is still running.
	lc.Disable(nil)
	close(release)

	if err := <-errCh; err != nil {
		t.Fatalf("Enable returned unexpected error: %v", err)
	}
	if lc.Active() {
		t.Fatal("lifecycle must NOT remain active after Disable occurred during in-flight start")
	}
	if got := sess.stops.Load(); got != 1 {
		t.Fatalf("in-flight session Stop() calls = %d, want 1", got)
	}
}

func TestVDDLifecycleSerializesConcurrentEnablesWithoutLeakingSession(t *testing.T) {
	var lc vddLifecycle
	var starts atomic.Int32
	var sessions []*fakeVDDSession
	var mu sync.Mutex

	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = lc.Enable(func() (stoppableSession, error) {
				starts.Add(1)
				s := &fakeVDDSession{}
				mu.Lock()
				sessions = append(sessions, s)
				mu.Unlock()
				return s, nil
			}, nil, nil)
		}()
	}
	wg.Wait()

	if got := starts.Load(); got != 1 {
		t.Fatalf("concurrent Enables invoked startSession %d times, want 1", got)
	}
	if !lc.Active() {
		t.Fatal("expected lifecycle active")
	}
	lc.Disable(nil)
	if lc.Active() {
		t.Fatal("expected lifecycle inactive after Disable")
	}
	if sessions[0].stops.Load() != 1 {
		t.Fatalf("Stop() count = %d, want 1", sessions[0].stops.Load())
	}
}

func TestVDDLifecycleHotkeyFailureRollsBackSessionAndEscapeStopsOnce(t *testing.T) {
	var lc vddLifecycle
	sess := &fakeVDDSession{}
	err := lc.Enable(func() (stoppableSession, error) {
		return sess, nil
	}, func() error {
		return errors.New("hotkey window failed")
	}, nil)
	if err == nil {
		t.Fatal("expected hotkey error")
	}
	if lc.Active() {
		t.Fatal("lifecycle must be inactive after hotkey failure")
	}
	if sess.stops.Load() != 1 {
		t.Fatalf("expected rollback Stop() = 1, got %d", sess.stops.Load())
	}

	sess2 := &fakeVDDSession{}
	if err := lc.Enable(func() (stoppableSession, error) {
		return sess2, nil
	}, func() error { return nil }, nil); err != nil {
		t.Fatalf("Enable failed: %v", err)
	}
	if !lc.Escape() {
		t.Fatal("first Escape should return true")
	}
	if lc.Escape() {
		t.Fatal("second Escape should return false")
	}
	if lc.Active() || sess2.stops.Load() != 1 {
		t.Fatalf("after Escape active=%v stops=%d, want false/1", lc.Active(), sess2.stops.Load())
	}
}
