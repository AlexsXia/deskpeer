package main

import (
	"testing"

	"syngnat.top/deskpeer/internal/identity"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/securemsg"
)

func TestControllerRejectsUnsignedOrTamperedAnswerFingerprint(t *testing.T) {
	targetIdentity, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	targetBundle, err := targetIdentity.PublicBundle()
	if err != nil {
		t.Fatal(err)
	}

	cs := &controllerSession{
		id:              "session-sdp-1",
		localID:         "controller-1",
		targetID:        "target-1",
		targetPublicKey: targetBundle,
	}

	answerSDP := "v=0\r\na=fingerprint:sha-256 11:22:33:44\r\n"
	unsignedEnv, err := protocol.NewEnvelope(
		protocol.TypeSignalAnswer,
		cs.id,
		cs.targetID,
		cs.localID,
		protocol.SignalPayload{Type: "answer", SDP: answerSDP},
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := cs.handleSignalAnswer(unsignedEnv); err == nil {
		t.Fatal("expected handleSignalAnswer to reject unsigned answer")
	}

	validSig, err := securemsg.SignSDPFingerprint(targetIdentity, cs.id, cs.targetID, cs.localID, "answer", answerSDP)
	if err != nil {
		t.Fatal(err)
	}
	tamperedEnv, err := protocol.NewEnvelope(
		protocol.TypeSignalAnswer,
		cs.id,
		cs.targetID,
		cs.localID,
		protocol.SignalPayload{
			Type:                 "answer",
			SDP:                  "v=0\r\na=fingerprint:sha-256 AA:BB:CC:DD\r\n",
			FingerprintSignature: validSig,
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := cs.handleSignalAnswer(tamperedEnv); err == nil {
		t.Fatal("expected handleSignalAnswer to reject tampered SDP fingerprint")
	}
}
