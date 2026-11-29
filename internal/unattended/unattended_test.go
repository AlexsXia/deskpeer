package unattended

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSetVerifyDisable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "unattended.json")
	if ok, err := Verify(path, "123456"); err != nil || ok {
		t.Fatalf("missing state: ok=%v err=%v", ok, err)
	}
	for _, pin := range []string{"", "12345", "1234567", "12345a"} {
		if err := SetPassword(path, pin); err == nil {
			t.Fatalf("invalid PIN %q accepted", pin)
		}
	}
	const pin = "012345"
	if err := SetPassword(path, pin); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %o", info.Mode().Perm())
	}
	if ok, err := Verify(path, "654321"); err != nil || ok {
		t.Fatalf("wrong PIN: ok=%v err=%v", ok, err)
	}
	if ok, err := Verify(path, pin); err != nil || !ok {
		t.Fatalf("correct PIN: ok=%v err=%v", ok, err)
	}
	if err := Disable(path); err != nil {
		t.Fatal(err)
	}
	if ok, err := Verify(path, pin); err != nil || ok {
		t.Fatalf("disabled state: ok=%v err=%v", ok, err)
	}
}

func TestNormalizePIN(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"012345", "012345"},
		{"123 456", "123456"},
		{"PIN: 123-456", "123456"},
		{"1234567", "123456"},
		{"abc", ""},
	}
	for _, tt := range tests {
		if got := NormalizePIN(tt.in); got != tt.want {
			t.Errorf("NormalizePIN(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
