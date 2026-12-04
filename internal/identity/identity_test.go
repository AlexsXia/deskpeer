package identity

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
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

func TestSaveRejectsIncompleteAndCorruptedIdentity(t *testing.T) {
	valid, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "identity.json")
	if err := valid.Save(path); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	other, err := Generate()
	if err != nil {
		t.Fatal(err)
	}

	var nilID *Identity
	cases := []struct {
		name string
		id   *Identity
		want error
	}{
		{name: "nil", id: nilID, want: ErrIncomplete},
		{name: "zero", id: &Identity{}, want: ErrIncomplete},
		{name: "device_id_only", id: &Identity{DeviceID: "dev-1"}, want: ErrIncomplete},
		{name: "missing_public_keys", id: &Identity{Ed25519Private: valid.Ed25519Private, X25519Private: valid.X25519Private}, want: ErrIncomplete},
		{name: "invalid_base64", id: &Identity{Ed25519Private: "!!!", Ed25519Public: valid.Ed25519Public, X25519Private: valid.X25519Private, X25519Public: valid.X25519Public}, want: ErrCorrupted},
		{name: "mismatched_ed25519_pair", id: &Identity{Ed25519Private: valid.Ed25519Private, Ed25519Public: other.Ed25519Public, X25519Private: valid.X25519Private, X25519Public: valid.X25519Public}, want: ErrCorrupted},
		{name: "mismatched_x25519_pair", id: &Identity{Ed25519Private: valid.Ed25519Private, Ed25519Public: valid.Ed25519Public, X25519Private: valid.X25519Private, X25519Public: other.X25519Public}, want: ErrCorrupted},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.id.Save(path)
			if !errors.Is(err, tc.want) {
				t.Fatalf("Save(%s) error = %v, want %v", tc.name, err, tc.want)
			}
			after, readErr := os.ReadFile(path)
			if readErr != nil {
				t.Fatal(readErr)
			}
			if string(after) != string(before) {
				t.Fatalf("Save(%s) modified existing valid file", tc.name)
			}
		})
	}
}

func TestLoadOrRecoverSelfHealsIncompleteAndCorruptedFiles(t *testing.T) {
	valid, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	other, err := Generate()
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name    string
		content string
		wantErr error
	}{
		{
			name:    "zero_key_json_bak_payload",
			content: "{\n  \"ed25519_private\": \"\",\n  \"ed25519_public\": \"\",\n  \"x25519_private\": \"\",\n  \"x25519_public\": \"\",\n  \"created_at\": \"0001-01-01T00:00:00Z\"\n}",
			wantErr: ErrIncomplete,
		},
		{
			name:    "empty_file",
			content: "",
			wantErr: ErrCorrupted,
		},
		{
			name:    "malformed_json",
			content: "{not-json",
			wantErr: ErrCorrupted,
		},
		{
			name:    "mismatched_keypair",
			content: `{"ed25519_private":"` + valid.Ed25519Private + `","ed25519_public":"` + other.Ed25519Public + `","x25519_private":"` + valid.X25519Private + `","x25519_public":"` + valid.X25519Public + `"}`,
			wantErr: ErrCorrupted,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "identity.json")
			if err := os.WriteFile(path, []byte(tc.content), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := Load(path); !errors.Is(err, tc.wantErr) {
				t.Fatalf("Load(%s) error = %v, want %v", tc.name, err, tc.wantErr)
			}

			healed, recovered, err := LoadOrRecover(path)
			if err != nil {
				t.Fatalf("LoadOrRecover(%s) error = %v", tc.name, err)
			}
			if !recovered {
				t.Fatalf("LoadOrRecover(%s) recovered = false, want true", tc.name)
			}
			if _, err := healed.SigningKey(); err != nil {
				t.Fatalf("healed SigningKey error = %v", err)
			}
			if _, err := healed.EncryptionKey(); err != nil {
				t.Fatalf("healed EncryptionKey error = %v", err)
			}
			if _, err := os.Stat(path + ".corrupt"); err != nil {
				t.Fatalf("expected backup .corrupt file: %v", err)
			}
			reloaded, err := Load(path)
			if err != nil {
				t.Fatalf("Load after heal error = %v", err)
			}
			if reloaded.Ed25519Public != healed.Ed25519Public || reloaded.X25519Public != healed.X25519Public {
				t.Fatalf("reloaded identity does not match healed identity")
			}
		})
	}
}

func TestLoadOrRecoverDoesNotOverwriteUnreadableFile(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("chmod 0000 permission test requires non-root POSIX environment")
	}
	path := filepath.Join(t.TempDir(), "identity.json")
	valid, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	if err := valid.Save(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o600) })

	if _, recovered, err := LoadOrRecover(path); err == nil || recovered {
		t.Fatalf("LoadOrRecover(0000) = (recovered=%t, err=%v), want permission error and no recovery", recovered, err)
	}
	if _, err := os.Stat(path + ".corrupt"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected .corrupt backup created for unreadable file: %v", err)
	}
}
