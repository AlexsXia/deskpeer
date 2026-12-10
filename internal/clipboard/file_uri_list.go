package clipboard

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"syngnat.top/deskpeer/internal/winlock"
)

// parseFileURIList decodes text/uri-list or x-special/gnome-copied-files
// payloads into normalized local absolute paths.
func parseFileURIList(raw []byte) []string {
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines))
	seen := make(map[string]struct{}, len(lines))
	for i, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if i == 0 && (line == "copy" || line == "cut") {
			continue
		}
		u, err := url.Parse(line)
		if err != nil || !strings.EqualFold(u.Scheme, "file") {
			continue
		}
		if u.Host != "" && !strings.EqualFold(u.Host, "localhost") {
			continue
		}
		path, err := url.PathUnescape(u.Path)
		if err != nil || path == "" || !filepath.IsAbs(path) {
			continue
		}
		path = filepath.Clean(path)
		if _, dup := seen[path]; dup {
			continue
		}
		seen[path] = struct{}{}
		out = append(out, path)
	}
	return out
}

// formatFileURIList encodes absolute local file paths as RFC 2483 text/uri-list.
func formatFileURIList(paths []string) []byte {
	var b strings.Builder
	for _, p := range paths {
		u := url.URL{Scheme: "file", Path: filepath.ToSlash(filepath.Clean(p))}
		b.WriteString(u.String())
		b.WriteString("\r\n")
	}
	return []byte(b.String())
}

func validateClipboardPath(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return os.ErrInvalid
	}
	if err := winlock.RejectReparsePointPath(path); err != nil {
		return err
	}
	if !info.Mode().IsRegular() && !info.IsDir() {
		return os.ErrInvalid
	}
	return nil
}

func filterClipboardPaths(paths []string) ([]string, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		if err := validateClipboardPath(p); err != nil {
			continue
		}
		out = append(out, p)
		if len(out) >= MaxFiles {
			break
		}
	}
	if len(out) == 0 {
		return nil, nil
	}
	return normalizeFilePaths(out)
}
