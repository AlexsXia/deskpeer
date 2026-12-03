package guestcode

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"syngnat.top/deskpeer/internal/protocol"
)

type AuditEvent struct {
	Timestamp int64  `json:"timestamp"`
	Kind      string `json:"kind"`
	Summary   string `json:"summary"`
}

type State struct {
	Code           string       `json:"code"`
	DeviceCode     string       `json:"device_code,omitempty"`
	ExpiresAt      int64        `json:"expires_at"`
	TargetID       string       `json:"target_id,omitempty"`
	TargetName     string       `json:"target_name,omitempty"`
	TargetPlatform string       `json:"target_platform,omitempty"`
	UpdatedAt      int64        `json:"updated_at,omitempty"`
	Locked         bool         `json:"locked,omitempty"`
	AuditEvents    []AuditEvent `json:"audit_events,omitempty"`
}

func AppendAuditEvent(state *State, kind, summary string) {
	if state == nil {
		return
	}
	ev := AuditEvent{
		Timestamp: time.Now().UTC().Unix(),
		Kind:      kind,
		Summary:   summary,
	}
	state.AuditEvents = append([]AuditEvent{ev}, state.AuditEvents...)
	if len(state.AuditEvents) > 20 {
		state.AuditEvents = state.AuditEvents[:20]
	}
}

type SharePolicy struct {
	Version            int                  `json:"version"`
	AutoRotateMinutes  int                  `json:"auto_rotate_minutes"`
	LockOnJoin         bool                 `json:"lock_on_join"`
	SingleUse          bool                 `json:"single_use"`
	DefaultPermissions protocol.Permissions `json:"default_permissions"`
	UpdatedAt          int64                `json:"updated_at,omitempty"`
}

func DefaultSharePolicy() SharePolicy {
	return SharePolicy{
		Version:            1,
		AutoRotateMinutes:  8,
		LockOnJoin:         false,
		SingleUse:          false,
		DefaultPermissions: protocol.DefaultAttendedPermissions(),
	}
}

func PolicyPath() string {
	return PolicyPathFor(Path())
}

func PolicyPathFor(codePath string) string {
	if strings.TrimSpace(codePath) == "" {
		codePath = Path()
	}
	return filepath.Join(filepath.Dir(codePath), "guest-share-policy.json")
}

func RotateRequestPath() string {
	return RotateRequestPathFor(Path())
}

func RotateRequestPathFor(codePath string) string {
	if strings.TrimSpace(codePath) == "" {
		codePath = Path()
	}
	return filepath.Join(filepath.Dir(codePath), "guest-code-rotate.req")
}

func LoadPolicy(path string) (SharePolicy, error) {
	if path == "" {
		return DefaultSharePolicy(), errors.New("guest policy path is required")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return DefaultSharePolicy(), err
	}
	var p SharePolicy
	if err := json.Unmarshal(data, &p); err != nil {
		return DefaultSharePolicy(), err
	}
	if p.AutoRotateMinutes <= 0 {
		p.AutoRotateMinutes = 8
	}
	p.DefaultPermissions = p.DefaultPermissions.Normalized()
	p.DefaultPermissions.Screen = true
	return p, nil
}

func SavePolicy(path string, p SharePolicy) error {
	if path == "" {
		return errors.New("guest policy path is required")
	}
	p.Version = 1
	if p.AutoRotateMinutes <= 0 {
		p.AutoRotateMinutes = 8
	}
	p.DefaultPermissions = p.DefaultPermissions.Normalized()
	p.DefaultPermissions.Screen = true
	p.UpdatedAt = time.Now().UTC().Unix()
	return writeAtomicJSON(path, ".guest-policy-*.tmp", p)
}

func RequestRotate(path string) error {
	if path == "" {
		return errors.New("guest rotate path is required")
	}
	return writeAtomicJSON(path, ".guest-rotate-*.tmp", map[string]int64{
		"requested_at": time.Now().UTC().UnixNano(),
	})
}

func ConsumeRotateRequest(path string) bool {
	if path == "" {
		return false
	}
	return os.Remove(path) == nil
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

func writeAtomicJSON(path, pattern string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("encode guest share file: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create guest share directory: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), pattern)
	if err != nil {
		return fmt.Errorf("create guest share temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return renameWithRetry(tmpName, path)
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
	if err := renameWithRetry(tmpName, path); err != nil {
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
