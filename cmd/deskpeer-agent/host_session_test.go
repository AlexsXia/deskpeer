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
	s := &liveSession{id: "session-1", controllerID: "controller-1", agent: a, hostStartedAt: time.Now().UTC()}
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
