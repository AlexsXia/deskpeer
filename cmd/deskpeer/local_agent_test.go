package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"syngnat.top/deskpeer/internal/agentcfg"
	"syngnat.top/deskpeer/internal/identity"
)

func TestLoadLocalAgentState(t *testing.T) {
	dir := t.TempDir()
	identityPath := filepath.Join(dir, "agent-identity.json")
	id, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	id.DeviceID = "agent-device"
	if err := id.Save(identityPath); err != nil {
		t.Fatal(err)
	}
	configPath := writeAgentConfig(t, dir, agentcfg.Config{
		Email:        "User@Example.com",
		IdentityPath: "agent-identity.json",
	})
	t.Setenv("DESKPEER_AGENT_CONFIG", configPath)

	state := loadLocalAgentState()
	if !state.Configured || !state.Registered {
		t.Fatalf("state = %#v, want configured and registered", state)
	}
	if state.DeviceID != "agent-device" || state.Email != "User@Example.com" {
		t.Fatalf("state = %#v", state)
	}
	if !state.accountMatches("user@example.com") {
		t.Fatal("account should match case-insensitively")
	}
	if state.accountMatches("other@example.com") {
		t.Fatal("different account should not match")
	}
}

func TestLoadLocalAgentStateWithoutIdentity(t *testing.T) {
	dir := t.TempDir()
	configPath := writeAgentConfig(t, dir, agentcfg.Config{
		Email:        "user@example.com",
		IdentityPath: "missing-identity.json",
	})
	t.Setenv("DESKPEER_AGENT_CONFIG", configPath)

	state := loadLocalAgentState()
	if !state.Configured || state.Registered {
		t.Fatalf("state = %#v, want configured but not registered", state)
	}
}

func TestLoadLocalAgentStateMissingConfig(t *testing.T) {
	t.Setenv("DESKPEER_AGENT_CONFIG", filepath.Join(t.TempDir(), "missing.json"))
	state := loadLocalAgentState()
	if state.Configured || state.Registered {
		t.Fatalf("state = %#v, want empty state", state)
	}
}

func TestReadCredentialEmail(t *testing.T) {
	path := filepath.Join(t.TempDir(), "credentials.txt")
	if err := os.WriteFile(path, []byte("email=user@example.com\npassword=secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := readCredentialEmail(path); got != "user@example.com" {
		t.Fatalf("readCredentialEmail = %q", got)
	}
}

func writeAgentConfig(t *testing.T, dir string, cfg agentcfg.Config) string {
	t.Helper()
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "agent.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
