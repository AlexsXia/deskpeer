package filetransfer

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestClipboardPasteFailClosedWhenUnauthorized(t *testing.T) {
	srcDir := t.TempDir()
	dstDir := t.TempDir()
	src := filepath.Join(srcDir, "secret.txt")
	if err := os.WriteFile(src, []byte("sensitive"), 0o600); err != nil {
		t.Fatal(err)
	}
	batchID := NewClipboardBatchID()
	var frames [][]byte
	if err := SendClipboardPasteBatchWithOpener(nil, batchID, []string{src}, nil, func(b []byte) error {
		frames = append(frames, append([]byte(nil), b...))
		return nil
	}, nil, nil); err != nil {
		t.Fatalf("SendClipboardPasteBatchWithOpener: %v", err)
	}

	rx, err := NewReceiver(dstDir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rx.Close() }()

	// Even if legacy allowClipboardFiles is false (default), unauthorized PurposeClipboardPaste
	// must fail closed with ErrClipboardFilesDisabled across manifest + pipelined chunks + complete.
	for i, frame := range frames {
		_, herr := rx.Handle(frame)
		if !errors.Is(herr, ErrClipboardFilesDisabled) {
			t.Fatalf("frame %d err = %v, want ErrClipboardFilesDisabled", i, herr)
		}
	}
	entries, err := os.ReadDir(dstDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected zero files written when unauthorized, got %d", len(entries))
	}
}

func TestClipboardPasteAuthorizedMultiFileAndFolderRoundTrip(t *testing.T) {
	srcRoot := t.TempDir()
	dstBase := t.TempDir()

	topFile := filepath.Join(srcRoot, "notes.txt")
	if err := os.WriteFile(topFile, []byte("hello top"), 0o600); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(srcRoot, "project")
	subDir := filepath.Join(folder, "sub")
	if err := os.MkdirAll(subDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "a.md"), []byte("alpha"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subDir, "b.go"), []byte("package sub"), 0o600); err != nil {
		t.Fatal(err)
	}

	batchID := NewClipboardBatchID()
	stageDir, err := ClipboardStagingDir(dstBase, batchID)
	if err != nil {
		t.Fatalf("ClipboardStagingDir: %v", err)
	}
	rx, err := NewReceiver(dstBase)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rx.Close() }()
	if err := rx.AuthorizeClipboardPasteBatch(batchID, stageDir); err != nil {
		t.Fatalf("AuthorizeClipboardPasteBatch: %v", err)
	}

	var frames [][]byte
	if err := SendClipboardPasteBatchWithOpener(nil, batchID, []string{topFile, folder}, nil, func(b []byte) error {
		frames = append(frames, append([]byte(nil), b...))
		return nil
	}, nil, nil); err != nil {
		t.Fatalf("SendClipboardPasteBatchWithOpener: %v", err)
	}

	var collector ClipboardPasteBatch
	var readyPaths []string
	for _, frame := range frames {
		ev, herr := rx.Handle(frame)
		if herr != nil {
			t.Fatalf("rx.Handle: %v", herr)
		}
		if paths, ok := collector.Add(ev, stageDir); ok {
			readyPaths = paths
		}
	}

	wantTop := []string{
		filepath.Join(stageDir, "notes.txt"),
		filepath.Join(stageDir, "project"),
	}
	if !slices.Equal(readyPaths, wantTop) {
		t.Fatalf("readyPaths = %#v, want %#v", readyPaths, wantTop)
	}
	gotB, err := os.ReadFile(filepath.Join(stageDir, "project", "sub", "b.go"))
	if err != nil || string(gotB) != "package sub" {
		t.Fatalf("nested file read = (%q, %v), want package sub", string(gotB), err)
	}
	// Ensure dstBase root was NOT polluted with copied files (only .deskpeer-clipboard).
	rootEntries, err := os.ReadDir(dstBase)
	if err != nil {
		t.Fatal(err)
	}
	if len(rootEntries) != 1 || rootEntries[0].Name() != ClipboardStagingSubdir {
		t.Fatalf("unexpected dstBase entries: %+v", rootEntries)
	}
}

func TestPruneClipboardStagingDirs(t *testing.T) {
	base := t.TempDir()
	var ids []string
	for i := 0; i < 6; i++ {
		id := NewClipboardBatchID()
		dir, err := ClipboardStagingDir(base, id)
		if err != nil {
			t.Fatal(err)
		}
		ts := time.Now().Add(time.Duration(i-10) * time.Minute)
		if err := os.Chtimes(dir, ts, ts); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	PruneClipboardStagingDirs(base, 3)
	entries, err := os.ReadDir(filepath.Join(base, ClipboardStagingSubdir))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 3 {
		t.Fatalf("remaining staging dirs = %d, want 3", len(entries))
	}
	var kept []string
	for _, e := range entries {
		kept = append(kept, e.Name())
	}
	for _, wantNew := range ids[3:] {
		if !slices.Contains(kept, wantNew) {
			t.Fatalf("expected newest batch %s to be kept, got %v", wantNew, kept)
		}
	}
	for _, wantOld := range ids[:3] {
		if slices.Contains(kept, wantOld) || strings.TrimSpace(wantOld) == "" {
			t.Fatalf("expected old batch %s to be pruned, got %v", wantOld, kept)
		}
	}
}
