package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"syngnat.top/deskpeer/internal/agentcfg"
	"syngnat.top/deskpeer/internal/identity"
)

type localAgentState struct {
	Configured   bool
	Registered   bool
	DeviceID     string
	Email        string
	ConfigPath   string
	IdentityPath string
}

func (s localAgentState) accountMatches(email string) bool {
	if !s.Registered || s.DeviceID == "" {
		return false
	}
	agentEmail := strings.ToLower(strings.TrimSpace(s.Email))
	userEmail := strings.ToLower(strings.TrimSpace(email))
	return agentEmail == "" || agentEmail == userEmail
}

func (a *app) refreshLocalAgentState() {
	a.localAgent = loadLocalAgentState()
}

func loadLocalAgentState() localAgentState {
	configPath := localAgentConfigPath()
	if configPath == "" {
		return localAgentState{}
	}
	data, err := os.ReadFile(configPath)
	if err != nil {
		return localAgentState{}
	}
	var cfg agentcfg.Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return localAgentState{}
	}

	base := filepath.Dir(configPath)
	email := strings.TrimSpace(cfg.Email)
	if email == "" {
		email = readCredentialEmail(resolveAgentPath(cfg.CredentialsFile, base))
	}
	identityPath := resolveAgentPath(cfg.IdentityPath, base)
	if identityPath == "" {
		if path := strings.TrimSpace(os.Getenv("DESKPEER_IDENTITY_PATH")); path != "" {
			identityPath = resolveAgentPath(path, base)
		} else if dir, err := os.UserConfigDir(); err == nil {
			identityPath = filepath.Join(dir, "DeskPeer", "agent-identity.json")
		}
	}

	state := localAgentState{
		Configured:   true,
		Email:        email,
		ConfigPath:   configPath,
		IdentityPath: identityPath,
	}
	if identityPath == "" {
		return state
	}
	id, err := identity.Load(identityPath)
	if err != nil {
		return state
	}
	state.Registered = id.DeviceID != ""
	state.DeviceID = id.DeviceID
	return state
}

func localAgentConfigPath() string {
	path := strings.TrimSpace(os.Getenv("DESKPEER_AGENT_CONFIG"))
	if path == "" {
		dir, err := os.UserConfigDir()
		if err != nil {
			return ""
		}
		path = filepath.Join(dir, "DeskPeer", "agent.json")
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	return absolute
}

func resolveAgentPath(path, base string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(base, path)
	}
	return filepath.Clean(path)
}

func readCredentialEmail(path string) string {
	if path == "" {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if ok && strings.EqualFold(strings.TrimSpace(key), "email") {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
