package hostsession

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

const (
	Version          = 1
	ActionDisconnect = "disconnect"
	ActionSendFile   = "send_file"
	ActionAllow      = "allow"
	ActionReject     = "reject"
	staleAfter       = 10 * time.Second
)

// State is the local, user-owned view of an active incoming session. It never
// contains screen, input, clipboard, or credential data.
type State struct {
	Version      int    `json:"version"`
	Active       bool   `json:"active"`
	SessionID    string `json:"session_id,omitempty"`
	ControllerID string `json:"controller_id,omitempty"`
	Transport    string `json:"transport,omitempty"`
	StartedAt    int64  `json:"started_at,omitempty"`
	UpdatedAt    int64  `json:"updated_at,omitempty"`
}

func (s State) Live(now time.Time) bool {
	if !s.Active || strings.TrimSpace(s.SessionID) == "" || s.UpdatedAt <= 0 {
		return false
	}
	updated := time.Unix(s.UpdatedAt, 0).UTC()
	delta := now.UTC().Sub(updated)
	return delta >= -5*time.Second && delta <= staleAfter
}

type ApprovalState struct {
	Version      int                  `json:"version"`
	SessionID    string               `json:"session_id,omitempty"`
	ControllerID string               `json:"controller_id,omitempty"`
	TargetID     string               `json:"target_id,omitempty"`
	Permissions  protocol.Permissions `json:"permissions,omitempty"`
	RequestedAt  int64                `json:"requested_at,omitempty"`
	ExpiresAt    int64                `json:"expires_at,omitempty"`
}

func (s ApprovalState) Live(now time.Time) bool {
	if strings.TrimSpace(s.SessionID) == "" || s.ExpiresAt <= 0 {
		return false
	}
	return now.UTC().Before(time.Unix(s.ExpiresAt, 0).UTC())
}

func (s ApprovalState) Remaining(now time.Time) time.Duration {
	if s.ExpiresAt <= 0 {
		return 0
	}
	remaining := time.Unix(s.ExpiresAt, 0).Sub(now)
	if remaining < 0 {
		return 0
	}
	return remaining
}

type ApprovalCommand struct {
	Version     int                  `json:"version"`
	SessionID   string               `json:"session_id"`
	Action      string               `json:"action"`
	Permissions protocol.Permissions `json:"permissions,omitempty"`
	RequestedAt int64                `json:"requested_at"`
}

// Command asks the local Agent to end one exact session.
type Command struct {
	Version     int    `json:"version"`
	SessionID   string `json:"session_id"`
	Action      string `json:"action"`
	Path        string `json:"path,omitempty"`
	RequestedAt int64  `json:"requested_at"`
}

func StatePath() string {
	if path := strings.TrimSpace(os.Getenv("DESKPEER_HOST_SESSION_PATH")); path != "" {
		if absolute, err := filepath.Abs(path); err == nil {
			return absolute
		}
		return path
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "DeskPeer", "host-session.json")
}

func CommandPath() string {
	if path := strings.TrimSpace(os.Getenv("DESKPEER_HOST_SESSION_COMMAND_PATH")); path != "" {
		if absolute, err := filepath.Abs(path); err == nil {
			return absolute
		}
		return path
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "DeskPeer", "host-session-command.json")
}

func ApprovalStatePath() string {
	if path := strings.TrimSpace(os.Getenv("DESKPEER_HOST_APPROVAL_PATH")); path != "" {
		if absolute, err := filepath.Abs(path); err == nil {
			return absolute
		}
		return path
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "DeskPeer", "host-approval.json")
}

func ApprovalCommandPath() string {
	if path := strings.TrimSpace(os.Getenv("DESKPEER_HOST_APPROVAL_COMMAND_PATH")); path != "" {
		if absolute, err := filepath.Abs(path); err == nil {
			return absolute
		}
		return path
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "DeskPeer", "host-approval-command.json")
}

func SaveState(path string, state State) error {
	if path == "" {
		return errors.New("host session state path is required")
	}
	state.Version = Version
	return writeJSON(path, ".host-session-*.tmp", state)
}

func LoadState(path string) (State, error) {
	if path == "" {
		return State{}, errors.New("host session state path is required")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return State{}, fmt.Errorf("read host session state: %w", err)
	}
	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		return State{}, fmt.Errorf("decode host session state: %w", err)
	}
	return state, nil
}

func ClearState(path string) error {
	return removeIfPresent(path)
}

func RequestDisconnect(path, sessionID string) error {
	if path == "" {
		return errors.New("host session command path is required")
	}
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return errors.New("host session id is required")
	}
	command := Command{
		Version:     Version,
		SessionID:   sessionID,
		Action:      ActionDisconnect,
		RequestedAt: time.Now().UTC().Unix(),
	}
	return writeJSON(path, ".host-session-command-*.tmp", command)
}

func RequestSendFile(path, sessionID, filePath string) error {
	if path == "" {
		return errors.New("host session command path is required")
	}
	sessionID = strings.TrimSpace(sessionID)
	filePath = strings.TrimSpace(filePath)
	if sessionID == "" {
		return errors.New("host session id is required")
	}
	if filePath == "" {
		return errors.New("file path is required")
	}
	absolute, err := filepath.Abs(filePath)
	if err != nil {
		return err
	}
	command := Command{
		Version:     Version,
		SessionID:   sessionID,
		Action:      ActionSendFile,
		Path:        absolute,
		RequestedAt: time.Now().UTC().Unix(),
	}
	return writeJSON(path, ".host-session-command-*.tmp", command)
}

func LoadCommand(path string) (Command, error) {
	if path == "" {
		return Command{}, errors.New("host session command path is required")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Command{}, fmt.Errorf("read host session command: %w", err)
	}
	var command Command
	if err := json.Unmarshal(data, &command); err != nil {
		return Command{}, fmt.Errorf("decode host session command: %w", err)
	}
	return command, nil
}

func ClearCommand(path string) error {
	return removeIfPresent(path)
}

func SaveApproval(path string, state ApprovalState) error {
	if path == "" {
		return errors.New("host approval state path is required")
	}
	state.Version = Version
	return writeJSON(path, ".host-approval-*.tmp", state)
}

func LoadApproval(path string) (ApprovalState, error) {
	if path == "" {
		return ApprovalState{}, errors.New("host approval state path is required")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ApprovalState{}, fmt.Errorf("read host approval state: %w", err)
	}
	var state ApprovalState
	if err := json.Unmarshal(data, &state); err != nil {
		return ApprovalState{}, fmt.Errorf("decode host approval state: %w", err)
	}
	return state, nil
}

func ClearApproval(path string) error {
	return removeIfPresent(path)
}

func RequestApprovalDecision(path, sessionID, action string) error {
	return RequestApprovalDecisionWithPermissions(path, sessionID, action, protocol.AllPermissions())
}

func RequestApprovalDecisionWithPermissions(path, sessionID, action string, permissions protocol.Permissions) error {
	if path == "" {
		return errors.New("host approval command path is required")
	}
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return errors.New("host approval session id is required")
	}
	action = strings.TrimSpace(action)
	if action != ActionAllow && action != ActionReject {
		return errors.New("host approval action must be allow or reject")
	}
	command := ApprovalCommand{
		Version:     Version,
		SessionID:   sessionID,
		Action:      action,
		Permissions: permissions.Normalized(),
		RequestedAt: time.Now().UTC().Unix(),
	}
	return writeJSON(path, ".host-approval-command-*.tmp", command)
}

func LoadApprovalCommand(path string) (ApprovalCommand, error) {
	if path == "" {
		return ApprovalCommand{}, errors.New("host approval command path is required")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ApprovalCommand{}, fmt.Errorf("read host approval command: %w", err)
	}
	var command ApprovalCommand
	if err := json.Unmarshal(data, &command); err != nil {
		return ApprovalCommand{}, fmt.Errorf("decode host approval command: %w", err)
	}
	return command, nil
}

func ClearApprovalCommand(path string) error {
	return removeIfPresent(path)
}

func removeIfPresent(path string) error {
	if path == "" {
		return errors.New("path is required")
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func writeJSON(path, pattern string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("encode host session file: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create host session directory: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), pattern)
	if err != nil {
		return fmt.Errorf("create host session temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod host session temp file: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write host session file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync host session file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close host session file: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace host session file: %w", err)
	}
	return nil
}
