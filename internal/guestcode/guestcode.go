package guestcode

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type State struct {
	Code           string `json:"code"`
	ExpiresAt      int64  `json:"expires_at"`
	TargetID       string `json:"target_id,omitempty"`
	TargetName     string `json:"target_name,omitempty"`
	TargetPlatform string `json:"target_platform,omitempty"`
	UpdatedAt      int64  `json:"updated_at,omitempty"`
}

func (s State) Expired(now time.Time) bool {
	return s.Code == "" || s.ExpiresAt <= now.UTC().Unix()
}

func Path() string {
	if path := strings.TrimSpace(os.Getenv("DESKPEER_GUEST_CODE_PATH")); path != "" {
		if absolute, err := filepath.Abs(path); err == nil {
			return absolute
		}
		return path
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "DeskPeer", "guest-code.json")
}

func Save(path string, state State) error {
	if path == "" {
		return errors.New("guest code path is required")
	}
	data, err := json.Marshal(state)
	if err != nil {
		return fmt.Errorf("encode guest code: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create guest code directory: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".guest-code-*.tmp")
	if err != nil {
		return fmt.Errorf("create guest code temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod guest code temp file: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write guest code: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync guest code: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close guest code: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace guest code: %w", err)
	}
	return nil
}

func Load(path string) (State, error) {
	if path == "" {
		return State{}, errors.New("guest code path is required")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return State{}, fmt.Errorf("read guest code: %w", err)
	}
	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		return State{}, fmt.Errorf("decode guest code: %w", err)
	}
	return state, nil
}
