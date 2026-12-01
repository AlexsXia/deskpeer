package clipboard

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"
)

func TestValidate(t *testing.T) {
	if err := Validate(KindText, []byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := Validate(KindPNG, []byte{1, 2, 3}); err != nil {
		t.Fatal(err)
	}
	if err := Validate(0, []byte("x")); err == nil {
		t.Fatal("unknown kind accepted")
	}
	if err := Validate(KindText, nil); err == nil {
		t.Fatal("empty clipboard accepted")
	}
	if err := Validate(KindPNG, make([]byte, MaxBytes+1)); err == nil {
		t.Fatal("oversized clipboard accepted")
	}
}

func TestFileListRoundTrip(t *testing.T) {
	dir := t.TempDir()
	paths := []string{filepath.Join(dir, "one.txt"), filepath.Join(dir, "two.txt")}
	data, err := EncodeFiles(paths)
	if err != nil {
		t.Fatal(err)
	}
	if err := Validate(KindFiles, data); err != nil {
		t.Fatal(err)
	}
	got, err := DecodeFiles(data)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, paths) {
		t.Fatalf("paths = %#v, want %#v", got, paths)
	}
	if _, err := EncodeFiles([]string{"relative.txt"}); err == nil {
		t.Fatal("relative clipboard path was accepted")
	}
}
func TestFilesHashTracksMetadata(t *testing.T) {
	path := filepath.Join(t.TempDir(), "changing.txt")
	if err := os.WriteFile(path, []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	first, err := FilesHash([]string{path})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("two-two"), 0o600); err != nil {
		t.Fatal(err)
	}
	next := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(path, next, next); err != nil {
		t.Fatal(err)
	}
	second, err := FilesHash([]string{path})
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("file metadata change did not change the clipboard hash")
	}
}

func TestClipboardChangeCounter(t *testing.T) {
	counter, ok := New().(ChangeCounter)
	if !ok {
		if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
			t.Fatalf("expected ChangeCounter implementation on %s", runtime.GOOS)
		}
		return
	}
	seq1, valid1 := counter.ChangeCount()
	seq2, valid2 := counter.ChangeCount()
	if valid1 != valid2 {
		t.Fatalf("ChangeCount validity changed between calls: %t vs %t", valid1, valid2)
	}
	if runtime.GOOS == "darwin" && (!valid1 || seq1 != seq2) {
		t.Fatalf("darwin ChangeCount = (%d, %t) then (%d, %t), want stable valid count", seq1, valid1, seq2, valid2)
	}
}
