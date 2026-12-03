package main

import (
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"syngnat.top/deskpeer/internal/hostsession"
	"syngnat.top/deskpeer/internal/unattended"
)

type fakeCurtain struct {
	mu           sync.Mutex
	active       bool
	enableErr    error
	enableCalls  int
	disableCalls int
	escapeFn     func()
}

func (f *fakeCurtain) Enable(onLocalEscape func()) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.enableCalls++
	if f.enableErr != nil {
		return f.enableErr
	}
	f.active = true
	f.escapeFn = onLocalEscape
	return nil
}

func (f *fakeCurtain) Disable() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.disableCalls++
	f.active = false
	f.escapeFn = nil
}

func (f *fakeCurtain) Active() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.active
}

func (f *fakeCurtain) Close() {
	f.Disable()
}

func (f *fakeCurtain) triggerEscape() {
	f.mu.Lock()
	cb := f.escapeFn
	f.active = false
	f.mu.Unlock()
	if cb != nil {
		cb()
	}
}

func TestPublishHostPresenceAndClear(t *testing.T) {
	path := filepath.Join(t.TempDir(), "host-session.json")
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	a := &agent{hostStatePath: path, log: logger}
	s := &liveSession{id: "session-1", controllerID: "controller-1", agent: a}
	s.hostStartedAt.Store(time.Now().UTC().Unix())
	s.publishHostPresence()
	state, err := hostsession.LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if !state.Active || state.SessionID != "session-1" || state.ControllerID != "controller-1" || state.Transport != "p2p" {
		t.Fatalf("host state = %#v", state)
	}

	other := &liveSession{id: "session-2", agent: a}
	a.sessionClosed(other)
	if _, err := hostsession.LoadState(path); err != nil {
		t.Fatalf("closing another session cleared state: %v", err)
	}

	a.current = s
	a.sessionClosed(s)
	if _, err := hostsession.LoadState(path); err == nil {
		t.Fatal("closing the active session left state behind")
	}
}

func TestEndSessionIgnoresDifferentSession(t *testing.T) {
	a := &agent{gate: unattended.NewGate(), pending: make(map[string]*pendingApproval)}
	current := &liveSession{id: "new", agent: a, done: make(chan struct{})}
	a.current = current
	a.endSession("old")
	if a.current != current {
		t.Fatal("stale session.end closed the current session")
	}
}

func TestPersistentPrivacyCurtainAutoEnablesEscapesAndClearsOnClose(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "host-session.json")
	policyPath := filepath.Join(dir, "host-policy.json")
	if err := hostsession.SavePolicy(policyPath, hostsession.Policy{PrivacyCurtain: true}); err != nil {
		t.Fatal(err)
	}
	curtain := &fakeCurtain{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	a := &agent{
		hostStatePath:  statePath,
		hostPolicyPath: policyPath,
		curtain:        curtain,
		log:            logger,
	}
	s := &liveSession{
		id:           "session-privacy",
		controllerID: "ctrl-1",
		agent:        a,
		done:         make(chan struct{}),
	}
	a.current = s
	s.startHostPresence()

	if !curtain.Active() || curtain.enableCalls != 1 {
		t.Fatalf("expected curtain active with 1 enable call, active=%v calls=%d", curtain.Active(), curtain.enableCalls)
	}
	state, err := hostsession.LoadState(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if !state.PrivacyCurtain {
		t.Fatalf("expected published PrivacyCurtain=true, got %#v", state)
	}

	curtain.triggerEscape()
	state, err = hostsession.LoadState(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if state.PrivacyCurtain {
		t.Fatalf("expected PrivacyCurtain=false after local escape, got %#v", state)
	}
	policy, err := hostsession.LoadPolicy(policyPath)
	if err != nil {
		t.Fatal(err)
	}
	if !policy.PrivacyCurtain {
		t.Fatal("local escape must preserve persistent PrivacyCurtain policy")
	}

	close(s.done)
	a.sessionClosed(s)
	if curtain.disableCalls == 0 {
		t.Fatal("expected sessionClosed to disable privacy curtain")
	}
}

func TestPrivacyCurtainEnableFailureKeepsStateFalseAndAudits(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "host-session.json")
	policyPath := filepath.Join(dir, "host-policy.json")
	if err := hostsession.SavePolicy(policyPath, hostsession.Policy{PrivacyCurtain: true}); err != nil {
		t.Fatal(err)
	}
	curtain := &fakeCurtain{enableErr: errors.New("unsupported OS")}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	a := &agent{
		hostStatePath:  statePath,
		hostPolicyPath: policyPath,
		curtain:        curtain,
		log:            logger,
	}
	s := &liveSession{
		id:           "session-fail",
		controllerID: "ctrl-1",
		agent:        a,
		done:         make(chan struct{}),
	}
	a.current = s
	s.startHostPresence()
	close(s.done)

	state, err := hostsession.LoadState(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if state.PrivacyCurtain {
		t.Fatalf("expected PrivacyCurtain=false on enable error, got %#v", state)
	}
	if len(state.AuditEvents) == 0 {
		t.Fatal("expected failure audit event")
	}
}

func TestEndSessionDisablesPrivacyCurtain(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "host-session.json")
	policyPath := filepath.Join(dir, "host-policy.json")
	if err := hostsession.SavePolicy(policyPath, hostsession.Policy{PrivacyCurtain: true}); err != nil {
		t.Fatal(err)
	}
	curtain := &fakeCurtain{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	a := &agent{
		hostStatePath:  statePath,
		hostPolicyPath: policyPath,
		curtain:        curtain,
		log:            logger,
		gate:           unattended.NewGate(),
		pending:        make(map[string]*pendingApproval),
	}
	s := &liveSession{
		id:           "session-end-curtain",
		controllerID: "ctrl-mobile",
		agent:        a,
		done:         make(chan struct{}),
	}
	a.current = s
	s.startHostPresence()

	if !curtain.Active() {
		t.Fatal("expected curtain active before endSession")
	}
	// endSession clears a.current before calling s.close() -> sessionClosed(s).
	// Privacy curtain must still be disabled cleanly.
	a.endSession(s.id)
	if curtain.Active() || curtain.disableCalls == 0 {
		t.Fatalf("expected endSession to disable privacy curtain, active=%v disableCalls=%d", curtain.Active(), curtain.disableCalls)
	}
}

type blockingCurtain struct {
	fakeCurtain
	entering chan struct{}
	release  chan struct{}
}

func (b *blockingCurtain) Enable(onLocalEscape func()) error {
	if b.entering != nil {
		close(b.entering)
	}
	if b.release != nil {
		<-b.release
	}
	return b.fakeCurtain.Enable(onLocalEscape)
}

func TestApplyPrivacyCurtainDoesNotStickWhenSessionClosedDuringEnable(t *testing.T) {
	curtain := &blockingCurtain{
		entering: make(chan struct{}),
		release:  make(chan struct{}),
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	a := &agent{
		curtain: curtain,
		log:     logger,
		gate:    unattended.NewGate(),
		pending: make(map[string]*pendingApproval),
	}
	s := &liveSession{
		id:           "session-race",
		controllerID: "ctrl-1",
		agent:        a,
		done:         make(chan struct{}),
	}
	a.current = s

	done := make(chan struct{})
	go func() {
		defer close(done)
		a.applyPrivacyCurtain(s, true, true)
	}()

	<-curtain.entering
	a.endSession(s.id)
	close(curtain.release)
	<-done

	if curtain.Active() {
		t.Fatal("expected privacy curtain not to remain active after session closed during Enable")
	}
}

func TestShouldAttemptAutoUnlock(t *testing.T) {
	if shouldAttemptAutoUnlock(hostsession.Policy{AutoUnlock: false}, true, "ctrl-1") {
		t.Fatal("should not unlock when policy.AutoUnlock is false")
	}
	if shouldAttemptAutoUnlock(hostsession.Policy{AutoUnlock: true}, false, "ctrl-1") {
		t.Fatal("should not unlock when session is not trusted")
	}
	if shouldAttemptAutoUnlock(hostsession.Policy{AutoUnlock: true}, true, "guest-abc") {
		t.Fatal("should not unlock for guest controller")
	}
	if shouldAttemptAutoUnlock(hostsession.Policy{AutoUnlock: true}, true, "") {
		t.Fatal("should not unlock with empty controller ID")
	}
	if !shouldAttemptAutoUnlock(hostsession.Policy{AutoUnlock: true}, true, "dev-iphone-1") {
		t.Fatal("expected auto-unlock allowed for trusted same-account controller when enabled")
	}
}

func TestTakeSessionAutoUnlockTrusted(t *testing.T) {
	a := &agent{
		pending: map[string]*pendingApproval{
			"sess-trusted": {
				controllerID: "dev-phone-1",
				trusted:      true,
			},
			"sess-guest": {
				controllerID: "guest-123",
				trusted:      false,
			},
		},
	}
	a.markSessionAutoUnlockTrusted("sess-unattended", "dev-mac-1")
	a.markSessionAutoUnlockTrusted("sess-guest-unattended", "guest-999")

	if !a.takeSessionAutoUnlockTrusted("sess-trusted", "dev-phone-1") {
		t.Fatal("expected pending trusted session to be recognized")
	}
	if a.takeSessionAutoUnlockTrusted("sess-trusted", "wrong-ctrl") {
		t.Fatal("mismatched controller must not inherit trusted flag")
	}
	if a.takeSessionAutoUnlockTrusted("sess-guest", "guest-123") {
		t.Fatal("guest pending session must never be trusted")
	}
	if !a.takeSessionAutoUnlockTrusted("sess-unattended", "dev-mac-1") {
		t.Fatal("expected same-account unattended session to be trusted for auto-unlock")
	}
	if a.takeSessionAutoUnlockTrusted("sess-unattended", "dev-mac-1") {
		t.Fatal("expected autoUnlockTrusted entry to be consumed on take")
	}
	if a.takeSessionAutoUnlockTrusted("sess-guest-unattended", "guest-999") {
		t.Fatal("guest controller must not be marked auto-unlock trusted")
	}
}

func TestAutoLockOnDisconnectLocksAfterCurtainDisable(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "host-session.json")
	policyPath := filepath.Join(dir, "host-policy.json")
	if err := hostsession.SavePolicy(policyPath, hostsession.Policy{
		PrivacyCurtain:       true,
		AutoLockOnDisconnect: true,
	}); err != nil {
		t.Fatal(err)
	}

	curtain := &fakeCurtain{}
	var lockCalls int
	var curtainActiveAtLock bool
	a := &agent{
		hostStatePath:  statePath,
		hostPolicyPath: policyPath,
		curtain:        curtain,
		log:            slog.New(slog.NewTextHandler(io.Discard, nil)),
		lockScreen: func() error {
			lockCalls++
			curtainActiveAtLock = curtain.Active()
			return nil
		},
	}

	// Never-started session (hostStartedAt.IsZero()) must not trigger auto-lock.
	unstarted := &liveSession{id: "sess-unstarted", agent: a, done: make(chan struct{})}
	a.current = unstarted
	close(unstarted.done)
	a.sessionClosed(unstarted)
	if lockCalls != 0 {
		t.Fatalf("unstarted session triggered %d lock calls, want 0", lockCalls)
	}

	// Established session with PrivacyCurtain + AutoLockOnDisconnect disables curtain before locking.
	s := &liveSession{id: "sess-lock", controllerID: "ctrl-1", agent: a, done: make(chan struct{})}
	a.current = s
	s.startHostPresence()
	if !curtain.Active() {
		t.Fatal("expected curtain active")
	}
	close(s.done)
	a.sessionClosed(s)
	if lockCalls != 1 {
		t.Fatalf("lockCalls = %d, want 1", lockCalls)
	}
	if curtain.Active() || curtainActiveAtLock {
		t.Fatalf("expected curtain disabled before lock (active=%v atLock=%v)", curtain.Active(), curtainActiveAtLock)
	}

	// If another session is still active, closing an older session must not lock.
	other := &liveSession{id: "sess-old", agent: a}
	other.hostStartedAt.Store(time.Now().UTC().Unix())
	active := &liveSession{id: "sess-new", agent: a}
	active.hostStartedAt.Store(time.Now().UTC().Unix())
	a.current = active
	a.sessionClosed(other)
	if lockCalls != 1 {
		t.Fatalf("stale session close triggered lockCalls = %d, want 1", lockCalls)
	}

	// Disabled policy must not lock.
	if err := hostsession.SavePolicy(policyPath, hostsession.Policy{AutoLockOnDisconnect: false}); err != nil {
		t.Fatal(err)
	}
	a.sessionClosed(active)
	if lockCalls != 1 {
		t.Fatalf("disabled policy triggered lockCalls = %d, want 1", lockCalls)
	}
}
