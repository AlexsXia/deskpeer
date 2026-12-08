package privacycurtain

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestWinCurtainCoreConcurrentEnableDisableSerializesAndNeverOrphans(t *testing.T) {
	core := &winCurtainCore{disableTimeout: 200 * time.Millisecond}

	var (
		liveMu    sync.Mutex
		liveHWNDs = make(map[uintptr]chan struct{})
		nextHWND  atomic.Uintptr
	)

	postClose := func(hwnd uintptr) {
		liveMu.Lock()
		ch := liveHWNDs[hwnd]
		liveMu.Unlock()
		if ch != nil {
			select {
			case ch <- struct{}{}:
			default:
			}
		}
	}

	enable := func(dropCloseMsg bool, failCreate bool) error {
		core.opMu.Lock()
		defer core.opMu.Unlock()

		alreadyActive, myGen, done := core.beginEnableLocked(postClose)
		if alreadyActive {
			return nil
		}

		ready := make(chan error, 1)
		go func() {
			defer close(done)
			if core.isStaleGen(myGen) {
				core.onLoopExit(0, done)
				ready <- ErrCanceled
				return
			}
			if failCreate {
				core.onLoopExit(0, done)
				ready <- errors.New("simulated create failure")
				return
			}
			hwnd := nextHWND.Add(1)
			closeCh := make(chan struct{}, 1)
			liveMu.Lock()
			liveHWNDs[hwnd] = closeCh
			liveMu.Unlock()
			defer func() {
				liveMu.Lock()
				delete(liveHWNDs, hwnd)
				liveMu.Unlock()
				core.onLoopExit(hwnd, done)
			}()

			if !core.commitLoop(myGen, hwnd, done) {
				ready <- ErrCanceled
				return
			}
			ready <- nil

			// Simulate Win32 message loop with WM_CLOSE and periodic WM_TIMER self-destruct check.
			ticker := time.NewTicker(5 * time.Millisecond)
			defer ticker.Stop()
			for {
				select {
				case <-closeCh:
					if !dropCloseMsg {
						return
					}
				case <-ticker.C:
					if core.isStaleGen(myGen) {
						return
					}
				}
			}
		}()

		err := <-ready
		if err != nil {
			core.failEnable(done)
			return err
		}
		return nil
	}

	disable := func() {
		core.mu.Lock()
		core.gen++
		core.stopping = true
		core.mu.Unlock()

		core.opMu.Lock()
		defer core.opMu.Unlock()
		core.disableLocked(postClose)
	}

	// Hammer concurrent Enable/Disable calls including dropped WM_CLOSE and failures.
	var wg sync.WaitGroup
	for g := 0; g < 12; g++ {
		g := g
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 15; i++ {
				switch (g + i) % 4 {
				case 0:
					_ = enable(false, false)
				case 1:
					_ = enable(true, false) // WM_CLOSE dropped -> relies on WM_TIMER gen check
				case 2:
					_ = enable(false, true) // simulated failure
				default:
					disable()
				}
			}
		}()
	}
	wg.Wait()

	// Final Disable must leave ZERO orphaned HWNDs and clean state.
	disable()

	liveMu.Lock()
	remaining := len(liveHWNDs)
	liveMu.Unlock()
	if remaining != 0 {
		t.Fatalf("orphaned curtain HWNDs remained after final Disable: %d", remaining)
	}
	if core.active.Load() {
		t.Fatal("core.active remained true after final Disable")
	}
}

func TestWinCurtainCoreDisableTimeoutPreservesStateAndSelfDestructsStaleGen(t *testing.T) {
	core := &winCurtainCore{disableTimeout: 30 * time.Millisecond}

	core.opMu.Lock()
	already, myGen, done := core.beginEnableLocked(nil)
	if already {
		t.Fatal("unexpected alreadyActive")
	}
	const primaryHWND uintptr = 0x1001
	if !core.commitLoop(myGen, primaryHWND, done) {
		t.Fatal("commitLoop failed for fresh generation")
	}
	core.opMu.Unlock()

	// Disable times out while the loop has NOT exited yet.
	core.opMu.Lock()
	timedOut := core.disableLocked(nil)
	core.opMu.Unlock()
	if !timedOut {
		t.Fatal("expected disableLocked to report timeout when loop hasn't exited")
	}

	// CRITICAL INVARIANT: on timeout, stopping/hwnd/done must NOT be cleared,
	// and gen must already be bumped so the loop self-destructs on next timer tick.
	core.mu.Lock()
	stopping := core.stopping
	trackedHWND := core.hwnd
	trackedDone := core.done
	core.mu.Unlock()
	if !stopping || trackedHWND != primaryHWND || trackedDone != done {
		t.Fatalf("Disable timeout cleared live loop tracking: stopping=%v hwnd=0x%x doneMatch=%v", stopping, trackedHWND, trackedDone == done)
	}
	if !core.isStaleGen(myGen) {
		t.Fatal("expected myGen to be stale immediately after Disable timeout")
	}

	// When the loop wakes on WM_TIMER, sees isStaleGen(myGen), self-destructs and exits:
	core.onLoopExit(primaryHWND, done)
	close(done)

	core.mu.Lock()
	if core.stopping || core.hwnd != 0 || core.done != nil || core.active.Load() {
		core.mu.Unlock()
		t.Fatalf("onLoopExit did not clean up after delayed self-destruct: stopping=%v hwnd=0x%x done=%v active=%v", core.stopping, core.hwnd, core.done != nil, core.active.Load())
	}
	core.mu.Unlock()
}

func TestWinCurtainCoreEnableErrorDoesNotClobberNewerLoop(t *testing.T) {
	core := &winCurtainCore{}
	staleDone := make(chan struct{})

	core.opMu.Lock()
	_, myGen, activeDone := core.beginEnableLocked(nil)
	if !core.commitLoop(myGen, 0x2002, activeDone) {
		t.Fatal("commitLoop failed")
	}
	core.opMu.Unlock()

	// Stale Enable error from an older done channel must NOT zero active hwnd/state.
	core.failEnable(staleDone)

	core.mu.Lock()
	if core.hwnd != 0x2002 || core.done != activeDone || !core.active.Load() {
		core.mu.Unlock()
		t.Fatalf("stale failEnable clobbered active loop: hwnd=0x%x active=%v", core.hwnd, core.active.Load())
	}
	core.mu.Unlock()
}
