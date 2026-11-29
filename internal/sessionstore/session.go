package sessionstore

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const version = 1

func DefaultPath() string {
	if path := strings.TrimSpace(os.Getenv("DESKPEER_SESSION_PATH")); path != "" {
		if absolute, err := filepath.Abs(path); err == nil {
			return absolute
		}
		return path
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "DeskPeer", "session.json")
}

type record struct {
	Version   int    `json:"version"`
	Protected bool   `json:"protected"`
	Token     string `json:"token"`
}

func Save(path, token string) error {
	if path == "" {
		return errors.New("session path is required")
	}
	if token == "" {
		return errors.New("session token is required")
	}
	protected, err := protectToken([]byte(token))
	if err != nil {
		return fmt.Errorf("protect session token: %w", err)
	}
	data, err := json.Marshal(record{
		Version:   version,
		Protected: tokenProtected(),
		Token:     base64.RawStdEncoding.EncodeToString(protected),
	})
	if err != nil {
		return fmt.Errorf("encode session: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create session directory: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".session-*.tmp")
	if err != nil {
		return fmt.Errorf("create session temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod session temp file: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write session temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync session temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close session temp file: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace session: %w", err)
	}
	return nil
}

func Load(path string) (string, error) {
	if path == "" {
		return "", errors.New("session path is required")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read session: %w", err)
	}
	var rec record
	if err := json.Unmarshal(data, &rec); err != nil {
		return "", fmt.Errorf("decode session: %w", err)
	}
	if rec.Version != version {
		return "", fmt.Errorf("unsupported session version %d", rec.Version)
	}
	protected, err := base64.RawStdEncoding.DecodeString(rec.Token)
	if err != nil {
		return "", fmt.Errorf("decode session token: %w", err)
	}
	if rec.Protected {
		protected, err = unprotectToken(protected)
		if err != nil {
			return "", fmt.Errorf("unprotect session token: %w", err)
		}
	}
	if len(protected) == 0 {
		return "", errors.New("session token is empty")
	}
	return string(protected), nil
}

func Clear(path string) error {
	if path == "" {
		return nil
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove session: %w", err)
	}
	return nil
}
