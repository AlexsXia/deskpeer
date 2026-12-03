//go:build darwin && cgo

package screenlock

import "testing"

func TestHasSACLockScreenImmediate(t *testing.T) {
	if !hasSACLockScreenImmediate() {
		t.Fatal("expected SACLockScreenImmediate symbol to resolve on macOS")
	}
}
