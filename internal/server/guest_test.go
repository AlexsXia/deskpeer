package server

import (
	"errors"
	"testing"
	"time"

	"syngnat.top/deskpeer/internal/auth"
	"syngnat.top/deskpeer/internal/store"
)

func TestGuestCodeReusableAndTokenSurvivesCodeExpiry(t *testing.T) {
	registry := newGuestRegistry()
	target := store.Device{
		ID:     "target-1",
		UserID: "user-1",
		Name:   "Office PC",
		Role:   store.DeviceRoleTarget,
	}
	issued, err := registry.create(target, target.UserID, nil)
	if err != nil {
		t.Fatal(err)
	}
	first, err := registry.join(issued.Code, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	second, err := registry.join(issued.Code, "127.0.0.2")
	if err != nil {
		t.Fatal(err)
	}
	if first.DeviceID == second.DeviceID {
		t.Fatalf("guest device ids should be unique: %q", first.DeviceID)
	}
	if first.ExpiresAt <= issued.ExpiresAt {
		t.Fatalf("guest session expiry %d should outlive code expiry %d", first.ExpiresAt, issued.ExpiresAt)
	}
	if _, ok := registry.lookupToken(first.Token); !ok {
		t.Fatal("first guest token is not valid")
	}

	registry.mu.Lock()
	pair := registry.byCode[registry.codeHash(issued.Code)]
	pair.expiresAt = time.Now().Add(-time.Second)
	member := registry.byToken[auth.HashToken(first.Token)]
	member.expiresAt = time.Now().Add(time.Hour)
	registry.mu.Unlock()

	if _, err := registry.join(issued.Code, "127.0.0.1"); !errors.Is(err, errGuestCode) {
		t.Fatalf("expired code join error = %v", err)
	}
	if _, ok := registry.lookupToken(first.Token); !ok {
		t.Fatal("guest token should remain valid after the code expires")
	}
}

func TestGuestCodeHashDoesNotStoreRawCode(t *testing.T) {
	registry := newGuestRegistry()
	target := store.Device{ID: "target-1", UserID: "user-1", Role: store.DeviceRoleTarget}
	issued, err := registry.create(target, target.UserID, nil)
	if err != nil {
		t.Fatal(err)
	}
	registry.mu.Lock()
	defer registry.mu.Unlock()
	if _, exists := registry.byCode[issued.Code]; exists {
		t.Fatal("guest code was stored in plaintext")
	}
	if _, exists := registry.byCode[registry.codeHash(issued.Code)]; !exists {
		t.Fatal("guest code hash was not stored")
	}
}
