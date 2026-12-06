//go:build windows

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"syngnat.top/deskpeer/internal/agentcfg"
	"syngnat.top/deskpeer/internal/winlock"
)

func serviceAgentIdentityPaths() []string {
	if strings.TrimSpace(os.Getenv("DESKPEER_MANAGED_AGENT_IDENTITY_PATH")) != "" {
		return nil
	}
	cfgPath := winlock.ServiceConfigPath()
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		return nil
	}
	var cfg agentcfg.Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil
	}
	base := filepath.Dir(cfgPath)
	var out []string
	addPath := func(raw string) {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return
		}
		if !filepath.IsAbs(raw) {
			raw = filepath.Join(base, raw)
		}
		out = appendUniqueNonEmpty(out, filepath.Clean(raw))
	}
	if len(cfg.Env) > 0 {
		addPath(cfg.Env["DESKPEER_IDENTITY_PATH"])
	}
	addPath(cfg.IdentityPath)
	return out
}
