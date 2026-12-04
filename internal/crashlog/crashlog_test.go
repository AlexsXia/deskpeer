package crashlog

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInstallEmptyPathIsNoop(t *testing.T) {
	cleanup, err := Install("")
	if err != nil {
		t.Fatalf("Install(\"\") error = %v", err)
	}
	cleanup()
}

func TestInstallCreatesAndRotatesLargeFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "crash.log")

	cleanup, err := Install(path)
	if err != nil {
		t.Fatalf("Install failed: %v", err)
	}
	cleanup()

	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected crash log created at %s: %v", path, err)
	}

	// Simulate an oversized crash log and ensure Install rotates it to .prev.
	big := make([]byte, maxCrashLogBytes+16)
	if err := os.WriteFile(path, big, 0o600); err != nil {
		t.Fatal(err)
	}
	cleanup2, err := Install(path)
	if err != nil {
		t.Fatalf("Install after oversize failed: %v", err)
	}
	cleanup2()

	if _, err := os.Stat(path + ".prev"); err != nil {
		t.Fatalf("expected rotated .prev file: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() != 0 {
		t.Fatalf("rotated crash log size = %d, want 0", info.Size())
	}
}

func TestDefaultPathHonorsEnvOverride(t *testing.T) {
	custom := filepath.Join(t.TempDir(), "custom-crash.log")
	t.Setenv("DESKPEER_TEST_CRASH_PATH", custom)
	if got := DefaultPath("DESKPEER_TEST_CRASH_PATH", "ignored.log"); got != custom {
		t.Fatalf("DefaultPath = %q, want %q", got, custom)
	}
}
