//go:build linux

package privacycurtain

import (
	"testing"

	"github.com/jezek/xgb/xproto"
)

func TestSupportedLinuxEnv(t *testing.T) {
	cases := []struct {
		display     string
		sessionType string
		want        bool
	}{
		{display: ":0", sessionType: "x11", want: true},
		{display: ":1.0", sessionType: "", want: true},
		{display: " :0 ", sessionType: "Wayland", want: false},
		{display: "", sessionType: "x11", want: false},
		{display: "", sessionType: "", want: false},
	}
	for _, tc := range cases {
		if got := supportedLinuxEnv(tc.display, tc.sessionType); got != tc.want {
			t.Errorf("supportedLinuxEnv(%q, %q) = %v, want %v", tc.display, tc.sessionType, got, tc.want)
		}
	}
}

func TestFindKeycodeForP(t *testing.T) {
	keysyms := []xproto.Keysym{
		0x0061, 0x0041, // minKeycode (8) -> a/A
		0x0070, 0x0050, // minKeycode+1 (9) -> p/P
	}
	code, ok := findKeycodeForP(8, 2, 2, keysyms)
	if !ok || code != 9 {
		t.Fatalf("findKeycodeForP() = (%d, %v), want (9, true)", code, ok)
	}
	if _, ok := findKeycodeForP(8, 1, 2, keysyms[:2]); ok {
		t.Fatal("expected not found when P keysym absent")
	}
}

func TestLinuxGammaZeroAndLinearHelpers(t *testing.T) {
	if !isAllZeroXRandRGamma([]uint16{0, 0}, []uint16{0, 0}, []uint16{0, 0}) {
		t.Fatal("expected all-zero ramp detection")
	}
	if isAllZeroXRandRGamma([]uint16{0, 1}, []uint16{0, 0}, []uint16{0, 0}) {
		t.Fatal("expected non-zero ramp detection")
	}
	ramp := linearXRandRGamma(256)
	if len(ramp) != 256 || ramp[0] != 0 || ramp[255] != 0xFFFF || ramp[128] == 0 {
		t.Fatalf("unexpected linear ramp endpoints: len=%d first=%d mid=%d last=%d", len(ramp), ramp[0], ramp[128], ramp[255])
	}
}
