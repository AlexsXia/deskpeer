package main

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"syngnat.top/deskpeer/internal/protocol"
)

func TestFileTransferFormattingAndErrorLocalization(t *testing.T) {
	if got := formatTransferBytes(512); got != "512 B" {
		t.Fatalf("formatTransferBytes(512) = %q", got)
	}
	if got := formatTransferBytes(1536); got != "1.5 KB" {
		t.Fatalf("formatTransferBytes(1536) = %q", got)
	}
	if got := formatTransferBytes(3 * 1024 * 1024); got != "3.0 MB" {
		t.Fatalf("formatTransferBytes(3MB) = %q", got)
	}
	if got := formatTransferProgress(50, 200); got != "50 B / 200 B · 25%" {
		t.Fatalf("formatTransferProgress(50, 200) = %q", got)
	}
	if got := formatTransferProgress(0, 0); got != "0 B / 0 B · 100%" {
		t.Fatalf("formatTransferProgress(0, 0) = %q", got)
	}

	prevLocale := appLocale
	prevChosen := appChosenLocale
	appLocale = func() string { return "en-US" }
	appChosenLocale = func() string { return "en" }
	t.Cleanup(func() {
		appLocale = prevLocale
		appChosenLocale = prevChosen
	})

	if got := localizeFileTransferError(errors.New("only regular files can be sent")); !strings.Contains(got, "regular files") {
		t.Fatalf("unexpected localized error: %q", got)
	}
}

func TestControllerSessionFileTransferControlFeedback(t *testing.T) {
	prevLocale := appLocale
	prevChosen := appChosenLocale
	appLocale = func() string { return "en-US" }
	appChosenLocale = func() string { return "en" }
	t.Cleanup(func() {
		appLocale = prevLocale
		appChosenLocale = prevChosen
	})

	cs := &controllerSession{
		done: make(chan struct{}),
	}
	cs.firstFrameReady.Store(true)

	// 1. Remote FileDone completion ACK (even for 0-byte files) populates card with remote saved path
	// and is not overwritten by late local completion checks.
	ackPayload, err := json.Marshal(protocol.ControlMessage{
		Type:     protocol.ControlFileProgress,
		FileID:   "file-001",
		FileName: "empty.txt",
		FilePath: `C:\Users\Alice\Downloads\DeskPeer\empty.txt`,
		FileDone: true,
		Sent:     0,
		Total:    0,
	})
	if err != nil {
		t.Fatal(err)
	}
	cs.handleControl(ackPayload)

	snap := cs.fileTransferSnapshot()
	if !snap.visible || snap.active || snap.tone != badgeSuccess {
		t.Fatalf("unexpected snapshot after ACK: %+v", snap)
	}
	if !strings.Contains(snap.detail, `C:\Users\Alice\Downloads\DeskPeer\empty.txt`) {
		t.Fatalf("expected remote path in detail, got %q", snap.detail)
	}
	if !cs.isFileTransferCompleted("file-001") {
		t.Fatal("expected file-001 recorded completed")
	}

	// 2. Remote ErrorCodeFileTransfer surfaces persistent danger card even after firstFrameReady.
	errPayload, err := json.Marshal(protocol.ControlMessage{
		Type:    protocol.ControlError,
		Code:    protocol.ErrorCodeFileTransfer,
		Message: "File transfer is disabled on the remote device.",
	})
	if err != nil {
		t.Fatal(err)
	}
	cs.handleControl(errPayload)

	snap = cs.fileTransferSnapshot()
	if !snap.visible || snap.active || snap.tone != badgeDanger {
		t.Fatalf("unexpected danger snapshot: %+v", snap)
	}
	if snap.detail != "File transfer is disabled on the remote device." {
		t.Fatalf("detail = %q", snap.detail)
	}

	// Dismissing clears visibility.
	cs.dismissFileTransferCard()
	snap = cs.fileTransferSnapshot()
	if snap.visible {
		t.Fatalf("expected card hidden after dismiss, got %+v", snap)
	}

	// Auto-hide timer should eventually dismiss success cards.
	cs.updateFileTransfer("send", "file-002", "auto.txt", "Saved on remote device", 10, 10, false, badgeSuccess, 20*time.Millisecond)
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if !cs.fileTransferSnapshot().visible {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("expected auto-hide timer to dismiss success card")
}
