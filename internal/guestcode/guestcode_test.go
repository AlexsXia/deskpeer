package guestcode

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"syngnat.top/deskpeer/internal/protocol"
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

func TestSharePolicyAndRotateTrigger(t *testing.T) {
	dir := t.TempDir()
	polPath := filepath.Join(dir, "guest-share-policy.json")
	rotPath := filepath.Join(dir, "guest-code-rotate.req")

	pol := SharePolicy{
		AutoRotateMinutes:  5,
		LockOnJoin:         true,
		SingleUse:          true,
		DefaultPermissions: protocol.Permissions{Mouse: false, Keyboard: false, Files: true},
	}
	if err := SavePolicy(polPath, pol); err != nil {
		t.Fatal(err)
	}
	got, err := LoadPolicy(polPath)
	if err != nil {
		t.Fatal(err)
	}
	if !got.LockOnJoin || !got.SingleUse || !got.DefaultPermissions.Screen || !got.DefaultPermissions.Files {
		t.Fatalf("unexpected policy: %+v", got)
	}
	if err := RequestRotate(rotPath); err != nil {
		t.Fatal(err)
	}
	if !ConsumeRotateRequest(rotPath) {
		t.Fatal("expected first ConsumeRotateRequest = true")
	}
	if ConsumeRotateRequest(rotPath) {
		t.Fatal("expected second ConsumeRotateRequest = false")
	}
}
