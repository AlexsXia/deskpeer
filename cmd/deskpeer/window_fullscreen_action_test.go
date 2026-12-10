package main

import (
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeFullscreenWindow struct {
	mu                sync.Mutex
	destroyed         bool
	fullscreen        bool
	setFullScreenCall int
	lastSetFullScreen bool
	listeners         map[int]func()
	nextListenerID    int
	offCount          int
	syncLeaveOnExit   bool
}

func (f *fakeFullscreenWindow) IsDestroyed() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.destroyed
}

func (f *fakeFullscreenWindow) IsFullScreen() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.fullscreen
}

func (f *fakeFullscreenWindow) SetFullScreen(v bool) {
	f.mu.Lock()
	f.setFullScreenCall++
	f.lastSetFullScreen = v
	syncLeave := f.syncLeaveOnExit && !v
	if syncLeave {
		f.fullscreen = false
	}
	f.mu.Unlock()
	if syncLeave {
		f.emitLeaveFullScreen()
	}
}

func (f *fakeFullscreenWindow) OnLeaveFullScreen(fn func()) func() {
	f.mu.Lock()
	if f.listeners == nil {
		f.listeners = make(map[int]func())
	}
	id := f.nextListenerID
	f.nextListenerID++
	f.listeners[id] = fn
	f.mu.Unlock()
	return func() {
		f.mu.Lock()
		delete(f.listeners, id)
		f.offCount++
		f.mu.Unlock()
	}
}

func (f *fakeFullscreenWindow) emitLeaveFullScreen() {
	f.mu.Lock()
	f.fullscreen = false
	cbs := make([]func(), 0, len(f.listeners))
	for _, fn := range f.listeners {
		cbs = append(cbs, fn)
	}
	f.mu.Unlock()
	for _, fn := range cbs {
		fn()
	}
}

func TestRunAfterLeavingFullscreenRunsActionWithoutWindow(t *testing.T) {
	done := make(chan struct{})
	runAfterLeavingFullscreen(nil, func() { close(done) })
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("action did not run for a nil window")
	}
}

func TestRunAfterLeavingFullscreenIgnoresNilAction(t *testing.T) {
	runAfterLeavingFullscreen(nil, nil)
	runAfterLeavingFullscreenWindow(&fakeFullscreenWindow{fullscreen: true}, time.Second, nil)
}

func TestRunAfterLeavingFullscreenRunsImmediatelyWhenNotFullscreenOrDestroyed(t *testing.T) {
	for _, tc := range []struct {
		name string
		win  *fakeFullscreenWindow
	}{
		{name: "not fullscreen", win: &fakeFullscreenWindow{fullscreen: false}},
		{name: "destroyed fullscreen", win: &fakeFullscreenWindow{fullscreen: true, destroyed: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			runAfterLeavingFullscreenWindow(tc.win, time.Second, func() { called = true })
			if !called {
				t.Fatal("expected action to run synchronously")
			}
			if tc.win.setFullScreenCall != 0 {
				t.Fatalf("SetFullScreen called %d times, want 0", tc.win.setFullScreenCall)
			}
		})
	}
}

func TestRunAfterLeavingFullscreenWaitsForLeaveEventBeforeRunningAction(t *testing.T) {
	win := &fakeFullscreenWindow{fullscreen: true}
	done := make(chan struct{})
	runAfterLeavingFullscreenWindow(win, 2*time.Second, func() { close(done) })

	win.mu.Lock()
	calls := win.setFullScreenCall
	lastVal := win.lastSetFullScreen
	win.mu.Unlock()
	if calls != 1 || lastVal {
		t.Fatalf("SetFullScreen calls=%d last=%v, want calls=1 last=false", calls, lastVal)
	}

	select {
	case <-done:
		t.Fatal("action ran before OnLeaveFullScreen fired")
	case <-time.After(40 * time.Millisecond):
	}

	win.emitLeaveFullScreen()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("action did not run after OnLeaveFullScreen")
	}

	win.mu.Lock()
	offCount := win.offCount
	remaining := len(win.listeners)
	win.mu.Unlock()
	if offCount != 1 || remaining != 0 {
		t.Fatalf("offCount=%d remaining listeners=%d, want 1 and 0", offCount, remaining)
	}
}

func TestRunAfterLeavingFullscreenFallsBackAfterGraceTimeout(t *testing.T) {
	win := &fakeFullscreenWindow{fullscreen: true}
	done := make(chan struct{})
	runAfterLeavingFullscreenWindow(win, 40*time.Millisecond, func() { close(done) })

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("action did not run after grace timeout")
	}

	win.mu.Lock()
	offCount := win.offCount
	win.mu.Unlock()
	if offCount != 1 {
		t.Fatalf("offCount = %d, want 1", offCount)
	}
}

func TestRunAfterLeavingFullscreenDeduplicatesConcurrentRequestsForSameWindow(t *testing.T) {
	win := &fakeFullscreenWindow{fullscreen: true}
	var actionCalls atomic.Int32
	done := make(chan struct{}, 2)

	runAfterLeavingFullscreenWindow(win, time.Second, func() {
		actionCalls.Add(1)
		done <- struct{}{}
	})
	// Second close/hide request while transition is still in flight must be ignored.
	runAfterLeavingFullscreenWindow(win, time.Second, func() {
		actionCalls.Add(1)
		done <- struct{}{}
	})

	win.mu.Lock()
	calls := win.setFullScreenCall
	win.mu.Unlock()
	if calls != 1 {
		t.Fatalf("SetFullScreen calls = %d, want 1", calls)
	}

	win.emitLeaveFullScreen()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("first action did not complete")
	}
	select {
	case <-done:
		t.Fatal("duplicate action ran concurrently")
	case <-time.After(40 * time.Millisecond):
	}
	if got := actionCalls.Load(); got != 1 {
		t.Fatalf("actionCalls = %d, want 1", got)
	}

	// Once transition finishes, entering fullscreen again should allow a new request.
	win.mu.Lock()
	win.fullscreen = true
	win.syncLeaveOnExit = true
	win.mu.Unlock()

	runAfterLeavingFullscreenWindow(win, time.Second, func() {
		actionCalls.Add(1)
		done <- struct{}{}
	})
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("subsequent action after previous exit did not complete")
	}
	if got := actionCalls.Load(); got != 2 {
		t.Fatalf("actionCalls = %d, want 2", got)
	}
}

func TestRunAfterLeavingFullscreenHandlesDuplicateLeaveCallbacksUnderRace(t *testing.T) {
	win := &fakeFullscreenWindow{fullscreen: true}
	done := make(chan struct{})
	runAfterLeavingFullscreenWindow(win, time.Second, func() { close(done) })

	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			win.emitLeaveFullScreen()
		}()
	}
	wg.Wait()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("action did not complete after concurrent leave callbacks")
	}
}

func TestCloseAllSessionsResetsFullscreenChromeState(t *testing.T) {
	a := &app{
		fullscreenChromeWasFS:  true,
		fullscreenChromeHidden: true,
		fullscreenChromePeek:   true,
	}
	a.closeAllSessions()
	if a.fullscreenChromeWasFS || a.fullscreenChromeHidden || a.fullscreenChromePeek {
		t.Fatalf("expected closeAllSessions to reset fullscreen chrome state, got wasFS=%v hidden=%v peek=%v",
			a.fullscreenChromeWasFS, a.fullscreenChromeHidden, a.fullscreenChromePeek)
	}
}

func TestFullscreenClosePathsUseLeaveFullscreenGuard(t *testing.T) {
	for _, tc := range []struct {
		file string
		want string
	}{
		{file: "close_behavior.go", want: "runAfterLeavingFullscreen"},
		{file: "session_controller.go", want: "runAfterLeavingFullscreen"},
		{file: "session_manager.go", want: "runAfterLeavingFullscreen"},
	} {
		data, err := os.ReadFile(tc.file)
		if err != nil {
			t.Fatalf("read %s: %v", tc.file, err)
		}
		if !strings.Contains(string(data), tc.want) {
			t.Fatalf("%s does not guard hide/close with %s", tc.file, tc.want)
		}
	}
}
