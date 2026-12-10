package clipboard

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func TestParseAndFormatFileURIList(t *testing.T) {
	raw := []byte("copy\n# comment\nfile:///tmp/hello%20world.txt\r\nfile://localhost/tmp/%E6%B5%8B%E8%AF%95.pdf\nfile://remote-host/etc/passwd\nhttps://example.com/a.txt\nfile:///tmp/hello%20world.txt\n")
	got := parseFileURIList(raw)
	want := []string{"/tmp/hello world.txt", "/tmp/测试.pdf"}
	if runtime.GOOS == "windows" {
		// On Windows filepath.IsAbs("/tmp/...") is false; test format round-trip only on POSIX.
		return
	}
	if !slices.Equal(got, want) {
		t.Fatalf("parseFileURIList = %#v, want %#v", got, want)
	}
	formatted := formatFileURIList(want)
	roundTrip := parseFileURIList(formatted)
	if !slices.Equal(roundTrip, want) {
		t.Fatalf("formatFileURIList round-trip = %#v, want %#v (raw=%q)", roundTrip, want, string(formatted))
	}
}

func TestFilterClipboardPathsAcceptsFilesAndDirsRejectsSymlinks(t *testing.T) {
	root := t.TempDir()
	filePath := filepath.Join(root, "doc.txt")
	if err := os.WriteFile(filePath, []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	dirPath := filepath.Join(root, "folder")
	if err := os.Mkdir(dirPath, 0o700); err != nil {
		t.Fatal(err)
	}
	missingPath := filepath.Join(root, "does-not-exist.txt")
	candidates := []string{filePath, dirPath, missingPath}

	symlinkPath := filepath.Join(root, "link.txt")
	if err := os.Symlink(filePath, symlinkPath); err == nil {
		candidates = append(candidates, symlinkPath)
	}

	got, err := filterClipboardPaths(candidates)
	if err != nil {
		t.Fatalf("filterClipboardPaths: %v", err)
	}
	want := []string{filePath, dirPath}
	if !slices.Equal(got, want) {
		t.Fatalf("filterClipboardPaths = %#v, want %#v", got, want)
	}
}
