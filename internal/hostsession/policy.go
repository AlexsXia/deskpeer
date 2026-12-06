package hostsession

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"syngnat.top/deskpeer/internal/winlock"
)

// Policy stores persistent local host preferences shared between the desktop
// settings UI and deskpeer-agent.
type Policy struct {
	Version              int    `json:"version"`
	PrivacyCurtain       bool   `json:"privacy_curtain"`
	AutoUnlock           bool   `json:"auto_unlock,omitempty"`
	AutoLockOnDisconnect bool   `json:"auto_lock_on_disconnect,omitempty"`
	DefaultShell         string `json:"default_shell,omitempty"`
	UpdatedAt            int64  `json:"updated_at,omitempty"`
}

func PolicyPath() string {
	if path := strings.TrimSpace(os.Getenv("DESKPEER_HOST_POLICY_PATH")); path != "" {
		if absolute, err := filepath.Abs(path); err == nil {
			return absolute
		}
		return path
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "DeskPeer", "host-policy.json")
}

// ResolvePolicyPathForAgent ensures a Windows LocalSystem service agent reads
// the active console user's host-policy.json when DESKPEER_HOST_POLICY_PATH is
// missing or resolved into the LocalSystem systemprofile directory.
func ResolvePolicyPathForAgent(configuredPath, activeConsoleHome string, isSystem bool) string {
	trimmed := strings.TrimSpace(configuredPath)
	home := strings.TrimSpace(activeConsoleHome)
	if !isSystem || home == "" {
		return trimmed
	}
	normalized := strings.ReplaceAll(strings.ToLower(trimmed), "\\", "/")
	inSystemProfile := trimmed == "" ||
		strings.Contains(normalized, "/system32/config/systemprofile") ||
		strings.Contains(normalized, "/syswow64/config/systemprofile")
	if !inSystemProfile {
		return trimmed
	}
	sep := string(filepath.Separator)
	if strings.Contains(home, "\\") {
		sep = "\\"
	}
	home = strings.TrimRight(home, "\\/")
	return home + sep + "AppData" + sep + "Roaming" + sep + "DeskPeer" + sep + "host-policy.json"
}

func LoadPolicy(path string) (Policy, error) {
	if strings.TrimSpace(path) == "" {
		return Policy{}, errors.New("host policy path is required")
	}
	var data []byte
	err := winlock.WithActiveConsoleUserFS(func() error {
		var rErr error
		data, rErr = os.ReadFile(path)
		return rErr
	})
	if errors.Is(err, os.ErrNotExist) {
		return Policy{Version: Version}, nil
	}
	if err != nil {
		return Policy{}, fmt.Errorf("read host policy: %w", err)
	}
	var policy Policy
	if err := json.Unmarshal(data, &policy); err != nil {
		return Policy{}, fmt.Errorf("decode host policy: %w", err)
	}
	if policy.Version == 0 {
		policy.Version = Version
	}
	policy.DefaultShell = strings.ToLower(strings.TrimSpace(policy.DefaultShell))
	return policy, nil
}

func SavePolicy(path string, policy Policy) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("host policy path is required")
	}
	policy.Version = Version
	policy.DefaultShell = strings.ToLower(strings.TrimSpace(policy.DefaultShell))
	policy.UpdatedAt = time.Now().UTC().Unix()
	return winlock.WithActiveConsoleUserFS(func() error {
		if err := winlock.RejectReparsePointPath(path); err != nil {
			return fmt.Errorf("unsafe host policy path: %w", err)
		}
		return writeJSONProtected(path, ".host-policy-*.tmp", policy)
	})
}
