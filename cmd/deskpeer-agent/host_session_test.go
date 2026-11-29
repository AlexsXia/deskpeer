package main

import (
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"syngnat.top/deskpeer/internal/hostsession"
	"syngnat.top/deskpeer/internal/unattended"
)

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
