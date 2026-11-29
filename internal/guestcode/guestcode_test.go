package guestcode

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestSaveLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "guest-code.json")
	want := State{
		Code:           "123456789",
		ExpiresAt:      time.Now().Add(time.Minute).Unix(),
		TargetID:       "device-1",
		TargetName:     "Office PC",
		TargetPlatform: "windows",
	}
	if err := Save(path, want); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("guest code permissions = %o", info.Mode().Perm())
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Code != want.Code || got.TargetID != want.TargetID || got.ExpiresAt != want.ExpiresAt {
		t.Fatalf("state = %#v, want %#v", got, want)
	}
}

func TestLoadMissing(t *testing.T) {
	if _, err := Load(filepath.Join(t.TempDir(), "missing.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Load missing error = %v", err)
	}
}
