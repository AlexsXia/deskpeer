package unattended

import (
	"errors"
	"path/filepath"
	"testing"

	"syngnat.top/deskpeer/internal/identity"
	"syngnat.top/deskpeer/internal/securemsg"
)

func TestVerifyEncrypted(t *testing.T) {
	target, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := target.PublicBundle()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "unattended.json")
	const pin = "012345"
	if err := SetPassword(path, pin); err != nil {
		t.Fatal(err)
	}
	context := securemsg.SessionContext("session-1", "controller-1", "target-1")
	encrypted, err := securemsg.Encrypt(bundle, []byte(pin), context)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyEncrypted(path, target, encrypted, "session-1", "controller-1", "target-1"); err != nil {
		t.Fatalf("valid credential: %v", err)
	}
	if err := VerifyEncrypted(path, target, encrypted, "session-2", "controller-1", "target-1"); !errors.Is(err, ErrInvalidCredential) {
		t.Fatalf("wrong session error = %v", err)
	}

	wrong, err := securemsg.Encrypt(bundle, []byte("654321"), context)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyEncrypted(path, target, wrong, "session-1", "controller-1", "target-1"); !errors.Is(err, ErrInvalidCredential) {
		t.Fatalf("wrong PIN error = %v", err)
	}
	if err := Disable(path); err != nil {
		t.Fatal(err)
	}
	if err := VerifyEncrypted(path, target, encrypted, "session-1", "controller-1", "target-1"); !errors.Is(err, ErrInvalidCredential) {
		t.Fatalf("disabled error = %v", err)
	}
	if err := VerifyEncrypted(path, target, "not-even-valid", "session-1", "controller-1", "target-1"); !errors.Is(err, ErrInvalidCredential) {
		t.Fatalf("disabled malformed error = %v", err)
	}
}
