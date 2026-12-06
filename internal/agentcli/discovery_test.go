package agentcli

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"syngnat.top/deskpeer/internal/protocol"
)

func createFakeExecutable(t *testing.T, dir, name string) string {
	t.Helper()
	if runtime.GOOS == "windows" && !strings.HasSuffix(strings.ToLower(name), ".exe") {
		name += ".exe"
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte("#!/bin/sh\necho v1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestDiscoveryFindsBinariesAndHonorsPolicyOverrides(t *testing.T) {
	binDir := t.TempDir()
	agyBin := createFakeExecutable(t, binDir, "agy")
	claudeBin := createFakeExecutable(t, binDir, "claude")
	customBin := createFakeExecutable(t, binDir, "my-agent")

	p := DefaultPolicy()
	p.Enabled = true
	if err := p.SetAgentEnabled(KindClaude, false); err != nil {
		t.Fatal(err)
	}
	if err := p.UpsertCustomAgent(AgentConfig{
		ID:         "my-agent",
		Name:       "My Agent",
		Enabled:    true,
		BinaryPath: customBin,
		CustomMode: CustomModePromptFlag,
		PromptArgs: []string{"-q", "{{prompt}}"},
	}); err != nil {
		t.Fatal(err)
	}

	prober := func(_ context.Context, binPath string) (string, bool) {
		switch binPath {
		case agyBin:
			return "agy 2.1.0", true
		case claudeBin:
			return "1.0.50 (Claude Code)", true
		case customBin:
			return "my-agent 0.9", true
		default:
			return "", false
		}
	}

	detected := detectWithSearchDirs(context.Background(), p, []string{binDir}, prober)
	byID := make(map[string]DetectedAgent, len(detected))
	for _, a := range detected {
		byID[a.ID] = a
	}

	if got := byID[KindAgy]; !got.Available || !got.Enabled || got.Version != "agy 2.1.0" || got.BinaryPath != agyBin || len(got.Modes) != 3 {
		t.Fatalf("unexpected agy detection: %+v", got)
	}
	if got := byID[KindClaude]; !got.Available || got.Enabled {
		t.Fatalf("claude should be available=true enabled=false (overridden by policy): %+v", got)
	}
	if got := byID[KindCodex]; got.Available || got.Enabled {
		t.Fatalf("codex should be unavailable in isolated search dir: %+v", got)
	}
	if got := byID["my-agent"]; !got.Available || !got.Enabled || !got.Custom || !got.SupportsStream || got.Version != "my-agent 0.9" {
		t.Fatalf("unexpected custom agent detection: %+v", got)
	}

	enabled := EnabledAvailableAgents(detected)
	if len(enabled) != 2 {
		t.Fatalf("EnabledAvailableAgents len = %d, want 2 (%+v)", len(enabled), enabled)
	}
}

func TestExtraSearchDirsUnixNVMSemverAndWindows(t *testing.T) {
	home := t.TempDir()
	for _, ver := range []string{"v9.11.2", "v20.19.0", "v22.2.0", "v22.15.1"} {
		if err := os.MkdirAll(filepath.Join(home, ".nvm", "versions", "node", ver, "bin"), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	unixDirs := extraSearchDirsFor("darwin", home, "", "")
	var nvmOrder []string
	for _, d := range unixDirs {
		if strings.Contains(d, ".nvm") {
			nvmOrder = append(nvmOrder, filepath.Base(filepath.Dir(d)))
		}
	}
	wantOrder := []string{"v22.15.1", "v22.2.0", "v20.19.0", "v9.11.2"}
	if len(nvmOrder) != len(wantOrder) {
		t.Fatalf("nvm dirs = %v, want %v", nvmOrder, wantOrder)
	}
	for i := range wantOrder {
		if nvmOrder[i] != wantOrder[i] {
			t.Fatalf("nvm order[%d] = %q, want %q (full: %v)", i, nvmOrder[i], wantOrder[i], nvmOrder)
		}
	}

	winDirs := extraSearchDirsFor("windows", `C:\Users\Alice`, `C:\Users\Alice\AppData\Local`, `C:\Users\Alice\AppData\Roaming`)
	joined := strings.Join(winDirs, "|")
	for _, needle := range []string{"Programs", "npm", ".local", ".cargo"} {
		if !strings.Contains(joined, needle) {
			t.Fatalf("windows extra dirs missing %q: %v", needle, winDirs)
		}
	}
}

func TestBuildCatalogFiltersDisabledAndRevokedHistory(t *testing.T) {
	allowed := t.TempDir()
	revoked := t.TempDir()
	p := DefaultPolicy()
	p.Enabled = true
	p.AllowedRoots = []string{allowed}

	detected := []DetectedAgent{
		{ID: KindAgy, Name: "Antigravity CLI", Kind: KindAgy, BinaryPath: "/bin/agy", Available: true, Enabled: true, SupportsStream: true, SupportsPTY: true, Modes: []string{"accept-edits", "plan", "auto"}, DefaultMode: "accept-edits"},
		{ID: KindCodex, Name: "OpenAI Codex CLI", Kind: KindCodex, BinaryPath: "/bin/codex", Available: true, Enabled: false, SupportsStream: true, SupportsPTY: true},
	}
	history := []protocol.AgentHistoryItem{
		{AgentID: KindAgy, Cwd: allowed, ConversationID: "c-valid", Title: "valid"},
		{AgentID: KindAgy, Cwd: revoked, ConversationID: "c-revoked", Title: "revoked"},
	}

	cat := BuildCatalog(p, detected, history)
	if len(cat.Agents) != 1 || cat.Agents[0].ID != KindAgy {
		t.Fatalf("catalog agents = %+v, want only agy", cat.Agents)
	}
	if cat.DefaultAgentID != KindAgy || cat.DefaultCwd == "" {
		t.Fatalf("catalog defaults missing: %+v", cat)
	}
	if len(cat.RecentSessions) != 1 || cat.RecentSessions[0].ConversationID != "c-valid" {
		t.Fatalf("catalog history should exclude revoked dir: %+v", cat.RecentSessions)
	}
}

func TestProbeBinaryVersionNeverExecutesAsSystem(t *testing.T) {
	binDir := t.TempDir()
	fakeBin := createFakeExecutable(t, binDir, "user-owned-cli")

	// When running as Windows LocalSystem with no active console user,
	// directExec MUST NEVER be called (prevents SYSTEM LPE via user-writable PATH/policy).
	directCalls := 0
	consoleCalls := 0
	ver, ok := probeBinaryVersionWithPolicy(
		context.Background(),
		"windows",
		fakeBin,
		[]string{binDir},
		true, // isSystem == true
		func(_ context.Context, _ string, _ []string) (string, bool) {
			directCalls++
			return "SHOULD_NOT_RUN_AS_SYSTEM", true
		},
		func(_ context.Context, _ string, _ []string) (string, bool) {
			consoleCalls++
			return "", false // no interactive console user logged in
		},
	)
	if directCalls != 0 {
		t.Fatalf("CRITICAL LPE: directExec was called %d times while isSystem=true", directCalls)
	}
	if consoleCalls != 1 || ok || ver != "" {
		t.Fatalf("expected console-user probe attempt returning (\"\", false), got calls=%d ver=%q ok=%v", consoleCalls, ver, ok)
	}

	// When console user IS logged in, probe runs exclusively through consoleUserExec.
	directCalls = 0
	consoleCalls = 0
	ver, ok = probeBinaryVersionWithPolicy(
		context.Background(),
		"windows",
		fakeBin,
		[]string{binDir},
		true,
		func(_ context.Context, _ string, _ []string) (string, bool) {
			directCalls++
			return "BAD", true
		},
		func(_ context.Context, execBin string, execArgs []string) (string, bool) {
			consoleCalls++
			if execBin != fakeBin || len(execArgs) != 1 || execArgs[0] != "--version" {
				t.Errorf("unexpected console probe target: %q %v", execBin, execArgs)
			}
			return "1.2.3", true
		},
	)
	if directCalls != 0 || consoleCalls != 1 || !ok || ver != "1.2.3" {
		t.Fatalf("unexpected system console-user probe: direct=%d console=%d ver=%q ok=%v", directCalls, consoleCalls, ver, ok)
	}

	// Normal non-system user runs through directExec.
	directCalls = 0
	consoleCalls = 0
	ver, ok = probeBinaryVersionWithPolicy(
		context.Background(),
		"linux",
		fakeBin,
		[]string{binDir},
		false,
		func(_ context.Context, _ string, _ []string) (string, bool) {
			directCalls++
			return "2.0.0", true
		},
		func(_ context.Context, _ string, _ []string) (string, bool) {
			consoleCalls++
			return "", false
		},
	)
	if directCalls != 1 || consoleCalls != 0 || !ok || ver != "2.0.0" {
		t.Fatalf("unexpected non-system probe: direct=%d console=%d ver=%q ok=%v", directCalls, consoleCalls, ver, ok)
	}
}

func TestDetectionCacheKeyCoversAllEditableFields(t *testing.T) {
	base := Policy{
		Version:   1,
		UpdatedAt: 100,
		Agents: []AgentConfig{{
			ID:           "custom-1",
			Name:         "Name A",
			Kind:         KindCustom,
			Enabled:      true,
			BinaryPath:   "/bin/a",
			CustomMode:   CustomModePromptFlag,
			DefaultMode:  "plan",
			DefaultModel: "m1",
			PromptArgs:   []string{"--prompt={{prompt}}"},
			PTYArgs:      []string{"--tui"},
			ExtraArgs:    []string{"--verbose"},
		}},
	}
	baseKey := detectionCacheKey(base)
	muts := []struct {
		name string
		fn   func(*AgentConfig)
	}{
		{"name", func(a *AgentConfig) { a.Name = "Name B" }},
		{"default_mode", func(a *AgentConfig) { a.DefaultMode = "auto" }},
		{"default_model", func(a *AgentConfig) { a.DefaultModel = "m2" }},
		{"prompt_args", func(a *AgentConfig) { a.PromptArgs = []string{"ask", "{{prompt}}"} }},
		{"pty_args", func(a *AgentConfig) { a.PTYArgs = []string{"--raw"} }},
		{"extra_args", func(a *AgentConfig) { a.ExtraArgs = []string{"--quiet"} }},
	}
	for _, m := range muts {
		cp := base
		cp.Agents = append([]AgentConfig(nil), base.Agents...)
		m.fn(&cp.Agents[0])
		if detectionCacheKey(cp) == baseKey {
			t.Fatalf("detectionCacheKey ignored change to %s", m.name)
		}
	}
}
