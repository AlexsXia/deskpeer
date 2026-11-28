package main

import (
	"bytes"
	"testing"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/identity"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/securemsg"
)

func TestBuildSessionRequestPayload(t *testing.T) {
	target, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := target.PublicBundle()
	if err != nil {
		t.Fatal(err)
	}
	device := client.Device{ID: "target-1", PublicKey: bundle}

	attended, err := buildSessionRequestPayload(device, "session-1", "controller-1", "")
	if err != nil {
		t.Fatal(err)
	}
	if attended.Mode != protocol.SessionModeAttended || attended.Unattended != "" {
		t.Fatalf("attended payload = %+v", attended)
	}

	payload, err := buildSessionRequestPayload(device, "session-1", "controller-1", "correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if payload.Mode != protocol.SessionModeUnattended || payload.Unattended == "" {
		t.Fatalf("unattended payload = %+v", payload)
	}
	context := securemsg.SessionContext("session-1", "controller-1", "target-1")
	plaintext, err := securemsg.Decrypt(target, payload.Unattended, context)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(plaintext, []byte("correct horse battery staple")) {
		t.Fatalf("decrypted password = %q", plaintext)
	}

	if _, err := buildSessionRequestPayload(device, "session-1", "controller-1", "short"); err == nil {
		t.Fatal("short password accepted")
	}
	if _, err := buildSessionRequestPayload(client.Device{ID: "target-2"}, "session-1", "controller-1", "correct horse battery staple"); err == nil {
		t.Fatal("device without public key accepted")
	}
}
