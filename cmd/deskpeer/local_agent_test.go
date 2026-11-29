package main

import (
	"path/filepath"
	"testing"

	"syngnat.top/deskpeer/internal/identity"
)

func TestLoadLocalAgentState(t *testing.T) {
	dir := t.TempDir()
	identityPath := filepath.Join(dir, "managed-agent-identity.json")
	id, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	id.DeviceID = "managed-device"
	if err := id.Save(identityPath); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DESKPEER_MANAGED_AGENT_IDENTITY_PATH", identityPath)

	state := loadLocalAgentState("User@Example.com")
	if !state.Configured || !state.Registered || !state.Managed {
		t.Fatalf("state = %#v, want configured, registered and managed", state)
	}
	if state.DeviceID != "managed-device" || state.Email != "User@Example.com" {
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
	identityPath := filepath.Join(t.TempDir(), "missing-identity.json")
	t.Setenv("DESKPEER_MANAGED_AGENT_IDENTITY_PATH", identityPath)

	state := loadLocalAgentState("user@example.com")
	if !state.Configured || state.Registered || !state.Managed {
		t.Fatalf("state = %#v, want configured, unregistered and managed", state)
	}
	if state.Email != "user@example.com" || state.IdentityPath != identityPath {
		t.Fatalf("state = %#v", state)
	}
}
