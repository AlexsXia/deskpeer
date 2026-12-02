package input

import "testing"

func TestMacKeyMappings(t *testing.T) {
	if code, ok := hidToMacKeycode(0x04); !ok || code != 0 {
		t.Fatalf("A = %d, %v", code, ok)
	}
	if code, ok := hidToMacKeycode(0x28); !ok || code != 36 {
		t.Fatalf("Return = %d, %v", code, ok)
	}
	if code, ok := keyNameToMacKeycode("pagedown"); !ok || code != 121 {
		t.Fatalf("PageDown = %d, %v", code, ok)
	}
	if code, ok := keyNameToMacKeycode("cmd"); !ok || code != 55 {
		t.Fatalf("cmd = %d, %v", code, ok)
	}
}
