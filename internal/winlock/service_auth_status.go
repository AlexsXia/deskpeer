package winlock

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ServiceAuthStatus records whether the background DeskPeerService agent
// exited due to permanent 401 authentication expiry for a specific
// service-session.json fingerprint.
type ServiceAuthStatus struct {
	AuthExpired bool      `json:"auth_expired"`
	SessionFP   string    `json:"session_fp,omitempty"`
	Message     string    `json:"message,omitempty"`
	UpdatedAt   time.Time `json:"updated_at,omitempty"`
}

// ServiceAuthStatusPath returns the shared ProgramData path where
// DeskPeerService's agent records permanent 401 auth expiry state.
func ServiceAuthStatusPath() string {
	return filepath.Join(ServiceDataDir(), "service-auth-status.json")
}

// SessionFileFingerprint returns a stable content+stat fingerprint for a
// session file, or "" when the file does not exist or cannot be read.
func SessionFileFingerprint(path string) string {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return ""
	}
	data, err := os.ReadFile(trimmed)
	if err != nil || len(data) == 0 {
		return ""
	}
	sum := sha256.Sum256(data)
	if info, statErr := os.Stat(trimmed); statErr == nil {
		return fmt.Sprintf("%x:%d:%d", sum[:8], info.ModTime().UnixNano(), info.Size())
	}
	return fmt.Sprintf("%x", sum[:8])
}

// WriteServiceAuthStatus atomically writes an auth-expired status marker tied
// to the current fingerprint of sessionPath.
func WriteServiceAuthStatus(statusPath, sessionPath, message string) error {
	statusPath = strings.TrimSpace(statusPath)
	if statusPath == "" {
		return nil
	}
	dir := filepath.Dir(statusPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create service auth status dir: %w", err)
	}
	if err := RejectReparsePointPath(statusPath); err != nil {
		return err
	}
	if info, err := os.Lstat(statusPath); err == nil {
		if info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("unsafe service auth status path: %s", statusPath)
		}
	}
	payload := ServiceAuthStatus{
		AuthExpired: true,
		SessionFP:   SessionFileFingerprint(sessionPath),
		Message:     strings.TrimSpace(message),
		UpdatedAt:   time.Now().UTC(),
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(dir, ".service-auth-*.tmp")
	if err != nil {
		return fmt.Errorf("create service auth status temp: %w", err)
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
	_ = tmp.Sync()
	if err := tmp.Close(); err != nil {
		return err
	}
	var renameErr error
	for attempt := 0; attempt < 5; attempt++ {
		renameErr = os.Rename(tmpName, statusPath)
		if renameErr == nil {
			return nil
		}
		if attempt < 4 {
			time.Sleep(25 * time.Millisecond)
		}
	}
	return fmt.Errorf("replace service auth status: %w", renameErr)
}

// ReadServiceAuthStatusForSession reads statusPath and reports whether the
// current sessionPath is still marked auth-expired (401). If sessionPath has
// changed since the status was recorded, it returns (zero, false).
func ReadServiceAuthStatusForSession(statusPath, sessionPath string) (ServiceAuthStatus, bool) {
	statusPath = strings.TrimSpace(statusPath)
	if statusPath == "" {
		return ServiceAuthStatus{}, false
	}
	data, err := os.ReadFile(statusPath)
	if err != nil {
		return ServiceAuthStatus{}, false
	}
	var st ServiceAuthStatus
	if err := json.Unmarshal(data, &st); err != nil || !st.AuthExpired {
		return ServiceAuthStatus{}, false
	}
	if st.SessionFP != "" && strings.TrimSpace(sessionPath) != "" {
		curFP := SessionFileFingerprint(sessionPath)
		if curFP != "" && curFP != st.SessionFP {
			return ServiceAuthStatus{}, false
		}
	}
	return st, true
}

// ClearServiceAuthStatus removes statusPath if present.
func ClearServiceAuthStatus(statusPath string) error {
	statusPath = strings.TrimSpace(statusPath)
	if statusPath == "" {
		return nil
	}
	if err := RejectReparsePointPath(statusPath); err != nil {
		return err
	}
	if err := os.Remove(statusPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
