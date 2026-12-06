package agentcli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const maxWindowsShimBytes = 16 * 1024

var (
	// ErrUnsupportedWindowsShim is returned when a .cmd/.bat file is not a
	// recognizable standard npm node.exe shim and therefore cannot be executed
	// safely without cmd.exe.
	ErrUnsupportedWindowsShim = errors.New("unsupported Windows .cmd/.bat shim (cmd /c is forbidden)")

	npmShimLineRe = regexp.MustCompile(`(?i)(?:"%_prog%"|"%~dp0\\?node\.exe"|"%dp0%\\node\.exe"|\bnode(?:\.exe)?\b)\s+"((?:%dp0%[\\/]|%~dp0[\\/]?)+[^"]+)"\s+%\*\s*$`)
)

func isWindowsBatchExt(path string) bool {
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(path)))
	return ext == ".cmd" || ext == ".bat"
}

// resolveLaunchTarget prepares the exact executable and argv for direct OS
// process creation (never using sh -c or cmd /c). On Windows, standard npm
// .cmd/.bat shims are unwrapped to (node.exe, [<realScript>, args...]);
// non-npm or unsafe batch files are rejected.
func resolveLaunchTarget(goos, absBin string, args []string, searchDirs []string) (string, []string, error) {
	if goos == "windows" && isWindowsBatchExt(absBin) {
		nodeExe, prefixArgs, err := ResolveWindowsNpmShim(absBin, searchDirs)
		if err != nil {
			return "", nil, err
		}
		combined := make([]string, 0, len(prefixArgs)+len(args))
		combined = append(combined, prefixArgs...)
		combined = append(combined, args...)
		return nodeExe, combined, nil
	}
	return absBin, args, nil
}

// ResolveWindowsNpmShim safely unwraps a standard npm-generated .cmd/.bat shim
// into a direct PE executable (node.exe) plus the verified JavaScript entrypoint
// inside the shim's own directory tree. It NEVER invokes cmd.exe.
func ResolveWindowsNpmShim(shimPath string, searchDirs []string) (string, []string, error) {
	trimmed := strings.TrimSpace(shimPath)
	if trimmed == "" || !isWindowsBatchExt(trimmed) {
		return "", nil, ErrUnsupportedWindowsShim
	}
	info, err := os.Stat(trimmed)
	if err != nil || info.IsDir() {
		return "", nil, fmt.Errorf("%w: %v", ErrUnsupportedWindowsShim, err)
	}
	if info.Size() <= 0 || info.Size() > maxWindowsShimBytes {
		return "", nil, fmt.Errorf("%w: unexpected shim size %d", ErrUnsupportedWindowsShim, info.Size())
	}
	raw, err := os.ReadFile(trimmed)
	if err != nil {
		return "", nil, fmt.Errorf("%w: %v", ErrUnsupportedWindowsShim, err)
	}
	relScript, ok := parseNpmShimScriptPath(string(raw))
	if !ok {
		return "", nil, ErrUnsupportedWindowsShim
	}

	shimDir := filepath.Dir(trimmed)
	realShimDir, err := filepath.EvalSymlinks(filepath.Clean(shimDir))
	if err != nil {
		return "", nil, fmt.Errorf("%w: resolve shim dir: %v", ErrUnsupportedWindowsShim, err)
	}
	realShimDir, err = filepath.Abs(filepath.Clean(realShimDir))
	if err != nil {
		return "", nil, fmt.Errorf("%w: abs shim dir: %v", ErrUnsupportedWindowsShim, err)
	}

	candidateScript := filepath.Join(realShimDir, filepath.FromSlash(relScript))
	realScript, err := filepath.EvalSymlinks(filepath.Clean(candidateScript))
	if err != nil {
		return "", nil, fmt.Errorf("%w: resolve shim target: %v", ErrUnsupportedWindowsShim, err)
	}
	realScript, err = filepath.Abs(filepath.Clean(realScript))
	if err != nil {
		return "", nil, fmt.Errorf("%w: abs shim target: %v", ErrUnsupportedWindowsShim, err)
	}
	if !isPathWithinRoot(realShimDir, realScript) {
		return "", nil, fmt.Errorf("%w: shim target escapes shim directory", ErrUnsupportedWindowsShim)
	}
	scriptInfo, err := os.Stat(realScript)
	if err != nil || scriptInfo.IsDir() {
		return "", nil, fmt.Errorf("%w: shim target is not a regular file", ErrUnsupportedWindowsShim)
	}
	if !isAllowedNodeScriptExt(realScript) {
		return "", nil, fmt.Errorf("%w: shim target extension is not .js/.mjs/.cjs", ErrUnsupportedWindowsShim)
	}

	nodeExe, err := findWindowsNodeExe(realShimDir, searchDirs)
	if err != nil {
		return "", nil, fmt.Errorf("%w: %v", ErrUnsupportedWindowsShim, err)
	}
	return nodeExe, []string{realScript}, nil
}

func parseNpmShimScriptPath(content string) (string, bool) {
	lines := strings.Split(content, "\n")
	// If the shim uses %_prog%, confirm it only assigns node / node.exe.
	usesProgVar := strings.Contains(strings.ToLower(content), `"%_prog%"`)
	if usesProgVar && !shimAssignsNodeProg(lines) {
		return "", false
	}

	var matched string
	for _, rawLine := range lines {
		line := strings.TrimSpace(strings.TrimRight(rawLine, "\r"))
		if line == "" {
			continue
		}
		m := npmShimLineRe.FindStringSubmatch(line)
		if len(m) != 2 {
			continue
		}
		// Reject lines with unexpected command chaining after the match (the
		// regex is anchored to %*$, and before the match npm cmd-shim uses the
		// exact `endLocal & goto #_undefined_# 2>NUL || title %COMSPEC% & ` prefix
		// or starts directly with `@` / `"%_prog%"`).
		prefix := strings.TrimSpace(line[:strings.Index(line, m[0])])
		if !isAllowedNpmShimPrefix(prefix) {
			continue
		}
		rel, ok := sanitizeNpmShimRelPath(m[1])
		if !ok {
			return "", false
		}
		if matched != "" && matched != rel {
			return "", false
		}
		matched = rel
	}
	return matched, matched != ""
}

func shimAssignsNodeProg(lines []string) bool {
	sawValid := false
	for _, rawLine := range lines {
		line := strings.TrimSpace(strings.TrimRight(rawLine, "\r"))
		lower := strings.ToLower(line)
		if !strings.Contains(lower, "_prog=") {
			continue
		}
		if strings.Contains(lower, `set "_prog=%dp0%\node.exe"`) ||
			strings.Contains(lower, `set "_prog=%~dp0\node.exe"`) ||
			strings.Contains(lower, `set "_prog=node"`) ||
			strings.Contains(lower, `set "_prog=node.exe"`) ||
			strings.Contains(lower, `set _prog=%dp0%\node.exe`) ||
			strings.Contains(lower, `set _prog=node`) {
			sawValid = true
			continue
		}
		// Any other _prog assignment is rejected.
		return false
	}
	return sawValid
}

func isAllowedNpmShimPrefix(prefix string) bool {
	trimmed := strings.TrimSpace(prefix)
	if trimmed == "" || trimmed == "@" {
		return true
	}
	lower := strings.ToLower(trimmed)
	return strings.HasPrefix(lower, "endlocal & goto #_undefined_# 2>nul || title %comspec% &") ||
		strings.HasPrefix(lower, "@endlocal & goto #_undefined_# 2>nul || title %comspec% &")
}

func sanitizeNpmShimRelPath(token string) (string, bool) {
	lower := strings.ToLower(token)
	var rest string
	switch {
	case strings.HasPrefix(lower, `%dp0%\`), strings.HasPrefix(lower, `%dp0%/`):
		rest = token[len(`%dp0%\`):]
	case strings.HasPrefix(lower, `%~dp0\`), strings.HasPrefix(lower, `%~dp0/`):
		rest = token[len(`%~dp0\`):]
	case strings.HasPrefix(lower, `%~dp0`):
		rest = token[len(`%~dp0`):]
	default:
		return "", false
	}
	if rest == "" || strings.ContainsAny(rest, "\x00\"'`&|;<>^%$!\r\n") {
		return "", false
	}
	normalized := strings.ReplaceAll(rest, "\\", "/")
	if strings.HasPrefix(normalized, "/") || strings.Contains(normalized, ":") {
		return "", false
	}
	for _, seg := range strings.Split(normalized, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", false
		}
	}
	if !isAllowedNodeScriptExt(normalized) {
		return "", false
	}
	return normalized, true
}

func isAllowedNodeScriptExt(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".js", ".mjs", ".cjs":
		return true
	default:
		return false
	}
}

func findWindowsNodeExe(shimDir string, searchDirs []string) (string, error) {
	candidates := make([]string, 0, len(searchDirs)+3)
	if shimDir != "" {
		candidates = append(candidates, filepath.Join(shimDir, "node.exe"))
	}
	for _, dir := range searchDirs {
		if strings.TrimSpace(dir) == "" {
			continue
		}
		candidates = append(candidates, filepath.Join(dir, "node.exe"))
	}
	if pf := strings.TrimSpace(os.Getenv("ProgramFiles")); pf != "" {
		candidates = append(candidates, filepath.Join(pf, "nodejs", "node.exe"))
	}
	if pf86 := strings.TrimSpace(os.Getenv("ProgramFiles(x86)")); pf86 != "" {
		candidates = append(candidates, filepath.Join(pf86, "nodejs", "node.exe"))
	}

	seen := make(map[string]struct{}, len(candidates))
	for _, cand := range candidates {
		cleaned := filepath.Clean(cand)
		key := strings.ToLower(cleaned)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		info, err := os.Stat(cleaned)
		if err != nil || info.IsDir() {
			continue
		}
		if realNode, rErr := filepath.EvalSymlinks(cleaned); rErr == nil {
			if absNode, aErr := filepath.Abs(filepath.Clean(realNode)); aErr == nil {
				return absNode, nil
			}
		}
		if absNode, aErr := filepath.Abs(cleaned); aErr == nil {
			return absNode, nil
		}
	}
	return "", errors.New("node.exe not found for npm shim")
}
