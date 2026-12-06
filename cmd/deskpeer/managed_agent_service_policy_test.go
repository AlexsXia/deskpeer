package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"syngnat.top/deskpeer/internal/sessionstore"
	"syngnat.top/deskpeer/internal/winlock"
)

func TestShouldDeferToWindowsService(t *testing.T) {
	if !shouldDeferToWindowsService(true, true, nil) {
		t.Fatal("expected defer=true when service running, config matches, and sync succeeded")
	}
	if !shouldPreserveExistingServiceSession(true, true) {
		t.Fatal("shareOnly sync must preserve existing valid service-session.json")
	}
	if shouldPreserveExistingServiceSession(true, false) {
		t.Fatal("shareOnly sync should proceed when no valid service-session.json exists")
	}
	if shouldPreserveExistingServiceSession(false, true) {
		t.Fatal("signed-in sync must update service-session.json")
	}
	for _, tc := range []struct {
		name    string
		running bool
		matches bool
		syncErr error
	}{
		{"not_running", false, true, nil},
		{"stale_binary", true, false, nil},
		{"sync_failed", true, true, errors.New("access denied")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if shouldDeferToWindowsService(tc.running, tc.matches, tc.syncErr) {
				t.Fatalf("%s: expected defer=false so user-mode managed agent runs", tc.name)
			}
		})
	}
}

func TestServiceBinaryConfigMatchesOrFallback(t *testing.T) {
	matchingCfg := winlock.ServiceBinaryConfig{
		AgentPath:  `C:\Program Files\DeskPeer\deskpeer-agent.exe`,
		ConfigPath: `C:\ProgramData\DeskPeer\service-agent.json`,
	}
	if !serviceBinaryConfigMatchesOrFallback(matchingCfg, nil, `C:\Program Files\DeskPeer\deskpeer-agent.exe`, `C:\ProgramData\DeskPeer\service-agent.json`) {
		t.Fatal("expected matching SCM config to return true")
	}
	if serviceBinaryConfigMatchesOrFallback(matchingCfg, errors.New("access denied"), `C:\Program Files\DeskPeer\deskpeer-agent.exe`, `C:\ProgramData\DeskPeer\service-agent.json`) {
		t.Fatal("expected SCM query error to fail closed to false for user-mode fallback")
	}
}

func TestServiceConfigDataNeedsAccountSync(t *testing.T) {
	if !serviceConfigDataNeedsAccountSync(nil, os.ErrNotExist, "https://43.139.148.5") {
		t.Fatal("missing service config must request account sync")
	}
	if !serviceConfigDataNeedsAccountSync([]byte("{bad"), nil, "https://43.139.148.5") {
		t.Fatal("corrupt service config must request account sync")
	}
	if !serviceConfigDataNeedsAccountSync([]byte(`{"url":"https://43.139.148.5","env":{"DESKPEER_SHARE_ONLY":"1"}}`), nil, "https://43.139.148.5") {
		t.Fatal("share-only service config must request account sync")
	}
	if !serviceConfigDataNeedsAccountSync([]byte(`{"url":"https://signal.syngnat.top"}`), nil, "https://43.139.148.5") {
		t.Fatal("legacy URL service config must request account sync")
	}
	if !serviceConfigDataNeedsAccountSync([]byte(`{"url":"https://43.139.148.5","env":{"DESKPEER_URL":"https://43.139.148.5"}}`), nil, "https://43.139.148.5") {
		t.Fatal("legacy env missing host policy / unlock cred paths must request account sync")
	}
	if !serviceConfigDataNeedsAccountSync([]byte(`{"url":"https://43.139.148.5","env":{"DESKPEER_HOST_POLICY_PATH":"p","DESKPEER_UNLOCK_CRED_PATH":"u","DESKPEER_REPLACE_LOCK_MODE":""}}`), nil, "https://43.139.148.5") {
		t.Fatal("account config without DESKPEER_REPLACE_LOCK_MODE=force must request account sync")
	}
	if serviceConfigDataNeedsAccountSync([]byte(`{"url":"https://43.139.148.5","env":{"DESKPEER_HOST_POLICY_PATH":"p","DESKPEER_UNLOCK_CRED_PATH":"u","DESKPEER_REPLACE_LOCK_MODE":"force"}}`), nil, "https://43.139.148.5") {
		t.Fatal("healthy account env with DESKPEER_REPLACE_LOCK_MODE=force should not need sync")
	}
	if serviceConfigDataNeedsAccountSync([]byte(`{"url":"https://43.139.148.5/"}`), nil, "https://43.139.148.5") {
		t.Fatal("matching normalized URL without share-only should not need sync")
	}
}

func TestShouldOverwriteServiceSessionAndSelectNewerSession(t *testing.T) {
	t1 := time.Date(2026, 12, 6, 13, 12, 0, 0, time.UTC)
	t2 := t1.Add(30 * time.Minute)
	older := sessionstore.Session{RefreshToken: "old-rt", AccessToken: "old-at", AccessExpiresAt: t1}
	newer := sessionstore.Session{RefreshToken: "new-rt", AccessToken: "new-at", AccessExpiresAt: t2}

	if !shouldOverwriteServiceSession(older, sessionstore.Session{}, false) {
		t.Fatal("missing service session must be populated from user session")
	}
	if shouldOverwriteServiceSession(older, newer, true) {
		t.Fatal("older user session must NOT overwrite a newer service-rotated session")
	}
	if !shouldOverwriteServiceSession(newer, older, true) {
		t.Fatal("newer user session must replace a stale service session")
	}
	if shouldOverwriteServiceSession(newer, newer, true) {
		t.Fatal("identical session must not trigger redundant overwrite")
	}
	if shouldOverwriteServiceSession(sessionstore.Session{}, older, true) {
		t.Fatal("empty candidate must never overwrite existing service session")
	}
	if got := selectNewerSession(older, newer); got.RefreshToken != "new-rt" {
		t.Fatalf("selectNewerSession(older, newer) = %q, want new-rt", got.RefreshToken)
	}
	if got := selectNewerSession(newer, older); got.RefreshToken != "new-rt" {
		t.Fatalf("selectNewerSession(newer, older) = %q, want new-rt", got.RefreshToken)
	}
}

func TestWindowsServiceReplaceLockModeNeverForcesShareOnly(t *testing.T) {
	if got := windowsServiceReplaceLockMode(true); got != "" {
		t.Fatalf("windowsServiceReplaceLockMode(true) = %q, want empty", got)
	}
	if got := windowsServiceReplaceLockMode(false); got != "force" {
		t.Fatalf("windowsServiceReplaceLockMode(false) = %q, want force", got)
	}
}

func TestWriteFileIfChangedSkipsIdenticalBytes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "service-agent.json")
	payload := []byte("{\"url\":\"https://43.139.148.5\"}\n")
	if err := writeFileIfChanged(path, payload); err != nil {
		t.Fatalf("initial writeFileIfChanged: %v", err)
	}
	oldTime := time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(path, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}

	// Rewriting identical bytes must NOT replace file or touch ModTime.
	if err := writeFileIfChanged(path, payload); err != nil {
		t.Fatalf("identical writeFileIfChanged: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(oldTime) {
		t.Fatalf("ModTime changed on identical rewrite: got %v, want %v", info.ModTime(), oldTime)
	}

	// Changing bytes must atomically update the file and ModTime.
	updated := []byte("{\"url\":\"https://43.139.148.5\",\"device_name\":\"PC\"}\n")
	if err := writeFileIfChanged(path, updated); err != nil {
		t.Fatalf("changed writeFileIfChanged: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(updated) {
		t.Fatalf("content = %q, want %q", got, updated)
	}
}
