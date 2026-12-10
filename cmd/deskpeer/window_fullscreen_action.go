package main

import (
	"sync"
	"time"

	"github.com/egoist/mygo"
)

// fullscreenExitGrace bounds how long a hide/close waits for macOS to finish
// leaving full screen. The system animation is well under this; the bound only
// keeps a broken transition from stranding a hidden or destroyed window.
const fullscreenExitGrace = 2 * time.Second

type fullscreenWindow interface {
	IsDestroyed() bool
	IsFullScreen() bool
	SetFullScreen(bool)
	OnLeaveFullScreen(func()) func()
}

var (
	pendingFullscreenExitMu sync.Mutex
	pendingFullscreenExit   = map[fullscreenWindow]struct{}{}
)

// runAfterLeavingFullscreen runs action once win has left macOS full screen.
//
// Hiding or closing an NSWindow while it still owns a fullscreen space leaves
// an empty black fullscreen space behind: AppKit tears the space down when the
// window finishes the exit transition, but the window is gone before that when
// it is hidden or closed mid-fullscreen. Callers therefore exit full screen
// first and defer the hide/close to the leave-full-screen callback, dispatching
// the deferred action back onto the UI main thread via mygo.RunOnMain without
// triggering an extra redraw on non-fullscreen paths.
func runAfterLeavingFullscreen(win *mygo.Window, action func()) {
	if win == nil {
		if action != nil {
			action()
		}
		return
	}
	runAfterLeavingFullscreenWindow(win, fullscreenExitGrace, mygo.RunOnMain, action)
}

func runAfterLeavingFullscreenWindow(win fullscreenWindow, grace time.Duration, dispatch func(func()), action func()) {
	if action == nil {
		return
	}
	if win == nil || win.IsDestroyed() || !win.IsFullScreen() {
		action()
		return
	}
	pendingFullscreenExitMu.Lock()
	if _, busy := pendingFullscreenExit[win]; busy {
		pendingFullscreenExitMu.Unlock()
		return
	}
	pendingFullscreenExit[win] = struct{}{}
	pendingFullscreenExitMu.Unlock()

	left := make(chan struct{})
	var once sync.Once
	off := win.OnLeaveFullScreen(func() {
		once.Do(func() { close(left) })
	})
	win.SetFullScreen(false)
	go func() {
		defer func() {
			pendingFullscreenExitMu.Lock()
			delete(pendingFullscreenExit, win)
			pendingFullscreenExitMu.Unlock()
		}()
		timer := time.NewTimer(grace)
		defer timer.Stop()
		select {
		case <-left:
		case <-timer.C:
		}
		if off != nil {
			off()
		}
		if dispatch != nil {
			dispatch(action)
			return
		}
		action()
	}()
}
