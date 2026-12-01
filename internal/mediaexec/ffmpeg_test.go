package mediaexec

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestFindFFmpegFindsBundledRuntime(t *testing.T) {
	root := t.TempDir()
	previous, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(previous) })
	name := "ffmpeg"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	bundled := filepath.Join(root, "resources", runtime.GOOS+"-"+runtime.GOARCH, "ffmpeg")
	if err := os.MkdirAll(bundled, 0o755); err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(bundled, name)
	if err := os.WriteFile(executable, []byte("test"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DESKPEER_DEV_CWD", "1")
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

func TestFindFFmpegFindsNestedAgentRuntime(t *testing.T) {
	root := t.TempDir()
	previous, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(previous) })
	name := "ffmpeg"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	bundled := filepath.Join(root, "resources", runtime.GOOS+"-"+runtime.GOARCH, "DeskPeerAgent.app", "Contents", "Resources", "ffmpeg")
	if err := os.MkdirAll(bundled, 0o755); err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(bundled, name)
	if err := os.WriteFile(executable, []byte("test"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DESKPEER_DEV_CWD", "1")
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

func TestFindFFmpegIgnoresUntrustedCWDWithoutDevFlag(t *testing.T) {
	root := t.TempDir()
	previous, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(previous) })
	name := "ffmpeg"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	cwdBin := filepath.Join(root, name)
	if err := os.WriteFile(cwdBin, []byte("planted"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DESKPEER_DEV_CWD", "")
	t.Setenv("DESKPEER_FFMPEG_PATH", "")
	t.Setenv("PATH", "")
	got, err := FindFFmpeg()
	if err == nil && filepath.Clean(got) == filepath.Clean(cwdBin) {
		t.Fatalf("FindFFmpeg() picked planted CWD binary %s", got)
	}
}
