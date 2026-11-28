package autostart

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildCommandQuotesPaths(t *testing.T) {
	command, err := BuildCommand(`C:\Program Files\DeskPeer\deskpeer-agent.exe`, `C:\Users\A\AppData\Roaming\DeskPeer\agent.json`)
	if err != nil {
		t.Fatal(err)
	}
	if command != `"C:\Program Files\DeskPeer\deskpeer-agent.exe" --config "C:\Users\A\AppData\Roaming\DeskPeer\agent.json"` {
		t.Fatalf("command = %q", command)
	}
}

func TestBuildCommandRejectsQuotes(t *testing.T) {
	if _, err := BuildCommand(`C:\bad"path.exe`, `C:\agent.json`); err == nil {
		t.Fatal("path containing quotes was accepted")
	}
}

func TestValidatePaths(t *testing.T) {
	dir := t.TempDir()
	executable := filepath.Join(dir, "deskpeer-agent.exe")
	config := filepath.Join(dir, "agent.json")
	for _, path := range []string{executable, config} {
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := ValidatePaths(executable, config); err != nil {
		t.Fatal(err)
	}
	if err := ValidatePaths(executable, filepath.Join(dir, "missing.json")); err == nil {
		t.Fatal("missing config was accepted")
	}
}

func TestCommandDoesNotUseShellMetacharacters(t *testing.T) {
	command, err := BuildCommand(`C:\DeskPeer\agent.exe`, `C:\Users\A\agent.json`)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(command, "&") || strings.Contains(command, "|") {
		t.Fatalf("unexpected shell metacharacter in %q", command)
	}
}
