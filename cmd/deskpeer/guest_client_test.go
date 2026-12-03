package main

import (
	"testing"

	"syngnat.top/deskpeer/internal/client"
)

func TestGuestClientDoesNotReplaceAccountTokens(t *testing.T) {
	a := &app{client: client.New("http://deskpeer.test")}
	a.client.SetTokens("account-token", "account-refresh")
	guest := a.guestAPI()
	guest.SetTokens("guest-token", "")
	a.guestMode = true
	a.guestLocalID = "guest-1"
	a.guestTarget = client.Device{ID: "target-1"}

	if a.sessionClient() != guest {
		t.Fatal("guest session did not use the guest client")
	}
	access, refresh := a.client.Tokens()
	if access != "account-token" || refresh != "account-refresh" {
		t.Fatalf("account tokens changed: access=%q refresh=%q", access, refresh)
	}
}

func TestSelectNavClearsGuestState(t *testing.T) {
	a := &app{}
	a.guestMode = true
	a.guestLocalID = "guest-1"
	a.guestTarget = client.Device{ID: "target-1"}
	a.guestSessionPIN = "123456"
	a.guestJoinAllowUnattended = true
	a.selectNav(navWorkspace)
	if a.guestMode || a.guestLocalID != "" || a.guestTarget.ID != "" || a.guestSessionPIN != "" || a.guestJoinAllowUnattended {
		t.Fatalf("guest state was not cleared: %#v", a)
	}
}
