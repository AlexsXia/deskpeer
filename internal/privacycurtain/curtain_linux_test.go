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
