//go:build windows

package consent

import "testing"

func TestMessageBoxTimeoutWAvailable(t *testing.T) {
	if err := procMessageBoxTimeoutW.Find(); err != nil {
		t.Fatalf("MessageBoxTimeoutW is unavailable: %v", err)
	}
}
