//go:build windows

package terminal

import (
	"strings"
	"testing"
)

func TestBuildWindowsEnvBlockUppercaseOrdinalSortAndDoubleNul(t *testing.T) {
	utf16Buf, merged := buildWindowsEnvBlock(
		[]string{"_FOO=1", "beta=2", "Alpha=3"},
		[]string{"ALPHA=override"},
	)
	var keys []string
	for _, kv := range merged {
		k, _, _ := strings.Cut(kv, "=")
		keys = append(keys, k)
	}
	alphaIdx, betaIdx, underscoreIdx := -1, -1, -1
	for i, k := range keys {
		switch strings.ToUpper(k) {
		case "ALPHA":
			alphaIdx = i
			if merged[i] != "ALPHA=override" {
				t.Fatalf("expected extra override for ALPHA, got %q", merged[i])
			}
		case "BETA":
			betaIdx = i
		case "_FOO":
			underscoreIdx = i
		}
	}
	if alphaIdx < 0 || betaIdx < 0 || underscoreIdx < 0 {
		t.Fatalf("missing expected keys in %v", merged)
	}
	// Uppercase ordinal order places ASCII letters ('B'=0x42) before '_' (0x5F).
	if !(alphaIdx < betaIdx && betaIdx < underscoreIdx) {
		t.Fatalf("expected ALPHA < beta < _FOO in uppercase ordinal order, got %v", keys)
	}
	if len(utf16Buf) < 2 || utf16Buf[len(utf16Buf)-1] != 0 || utf16Buf[len(utf16Buf)-2] != 0 {
		t.Fatalf("expected double-NUL terminated UTF-16 env block, tail=%v", utf16Buf[max(0, len(utf16Buf)-4):])
	}
}

func TestBuildWindowsEnvBlockStripsDeskPeerAndClaudeMarkers(t *testing.T) {
	_, merged := buildWindowsEnvBlock(
		[]string{
			"PATH=C:\\Windows\\System32",
			"DESKPEER_PASSWORD=secret",
			"deskpeer_session_path=C:\\secret.json",
			"CLAUDECODE=1",
			"CLAUDE_CODE_ENTRYPOINT=cli",
		},
		[]string{
			"DESKPEER_TOKEN=extra-secret",
			"claudecode=1",
			"KEEP_ME=ok",
		},
	)
	for _, kv := range merged {
		k, _, _ := strings.Cut(kv, "=")
		upper := strings.ToUpper(k)
		if strings.HasPrefix(upper, "DESKPEER_") || upper == "CLAUDECODE" || upper == "CLAUDE_CODE_ENTRYPOINT" {
			t.Fatalf("sensitive env var %q leaked into Windows env block: %v", kv, merged)
		}
	}
}
