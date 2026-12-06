package uibridge

import "strings"

// MarkdownSegment represents either a prose paragraph block or a fenced code block.
type MarkdownSegment struct {
	IsCode bool
	Lang   string
	Body   string
}

// SplitMarkdownCodeBlocks splits markdown text into prose and fenced ``` code segments.
func SplitMarkdownCodeBlocks(raw string) []MarkdownSegment {
	if !strings.Contains(raw, "```") {
		return []MarkdownSegment{{Body: raw}}
	}
	var out []MarkdownSegment
	rest := raw
	for len(rest) > 0 {
		idx := strings.Index(rest, "```")
		if idx < 0 {
			if strings.TrimSpace(rest) != "" {
				out = append(out, MarkdownSegment{Body: rest})
			}
			break
		}
		if idx > 0 {
			prose := strings.TrimRight(rest[:idx], "\n")
			if strings.TrimSpace(prose) != "" {
				out = append(out, MarkdownSegment{Body: prose})
			}
		}
		after := rest[idx+3:]
		nl := strings.IndexByte(after, '\n')
		if nl < 0 {
			out = append(out, MarkdownSegment{Body: rest[idx:]})
			break
		}
		lang := strings.TrimSpace(after[:nl])
		codeRest := after[nl+1:]
		end := strings.Index(codeRest, "```")
		if end < 0 {
			out = append(out, MarkdownSegment{IsCode: true, Lang: lang, Body: strings.TrimRight(codeRest, "\n")})
			break
		}
		out = append(out, MarkdownSegment{IsCode: true, Lang: lang, Body: strings.TrimRight(codeRest[:end], "\n")})
		rest = strings.TrimLeft(codeRest[end+3:], "\r\n")
	}
	if len(out) == 0 {
		return []MarkdownSegment{{Body: raw}}
	}
	return out
}

// ParentDirWithinRoots returns the parent directory of dir if and only if dir is strictly
// inside one of allowedRoots (never climbing above an allowed root). Supports both POSIX
// ('/') and Windows ('\') host paths regardless of the controller's local OS.
func ParentDirWithinRoots(dir string, allowedRoots []string) (string, bool) {
	trimmed := strings.TrimSpace(dir)
	if trimmed == "" || len(allowedRoots) == 0 {
		return "", false
	}
	winStyle := isWindowsPath(trimmed)
	sep := "/"
	if winStyle {
		sep = `\`
	}
	normDir := normalizeRemotePath(trimmed, winStyle)
	if normDir == "" {
		return "", false
	}
	// If already at an allowed root, do not allow climbing above it.
	for _, r := range allowedRoots {
		nr := normalizeRemotePath(r, isWindowsPath(r) || winStyle)
		if nr != "" && remotePathsEqual(normDir, nr, winStyle) {
			return "", false
		}
	}
	parent, ok := remoteParentPath(normDir, sep, winStyle)
	if !ok {
		return "", false
	}
	for _, r := range allowedRoots {
		nr := normalizeRemotePath(r, isWindowsPath(r) || winStyle)
		if nr != "" && isPathEqualOrUnder(parent, nr, sep, winStyle) {
			return parent, true
		}
	}
	return "", false
}

func isWindowsPath(p string) bool {
	if len(p) >= 2 && p[1] == ':' && ((p[0] >= 'a' && p[0] <= 'z') || (p[0] >= 'A' && p[0] <= 'Z')) {
		return true
	}
	return strings.Contains(p, `\`) && !strings.Contains(p, "/")
}

func normalizeRemotePath(p string, winStyle bool) string {
	s := strings.TrimSpace(p)
	if s == "" {
		return ""
	}
	if winStyle {
		s = strings.ReplaceAll(s, "/", `\`)
		for len(s) > 3 && strings.HasSuffix(s, `\`) {
			s = s[:len(s)-1]
		}
		if len(s) == 2 && s[1] == ':' {
			s += `\`
		}
		return s
	}
	for len(s) > 1 && strings.HasSuffix(s, "/") {
		s = s[:len(s)-1]
	}
	return s
}

func remoteParentPath(normDir, sep string, winStyle bool) (string, bool) {
	if winStyle {
		if len(normDir) <= 3 && strings.HasSuffix(normDir, `:\`) {
			return "", false
		}
		idx := strings.LastIndex(normDir, sep)
		if idx < 0 {
			return "", false
		}
		if idx <= 2 && len(normDir) >= 3 && normDir[1] == ':' {
			return normDir[:3], true
		}
		return normDir[:idx], true
	}
	if normDir == "/" {
		return "", false
	}
	idx := strings.LastIndex(normDir, sep)
	if idx < 0 {
		return "", false
	}
	if idx == 0 {
		return "/", true
	}
	return normDir[:idx], true
}

func remotePathsEqual(a, b string, winStyle bool) bool {
	if winStyle {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func isPathEqualOrUnder(path, root, sep string, winStyle bool) bool {
	if remotePathsEqual(path, root, winStyle) {
		return true
	}
	prefix := root
	if !strings.HasSuffix(prefix, sep) {
		prefix += sep
	}
	if winStyle {
		return len(path) > len(prefix) && strings.EqualFold(path[:len(prefix)], prefix)
	}
	return strings.HasPrefix(path, prefix)
}
