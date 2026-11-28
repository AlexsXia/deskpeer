package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"syngnat.top/deskpeer/internal/auth"
)

func TestStoreLifecycle(t *testing.T) {
	dbPath := t.TempDir() + "/deskpeer.db"
	s, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	ctx := context.Background()
	hash, err := auth.HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	user, err := s.CreateUser(ctx, "Ada@Example.com", hash, "user")
	if err != nil {
		t.Fatal(err)
	}
	if user.Email != "ada@example.com" {
		t.Fatalf("email = %q", user.Email)
	}

	got, err := s.GetUserByEmail(ctx, "ADA@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != user.ID {
		t.Fatalf("user id = %q", got.ID)
	}

	access, _, err := s.CreateAuthToken(ctx, user.ID, TokenAccess, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	tokenUser, err := s.LookupAuthToken(ctx, access, TokenAccess)
	if err != nil {
		t.Fatal(err)
	}
	if tokenUser.ID != user.ID {
		t.Fatalf("token user = %q", tokenUser.ID)
	}

	if err := s.RevokeAuthToken(ctx, access); err != nil {
		t.Fatal(err)
	}
	if _, err := s.LookupAuthToken(ctx, access, TokenAccess); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected revoked token not found, got %v", err)
	}

	device, err := s.CreateDevice(ctx, user.ID, "Office PC", "windows", "public-key")
	if err != nil {
		t.Fatal(err)
	}
	devices, err := s.ListDevices(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 || devices[0].ID != device.ID {
		t.Fatalf("devices = %#v", devices)
	}
	if err := s.TouchDevice(ctx, device.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.AddAudit(ctx, user.ID, device.ID, "device.created", "127.0.0.1", "{}"); err != nil {
		t.Fatal(err)
	}
}
