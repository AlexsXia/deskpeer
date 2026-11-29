package main

import (
	"testing"

	"syngnat.top/deskpeer/internal/protocol"
)

func TestPendingApprovalKeepsOfferAndICE(t *testing.T) {
	a := &agent{pending: map[string]*pendingApproval{
		"session-1": {controllerID: "controller-1", permissions: protocol.Permissions{Screen: true, Mouse: true}},
	}}
	offer, err := protocol.NewEnvelope(protocol.TypeSignalOffer, "session-1", "controller-1", "target-1", protocol.SignalPayload{Type: "offer", SDP: "v=0"})
	if err != nil {
		t.Fatal(err)
	}
	if !a.holdOfferForApproval(offer) {
		t.Fatal("offer was not held")
	}
	ice, err := protocol.NewEnvelope(protocol.TypeSignalICE, "session-1", "controller-1", "target-1", protocol.ICEPayload{Candidate: "candidate"})
	if err != nil {
		t.Fatal(err)
	}
	if !a.holdICEForApproval(ice) {
		t.Fatal("ICE was not held")
	}
	got, permissions := a.takePendingForOffer("session-1", "controller-1")
	if len(got) != 1 || got[0].Type != protocol.TypeSignalICE {
		t.Fatalf("ICE = %#v", got)
	}
	if !permissions.Screen || !permissions.Mouse || permissions.Keyboard {
		t.Fatalf("permissions = %#v", permissions)
	}
	if _, ok := a.pending["session-1"]; ok {
		t.Fatal("pending approval was not removed")
	}
	if a.holdOfferForApproval(offer) {
		t.Fatal("removed approval accepted an offer")
	}
}
