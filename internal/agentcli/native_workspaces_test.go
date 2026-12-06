package agentcli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"syngnat.top/deskpeer/internal/protocol"
)

func TestDiscoverNativeWorkspacesAndHistoryMergeForFakeHome(t *testing.T) {
	base := t.TempDir()
	home := filepath.Join(base, "home")
	wsAllowedA := filepath.Join(base, "allowed-root", "repo-a")
	wsSharedAllowed := filepath.Join(base, "allowed-root", "shared-repo")
	wsUnallowed := filepath.Join(base, "private-other", "secret-repo")
	wsAntigravity := filepath.Join(base, "allowed-root", "agy-repo")
	wsDeleted := filepath.Join(base, "does-not-exist-dir")
	regularFile := filepath.Join(base, "allowed-root", "not-a-dir.txt")

	for _, d := range []string{
		home,
		wsAllowedA,
		wsSharedAllowed,
		wsUnallowed,
		wsAntigravity,
		filepath.Join(home, ".claude", "projects", "enc-a"),
		filepath.Join(home, ".codex", "sessions", "2026", "12", "06"),
		filepath.Join(home, ".gemini", "antigravity"),
	} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(regularFile, []byte("plain file"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Canonicalize paths (handles macOS /var -> /private/var symlinks).
	canon := func(p string) string {
		r, err := filepath.EvalSymlinks(p)
		if err != nil {
			return filepath.Clean(p)
		}
		return filepath.Clean(r)
	}
	cAllowedRoot := canon(filepath.Join(base, "allowed-root"))
	cAllowedA := canon(wsAllowedA)
	cShared := canon(wsSharedAllowed)
	cUnallowed := canon(wsUnallowed)
	cAgy := canon(wsAntigravity)

	// 1. Claude ~/.claude.json
	claudeJSON, _ := json.Marshal(map[string]any{
		"projects": map[string]any{
			wsAllowedA:  map[string]any{"lastCost": 0.1},
			wsUnallowed: map[string]any{"lastCost": 0.2},
			wsDeleted:   map[string]any{},
			regularFile: map[string]any{},
		},
	})
	if err := os.WriteFile(filepath.Join(home, ".claude.json"), claudeJSON, 0o600); err != nil {
		t.Fatal(err)
	}

	// 2. Claude ~/.claude/history.jsonl (ms timestamps + malformed line)
	claudeHistoryLines := strings.Join([]string{
		fmt.Sprintf(`{"project":%q,"sessionId":"claude-s1","display":"Fix auth flow","timestamp":1765000100000}`, wsAllowedA),
		`{not valid json at all`,
		fmt.Sprintf(`{"project":%q,"sessionId":"claude-shared","display":"Shared repo audit","timestamp":1765000500000}`, wsSharedAllowed),
		fmt.Sprintf(`{"project":%q,"sessionId":"claude-secret","display":"Secret outside allowed root","timestamp":1765000900000}`, wsUnallowed),
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(home, ".claude", "history.jsonl"), []byte(claudeHistoryLines), 0o600); err != nil {
		t.Fatal(err)
	}

	// 3. Claude ~/.claude/projects/<encoded>/*.jsonl fallback session
	claudeProjPath := filepath.Join(home, ".claude", "projects", "enc-a", "claude-proj-only.jsonl")
	claudeProjLine := fmt.Sprintf(`{"cwd":%q,"sessionId":"claude-proj-only","summary":"Project transcript fallback","timestamp":"2026-12-06T01:00:00Z"}`+"\n", wsAllowedA)
	if err := os.WriteFile(claudeProjPath, []byte(claudeProjLine), 0o600); err != nil {
		t.Fatal(err)
	}
	claudeProjTime, _ := time.Parse(time.RFC3339, "2026-12-06T01:00:00Z")
	_ = os.Chtimes(claudeProjPath, claudeProjTime, claudeProjTime)

	// 4. Codex ~/.codex/config.toml
	codexTOML := fmt.Sprintf("[projects.%q]\ntrust_level = \"trusted\"\n[projects.%q]\ntrust_level = \"trusted\"\n", wsSharedAllowed, wsDeleted)
	if err := os.WriteFile(filepath.Join(home, ".codex", "config.toml"), []byte(codexTOML), 0o600); err != nil {
		t.Fatal(err)
	}

	// 5. Codex ~/.codex/.codex-global-state.json (map form with rootPaths)
	codexState, _ := json.Marshal(map[string]any{
		"local-projects": map[string]any{
			"proj-1": map[string]any{
				"id":        "proj-1",
				"rootPaths": []string{wsSharedAllowed},
				"updatedAt": int64(1765000600000),
			},
		},
	})
	if err := os.WriteFile(filepath.Join(home, ".codex", ".codex-global-state.json"), codexState, 0o600); err != nil {
		t.Fatal(err)
	}

	// 6. Codex ~/.codex/session_index.jsonl + realistic large (>20 KiB) ~/.codex/sessions/.../*.jsonl header
	codexIndex := strings.Join([]string{
		`{"id":"codex-t1","thread_name":"Refactor agent discovery","updated_at":"2026-12-06T03:00:00Z"}`,
		`{"id":"codex-secret","thread_name":"Private outside root","updated_at":"2026-12-06T04:00:00Z"}`,
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(home, ".codex", "session_index.jsonl"), []byte(codexIndex), 0o600); err != nil {
		t.Fatal(err)
	}
	largePadding := strings.Repeat("x", 24*1024)
	codexSess1, _ := json.Marshal(map[string]any{
		"timestamp": "2026-12-06T02:55:00Z",
		"type":      "session_meta",
		"payload": map[string]any{
			"id":                "codex-t1",
			"cwd":               wsSharedAllowed,
			"timestamp":         "2026-12-06T02:55:00Z",
			"base_instructions": largePadding,
		},
	})
	rollout1Path := filepath.Join(home, ".codex", "sessions", "2026", "12", "06", "rollout-1.jsonl")
	if err := os.WriteFile(rollout1Path, append(codexSess1, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	rollout1Time, _ := time.Parse(time.RFC3339, "2026-12-06T02:55:00Z")
	_ = os.Chtimes(rollout1Path, rollout1Time, rollout1Time)
	codexSessSecret, _ := json.Marshal(map[string]any{
		"timestamp": "2026-12-06T03:55:00Z",
		"type":      "session_meta",
		"payload": map[string]any{
			"id":  "codex-secret",
			"cwd": wsUnallowed,
		},
	})
	if err := os.WriteFile(filepath.Join(home, ".codex", "sessions", "2026", "12", "06", "rollout-secret.jsonl"), append(codexSessSecret, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}

	// 7. Antigravity workspace config
	agyCfg, _ := json.Marshal(map[string]any{"workspaces": []string{wsAntigravity}})
	if err := os.WriteFile(filepath.Join(home, ".gemini", "antigravity", "workspaces.json"), agyCfg, 0o600); err != nil {
		t.Fatal(err)
	}

	policy := DefaultPolicy()
	policy.Enabled = true
	policy.AllowedRoots = []string{cAllowedRoot}

	workspaces := DiscoverNativeWorkspacesForHome(home, policy)
	if len(workspaces) != 4 {
		t.Fatalf("discovered workspaces len = %d, want 4: %+v", len(workspaces), workspaces)
	}
	// Allowed workspaces MUST sort before unallowed ones; shared repo has both claude+codex and newest LastUsedAt.
	if workspaces[0].Path != cShared || !workspaces[0].Allowed || !reflect.DeepEqual(workspaces[0].AgentIDs, []string{KindClaude, KindCodex}) || workspaces[0].SessionCount != 2 {
		t.Fatalf("unexpected workspaces[0]: %+v", workspaces[0])
	}
	// Unallowed workspace must be last (Allowed=false) despite having a high timestamp.
	last := workspaces[len(workspaces)-1]
	if last.Path != cUnallowed || last.Allowed {
		t.Fatalf("expected unallowed workspace last with Allowed=false, got %+v", last)
	}
	// Verify deleted dir and regular file were excluded, and Antigravity workspace was found.
	var foundAgy bool
	for _, ws := range workspaces {
		if ws.Path == wsDeleted || ws.Path == regularFile {
			t.Fatalf("invalid path leaked into discovered workspaces: %+v", ws)
		}
		if ws.Path == cAgy {
			foundAgy = true
		}
	}
	if !foundAgy {
		t.Fatalf("expected Antigravity workspace %q in %+v", cAgy, workspaces)
	}

	// Guest filtering MUST hide unallowed workspaces completely.
	guestWS := FilterDiscoveredWorkspaces(workspaces, false)
	for _, ws := range guestWS {
		if !ws.Allowed || ws.Path == cUnallowed {
			t.Fatalf("FilterDiscoveredWorkspaces(false) leaked unallowed path: %+v", ws)
		}
	}

	// DeskPeer history store + native history merge.
	histPath := filepath.Join(base, "agent-cli-sessions.json")
	store := NewHistoryStoreForHome(histPath, home)
	// Record one unique DeskPeer session and one overlapping Claude session (to verify dedupe + Source="deskpeer").
	if _, err := store.Record(protocol.AgentHistoryItem{
		AgentID:        KindAgy,
		Cwd:            cAgy,
		ConversationID: "agy-desk-1",
		Title:          "DeskPeer direct run",
		UpdatedAt:      1765000200,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Record(protocol.AgentHistoryItem{
		AgentID:        KindClaude,
		Cwd:            cAllowedA,
		ConversationID: "claude-s1",
		Title:          "", // empty title should be filled from native match during merge
		UpdatedAt:      1765000150,
	}); err != nil {
		t.Fatal(err)
	}

	merged := store.ListWithNative(policy, "", 20)
	byKey := make(map[string]protocol.AgentHistoryItem, len(merged))
	for _, item := range merged {
		k := item.AgentID + ":" + item.ConversationID
		if _, dup := byKey[k]; dup {
			t.Fatalf("duplicate session in merged history: %s", k)
		}
		if item.Cwd == cUnallowed || item.ConversationID == "claude-secret" || item.ConversationID == "codex-secret" {
			t.Fatalf("CRITICAL: native session outside AllowedRoots leaked: %+v", item)
		}
		byKey[k] = item
	}
	// Expect: agy-desk-1 (deskpeer), claude-s1 (deskpeer, deduped + title filled), claude-shared (native), claude-proj-only (native), codex-t1 (native).
	if len(byKey) != 5 {
		t.Fatalf("merged sessions count = %d, want 5: %+v", len(byKey), merged)
	}
	if it := byKey[KindClaude+":claude-s1"]; it.Source != HistorySourceDeskPeer || it.Title != "Fix auth flow" {
		t.Fatalf("deduped claude-s1 mismatch: %+v", it)
	}
	if it := byKey[KindCodex+":codex-t1"]; it.Source != HistorySourceNative || it.Title != "Refactor agent discovery" || it.Cwd != cShared {
		t.Fatalf("native codex-t1 mismatch: %+v", it)
	}
	if it := byKey[KindAgy+":agy-desk-1"]; it.Source != HistorySourceDeskPeer {
		t.Fatalf("deskpeer agy-desk-1 mismatch: %+v", it)
	}
	// Verify descending UpdatedAt sort order.
	for i := 1; i < len(merged); i++ {
		if merged[i].UpdatedAt > merged[i-1].UpdatedAt {
			t.Fatalf("merged history not sorted by UpdatedAt desc: %+v", merged)
		}
	}

	// Agent filter works.
	onlyCodex := store.ListWithNative(policy, KindCodex, 10)
	if len(onlyCodex) != 1 || onlyCodex[0].ConversationID != "codex-t1" {
		t.Fatalf("codex-filtered merged history = %+v, want only codex-t1", onlyCodex)
	}

	// Empty AllowedRoots MUST return nil (fail-closed).
	emptyPolicy := DefaultPolicy()
	if got := store.ListWithNative(emptyPolicy, "", 10); len(got) != 0 {
		t.Fatalf("empty AllowedRoots leaked native history: %+v", got)
	}
}

func TestParseTOMLProjectHeaderWindowsAndUnix(t *testing.T) {
	cases := []struct {
		line string
		want string
		ok   bool
	}{
		{`[projects."/Users/alice/workspace/deskpeer"]`, `/Users/alice/workspace/deskpeer`, true},
		{`[projects."C:\\Users\\Alice\\src\\app"]`, `C:\Users\Alice\src\app`, true},
		{`[projects.'C:\Users\Alice\src\app']`, `C:\Users\Alice\src\app`, true},
		{`[model_providers.custom]`, ``, false},
		{`[projects.""]`, ``, false},
	}
	for _, tc := range cases {
		got, ok := parseTOMLProjectHeader(tc.line)
		if ok != tc.ok || got != tc.want {
			t.Errorf("parseTOMLProjectHeader(%q) = (%q, %v), want (%q, %v)", tc.line, got, ok, tc.want, tc.ok)
		}
	}
}
