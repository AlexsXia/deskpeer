package unattended

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSetVerifyDisable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "unattended.json")
	if ok, err := Verify(path, "anything"); err != nil || ok {
		t.Fatalf("missing state: ok=%v err=%v", ok, err)
	}
	if err := SetPassword(path, "short"); err == nil {
		t.Fatal("short password accepted")
	}
	if err := SetPassword(path, "correct horse battery staple"); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %o", info.Mode().Perm())
	}
	if ok, err := Verify(path, "wrong password"); err != nil || ok {
		t.Fatalf("wrong password: ok=%v err=%v", ok, err)
	}
	if ok, err := Verify(path, "correct horse battery staple"); err != nil || !ok {
		t.Fatalf("correct password: ok=%v err=%v", ok, err)
	}
	if err := Disable(path); err != nil {
		t.Fatal(err)
	}
	if ok, err := Verify(path, "correct horse battery staple"); err != nil || ok {
		t.Fatalf("disabled state: ok=%v err=%v", ok, err)
	}
}
