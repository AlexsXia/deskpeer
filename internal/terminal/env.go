package terminal

import "strings"

// SanitizeChildEnv returns a copy of env with DeskPeer internal configuration/
// credential variables (DESKPEER_*, case-insensitive) and nested Claude Code
// session markers (CLAUDECODE, CLAUDE_CODE_ENTRYPOINT) stripped so remote
// shells and Agent CLIs never inherit host secrets or fail nested-session checks.
func SanitizeChildEnv(env []string) []string {
	if len(env) == 0 {
		return nil
	}
	out := make([]string, 0, len(env))
	for _, kv := range env {
		k, _, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if shouldStripChildEnvKey(k) {
			continue
		}
		out = append(out, kv)
	}
	return out
}

func shouldStripChildEnvKey(key string) bool {
	upper := strings.ToUpper(strings.TrimSpace(key))
	if upper == "" {
		return true
	}
	if strings.HasPrefix(upper, "DESKPEER_") {
		return true
	}
	switch upper {
	case "CLAUDECODE", "CLAUDE_CODE_ENTRYPOINT":
		return true
	}
	return false
}
