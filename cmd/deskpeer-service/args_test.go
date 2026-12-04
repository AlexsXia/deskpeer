package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseServiceArgs(t *testing.T) {
	dir := t.TempDir()
	agent := filepath.Join(dir, "deskpeer-agent.exe")
	config := filepath.Join(dir, "agent.json")
	for _, path := range []string{agent, config} {
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := parseServiceArgs([]string{"--agent", agent, "--config=" + config})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AgentPath != agent || cfg.ConfigPath != config {
		t.Fatalf("config = %#v", cfg)
	}
	command, err := buildAgentCommand(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(command, `"`) || !strings.Contains(command, `--config "`) {
		t.Fatalf("command = %q", command)
	}
}

func TestParseServiceArgsRejectsMissingPaths(t *testing.T) {
	if _, err := parseServiceArgs([]string{"--agent", "agent.exe"}); err == nil {
		t.Fatal("missing config was accepted")
	}
	if _, err := parseServiceArgs([]string{"--unknown", "value"}); err == nil {
		t.Fatal("unknown argument was accepted")
	}
}

func TestParseServiceArgsAllowMissingConfigCreatesInstallFriendlyConfig(t *testing.T) {
	dir := t.TempDir()
	agent := filepath.Join(dir, "deskpeer-agent.exe")
	config := filepath.Join(dir, "missing", "service-agent.json")
	if err := os.WriteFile(agent, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := parseServiceArgs([]string{"--agent", agent, "--config", config}); err == nil {
		t.Fatal("parseServiceArgs unexpectedly accepted missing config file")
	}
	cfg, err := parseServiceArgsAllowMissingConfig([]string{"--agent", agent, "--config", config, "--owner-sid", "S-1-5-21-1-2-3-1001"})
	if err != nil {
		t.Fatalf("parseServiceArgsAllowMissingConfig: %v", err)
	}
	if cfg.OwnerSID != "S-1-5-21-1-2-3-1001" || cfg.ConfigPath != config {
		t.Fatalf("cfg = %#v", cfg)
	}
}
