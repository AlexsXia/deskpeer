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

func TestMacKeypadMappings(t *testing.T) {
	tests := []struct {
		name string
		hid  uint32
		mac  uint16
	}{
		{"NumLock/Clear", 0x53, 71},
		{"NumpadDivide", 0x54, 75},
		{"NumpadMultiply", 0x55, 67},
		{"NumpadSubtract", 0x56, 78},
		{"NumpadAdd", 0x57, 69},
		{"NumpadEnter", 0x58, 76},
		{"Numpad1", 0x59, 83},
		{"Numpad2", 0x5a, 84},
		{"Numpad3", 0x5b, 85},
		{"Numpad4", 0x5c, 86},
		{"Numpad5", 0x5d, 87},
		{"Numpad6", 0x5e, 88},
		{"Numpad7", 0x5f, 89},
		{"Numpad8", 0x60, 91},
		{"Numpad9", 0x61, 92},
		{"Numpad0", 0x62, 82},
		{"NumpadDecimal", 0x63, 65},
		{"NumpadEqual", 0x67, 81},
	}
	for _, tt := range tests {
		code, ok := hidToMacKeycode(tt.hid)
		if !ok || code != tt.mac {
			t.Errorf("%s (HID 0x%02x) = %d, %v; want %d, true", tt.name, tt.hid, code, ok, tt.mac)
		}
	}
}
