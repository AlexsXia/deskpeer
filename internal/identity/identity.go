package identity

import (
	"bytes"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var (
	ErrIncomplete = errors.New("identity is incomplete")
	ErrCorrupted  = errors.New("identity is corrupted")
)

type Identity struct {
	DeviceID       string    `json:"device_id,omitempty"`
	Ed25519Private string    `json:"ed25519_private"`
	Ed25519Public  string    `json:"ed25519_public"`
	X25519Private  string    `json:"x25519_private"`
	X25519Public   string    `json:"x25519_public"`
	CreatedAt      time.Time `json:"created_at"`
}

type PublicBundle struct {
	Ed25519 string `json:"ed25519"`
	X25519  string `json:"x25519"`
}

func (i *Identity) Validate() error {
	if i == nil {
		return ErrIncomplete
	}
	if strings.TrimSpace(i.Ed25519Private) == "" ||
		strings.TrimSpace(i.Ed25519Public) == "" ||
		strings.TrimSpace(i.X25519Private) == "" ||
		strings.TrimSpace(i.X25519Public) == "" {
		return ErrIncomplete
	}
	edPriv, err := i.SigningKey()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrCorrupted, err)
	}
	rawEdPub, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(strings.TrimSpace(i.Ed25519Public), "="))
	if err != nil || len(rawEdPub) != ed25519.PublicKeySize || !bytes.Equal(edPriv.Public().(ed25519.PublicKey), rawEdPub) {
		return fmt.Errorf("%w: ed25519 public key mismatch", ErrCorrupted)
	}
	xPriv, err := i.EncryptionKey()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrCorrupted, err)
	}
	rawXPub, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(strings.TrimSpace(i.X25519Public), "="))
	if err != nil || len(rawXPub) != 32 || !bytes.Equal(xPriv.PublicKey().Bytes(), rawXPub) {
		return fmt.Errorf("%w: x25519 public key mismatch", ErrCorrupted)
	}
	return nil
}

func Load(path string) (*Identity, error) {
	if path == "" {
		return nil, errors.New("identity path is required")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read identity: %w", err)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, fmt.Errorf("decode identity: %w: file is empty", ErrCorrupted)
	}
	var id Identity
	if err := json.Unmarshal(data, &id); err != nil {
		return nil, fmt.Errorf("decode identity: %w: %v", ErrCorrupted, err)
	}
	if err := id.Validate(); err != nil {
		return nil, err
	}
	return &id, nil
}

func LoadOrCreate(path string) (*Identity, error) {
	id, _, err := LoadOrRecover(path)
	return id, err
}

// LoadOrRecover loads the identity at path, creating a new one if missing or
// quarantining and regenerating if the stored identity is incomplete or corrupted.
func LoadOrRecover(path string) (*Identity, bool, error) {
	id, err := Load(path)
	if err == nil {
		return id, false, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		created, genErr := Generate()
		if genErr != nil {
			return nil, false, genErr
		}
		if saveErr := created.Save(path); saveErr != nil {
			return nil, false, saveErr
		}
		return created, false, nil
	}
	if errors.Is(err, ErrIncomplete) || errors.Is(err, ErrCorrupted) {
		backupPath := path + ".corrupt"
		_ = os.Remove(backupPath)
		_ = os.Rename(path, backupPath)
		created, genErr := Generate()
		if genErr != nil {
			return nil, false, genErr
		}
		if saveErr := created.Save(path); saveErr != nil {
			return nil, false, saveErr
		}
		return created, true, nil
	}
	return nil, false, err
}

func Generate() (*Identity, error) {
	edPub, edPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generate ed25519 key: %w", err)
	}
	xPriv, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generate x25519 key: %w", err)
	}
	return &Identity{
		Ed25519Private: base64.RawStdEncoding.EncodeToString(edPriv.Seed()),
		Ed25519Public:  base64.RawStdEncoding.EncodeToString(edPub),
		X25519Private:  base64.RawStdEncoding.EncodeToString(xPriv.Bytes()),
		X25519Public:   base64.RawStdEncoding.EncodeToString(xPriv.PublicKey().Bytes()),
		CreatedAt:      time.Now().UTC(),
	}, nil
}

func (i *Identity) Save(path string) error {
	if path == "" {
		return errors.New("identity path is required")
	}
	if err := i.Validate(); err != nil {
		return fmt.Errorf("save identity: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create identity directory: %w", err)
	}
	data, err := json.MarshalIndent(i, "", "  ")
	if err != nil {
		return fmt.Errorf("encode identity: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".identity-*.tmp")
	if err != nil {
		return fmt.Errorf("create identity temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod identity temp file: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write identity temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync identity temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close identity temp file: %w", err)
	}
	if err := renameWithRetry(tmpName, path); err != nil {
		return fmt.Errorf("replace identity: %w", err)
	}
	return nil
}

func renameWithRetry(src, dst string) error {
	var err error
	for attempt := 0; attempt < 5; attempt++ {
		err = os.Rename(src, dst)
		if err == nil {
			return nil
		}
		if attempt < 4 {
			time.Sleep(25 * time.Millisecond)
		}
	}
	return err
}

func (i *Identity) PublicBundle() (string, error) {
	data, err := json.Marshal(PublicBundle{Ed25519: i.Ed25519Public, X25519: i.X25519Public})
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func ParsePublicBundle(encoded string) (PublicBundle, error) {
	encoded = strings.TrimSpace(encoded)
	if encoded == "" {
		return PublicBundle{}, errors.New("public key bundle is empty")
	}
	var bundle PublicBundle
	if err := json.Unmarshal([]byte(encoded), &bundle); err != nil {
		return PublicBundle{}, fmt.Errorf("decode public key bundle: %w", err)
	}
	return bundle, nil
}

func (b PublicBundle) Ed25519PublicKey() (ed25519.PublicKey, error) {
	encoded := strings.TrimSpace(b.Ed25519)
	if encoded == "" {
		return nil, errors.New("ed25519 public key is missing")
	}
	raw, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(encoded, "="))
	if err != nil {
		return nil, fmt.Errorf("decode ed25519 public key: %w", err)
	}
	if len(raw) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("invalid ed25519 public key length: %d", len(raw))
	}
	return ed25519.PublicKey(raw), nil
}

func (i *Identity) SigningKey() (ed25519.PrivateKey, error) {
	seed, err := base64.RawStdEncoding.DecodeString(i.Ed25519Private)
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, errors.New("invalid ed25519 private key")
	}
	return ed25519.NewKeyFromSeed(seed), nil
}

func (i *Identity) EncryptionKey() (*ecdh.PrivateKey, error) {
	raw, err := base64.RawStdEncoding.DecodeString(i.X25519Private)
	if err != nil || len(raw) != 32 {
		return nil, errors.New("invalid x25519 private key")
	}
	return ecdh.X25519().NewPrivateKey(raw)
}
