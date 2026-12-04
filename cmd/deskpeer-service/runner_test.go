package main

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeSessionSource struct {
	mu sync.RWMutex
	id uint32
	ok bool
}

func (s *fakeSessionSource) ActiveSession() (uint32, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.id, s.ok, nil
}

func (s *fakeSessionSource) set(id uint32, ok bool) {
	s.mu.Lock()
	s.id = id
	s.ok = ok
	s.mu.Unlock()
}

type fakeChild struct {
	done   chan struct{}
	once   sync.Once
	killed atomic.Bool
}

func newFakeChild() *fakeChild {
	return &fakeChild{done: make(chan struct{})}
}

func (c *fakeChild) Done() <-chan struct{} { return c.done }

func (c *fakeChild) Kill() error {
	c.once.Do(func() {
		c.killed.Store(true)
		close(c.done)
	})
	return nil
}

func (c *fakeChild) exit() {
	c.once.Do(func() { close(c.done) })
}

type fakeLauncher struct {
	launches chan uint32
	mu       sync.Mutex
	children []*fakeChild
}

func (l *fakeLauncher) Launch(sessionID uint32) (childProcess, error) {
	child := newFakeChild()
	l.mu.Lock()
	l.children = append(l.children, child)
	l.mu.Unlock()
	l.launches <- sessionID
	return child, nil
}

func (l *fakeLauncher) last() *fakeChild {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.children[len(l.children)-1]
}

func waitLaunch(t *testing.T, ch <-chan uint32, want uint32) {
	t.Helper()
	select {
	case got := <-ch:
		if got != want {
			t.Fatalf("session = %d, want %d", got, want)
		}
	case <-time.After(time.Second):
		t.Fatalf("timed out waiting for session %d", want)
	}
}

func waitKilled(t *testing.T, child *fakeChild) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if child.killed.Load() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("child was not killed")
}

func TestSessionRunnerLifecycle(t *testing.T) {
	source := &fakeSessionSource{}
	launcher := &fakeLauncher{launches: make(chan uint32, 8)}
	r := &sessionRunner{
		source:       source,
		launcher:     launcher,
		log:          slog.New(slog.NewTextHandler(io.Discard, nil)),
		pollInterval: 5 * time.Millisecond,
		restartDelay: 20 * time.Millisecond,
	}
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan struct{})
	go func() {
		r.Run(ctx)
		close(finished)
	}()
	source.set(1, true)
	waitLaunch(t, launcher.launches, 1)
	first := launcher.last()

	select {
	case sid := <-launcher.launches:
		t.Fatalf("unexpected duplicate launch in session %d", sid)
	case <-time.After(40 * time.Millisecond):
	}

	source.set(2, true)
	waitLaunch(t, launcher.launches, 2)
	waitKilled(t, first)
	second := launcher.last()

	second.exit()
	waitLaunch(t, launcher.launches, 2)
	third := launcher.last()
	if third == second {
		t.Fatal("exited child was reused")
	}

	cancel()
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("runner did not stop")
	}
}

func TestSessionRunnerRestartsOnConfigOrAgentChange(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "service-agent.json")
	agentPath := filepath.Join(dir, "deskpeer-agent.exe")
	if err := os.WriteFile(cfgPath, []byte(`{"url":"https://43.139.148.5"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(agentPath, []byte("binary-v1"), 0o700); err != nil {
		t.Fatal(err)
	}

	source := &fakeSessionSource{id: 1, ok: true}
	launcher := &fakeLauncher{launches: make(chan uint32, 8)}
	r := &sessionRunner{
		source:       source,
		launcher:     launcher,
		log:          slog.New(slog.NewTextHandler(io.Discard, nil)),
		pollInterval: 5 * time.Millisecond,
		restartDelay: 20 * time.Millisecond,
		configPath:   cfgPath,
		agentPath:    agentPath,
	}
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan struct{})
	go func() {
		r.Run(ctx)
		close(finished)
	}()
	defer func() {
		cancel()
		<-finished
	}()

	waitLaunch(t, launcher.launches, 1)
	first := launcher.last()

	// Modifying configPath restarts the running child.
	if err := os.WriteFile(cfgPath, []byte(`{"url":"https://43.139.148.5","device_name":"PC"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	waitKilled(t, first)
	waitLaunch(t, launcher.launches, 1)
	second := launcher.last()

	// Modifying agentPath also restarts the running child.
	if err := os.WriteFile(agentPath, []byte("binary-v2-longer"), 0o700); err != nil {
		t.Fatal(err)
	}
	waitKilled(t, second)
	waitLaunch(t, launcher.launches, 1)
}

func TestSessionRunnerBacksOffOnRapidExitAndResetsOnSessionUpdate(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "service-agent.json")
	sessionPath := filepath.Join(dir, "service-session.json")
	if err := os.WriteFile(cfgPath, []byte(`{"url":"https://43.139.148.5"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sessionPath, []byte(`{"refresh_token":"old"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	source := &fakeSessionSource{id: 1, ok: true}
	launcher := &fakeLauncher{launches: make(chan uint32, 16)}
	r := &sessionRunner{
		source:       source,
		launcher:     launcher,
		log:          slog.New(slog.NewTextHandler(io.Discard, nil)),
		pollInterval: 5 * time.Millisecond,
		restartDelay: 25 * time.Millisecond,
		configPath:   cfgPath,
	}
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan struct{})
	go func() {
		r.Run(ctx)
		close(finished)
	}()
	defer func() {
		cancel()
		<-finished
	}()

	// Launch #1 and exit immediately (rapid failure 1 -> 25ms backoff).
	waitLaunch(t, launcher.launches, 1)
	launcher.last().exit()

	// Launch #2 and exit immediately (rapid failure 2 -> 50ms backoff).
	waitLaunch(t, launcher.launches, 1)
	launcher.last().exit()

	// Launch #3 and exit immediately (rapid failure 3 -> 100ms backoff).
	waitLaunch(t, launcher.launches, 1)
	launcher.last().exit()

	// Should NOT relaunch immediately within 40ms under backoff.
	select {
	case sid := <-launcher.launches:
		t.Fatalf("unexpected immediate relaunch %d during rapid-exit backoff", sid)
	case <-time.After(40 * time.Millisecond):
	}

	// Updating service-session.json clears backoff and relaunches promptly.
	if err := os.WriteFile(sessionPath, []byte(`{"refresh_token":"fresh-longer-token"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	waitLaunch(t, launcher.launches, 1)
}
