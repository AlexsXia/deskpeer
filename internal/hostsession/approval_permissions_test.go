package hostsession

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"syngnat.top/deskpeer/internal/protocol"
)

func TestApprovalPermissionsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "approval.json")
	want := protocol.Permissions{Screen: true, Mouse: true, Keyboard: false, Clipboard: true}
	if err := SaveApproval(statePath, ApprovalState{SessionID: "session-1", Permissions: want, ExpiresAt: time.Now().Add(time.Minute).Unix()}); err != nil {
		t.Fatal(err)
	}
	state, err := LoadApproval(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if state.Permissions != want {
		t.Fatalf("state permissions = %#v, want %#v", state.Permissions, want)
	}

	commandPath := filepath.Join(dir, "approval-command.json")
	if err := RequestApprovalDecisionWithPermissions(commandPath, "session-1", ActionAllow, want); err != nil {
		t.Fatal(err)
	}
	command, err := LoadApprovalCommand(commandPath)
	if err != nil {
		t.Fatal(err)
	}
	if command.Permissions != want {
		t.Fatalf("command permissions = %#v, want %#v", command.Permissions, want)
	}
}
func TestHostSendFileCommand(t *testing.T) {
	path := filepath.Join(t.TempDir(), "host-session-command.json")
	source := filepath.Join(t.TempDir(), "report.txt")
	if err := os.WriteFile(source, []byte("report"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := RequestSendFile(path, "session-1", source); err != nil {
		t.Fatal(err)
	}
	command, err := LoadCommand(path)
	if err != nil {
		t.Fatal(err)
	}
	if command.Action != ActionSendFile || command.SessionID != "session-1" || command.Path != source {
		t.Fatalf("command = %#v", command)
	}
}
