package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/hostsession"
	"syngnat.top/deskpeer/internal/protocol"
)

func TestHostApprovalBackdropClickAndEscapeDoNotDismissOrReject(t *testing.T) {
	cmdPath := filepath.Join(t.TempDir(), "host-approval-command.json")
	t.Setenv("DESKPEER_HOST_APPROVAL_COMMAND_PATH", cmdPath)

	origLocale := appLocale
	origChosen := appChosenLocale
	origSet := appSetLocale
	t.Cleanup(func() {
		appLocale = origLocale
		appChosenLocale = origChosen
		appSetLocale = origSet
	})
	appLocale = func() string { return "en" }
	appChosenLocale = func() string { return "en" }
	appSetLocale = func(string) {}

	a := &app{
		client:                  client.New(defaultServerURL),
		appearance:              appearanceLight,
		hostApprovalOpen:        true,
		hostApprovalPermissions: protocol.DefaultAttendedPermissions(),
		hostApproval: hostsession.ApprovalState{
			SessionID:      "sess-approval-1",
			ControllerID:   "guest-DM1234",
			ControllerName: "guest-DM",
			TransportHint:  "p2p",
			Permissions:    protocol.DefaultAttendedPermissions(),
			RequestedAt:    time.Now().Unix(),
		},
	}

	tester := ui.NewTester(a.view, 1060, 700)
	if !tester.HasText("Allow this device to control this PC?") {
		t.Fatal("approval dialog did not render")
	}

	// Clicking outside the 810x540 dialog (on the backdrop) must not close or reject.
	tester.ClickAt(20, 20)
	if !a.hostApprovalOpen {
		t.Fatal("clicking outside closed hostApprovalOpen")
	}
	if a.hostApprovalSubmitting {
		t.Fatal("clicking outside triggered a host approval decision")
	}

	// Pressing Escape must also keep the confirmation dialog open without rejecting.
	tester.Key(0, ui.KeyEscape)
	if !a.hostApprovalOpen {
		t.Fatal("pressing Escape closed hostApprovalOpen")
	}
	if a.hostApprovalSubmitting {
		t.Fatal("pressing Escape triggered a host approval decision")
	}
	if _, err := os.Stat(cmdPath); !os.IsNotExist(err) {
		t.Fatalf("expected no approval decision file, got stat err=%v", err)
	}

	// Clicking the explicit Decline Access button writes the reject decision.
	if err := tester.Click("Decline Access"); err != nil {
		t.Fatalf("Click(Decline Access): %v", err)
	}
	cmd, err := hostsession.LoadApprovalCommand(cmdPath)
	if err != nil {
		t.Fatalf("LoadApprovalCommand: %v", err)
	}
	if cmd.SessionID != "sess-approval-1" || cmd.Action != hostsession.ActionReject {
		t.Fatalf("approval command = %+v", cmd)
	}
}

func TestApplyHostApprovalNoExpiryStaysOpen(t *testing.T) {
	a := &app{}
	state := hostsession.ApprovalState{
		SessionID:    "sess-manual-1",
		ControllerID: "guest-1234",
		Permissions:  protocol.DefaultAttendedPermissions(),
		RequestedAt:  time.Now().Unix(),
		ExpiresAt:    0,
	}
	if !state.Live(time.Now().Add(time.Hour)) {
		t.Fatal("manual approval state should stay live with ExpiresAt == 0")
	}
	a.applyHostApproval(state, true)
	if !a.hostApprovalOpen || a.hostApproval.SessionID != "sess-manual-1" {
		t.Fatalf("expected hostApprovalOpen=true for sess-manual-1, got open=%v session=%q", a.hostApprovalOpen, a.hostApproval.SessionID)
	}
	a.applyHostApproval(hostsession.ApprovalState{}, false)
	if a.hostApprovalOpen || a.hostApproval.SessionID != "" {
		t.Fatalf("expected closed state after open=false, got open=%v session=%q", a.hostApprovalOpen, a.hostApproval.SessionID)
	}
}
