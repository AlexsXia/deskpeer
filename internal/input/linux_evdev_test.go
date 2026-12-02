package input

import "testing"

func TestLinuxKeyMappings(t *testing.T) {
	if code, ok := hidToLinuxKeycode(0x04); !ok || code != 30 {
		t.Fatalf("A = %d, %v", code, ok)
	}
	if code, ok := hidToLinuxKeycode(0x28); !ok || code != 28 {
		t.Fatalf("Return = %d, %v", code, ok)
	}
	if code, ok := keyNameToLinuxKeycode("pagedown"); !ok || code != 109 {
		t.Fatalf("PageDown = %d, %v", code, ok)
	}
	if code, ok := keyNameToLinuxKeycode("cmd"); !ok || code != 125 {
		t.Fatalf("cmd = %d, %v", code, ok)
	}
}
