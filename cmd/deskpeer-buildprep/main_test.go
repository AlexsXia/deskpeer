package main

import (
	"path/filepath"
	"testing"
)

func TestAgentResourcePath(t *testing.T) {
	tests := []struct {
		goos   string
		goarch string
		want   string
	}{
		{goos: "linux", goarch: "amd64", want: filepath.Join("resources", "linux-amd64", "deskpeer-agent")},
		{goos: "windows", goarch: "amd64", want: filepath.Join("resources", "windows-amd64", "deskpeer-agent.exe")},
	}
	for _, test := range tests {
		if got := agentResourcePath(test.goos, test.goarch); got != test.want {
			t.Fatalf("agentResourcePath(%q, %q) = %q, want %q", test.goos, test.goarch, got, test.want)
		}
	}
}

func TestAgentBundlePath(t *testing.T) {
	want := filepath.Join("resources", "darwin-arm64", "DeskPeerAgent.app")
	if got := agentBundlePath("arm64"); got != want {
		t.Fatalf("agentBundlePath(%q) = %q, want %q", "arm64", got, want)
	}
}
