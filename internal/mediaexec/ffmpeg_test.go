package mediaexec

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFindFFmpegFindsBundledRuntime(t *testing.T) {
	root := t.TempDir()
	previous, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(previous) })
	bundled := filepath.Join(root, "resources", "windows-amd64", "ffmpeg")
	if err := os.MkdirAll(bundled, 0o755); err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(bundled, "ffmpeg.exe")
	if err := os.WriteFile(executable, []byte("test"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DESKPEER_FFMPEG_PATH", "")
	t.Setenv("PATH", "")
	got, err := FindFFmpeg()
	if err != nil {
		t.Fatal(err)
	}
	gotResolved, err := filepath.EvalSymlinks(got)
	if err != nil {
		t.Fatal(err)
	}
	wantResolved, err := filepath.EvalSymlinks(executable)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Clean(gotResolved) != filepath.Clean(wantResolved) {
		t.Fatalf("FindFFmpeg() = %s, want %s", got, executable)
	}
}
