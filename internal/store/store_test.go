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

func TestDeleteDeviceEvictOldestControllerAndPruneExpired(t *testing.T) {
	path := t.TempDir() + "/deskpeer.db"
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	hash, _ := auth.HashPassword("correct horse battery staple")
	u, err := s.CreateUser(ctx, "prune@example.com", hash, "user")
	if err != nil {
		t.Fatal(err)
	}
	c1, err := s.CreateDevice(ctx, u.ID, "ctrl-1", "android", "", DeviceRoleController)
	if err != nil {
		t.Fatal(err)
	}
	c2, err := s.CreateDevice(ctx, u.ID, "ctrl-2", "darwin", "", DeviceRoleController)
	if err != nil {
		t.Fatal(err)
	}
	target, err := s.CreateDevice(ctx, u.ID, "target-1", "windows", "", DeviceRoleTarget)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE devices SET created_at = 100 WHERE id = ?`, c1.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE devices SET created_at = 200 WHERE id = ?`, c2.ID); err != nil {
		t.Fatal(err)
	}

	evicted, err := s.DeleteOldestControllerDevice(ctx, u.ID, func(id string) bool { return id == c1.ID })
	if err != nil || evicted != c2.ID {
		t.Fatalf("DeleteOldestControllerDevice = (%q, %v), want %q", evicted, err, c2.ID)
	}
	if err := s.DeleteDevice(ctx, u.ID, target.ID); err != nil {
		t.Fatalf("DeleteDevice(target) = %v", err)
	}
	if err := s.DeleteDevice(ctx, u.ID, target.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second DeleteDevice = %v, want ErrNotFound", err)
	}

	activeTok, _, err := s.CreateAuthToken(ctx, u.ID, TokenAccess, time.Hour)
	if err != nil || activeTok == "" {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if _, err := s.db.ExecContext(ctx, `INSERT INTO auth_tokens(id,user_id,kind,token_hash,created_at,expires_at) VALUES('exp1',?,?,?,?,?)`,
		u.ID, TokenAccess, "expired-hash-1", now.Add(-2*time.Hour).Unix(), now.Add(-time.Minute).Unix()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO audit_events(id,user_id,device_id,kind,ip,metadata,created_at) VALUES('aud-old',?,?, 'login', '', '', ?)`,
		u.ID, c1.ID, now.Add(-91*24*time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO audit_events(id,user_id,device_id,kind,ip,metadata,created_at) VALUES('aud-new',?,?, 'login', '', '', ?)`,
		u.ID, c1.ID, now.Unix()); err != nil {
		t.Fatal(err)
	}

	pruned, err := s.PruneExpired(ctx, now)
	if err != nil || pruned != 2 {
		t.Fatalf("PruneExpired = (%d, %v), want 2", pruned, err)
	}
	if _, err := s.LookupAuthToken(ctx, activeTok, TokenAccess); err != nil {
		t.Fatalf("active token should remain: %v", err)
	}
}

func TestUserPreferencesAndDeviceMetadata(t *testing.T) {
	path := t.TempDir() + "/deskpeer.db"
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	hash, _ := auth.HashPassword("correct horse battery staple")
	u, err := s.CreateUser(ctx, "prefs@example.com", hash, "user")
	if err != nil {
		t.Fatal(err)
	}

	defPrefs, err := s.GetUserPreferences(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if defPrefs.ThemePreset != "12t" || defPrefs.ColorMode != "dark" || defPrefs.Language != "system" || defPrefs.BitrateCapMbps != 0 || defPrefs.DefaultTurn {
		t.Fatalf("unexpected default prefs: %+v", defPrefs)
	}

	updated, err := s.UpsertUserPreferences(ctx, AccountPreferences{
		UserID:                u.ID,
		ThemePreset:           "12t",
		ColorMode:             "light",
		Language:              "en",
		DefaultCodec:          "vp9",
		BitrateCapMbps:        500,
		DefaultTurn:           true,
		AutoLockOnDisconnect:  true,
		DefaultAllowClipboard: false,
		DefaultAllowFiles:     true,
	})
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := s.GetUserPreferences(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.ColorMode != updated.ColorMode || loaded.Language != "en" || loaded.DefaultCodec != "vp9" || loaded.BitrateCapMbps != 500 || !loaded.AutoLockOnDisconnect || loaded.DefaultAllowClipboard {
		t.Fatalf("loaded prefs mismatch: %+v", loaded)
	}

	clamped, err := s.UpsertUserPreferences(ctx, AccountPreferences{
		UserID:         u.ID,
		BitrateCapMbps: 15000,
	})
	if err != nil {
		t.Fatal(err)
	}
	if clamped.BitrateCapMbps != MaxBitrateCapMbps {
		t.Fatalf("clamped BitrateCapMbps = %d, want %d", clamped.BitrateCapMbps, MaxBitrateCapMbps)
	}

	dev, err := s.CreateDevice(ctx, u.ID, "Office-WS", "windows", "pub-1", DeviceRoleTarget)
	if err != nil {
		t.Fatal(err)
	}
	grp := "深圳机房"
	fav := true
	pol := "pin"
	mac := "aa:bb:cc:dd:ee:ff"
	ip := "192.168.1.108"
	codec := "vp9"
	tags := "gpu,studio"
	patched, err := s.UpdateDeviceMetadata(ctx, u.ID, dev.ID, DevicePatch{
		GroupName:      &grp,
		Favorite:       &fav,
		AuthPolicy:     &pol,
		MACAddress:     &mac,
		LastIP:         &ip,
		PreferredCodec: &codec,
		Tags:           &tags,
	})
	if err != nil {
		t.Fatal(err)
	}
	if patched.GroupName != grp || !patched.Favorite || patched.AuthPolicy != "pin" || patched.MACAddress != mac || patched.LastIP != ip || patched.PreferredCodec != "vp9" || patched.Tags != tags {
		t.Fatalf("patched device = %+v", patched)
	}

	light := "light"
	if _, err := s.PatchUserPreferences(ctx, u.ID, func(p *AccountPreferences) error {
		p.ColorMode = light
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	patchedPrefs, err := s.PatchUserPreferences(ctx, u.ID, func(p *AccountPreferences) error {
		p.BitrateCapMbps = 32
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if patchedPrefs.ColorMode != "light" || patchedPrefs.BitrateCapMbps != 32 {
		t.Fatalf("PatchUserPreferences lost prior color_mode: %+v", patchedPrefs)
	}
}

func TestUserPreferencesLanguageColumnMigration(t *testing.T) {
	dbPath := t.TempDir() + "/legacy.db"
	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rawDB.Exec(`
		CREATE TABLE users (id TEXT PRIMARY KEY, email TEXT NOT NULL UNIQUE, password_hash TEXT NOT NULL, role TEXT NOT NULL, created_at INTEGER NOT NULL);
		CREATE TABLE user_preferences (
			user_id TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
			theme_preset TEXT NOT NULL DEFAULT '12t',
			color_mode TEXT NOT NULL DEFAULT 'dark',
			default_codec TEXT NOT NULL DEFAULT 'auto',
			bitrate_cap_mbps INTEGER NOT NULL DEFAULT 24,
			default_turn INTEGER NOT NULL DEFAULT 0,
			auto_lock_on_disconnect INTEGER NOT NULL DEFAULT 0,
			default_allow_clipboard INTEGER NOT NULL DEFAULT 1,
			default_allow_files INTEGER NOT NULL DEFAULT 1,
			updated_at INTEGER NOT NULL
		);
		INSERT INTO users(id, email, password_hash, role, created_at) VALUES ('u-legacy', 'legacy@example.com', 'h', 'user', 1);
		INSERT INTO user_preferences(user_id, theme_preset, color_mode, default_codec, bitrate_cap_mbps, default_turn, auto_lock_on_disconnect, default_allow_clipboard, default_allow_files, updated_at)
		VALUES ('u-legacy', '12t', 'light', 'vp9', 48, 0, 1, 1, 0, 1);
	`); err != nil {
		t.Fatal(err)
	}
	_ = rawDB.Close()

	s, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open legacy DB: %v", err)
	}
	defer s.Close()

	prefs, err := s.GetUserPreferences(context.Background(), "u-legacy")
	if err != nil {
		t.Fatalf("GetUserPreferences after migration: %v", err)
	}
	if prefs.Language != "system" || prefs.ColorMode != "light" || prefs.BitrateCapMbps != 48 {
		t.Fatalf("migrated prefs = %+v", prefs)
	}
}
