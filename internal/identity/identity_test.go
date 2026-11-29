package identity

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestGenerateSaveLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "identity.json")
	id, err := LoadOrCreate(path)
	if err != nil {
		t.Fatal(err)
	}
	if id.Ed25519Public == "" || id.X25519Public == "" {
		t.Fatal("missing public keys")
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() == 0 {
		t.Fatal("identity file is empty")
	}

	again, err := LoadOrCreate(path)
	if err != nil {
		t.Fatal(err)
	}
	if again.Ed25519Public != id.Ed25519Public || again.X25519Public != id.X25519Public {
		t.Fatal("identity changed on reload")
	}
	if _, err := again.SigningKey(); err != nil {
		t.Fatal(err)
	}
	if _, err := again.EncryptionKey(); err != nil {
		t.Fatal(err)
	}
}

func TestLoadMissingDoesNotCreate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "identity.json")
	if _, err := Load(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Load missing identity error = %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Load created an identity file: %v", err)
	}
}
