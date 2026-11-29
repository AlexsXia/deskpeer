package main

import (
	"testing"

	"syngnat.top/deskpeer/internal/client"
)

func TestFinishGuestJoinClearsBusyBeforeStartingSession(t *testing.T) {
	a := &app{
		busy:               true,
		guestCodeInput:     "123456789",
		guestCodeSelection: textInputSelection{Caret: 5, Pending: true},
	}
	started := false
	a.finishGuestJoin(client.GuestJoin{
		DeviceID: "guest-1",
		Target:   client.Device{ID: "target-1"},
	}, func() {
		if a.busy {
			t.Fatal("session started while connect was still busy")
		}
		started = true
	})

	if !started {
		t.Fatal("session was not started")
	}
	if a.busy {
		t.Fatal("connect remained busy")
	}
	if !a.guestMode || a.guestLocalID != "guest-1" || a.guestTarget.ID != "target-1" {
		t.Fatalf("guest state = mode:%v local:%q target:%q", a.guestMode, a.guestLocalID, a.guestTarget.ID)
	}
	if a.guestCodeInput != "" || a.guestCodeSelection.Pending {
		t.Fatalf("remote code was not cleared: input=%q selection=%+v", a.guestCodeInput, a.guestCodeSelection)
	}
	if a.status != "Connecting…" {
		t.Fatalf("status = %q", a.status)
	}
}
