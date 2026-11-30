//go:build darwin && cgo

package permission

import "testing"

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
