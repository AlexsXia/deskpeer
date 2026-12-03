//go:build windows

package privacycurtain

import "testing"

func TestWindowsMagCursorLifecycle(t *testing.T) {
	var initCalls, uninitCalls int
	var showCalls []bool
	cur := windowsMagCursor{
		availableFn: func() bool { return true },
		initFn: func() bool {
			initCalls++
			return true
		},
		showFn: func(show bool) bool {
			showCalls = append(showCalls, show)
			return true
		},
		uninitFn: func() {
			uninitCalls++
		},
	}

	cur.hide()
	if !cur.initialized || !cur.hidden || initCalls != 1 {
		t.Fatalf("after hide: initialized=%v hidden=%v initCalls=%d", cur.initialized, cur.hidden, initCalls)
	}
	cur.reassert()
	cur.restore()
	cur.restore() // idempotent

	if cur.initialized || cur.hidden || uninitCalls != 1 {
		t.Fatalf("after restore: initialized=%v hidden=%v uninitCalls=%d", cur.initialized, cur.hidden, uninitCalls)
	}
	if len(showCalls) != 3 || showCalls[0] || showCalls[1] || !showCalls[2] {
		t.Fatalf("showCalls = %v, want [false false true]", showCalls)
	}
}

func TestWindowsMagCursorGracefulWhenUnavailableOrInitFails(t *testing.T) {
	unavail := windowsMagCursor{
		availableFn: func() bool { return false },
		initFn:      func() bool { t.Fatal("initFn must not run when unavailable"); return false },
		showFn:      func(bool) bool { t.Fatal("showFn must not run when unavailable"); return false },
		uninitFn:    func() { t.Fatal("uninitFn must not run when unavailable") },
	}
	unavail.hide()
	unavail.reassert()
	unavail.restore()

	initFail := windowsMagCursor{
		availableFn: func() bool { return true },
		initFn:      func() bool { return false },
		showFn:      func(bool) bool { t.Fatal("showFn must not run when init fails"); return false },
		uninitFn:    func() { t.Fatal("uninitFn must not run when init fails") },
	}
	initFail.hide()
	initFail.reassert()
	initFail.restore()
}
