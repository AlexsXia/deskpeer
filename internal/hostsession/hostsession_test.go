package hostsession

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"syngnat.top/deskpeer/internal/protocol"
)

func TestStateSaveLoadAndLiveness(t *testing.T) {
	path := filepath.Join(t.TempDir(), "host-session.json")
	now := time.Now().UTC()
	state := State{
		Active:       true,
		SessionID:    "session-1",
		ControllerID: "controller-1",
		Transport:    "p2p",
		StartedAt:    now.Add(-time.Minute).Unix(),
		UpdatedAt:    now.Unix(),
	}
	if err := SaveState(path, state); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("state permissions = %o", info.Mode().Perm())
	}
	got, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.SessionID != state.SessionID || got.ControllerID != state.ControllerID || got.Transport != state.Transport {
		t.Fatalf("state = %#v, want %#v", got, state)
	}
	if !got.Live(now) {
		t.Fatal("fresh state is not live")
	}
	if got.Live(now.Add(staleAfter + time.Second)) {
		t.Fatal("stale state is still live")
	}
	if err := ClearState(path); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadState(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("LoadState after clear = %v", err)
	}
}

func TestDisconnectCommandIsBoundToSession(t *testing.T) {
	path := filepath.Join(t.TempDir(), "host-session-command.json")
	if err := RequestDisconnect(path, "session-1"); err != nil {
		t.Fatal(err)
	}
	command, err := LoadCommand(path)
	if err != nil {
		t.Fatal(err)
	}
	if command.Action != ActionDisconnect || command.SessionID != "session-1" || command.RequestedAt == 0 {
		t.Fatalf("command = %#v", command)
	}
	if err := ClearCommand(path); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCommand(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("LoadCommand after clear = %v", err)
	}
}

func TestRejectsEmptySessionID(t *testing.T) {
	path := filepath.Join(t.TempDir(), "host-session-command.json")
	if err := RequestDisconnect(path, "  "); err == nil {
		t.Fatal("RequestDisconnect accepted an empty session id")
	}
}

func TestApprovalStateAndDecision(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "host-approval.json")
	commandPath := filepath.Join(dir, "host-approval-command.json")
	now := time.Now().UTC()
	state := ApprovalState{
		SessionID:    "session-2",
		ControllerID: "controller-2",
		TargetID:     "target-2",
		RequestedAt:  now.Unix(),
		ExpiresAt:    now.Add(30 * time.Second).Unix(),
	}
	if err := SaveApproval(statePath, state); err != nil {
		t.Fatal(err)
	}
	got, err := LoadApproval(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Live(now) || got.SessionID != state.SessionID || got.ControllerID != state.ControllerID {
		t.Fatalf("approval = %#v", got)
	}
	if got.Remaining(now) < 29*time.Second {
		t.Fatalf("remaining = %v", got.Remaining(now))
	}
	if got.Live(now.Add(31 * time.Second)) {
		t.Fatal("expired approval is still live")
	}
	noExpiry := ApprovalState{
		SessionID:    "session-no-expiry",
		ControllerID: "controller-2",
		TargetID:     "target-2",
		RequestedAt:  now.Unix(),
		ExpiresAt:    0,
	}
	if !noExpiry.Live(now.Add(2 * time.Hour)) {
		t.Fatal("manual approval without expiry should stay live")
	}
	if (ApprovalState{SessionID: "   ", ExpiresAt: 0}).Live(now) {
		t.Fatal("empty session id should not be live")
	}
	if err := RequestApprovalDecision(commandPath, state.SessionID, ActionAllow); err != nil {
		t.Fatal(err)
	}
	command, err := LoadApprovalCommand(commandPath)
	if err != nil {
		t.Fatal(err)
	}
	if command.SessionID != state.SessionID || command.Action != ActionAllow || command.RequestedAt == 0 {
		t.Fatalf("approval command = %#v", command)
	}
	if err := ClearApprovalCommand(commandPath); err != nil {
		t.Fatal(err)
	}
	if err := ClearApproval(statePath); err != nil {
		t.Fatal(err)
	}
}

func TestApprovalDecisionValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "host-approval-command.json")
	if err := RequestApprovalDecision(path, "", ActionAllow); err == nil {
		t.Fatal("accepted empty approval session")
	}
	if err := RequestApprovalDecision(path, "session-1", "invalid"); err == nil {
		t.Fatal("accepted invalid approval action")
	}
}

func TestQueuedCommandsPreserveConcurrentSendFileAndDisconnect(t *testing.T) {
	cmdDir := filepath.Join(t.TempDir(), "host-session-commands")
	filePath := filepath.Join(t.TempDir(), "notes.txt")
	if err := EnqueueSendFile(cmdDir, "sess-1", filePath); err != nil {
		t.Fatal(err)
	}
	if err := EnqueueDisconnect(cmdDir, "sess-1"); err != nil {
		t.Fatal(err)
	}
	cmds, err := LoadQueuedCommands(cmdDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(cmds) != 2 || cmds[0].Command.Action != ActionSendFile || cmds[1].Command.Action != ActionDisconnect {
		t.Fatalf("queued commands = %#v", cmds)
	}
	for _, item := range cmds {
		if err := RemoveQueuedCommand(item.Path); err != nil {
			t.Fatal(err)
		}
	}
	remaining, err := LoadQueuedCommands(cmdDir)
	if err != nil || len(remaining) != 0 {
		t.Fatalf("remaining = %#v err=%v", remaining, err)
	}
}

func TestShieldCommandsAndTrustApproval(t *testing.T) {
	dir := t.TempDir()
	cmdDir := filepath.Join(dir, "host-session-commands")
	approvalPath := filepath.Join(dir, "host-approval-command.json")

	if err := EnqueuePauseInput(cmdDir, "s-1", true); err != nil {
		t.Fatal(err)
	}
	if err := EnqueueSetPrivacyCurtain(cmdDir, "s-1", true); err != nil {
		t.Fatal(err)
	}
	if err := EnqueueUpdatePermissions(cmdDir, "s-1", protocol.Permissions{Mouse: false, Clipboard: true}); err != nil {
		t.Fatal(err)
	}
	cmds, err := LoadQueuedCommands(cmdDir)
	if err != nil || len(cmds) != 3 {
		t.Fatalf("cmds = %#v err=%v", cmds, err)
	}
	if cmds[0].Command.Action != ActionPauseInput || cmds[1].Command.Action != ActionSetPrivacyCurtain || cmds[2].Command.Action != ActionUpdatePermissions {
		t.Fatalf("unexpected actions: %#v", cmds)
	}
	if cmds[2].Command.Permissions == nil || !cmds[2].Command.Permissions.Screen || !cmds[2].Command.Permissions.Clipboard {
		t.Fatalf("unexpected permissions: %#v", cmds[2].Command.Permissions)
	}

	if err := RequestApprovalDecisionFull(approvalPath, "s-1", ActionAllow, protocol.Permissions{Mouse: true}, true); err != nil {
		t.Fatal(err)
	}
	gotApp, err := LoadApprovalCommand(approvalPath)
	if err != nil || !gotApp.TrustController || !gotApp.Permissions.Mouse {
		t.Fatalf("got approval = %#v err=%v", gotApp, err)
	}

	// ClearApprovalIfMatch must not delete another session's approval file.
	statePath := filepath.Join(dir, "host-approval.json")
	if err := SaveApproval(statePath, ApprovalState{SessionID: "sess-b", ControllerID: "c", TargetID: "t", RequestedAt: 1, ExpiresAt: 9999999999}); err != nil {
		t.Fatal(err)
	}
	if err := ClearApprovalIfMatch(statePath, "sess-a"); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadApproval(statePath); err != nil {
		t.Fatalf("ClearApprovalIfMatch deleted mismatching session: %v", err)
	}
	if err := ClearApprovalIfMatch(statePath, "sess-b"); err != nil {
		t.Fatal(err)
	}

	// LoadQueuedCommands discards malformed JSON command files cleanly.
	corruptPath := filepath.Join(cmdDir, "999-corrupt.json")
	if err := os.WriteFile(corruptPath, []byte("{not-json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadQueuedCommands(cmdDir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(corruptPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected corrupt command file to be removed, stat err = %v", err)
	}
}

func TestSessionKindRoundTripAndHelpers(t *testing.T) {
	dir := t.TempDir()
	now := time.Now().UTC()

	// State JSON round-trip + IsAgentCLI helper.
	statePath := filepath.Join(dir, "host-session.json")
	agentState := State{
		Active:       true,
		SessionID:    "sess-agent-1",
		SessionKind:  protocol.SessionKindAgent,
		ControllerID: "ctrl-1",
		Permissions:  protocol.AgentOnlyPermissions(),
		StartedAt:    now.Unix(),
		UpdatedAt:    now.Unix(),
	}
	if err := SaveState(statePath, agentState); err != nil {
		t.Fatal(err)
	}
	gotState, err := LoadState(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if gotState.SessionKind != protocol.SessionKindAgent || !gotState.IsAgentCLI() {
		t.Fatalf("loaded agent state = %#v, want session_kind=agent", gotState)
	}
	if gotState.Permissions != protocol.AgentOnlyPermissions() {
		t.Fatalf("loaded agent permissions = %#v, want AgentOnlyPermissions", gotState.Permissions)
	}
	if (State{SessionKind: " AGENT "}).IsAgentCLI() != true {
		t.Fatal("State.IsAgentCLI should normalize case and whitespace")
	}
	if (State{SessionKind: protocol.SessionKindDesktop}).IsAgentCLI() {
		t.Fatal("desktop State must not report IsAgentCLI=true")
	}
	if (State{}).IsAgentCLI() {
		t.Fatal("empty State must not report IsAgentCLI=true")
	}

	// ApprovalState JSON round-trip + IsAgentCLI helper.
	approvalPath := filepath.Join(dir, "host-approval.json")
	agentApproval := ApprovalState{
		SessionID:    "sess-agent-2",
		SessionKind:  protocol.SessionKindAgent,
		ControllerID: "guest-1",
		TargetID:     "target-1",
		Permissions:  protocol.AgentOnlyPermissions(),
		RequestedAt:  now.Unix(),
	}
	if err := SaveApproval(approvalPath, agentApproval); err != nil {
		t.Fatal(err)
	}
	gotApproval, err := LoadApproval(approvalPath)
	if err != nil {
		t.Fatal(err)
	}
	if gotApproval.SessionKind != protocol.SessionKindAgent || !gotApproval.IsAgentCLI() {
		t.Fatalf("loaded agent approval = %#v, want session_kind=agent", gotApproval)
	}
	if (ApprovalState{SessionKind: " AGENT "}).IsAgentCLI() != true {
		t.Fatal("ApprovalState.IsAgentCLI should normalize case and whitespace")
	}
	if (ApprovalState{SessionKind: protocol.SessionKindDesktop}).IsAgentCLI() {
		t.Fatal("desktop ApprovalState must not report IsAgentCLI=true")
	}
	if (ApprovalState{}).IsAgentCLI() {
		t.Fatal("empty ApprovalState must not report IsAgentCLI=true")
	}

	// RequestApprovalDecisionFull must preserve AgentOnlyPermissions without forcing Screen=true or TrustController=true.
	cmdPath := filepath.Join(dir, "host-approval-command.json")
	if err := RequestApprovalDecisionFull(cmdPath, "sess-agent-2", ActionAllow, protocol.AgentOnlyPermissions(), true); err != nil {
		t.Fatal(err)
	}
	gotCmd, err := LoadApprovalCommand(cmdPath)
	if err != nil {
		t.Fatal(err)
	}
	if gotCmd.Permissions != protocol.AgentOnlyPermissions() {
		t.Fatalf("agent approval command permissions = %#v, want AgentOnlyPermissions (Screen=false)", gotCmd.Permissions)
	}
	if gotCmd.TrustController {
		t.Fatal("agent approval command must force TrustController=false")
	}

	// Shell session helpers and RequestApprovalDecisionFull isolation.
	shellState := State{SessionKind: " SHELL "}
	if !shellState.IsShell() || shellState.IsAgentCLI() {
		t.Fatalf("shell state helpers mismatch: isShell=%v isAgent=%v", shellState.IsShell(), shellState.IsAgentCLI())
	}
	if (State{SessionKind: protocol.SessionKindDesktop}).IsShell() || (State{}).IsShell() {
		t.Fatal("non-shell State must not report IsShell=true")
	}
	shellApproval := ApprovalState{SessionKind: " shell "}
	if !shellApproval.IsShell() || shellApproval.IsAgentCLI() {
		t.Fatalf("shell approval helpers mismatch: isShell=%v isAgent=%v", shellApproval.IsShell(), shellApproval.IsAgentCLI())
	}
	if (ApprovalState{SessionKind: protocol.SessionKindAgent}).IsShell() || (ApprovalState{}).IsShell() {
		t.Fatal("non-shell ApprovalState must not report IsShell=true")
	}
	if err := RequestApprovalDecisionFull(cmdPath, "sess-shell-1", ActionAllow, protocol.ShellOnlyPermissions(), true); err != nil {
		t.Fatal(err)
	}
	gotShellCmd, err := LoadApprovalCommand(cmdPath)
	if err != nil {
		t.Fatal(err)
	}
	if gotShellCmd.Permissions != protocol.ShellOnlyPermissions() {
		t.Fatalf("shell approval command permissions = %#v, want ShellOnlyPermissions (Screen=false)", gotShellCmd.Permissions)
	}
	if gotShellCmd.TrustController {
		t.Fatal("shell approval command must force TrustController=false")
	}

	// File Transfer session helpers and RequestApprovalDecisionFull isolation.
	filesState := State{SessionKind: " FILES "}
	if !filesState.IsFiles() || filesState.IsAgentCLI() || filesState.IsShell() {
		t.Fatalf("files state helpers mismatch: isFiles=%v isAgent=%v isShell=%v", filesState.IsFiles(), filesState.IsAgentCLI(), filesState.IsShell())
	}
	if (State{SessionKind: protocol.SessionKindDesktop}).IsFiles() || (State{}).IsFiles() {
		t.Fatal("non-files State must not report IsFiles=true")
	}
	filesApproval := ApprovalState{SessionKind: " files "}
	if !filesApproval.IsFiles() || filesApproval.IsAgentCLI() || filesApproval.IsShell() {
		t.Fatalf("files approval helpers mismatch: isFiles=%v isAgent=%v isShell=%v", filesApproval.IsFiles(), filesApproval.IsAgentCLI(), filesApproval.IsShell())
	}
	if err := RequestApprovalDecisionFull(cmdPath, "sess-files-1", ActionAllow, protocol.FilesOnlyPermissions(), true); err != nil {
		t.Fatal(err)
	}
	gotFilesCmd, err := LoadApprovalCommand(cmdPath)
	if err != nil {
		t.Fatal(err)
	}
	if gotFilesCmd.Permissions != protocol.FilesOnlyPermissions() {
		t.Fatalf("files approval command permissions = %#v, want FilesOnlyPermissions (Screen=false)", gotFilesCmd.Permissions)
	}
	if gotFilesCmd.TrustController {
		t.Fatal("files approval command must force TrustController=false")
	}
}
