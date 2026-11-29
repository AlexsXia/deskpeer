package hostsession

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestStateSaveLoadAndLiveness(t *testing.T) {
	path := filepath.Join(t.TempDir(), "host-session.json")
	now := time.Now().UTC()
	state := State{
		Active:       true,
		SessionID:    "session-1",
		ControllerID: "controller-1",
		Transport:    "p2p",
		StartedAt:    now.Add(-time.Minute).Unix(),
		UpdatedAt:    now.Unix(),
	}
	if err := SaveState(path, state); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("state permissions = %o", info.Mode().Perm())
	}
	got, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.SessionID != state.SessionID || got.ControllerID != state.ControllerID || got.Transport != state.Transport {
		t.Fatalf("state = %#v, want %#v", got, state)
	}
	if !got.Live(now) {
		t.Fatal("fresh state is not live")
	}
	if got.Live(now.Add(staleAfter + time.Second)) {
		t.Fatal("stale state is still live")
	}
	if err := ClearState(path); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadState(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("LoadState after clear = %v", err)
	}
}

func TestDisconnectCommandIsBoundToSession(t *testing.T) {
	path := filepath.Join(t.TempDir(), "host-session-command.json")
	if err := RequestDisconnect(path, "session-1"); err != nil {
		t.Fatal(err)
	}
	command, err := LoadCommand(path)
	if err != nil {
		t.Fatal(err)
	}
	if command.Action != ActionDisconnect || command.SessionID != "session-1" || command.RequestedAt == 0 {
		t.Fatalf("command = %#v", command)
	}
	if err := ClearCommand(path); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCommand(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("LoadCommand after clear = %v", err)
	}
}

func TestRejectsEmptySessionID(t *testing.T) {
	path := filepath.Join(t.TempDir(), "host-session-command.json")
	if err := RequestDisconnect(path, "  "); err == nil {
		t.Fatal("RequestDisconnect accepted an empty session id")
	}
}
