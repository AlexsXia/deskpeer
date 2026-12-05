package privacycurtain

import (
	"sync"
	"sync/atomic"
)

type stoppableSession interface {
	Stop()
}

// vddLifecycle coordinates Enable, Disable, and local-escape transitions for
// virtual-display privacy blackout so a Disable arriving while StartPrivacySession
// is still in-flight can never leave physical monitors blacked out after disconnect.
type vddLifecycle struct {
	opMu    sync.Mutex // serializes Start attempts so concurrent Enables never leak adapters
	mu      sync.Mutex
	gen     uint64
	active  atomic.Bool
	session stoppableSession
}

func (l *vddLifecycle) Active() bool {
	return l.active.Load()
}

func (l *vddLifecycle) CurrentGen() uint64 {
	l.mu.Lock()
	g := l.gen
	l.mu.Unlock()
	return g
}

// Enable runs startSession (outside l.mu so Disable never blocks) and commits
// the session only if no Disable/Escape occurred in the meantime. If a hotkey
// loop hook is provided and fails, Enable immediately stops the session.
func (l *vddLifecycle) Enable(
	startSession func() (stoppableSession, error),
	startHotkey func() error,
	stopHotkey func(),
) error {
	l.opMu.Lock()
	defer l.opMu.Unlock()

	l.mu.Lock()
	if l.active.Load() && l.session != nil {
		l.mu.Unlock()
		return nil
	}
	myGen := l.gen
	l.mu.Unlock()

	sess, err := startSession()
	if err != nil {
		return err
	}

	l.mu.Lock()
	if l.gen != myGen {
		l.mu.Unlock()
		if sess != nil {
			sess.Stop()
		}
		return nil
	}
	l.session = sess
	l.active.Store(true)
	l.mu.Unlock()

	if startHotkey != nil {
		if hkErr := startHotkey(); hkErr != nil {
			l.Disable(stopHotkey)
			return hkErr
		}
		l.mu.Lock()
		stale := l.gen != myGen
		l.mu.Unlock()
		if stale && stopHotkey != nil {
			stopHotkey()
		}
	}
	return nil
}

// Disable invalidates any in-flight Enable and stops any active session + hotkey loop.
func (l *vddLifecycle) Disable(stopHotkey func()) {
	l.mu.Lock()
	l.gen++
	sess := l.session
	l.session = nil
	l.active.Store(false)
	l.mu.Unlock()

	if sess != nil {
		sess.Stop()
	}
	if stopHotkey != nil {
		stopHotkey()
	}
}

// Escape transitions an active session to inactive on local hotkey press and
// stops the underlying session immediately. Returns true if an active session
// was escaped.
func (l *vddLifecycle) Escape() bool {
	l.mu.Lock()
	if !l.active.Load() && l.session == nil {
		l.mu.Unlock()
		return false
	}
	l.gen++
	sess := l.session
	l.session = nil
	l.active.Store(false)
	l.mu.Unlock()

	if sess != nil {
		sess.Stop()
	}
	return true
}
