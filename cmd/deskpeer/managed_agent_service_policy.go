package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"syngnat.top/deskpeer/internal/agentcfg"
	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/sessionstore"
	"syngnat.top/deskpeer/internal/winlock"
)

// shouldDeferToWindowsService reports whether the desktop UI can rely on the
// elevated Windows service as the host agent instead of spawning a user-mode
// managed agent process.
func shouldDeferToWindowsService(serviceRunning, configMatches bool, syncErr error) bool {
	return serviceRunning && configMatches && syncErr == nil
}

// shouldPreserveExistingServiceSession reports whether a share-only config sync
// (for example after an unauthenticated startup or transient restore failure)
// must avoid erasing an already valid service-session.json on disk. Only an
// explicit user sign-out clears service-session.json first.
func shouldPreserveExistingServiceSession(shareOnly, hasValidServiceSession bool) bool {
	return shareOnly && hasValidServiceSession
}

// shouldOverwriteServiceSession reports whether candidate (from user session.json
// or the live API client) should overwrite an existing service-session.json.
// Independent service sessions issued via /api/v1/auth/agent-session are never
// overwritten by a user-side session, and when sharing tokens on legacy servers,
// a strictly newer service-rotated AccessExpiresAt must not be regressed.
func shouldOverwriteServiceSession(candidate, existing sessionstore.Session, hasExisting bool) bool {
	if candidate.RefreshToken == "" {
		return false
	}
	if !hasExisting || existing.RefreshToken == "" {
		return true
	}
	if existing.Independent && !candidate.Independent {
		return false
	}
	if candidate.Independent && !existing.Independent {
		return true
	}
	if candidate.RefreshToken == existing.RefreshToken && !candidate.AccessExpiresAt.After(existing.AccessExpiresAt) {
		return false
	}
	if existing.AccessExpiresAt.After(candidate.AccessExpiresAt) {
		return false
	}
	return true
}

// serviceSessionNeedsSync reports whether service-session.json should be
// issued or updated from desktopSaved.
func serviceSessionNeedsSync(existing sessionstore.Session, hasExisting bool, desktopSaved sessionstore.Session, authExpired, force bool) bool {
	if desktopSaved.RefreshToken == "" {
		return false
	}
	if force || !hasExisting || existing.RefreshToken == "" || authExpired {
		return true
	}
	if existing.Independent {
		return existing.RefreshToken == desktopSaved.RefreshToken
	}
	if existing.RefreshToken == desktopSaved.RefreshToken {
		return true
	}
	return !existing.AccessExpiresAt.After(desktopSaved.AccessExpiresAt)
}

func isAgentSessionEndpointUnsupported(err error) bool {
	var httpErr *client.HTTPError
	return errors.As(err, &httpErr) && (httpErr.Status == http.StatusNotFound || httpErr.Status == http.StatusMethodNotAllowed)
}

// selectNewerSession picks the fresher non-empty session between a and b.
func selectNewerSession(a, b sessionstore.Session) sessionstore.Session {
	if a.RefreshToken == "" {
		return b
	}
	if b.RefreshToken == "" {
		return a
	}
	if b.AccessExpiresAt.After(a.AccessExpiresAt) {
		return b
	}
	return a
}

// windowsServiceReplaceLockMode returns the DESKPEER_REPLACE_LOCK_MODE written
// into service-agent.json. Anonymous share-only mode must NEVER use "force" so
// it cannot preempt or kill a live signed-in user-mode agent.
func windowsServiceReplaceLockMode(shareOnly bool) string {
	if shareOnly {
		return ""
	}
	return "force"
}

// writeFileIfChanged atomically writes data to path only when the existing file
// is missing or its bytes differ, avoiding spurious ModTime bumps that would
// trigger unnecessary DeskPeerService agent restarts.
func writeFileIfChanged(path string, data []byte) error {
	if existing, err := os.ReadFile(path); err == nil && bytes.Equal(existing, data) {
		return nil
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".service-agent-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	_ = tmp.Sync()
	if err := tmp.Close(); err != nil {
		return err
	}
	preserveExistingServiceFileDACL(path, tmpName)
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
	return renameErr
}

// serviceBinaryConfigMatchesOrFallback returns false when querying the SCM
// fails so a non-admin desktop client falls back to a user-mode managed agent
// instead of blindly trusting an unreadable or stale service registration.
func serviceBinaryConfigMatchesOrFallback(cfg winlock.ServiceBinaryConfig, queryErr error, wantAgentExe, wantConfigPath string) bool {
	if queryErr != nil {
		return false
	}
	return winlock.ServiceConfigMatches(cfg, wantAgentExe, wantConfigPath)
}

func serviceConfigDataNeedsAccountSync(data []byte, readErr error, baseURL string) bool {
	if readErr != nil {
		return true
	}
	var cfg agentcfg.Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return true
	}
	if strings.TrimSpace(cfg.Env["DESKPEER_SHARE_ONLY"]) != "" {
		return true
	}
	if len(cfg.Env) > 0 &&
		(strings.TrimSpace(cfg.Env["DESKPEER_HOST_POLICY_PATH"]) == "" ||
			strings.TrimSpace(cfg.Env["DESKPEER_UNLOCK_CRED_PATH"]) == "" ||
			!strings.EqualFold(strings.TrimSpace(cfg.Env["DESKPEER_REPLACE_LOCK_MODE"]), "force")) {
		return true
	}
	targetURL := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if targetURL == "" {
		return false
	}
	return strings.TrimRight(strings.TrimSpace(cfg.URL), "/") != targetURL
}
