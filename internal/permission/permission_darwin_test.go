//go:build darwin && cgo

package permission

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMissingTCCEntry(t *testing.T) {
	for _, message := range []string{
		`tccutil: No such bundle identifier "example.test": The operation could not be completed. (OSStatus error -10814.)`,
		`tccutil: failed (OSStatus error -10814)`,
	} {
		if !missingTCCEntry(message) {
			t.Fatalf("missing entry not detected in %q", message)
		}
	}
	if missingTCCEntry("tccutil: Operation not permitted") {
		t.Fatal("generic tccutil failure treated as a missing entry")
	}
}

func TestProbeFullDiskAccessFallback(t *testing.T) {
	probes := defaultFullDiskProbes("/Users/tester")
	if len(probes) != 4 || probes[0].path != filepath.Join("/Library", "Application Support", "com.apple.TCC", "TCC.db") {
		t.Fatalf("unexpected default probes: %#v", probes)
	}

	// First path missing (ENOENT), second path permission denied (EPERM) -> StatusDenied.
	gotDenied := probeFullDiskAccess(probes, func(p fullDiskProbe) error {
		if p.path == probes[0].path {
			return os.ErrNotExist
		}
		if p.path == probes[1].path {
			return os.ErrPermission
		}
		return os.ErrNotExist
	})
	if gotDenied != StatusDenied {
		t.Fatalf("fallback to EPERM returned %s, want %s", gotDenied, StatusDenied)
	}

	// First two missing, third succeeds -> StatusGranted.
	gotGranted := probeFullDiskAccess(probes, func(p fullDiskProbe) error {
		if p.path == probes[2].path {
			return nil
		}
		return os.ErrNotExist
	})
	if gotGranted != StatusGranted {
		t.Fatalf("fallback to readable dir returned %s, want %s", gotGranted, StatusGranted)
	}

	// All missing -> StatusUnknown.
	gotUnknown := probeFullDiskAccess(probes, func(fullDiskProbe) error {
		return os.ErrNotExist
	})
	if gotUnknown != StatusUnknown {
		t.Fatalf("all ENOENT returned %s, want %s", gotUnknown, StatusUnknown)
	}
}
