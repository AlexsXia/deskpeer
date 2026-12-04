package main

import (
	"encoding/json"
	"strings"

	"syngnat.top/deskpeer/internal/agentcfg"
	"syngnat.top/deskpeer/internal/winlock"
)

// shouldDeferToWindowsService reports whether the desktop UI can rely on the
// elevated Windows service as the host agent instead of spawning a user-mode
// managed agent process.
func shouldDeferToWindowsService(serviceRunning, configMatches bool, syncErr error) bool {
	return serviceRunning && configMatches && syncErr == nil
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
	targetURL := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if targetURL == "" {
		return false
	}
	return strings.TrimRight(strings.TrimSpace(cfg.URL), "/") != targetURL
}
