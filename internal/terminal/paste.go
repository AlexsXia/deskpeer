package terminal

import "strings"

const (
	bracketedPasteStart = "\x1b[200~"
	bracketedPasteEnd   = "\x1b[201~"
)

// NormalizeLineEndingsCR converts CRLF (\r\n) and LF (\n) into carriage returns (\r),
// matching standard terminal emulator input sent to Unix PTYs and Windows ConPTY.
func NormalizeLineEndingsCR(raw string) string {
	if !strings.ContainsAny(raw, "\r\n") {
		return raw
	}
	s := strings.ReplaceAll(raw, "\r\n", "\r")
	s = strings.ReplaceAll(s, "\n", "\r")
	return s
}

// FormatCommandInput prepares a single- or multi-line command draft submitted from
// a terminal composer box for execution in a remote PTY/ConPTY.
func FormatCommandInput(raw string) []byte {
	if raw == "" {
		return []byte{'\r'}
	}
	norm := NormalizeLineEndingsCR(raw)
	trimmed := strings.TrimRight(norm, "\r")
	if trimmed == "" {
		return []byte(norm)
	}
	return []byte(trimmed + "\r")
}

// FormatPasteInput prepares clipboard text for pasting into a live PTY/ConPTY.
// Line endings are normalized to CR; when bracketedPaste is active (DECSET ?2004h),
// any embedded bracketed-paste markers are stripped before wrapping in ESC[200~ ... ESC[201~.
func FormatPasteInput(raw []byte, bracketedPaste bool) []byte {
	if len(raw) == 0 {
		return nil
	}
	norm := NormalizeLineEndingsCR(string(raw))
	if !bracketedPaste {
		return []byte(norm)
	}
	safe := strings.ReplaceAll(norm, bracketedPasteStart, "")
	safe = strings.ReplaceAll(safe, bracketedPasteEnd, "")
	return []byte(bracketedPasteStart + safe + bracketedPasteEnd)
}
