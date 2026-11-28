package filetransfer

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSafeNameRejectsTraversalAndReservedNames(t *testing.T) {
	bad := []string{"", ".", "..", "../secret.txt", `..\\secret.txt`, `C:\\Windows\\win.ini`, "CON", "nul.txt", "a/b.txt"}
	for _, name := range bad {
		if _, err := SafeName(name); err == nil {
			t.Fatalf("SafeName(%q) was accepted", name)
		}
	}
	for _, name := range []string{"report.txt", "a..b.txt", "屏幕截图.png"} {
		if got, err := SafeName(name); err != nil || got != name {
			t.Fatalf("SafeName(%q) = %q, %v", name, got, err)
		}
	}
}

func TestFileTransferRoundTrip(t *testing.T) {
	sourceDir := t.TempDir()
	destDir := t.TempDir()
	content := bytes.Repeat([]byte("DeskPeer file transfer\n"), 40000)
	source := filepath.Join(sourceDir, "sample.txt")
	if err := os.WriteFile(source, content, 0o600); err != nil {
		t.Fatal(err)
	}
	receiver, err := NewReceiver(destDir)
	if err != nil {
		t.Fatal(err)
	}
	var frames [][]byte
	var progress int64
	done := make(chan struct{})
	manifest, err := SendFile(done, source, func(data []byte) error {
		frames = append(frames, append([]byte(nil), data...))
		return nil
	}, func() uint64 { return 0 }, func(event Event) {
		progress = event.Sent
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(frames) < 2 || progress != int64(len(content)) {
		t.Fatalf("frames=%d progress=%d", len(frames), progress)
	}
	var completed Event
	for _, frame := range frames {
		event, err := receiver.Handle(frame)
		if err != nil {
			t.Fatal(err)
		}
		if event.Type == "complete" {
			completed = event
		}
	}
	if completed.Type != "complete" {
		t.Fatal("transfer did not complete")
	}
	got, err := os.ReadFile(completed.Path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, content) {
		t.Fatal("received file differs")
	}
	sum := sha256.Sum256(content)
	if manifest.SHA256 != hex.EncodeToString(sum[:]) {
		t.Fatal("manifest checksum differs")
	}
}

func TestFileTransferRejectsChecksumMismatch(t *testing.T) {
	receiver, err := NewReceiver(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	manifest := Manifest{ID: strings.Repeat("a", 32), Name: "bad.txt", Size: 3, SHA256: strings.Repeat("0", 64)}
	frame, _ := EncodeManifest(manifest)
	if _, err := receiver.Handle(frame); err != nil {
		t.Fatal(err)
	}
	chunk, _ := EncodeChunk(manifest.ID, 0, []byte("bad"))
	if _, err := receiver.Handle(chunk); err != nil {
		t.Fatal(err)
	}
	complete, _ := EncodeComplete(Complete{ID: manifest.ID})
	if _, err := receiver.Handle(complete); err == nil {
		t.Fatal("checksum mismatch was accepted")
	}
}
