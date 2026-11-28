package unattended

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"syngnat.top/deskpeer/internal/auth"
)

const MinPasswordLength = 10

type State struct {
	Enabled      bool      `json:"enabled"`
	PasswordHash string    `json:"password_hash,omitempty"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func Load(path string) (State, error) {
	if path == "" {
		return State{}, errors.New("unattended state path is required")
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return State{}, nil
	}
	if err != nil {
		return State{}, fmt.Errorf("read unattended state: %w", err)
	}
	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		return State{}, fmt.Errorf("decode unattended state: %w", err)
	}
	return state, nil
}

func SetPassword(path, password string) error {
	if len(password) < MinPasswordLength {
		return fmt.Errorf("unattended password must be at least %d characters", MinPasswordLength)
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	return save(path, State{Enabled: true, PasswordHash: hash, UpdatedAt: time.Now().UTC()})
}

func Disable(path string) error {
	return save(path, State{Enabled: false, UpdatedAt: time.Now().UTC()})
}

func Verify(path, password string) (bool, error) {
	state, err := Load(path)
	if err != nil {
		return false, err
	}
	if !state.Enabled || state.PasswordHash == "" {
		return false, nil
	}
	return auth.VerifyPassword(state.PasswordHash, password)
}

func save(path string, state State) error {
	if path == "" {
		return errors.New("unattended state path is required")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".unattended-*.tmp")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if err := temp.Chmod(0o600); err != nil {
		_ = temp.Close()
		return err
	}
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tempName, path); err != nil {
		return err
	}
	// CreateTemp's mode is preserved by rename on Unix. Windows does not
	// expose POSIX permission bits, but the call keeps the mode correct
	// on the platforms where it matters.
	return os.Chmod(path, 0o600)
}
