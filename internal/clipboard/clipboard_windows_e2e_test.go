//go:build windows

package clipboard

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestWindowsFileClipboardRoundTrip(t *testing.T) {
	if os.Getenv("DESKPEER_CLIPBOARD_E2E") != "1" {
		t.Skip("set DESKPEER_CLIPBOARD_E2E=1 to exercise the system clipboard")
	}
	backend := New()
	previousKind, previousData, previousErr := backend.Read()

	dir := t.TempDir()
	paths := []string{filepath.Join(dir, "one.txt"), filepath.Join(dir, "two.txt")}
	for _, path := range paths {
		if err := os.WriteFile(path, []byte(filepath.Base(path)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	data, err := EncodeFiles(paths)
	if err != nil {
		t.Fatal(err)
	}
	if err := backend.Write(KindFiles, data); err != nil {
		t.Fatal(err)
	}
	kind, gotData, err := backend.Read()
	if err != nil {
		t.Fatal(err)
	}
	if kind != KindFiles {
		t.Fatalf("kind = %d, want files", kind)
	}
	got, err := DecodeFiles(gotData)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := DecodeFiles(data)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("files = %#v, want %#v", got, want)
	}
	if previousErr == nil {
		if err := backend.Write(previousKind, previousData); err != nil {
			t.Logf("restore clipboard: %v", err)
		}
	}
}
