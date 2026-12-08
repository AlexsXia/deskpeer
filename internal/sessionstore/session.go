package sessionstore

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	version       = 2
	legacyVersion = 1
)

type Session struct {
	AccessToken     string    `json:"access_token,omitempty"`
	RefreshToken    string    `json:"refresh_token"`
	AccessExpiresAt time.Time `json:"access_expires_at,omitempty"`
	Independent     bool      `json:"independent,omitempty"`
}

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
	Version         int       `json:"version"`
	Protected       bool      `json:"protected"`
	Token           string    `json:"token"`
	AccessToken     string    `json:"access_token,omitempty"`
	AccessExpiresAt time.Time `json:"access_expires_at,omitempty"`
	Independent     bool      `json:"independent,omitempty"`
}

func Save(path, token string) error {
	return SaveSession(path, Session{RefreshToken: token})
}

func SaveSession(path string, session Session) error {
	return saveSessionWithScope(path, session, false)
}

func SaveSessionMachine(path string, session Session) error {
	return saveSessionWithScope(path, session, true)
}

func saveSessionWithScope(path string, session Session, machineScope bool) error {
	if path == "" {
		return errors.New("session path is required")
	}
	if session.RefreshToken == "" {
		return errors.New("session token is required")
	}
	var protected []byte
	var err error
	if machineScope {
		protected, err = protectTokenWithScope([]byte(session.RefreshToken), true)
	} else {
		protected, err = protectToken([]byte(session.RefreshToken))
	}
	if err != nil {
		return fmt.Errorf("protect session token: %w", err)
	}
	access := ""
	if session.AccessToken != "" {
		var protectedAccess []byte
		var protectErr error
		if machineScope {
			protectedAccess, protectErr = protectTokenWithScope([]byte(session.AccessToken), true)
		} else {
			protectedAccess, protectErr = protectToken([]byte(session.AccessToken))
		}
		if protectErr != nil {
			return fmt.Errorf("protect access token: %w", protectErr)
		}
		access = base64.RawStdEncoding.EncodeToString(protectedAccess)
	}
	data, err := json.Marshal(record{
		Version:         version,
		Protected:       tokenProtected(),
		Token:           base64.RawStdEncoding.EncodeToString(protected),
		AccessToken:     access,
		AccessExpiresAt: session.AccessExpiresAt.UTC(),
		Independent:     session.Independent,
	})
	if err != nil {
		return fmt.Errorf("encode session: %w", err)
	}
	return writeRecord(path, data)
}

func writeRecord(path string, data []byte) error {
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
	preserveExistingFileDACL(path, tmpName)
	var renameErr error
	for attempt := 0; attempt < 5; attempt++ {
		renameErr = os.Rename(tmpName, path)
		if renameErr == nil {
			return nil
		}
		if attempt < 4 {
			time.Sleep(25 * time.Millisecond)
		}
	}
	return fmt.Errorf("replace session: %w", renameErr)
}

func Load(path string) (string, error) {
	session, err := LoadSession(path)
	if err != nil {
		return "", err
	}
	return session.RefreshToken, nil
}

func LoadSession(path string) (Session, error) {
	if path == "" {
		return Session{}, errors.New("session path is required")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Session{}, fmt.Errorf("read session: %w", err)
	}
	var rec record
	if err := json.Unmarshal(data, &rec); err != nil {
		return Session{}, fmt.Errorf("decode session: %w", err)
	}
	if rec.Version != legacyVersion && rec.Version != version {
		return Session{}, fmt.Errorf("unsupported session version %d", rec.Version)
	}
	refresh, err := decodeToken(rec.Token, rec.Protected)
	if err != nil {
		return Session{}, fmt.Errorf("decode refresh token: %w", err)
	}
	if refresh == "" {
		return Session{}, errors.New("session token is empty")
	}
	access := ""
	if rec.AccessToken != "" {
		access, err = decodeToken(rec.AccessToken, rec.Protected)
		if err != nil {
			return Session{}, fmt.Errorf("decode access token: %w", err)
		}
	}
	return Session{
		AccessToken:     access,
		RefreshToken:    refresh,
		AccessExpiresAt: rec.AccessExpiresAt,
		Independent:     rec.Independent,
	}, nil
}

func decodeToken(encoded string, protected bool) (string, error) {
	token, err := base64.RawStdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	if protected {
		token, err = unprotectToken(token)
		if err != nil {
			return "", err
		}
	}
	if len(token) == 0 {
		return "", errors.New("token is empty")
	}
	return string(token), nil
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
