package store

import (
	"context"
	"database/sql"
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

	device, err := s.CreateDevice(ctx, user.ID, "Office PC", "windows", "public-key", DeviceRoleTarget)
	if err != nil {
		t.Fatal(err)
	}
	if device.Role != DeviceRoleTarget {
		t.Fatalf("device role = %q", device.Role)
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

func TestGetUserByEmailTreatsInputAsData(t *testing.T) {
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
	user, err := s.CreateUser(ctx, "ada@example.com", hash, "user")
	if err != nil {
		t.Fatal(err)
	}

	for _, email := range []string{
		"ada@example.com' OR '1'='1",
		"' OR 1=1 --",
		"x'); DROP TABLE users; --",
	} {
		if _, err := s.GetUserByEmail(ctx, email); !errors.Is(err, ErrNotFound) {
			t.Fatalf("email %q was not treated as data: %v", email, err)
		}
	}

	got, err := s.GetUserByEmail(ctx, "ada@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != user.ID {
		t.Fatalf("original user changed: got %q want %q", got.ID, user.ID)
	}
}

func TestOpenMigratesDeviceRole(t *testing.T) {
	path := t.TempDir() + "/deskpeer.db"
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE devices (
		id TEXT PRIMARY KEY,
		user_id TEXT NOT NULL,
		name TEXT NOT NULL,
		platform TEXT NOT NULL,
		public_key TEXT NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL,
		last_seen_at INTEGER
	)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO devices(id,user_id,name,platform,public_key,created_at) VALUES
		('controller','user','PC (controller)','windows','',1),
		('target','user','PC','windows','',1)`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	controller, err := s.GetDevice(ctx, "controller")
	if err != nil {
		t.Fatal(err)
	}
	if controller.Role != DeviceRoleController {
		t.Fatalf("controller role = %q, want %q", controller.Role, DeviceRoleController)
	}
	target, err := s.GetDevice(ctx, "target")
	if err != nil {
		t.Fatal(err)
	}
	if target.Role != DeviceRoleTarget {
		t.Fatalf("target role = %q, want %q", target.Role, DeviceRoleTarget)
	}
}

func TestOpenEnablesWALAndDoesNotReclassifyTargetNames(t *testing.T) {
	path := t.TempDir() + "/deskpeer.db"
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	var mode string
	if err := s.db.QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&mode); err != nil {
		t.Fatal(err)
	}
	if mode != "wal" {
		t.Fatalf("journal_mode = %q, want wal", mode)
	}
	hash, _ := auth.HashPassword("correct horse battery staple")
	u, err := s.CreateUser(ctx, "wal@example.com", hash, "user")
	if err != nil {
		t.Fatal(err)
	}
	dev, err := s.CreateDevice(ctx, u.ID, "My PC (controller)", "windows", "", DeviceRoleTarget)
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Close()

	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	got, err := reopened.GetDevice(ctx, dev.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Role != DeviceRoleTarget {
		t.Fatalf("reopened device role = %q, want %q", got.Role, DeviceRoleTarget)
	}
}

func TestRotateRefreshTokenIsAtomic(t *testing.T) {
	path := t.TempDir() + "/deskpeer.db"
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	hash, _ := auth.HashPassword("correct horse battery staple")
	u, err := s.CreateUser(ctx, "rotate@example.com", hash, "user")
	if err != nil {
		t.Fatal(err)
	}
	refresh, _, err := s.CreateAuthToken(ctx, u.ID, TokenRefresh, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	acc, nextRef, _, err := s.RotateRefreshToken(ctx, refresh, time.Minute, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if acc == "" || nextRef == "" || nextRef == refresh {
		t.Fatal("invalid rotated tokens")
	}
	if _, _, _, err := s.RotateRefreshToken(ctx, refresh, time.Minute, time.Hour); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second rotate error = %v, want ErrNotFound", err)
	}
}
