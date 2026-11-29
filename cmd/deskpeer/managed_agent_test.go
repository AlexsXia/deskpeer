package main

import (
	"testing"

	"syngnat.top/deskpeer/internal/client"
)

func TestManagedAgentCommandMarksAnonymousShareMode(t *testing.T) {
	a := &app{client: client.New("https://deskpeer.test")}
	normal := a.newManagedAgentCommand("deskpeer-agent.exe", false)
	share := a.newManagedAgentCommand("deskpeer-agent.exe", true)
	if envContains(normal.Env, "DESKPEER_SHARE_ONLY=1") {
		t.Fatal("normal managed agent command enabled share-only mode")
	}
	if !envContains(share.Env, "DESKPEER_SHARE_ONLY=1") {
		t.Fatal("share-only managed agent command did not enable share-only mode")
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
