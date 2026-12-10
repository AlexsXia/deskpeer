package main

import (
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"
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
	runAfterLeavingFullscreenWindow(&fakeFullscreenWindow{fullscreen: true}, time.Second, nil, nil)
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
			dispatched := false
			runAfterLeavingFullscreenWindow(tc.win, time.Second, func(fn func()) {
				dispatched = true
				fn()
			}, func() { called = true })
			if !called {
				t.Fatal("expected action to run synchronously")
			}
			if dispatched {
				t.Fatal("non-fullscreen or destroyed path must run action directly without async dispatch")
			}
			if tc.win.setFullScreenCall != 0 {
				t.Fatalf("SetFullScreen called %d times, want 0", tc.win.setFullScreenCall)
			}
		})
	}
}

func TestRunAfterLeavingFullscreenWaitsForLeaveEventAndDispatchesOnMain(t *testing.T) {
	win := &fakeFullscreenWindow{fullscreen: true}
	var dispatchCalls atomic.Int32
	done := make(chan struct{})
	runAfterLeavingFullscreenWindow(win, 2*time.Second, func(fn func()) {
		dispatchCalls.Add(1)
		fn()
	}, func() { close(done) })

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

	if got := dispatchCalls.Load(); got != 1 {
		t.Fatalf("dispatchCalls = %d, want 1", got)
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
	runAfterLeavingFullscreenWindow(win, 40*time.Millisecond, nil, func() { close(done) })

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

	runAfterLeavingFullscreenWindow(win, time.Second, nil, func() {
		actionCalls.Add(1)
		done <- struct{}{}
	})
	// Second close/hide request while transition is still in flight must be ignored.
	runAfterLeavingFullscreenWindow(win, time.Second, nil, func() {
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

	runAfterLeavingFullscreenWindow(win, time.Second, nil, func() {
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
	runAfterLeavingFullscreenWindow(win, time.Second, nil, func() { close(done) })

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

func TestHideMainWindowToTrayCancelsWhenReshownOrApprovalOpensDuringFullscreenExit(t *testing.T) {
	cases := []struct {
		name      string
		mutate    func(a *app)
		wantHides int32
	}{
		{
			name:      "normal completion hides to tray",
			mutate:    func(*app) {},
			wantHides: 1,
		},
		{
			name:      "showMainWindow during transition cancels hide",
			mutate:    func(a *app) { a.showMainWindow() },
			wantHides: 0,
		},
		{
			name:      "hostApprovalOpen during transition cancels hide",
			mutate:    func(a *app) { a.hostApprovalOpen = true },
			wantHides: 0,
		},
		{
			name:      "closeToTray turned off during transition cancels hide",
			mutate:    func(a *app) { a.closeToTray = false },
			wantHides: 0,
		},
		{
			name:      "quitting during transition cancels hide",
			mutate:    func(a *app) { a.quitting.Store(true) },
			wantHides: 0,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			win := &fakeFullscreenWindow{fullscreen: true}
			var hides atomic.Int32
			dispatched := make(chan struct{})
			a := &app{
				closeToTray:  true,
				hideToTrayFn: func() { hides.Add(1) },
			}
			a.hideMainWindowToTrayWith(win, time.Second, func(fn func()) {
				fn()
				close(dispatched)
			})
			tc.mutate(a)
			win.emitLeaveFullScreen()
			select {
			case <-dispatched:
			case <-time.After(time.Second):
				t.Fatal("timed out waiting for dispatched hide callback")
			}
			if got := hides.Load(); got != tc.wantHides {
				t.Fatalf("hideToTray calls = %d, want %d", got, tc.wantHides)
			}
		})
	}
}

func TestHandleSessionWindowCloseFullscreenDetachesBeforeDestroyAndIgnoresStaleOnClosed(t *testing.T) {
	oldWin := new(mygo.Window)
	newWin := new(mygo.Window)
	fakeFS := &fakeFullscreenWindow{fullscreen: true}

	a := &app{
		sessions:               []*controllerSession{{id: "s1"}},
		activeSessionID:        "s1",
		fullscreenChromeWasFS:  true,
		fullscreenChromeHidden: true,
		fullscreenChromePeek:   true,
	}
	a.session = a.sessions[0]
	a.sessionWin.Store(oldWin)
	a.sessionWinFocused.Store(true)

	destroyed := make(chan struct{})
	ev := &mygo.CloseEvent{}
	a.handleSessionWindowCloseWith(fakeFS, ev, nil, func() {
		if a.sessionWin.CompareAndSwap(oldWin, nil) {
			a.sessionWinFocused.Store(false)
			a.closeAllSessions()
		}
	}, time.Second, nil, func() { close(destroyed) })

	if !ev.DefaultPrevented() {
		t.Fatal("expected CloseEvent to be prevented while leaving fullscreen")
	}
	if got := a.sessionWin.Load(); got != nil {
		t.Fatalf("expected dying fullscreen sessionWin to be detached immediately, got %p", got)
	}
	if len(a.sessions) != 0 || a.session != nil {
		t.Fatalf("expected session torn down immediately on fullscreen close, got len=%d session=%v", len(a.sessions), a.session)
	}

	// Simulate a brand-new session window opening and entering fullscreen while oldWin is still finishing its exit animation.
	newSession := &controllerSession{id: "s2"}
	a.sessions = []*controllerSession{newSession}
	a.session = newSession
	a.activeSessionID = "s2"
	a.sessionWin.Store(newWin)
	a.sessionWinFocused.Store(true)
	a.fullscreenChromeWasFS = true
	a.fullscreenChromeHidden = true

	// Now oldWin finishes leaving fullscreen, destroys, and fires OnClosed.
	fakeFS.emitLeaveFullScreen()
	select {
	case <-destroyed:
	case <-time.After(time.Second):
		t.Fatal("old fullscreen window was not destroyed after OnLeaveFullScreen")
	}
	a.handleSessionWindowClosed(oldWin)

	if got := a.sessionWin.Load(); got != newWin {
		t.Fatalf("stale OnClosed replaced active sessionWin: got %p, want %p", got, newWin)
	}
	if !a.sessionWinFocused.Load() {
		t.Fatal("stale OnClosed cleared focus state of the new session window")
	}
	if !a.fullscreenChromeWasFS || !a.fullscreenChromeHidden {
		t.Fatalf("stale OnClosed reset fullscreen chrome state of the new session window: wasFS=%v hidden=%v",
			a.fullscreenChromeWasFS, a.fullscreenChromeHidden)
	}
	if len(a.sessions) != 1 || a.session != newSession {
		t.Fatalf("stale OnClosed tore down the new session: len=%d session=%v", len(a.sessions), a.session)
	}

	// Closing the active window itself should still clean up everything.
	a.handleSessionWindowClosed(newWin)
	if a.sessionWin.Load() != nil || a.sessionWinFocused.Load() || a.fullscreenChromeWasFS || a.fullscreenChromeHidden || len(a.sessions) != 0 {
		t.Fatalf("active OnClosed did not clean up session window state: win=%v focused=%v wasFS=%v hidden=%v sessions=%d",
			a.sessionWin.Load(), a.sessionWinFocused.Load(), a.fullscreenChromeWasFS, a.fullscreenChromeHidden, len(a.sessions))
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
		{file: "close_behavior.go", want: "hideMainWindowToTray"},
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
