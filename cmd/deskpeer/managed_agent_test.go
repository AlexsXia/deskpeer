package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"syngnat.top/deskpeer/internal/client"
)

func TestManagedAgentCommandMarksAnonymousShareMode(t *testing.T) {
	originalIsDev := appIsDev
	appIsDev = func() bool { return false }
	t.Cleanup(func() { appIsDev = originalIsDev })

	a := &app{client: client.New("https://deskpeer.test")}
	normal, err := a.newManagedAgentCommand("deskpeer-agent.exe", false)
	if err != nil {
		t.Fatal(err)
	}
	share, err := a.newManagedAgentCommand("deskpeer-agent.exe", true)
	if err != nil {
		t.Fatal(err)
	}
	if envContains(normal.Env, "DESKPEER_SHARE_ONLY=1") {
		t.Fatal("normal managed agent command enabled share-only mode")
	}
	if !envContains(share.Env, "DESKPEER_SHARE_ONLY=1") {
		t.Fatal("share-only managed agent command did not enable share-only mode")
	}
}

func TestDevelopmentManagedAgentCommandUsesStagedExecutable(t *testing.T) {
	if !shouldStageManagedAgent() {
		t.Skip("this platform replaces a running Agent without staging it")
	}
	originalIsDev := appIsDev
	appIsDev = func() bool { return true }
	t.Cleanup(func() { appIsDev = originalIsDev })

	source := filepath.Join(t.TempDir(), "deskpeer-agent.exe")
	if err := os.WriteFile(source, []byte("agent-binary"), 0o700); err != nil {
		t.Fatal(err)
	}
	a := &app{client: client.New("https://deskpeer.test")}
	cmd, err := a.newManagedAgentCommand(source, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cleanupStagedAgentCommand(cmd) })
	if cmd.Path == source {
		t.Fatal("development command still launches the watched Agent executable")
	}
	dir, ok := stagedDevAgentDir(cmd.Path)
	if !ok || !strings.HasPrefix(filepath.Base(dir), devManagedAgentDirPrefix) {
		t.Fatalf("staged path = %q", cmd.Path)
	}
	data, err := os.ReadFile(cmd.Path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "agent-binary" {
		t.Fatalf("staged content = %q", data)
	}
}

func envContains(env []string, want string) bool {
	for _, value := range env {
		if value == want {
			return true
		}
	}
	return false
}
