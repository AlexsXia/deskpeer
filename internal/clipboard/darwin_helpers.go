package clipboard

import "strings"

func appleScriptString(value string) string {
	value = strings.ReplaceAll(value, "\\", "\\\\")
	value = strings.ReplaceAll(value, "\"", "\\\"")
	value = strings.ReplaceAll(value, "\n", "\\n")
	value = strings.ReplaceAll(value, "\r", "\\r")
	return "\"" + value + "\""
}

func clipboardInfoHasPNG(info string) bool {
	return strings.Contains(info, "PNGf") || strings.Contains(strings.ToLower(info), "image/png")
}

// ensureUTF8Env ensures macOS pbcopy/pbpaste run under a UTF-8 locale even when
// launched from a GUI .app bundle where LaunchServices leaves LANG/LC_CTYPE unset.
func ensureUTF8Env(env []string) []string {
	out := make([]string, 0, len(env)+1)
	hasUTF8 := false
	for _, kv := range env {
		out = append(out, kv)
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if k == "LC_ALL" || k == "LC_CTYPE" || k == "LANG" {
			if strings.Contains(strings.ToUpper(v), "UTF-8") || strings.Contains(strings.ToUpper(v), "UTF8") {
				hasUTF8 = true
			}
		}
	}
	if !hasUTF8 {
		out = append(out, "LC_CTYPE=UTF-8")
	}
	return out
}
