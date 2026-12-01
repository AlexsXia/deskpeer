//go:build windows

package input

import "testing"

func TestHIDToScanCode(t *testing.T) {
	cases := []struct {
		code     uint32
		scan     uint16
		extended bool
	}{
		{0x04, 0x1E, false},
		{0x1E, 0x02, false},
		{0x28, 0x1C, false},
		{0x52, 0x48, true},
		{0x53, 0x45, true},
		{0x62, 0x52, false},
		{0x63, 0x53, false},
		{0xE0, 0x1D, false},
		{0xE4, 0x1D, true},
	}
	for _, tc := range cases {
		scan, extended, ok := hidToScanCode(tc.code)
		if !ok || scan != tc.scan || extended != tc.extended {
			t.Fatalf("0x%x -> (0x%x,%v,%v), want (0x%x,%v,true)", tc.code, scan, extended, ok, tc.scan, tc.extended)
		}
	}
	if _, _, ok := hidToScanCode(0x48); ok {
		t.Fatal("Pause (0x48) should not map to scan code 0x1D (Left Ctrl)")
	}
	if _, _, ok := hidToScanCode(0xFFFF); ok {
		t.Fatal("unknown HID code was accepted")
	}
}
