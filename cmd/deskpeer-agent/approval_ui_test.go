package main

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"syngnat.top/deskpeer/internal/consent"
	"syngnat.top/deskpeer/internal/hostsession"
	"syngnat.top/deskpeer/internal/protocol"
)

func TestUIApprovalPrompterWaitsForDecision(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "host-approval.json")
	commandPath := filepath.Join(dir, "host-approval-command.json")
	prompter := &uiApprovalPrompter{statePath: statePath, commandPath: commandPath}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	result := make(chan consent.Decision, 1)
	errs := make(chan error, 1)
	go func() {
		decision, err := prompter.Ask(ctx, consent.Request{SessionID: "session-1", ControllerID: "controller-1", TargetID: "target-1", Permissions: protocol.DefaultAttendedPermissions()})
		result <- decision
		errs <- err
	}()
	deadline := time.Now().Add(2 * time.Second)
	for {
		state, err := hostsession.LoadApproval(statePath)
		if err == nil && state.SessionID == "session-1" {
			if state.ExpiresAt != 0 {
				t.Fatalf("ExpiresAt = %d, want 0 (no auto-expiry)", state.ExpiresAt)
			}
			if !state.Live(time.Now().Add(time.Hour)) {
				t.Fatal("approval state should remain live without auto-expiry")
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("approval state was not written")
		}
		time.Sleep(20 * time.Millisecond)
	}
	want := protocol.DefaultAttendedPermissions()
	want.Mouse = false
	if err := hostsession.RequestApprovalDecisionWithPermissions(commandPath, "session-1", hostsession.ActionAllow, want); err != nil {
		t.Fatal(err)
	}
	decision := <-result
	if !decision.Allowed || decision.Permissions.Mouse || !decision.Permissions.Keyboard {
		t.Fatalf("decision = %#v", decision)
	}
	if err := <-errs; err != nil {
		t.Fatal(err)
	}
	if _, err := hostsession.LoadApproval(statePath); err == nil {
		t.Fatal("approval state was not cleared")
	}
}
