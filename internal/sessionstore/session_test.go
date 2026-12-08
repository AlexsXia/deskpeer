package sessionstore

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestSaveLoadClear(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	token := "refresh-token-value"
	if err := Save(path, token); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("session permissions = %o", info.Mode().Perm())
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" && bytes.Contains(raw, []byte(token)) {
		t.Fatal("DPAPI-protected session contains the plaintext token")
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != token {
		t.Fatalf("token = %q", got)
	}
	if err := Clear(path); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Load after Clear error = %v", err)
	}
}

func TestSaveLoadSession(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	want := Session{
		AccessToken:     "access-token-value",
		RefreshToken:    "refresh-token-value",
		AccessExpiresAt: time.Now().UTC().Add(10 * time.Minute).Truncate(time.Second),
		Independent:     true,
	}
	if err := SaveSession(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := LoadSession(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.AccessToken != want.AccessToken || got.RefreshToken != want.RefreshToken || !got.AccessExpiresAt.Equal(want.AccessExpiresAt) || !got.Independent {
		t.Fatalf("session = %#v, want %#v", got, want)
	}
}

func TestLoadLegacySession(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	data, err := json.Marshal(record{
		Version:   legacyVersion,
		Protected: false,
		Token:     base64.RawStdEncoding.EncodeToString([]byte("legacy-refresh")),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := LoadSession(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.RefreshToken != "legacy-refresh" || got.AccessToken != "" {
		t.Fatalf("legacy session = %#v", got)
	}
}
