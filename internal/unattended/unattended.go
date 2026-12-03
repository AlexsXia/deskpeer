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

const PINLength = 6

// NormalizePIN keeps at most PINLength ASCII digits from raw input. It lets
// paste flows accept spaces or punctuation while storing only the PIN.
func NormalizePIN(raw string) string {
	digits := make([]byte, 0, PINLength)
	for i := 0; i < len(raw) && len(digits) < PINLength; i++ {
		if raw[i] < '0' || raw[i] > '9' {
			continue
		}
		digits = append(digits, raw[i])
	}
	return string(digits)
}

func ValidatePIN(pin string) error {
	if len(pin) != PINLength {
		return fmt.Errorf("unattended PIN must be exactly %d digits", PINLength)
	}
	for i := 0; i < len(pin); i++ {
		if pin[i] < '0' || pin[i] > '9' {
			return errors.New("unattended PIN must contain only digits")
		}
	}
	return nil
}

type State struct {
	Enabled       bool      `json:"enabled"`
	PasswordHash  string    `json:"password_hash,omitempty"`
	AllowExternal *bool     `json:"allow_external,omitempty"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// ExternalAllowed reports whether external (guest-*) callers are permitted to
// authenticate with the unattended PIN. Legacy state files without the field
// default to true.
func (s State) ExternalAllowed() bool {
	return s.AllowExternal == nil || *s.AllowExternal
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

func SetPassword(path, pin string) error {
	if err := ValidatePIN(pin); err != nil {
		return err
	}
	hash, err := auth.HashSecret(pin)
	if err != nil {
		return err
	}
	allowExternal := true
	if prev, err := Load(path); err == nil && prev.AllowExternal != nil {
		allowExternal = *prev.AllowExternal
	}
	return save(path, State{
		Enabled:       true,
		PasswordHash:  hash,
		AllowExternal: &allowExternal,
		UpdatedAt:     time.Now().UTC(),
	})
}

func SetAllowExternal(path string, allow bool) error {
	state, err := Load(path)
	if err != nil {
		return err
	}
	state.AllowExternal = &allow
	state.UpdatedAt = time.Now().UTC()
	return save(path, state)
}

func Disable(path string) error {
	var allowExternal *bool
	if prev, err := Load(path); err == nil && prev.AllowExternal != nil {
		v := *prev.AllowExternal
		allowExternal = &v
	}
	return save(path, State{
		Enabled:       false,
		AllowExternal: allowExternal,
		UpdatedAt:     time.Now().UTC(),
	})
}

func Verify(path, pin string) (bool, error) {
	state, err := Load(path)
	if err != nil {
		return false, err
	}
	if err := ValidatePIN(pin); err != nil {
		return false, nil
	}
	if !state.Enabled || state.PasswordHash == "" {
		return false, nil
	}
	return auth.VerifyPassword(state.PasswordHash, pin)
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
