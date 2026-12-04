package main

import (
	"errors"
	"os"
	"testing"

	"syngnat.top/deskpeer/internal/winlock"
)

func TestShouldDeferToWindowsService(t *testing.T) {
	if !shouldDeferToWindowsService(true, true, nil) {
		t.Fatal("expected defer=true when service running, config matches, and sync succeeded")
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
	if serviceConfigDataNeedsAccountSync([]byte(`{"url":"https://43.139.148.5/"}`), nil, "https://43.139.148.5") {
		t.Fatal("matching normalized URL without share-only should not need sync")
	}
}
