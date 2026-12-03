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

	attended, err := buildSessionRequestPayload(device, "session-1", "controller-1", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if attended.Mode != protocol.SessionModeAttended || attended.Unattended != "" {
		t.Fatalf("attended payload = %+v", attended)
	}

	trusted, err := buildSessionRequestPayload(device, "session-1", "controller-1", "", true)
	if err != nil {
		t.Fatal(err)
	}
	if trusted.Mode != protocol.SessionModeTrusted || trusted.Unattended != "" {
		t.Fatalf("trusted payload = %+v", trusted)
	}

	const pin = "012345"
	payload, err := buildSessionRequestPayload(device, "session-1", "controller-1", pin, true)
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
	if !bytes.Equal(plaintext, []byte(pin)) {
		t.Fatalf("decrypted PIN = %q", plaintext)
	}

	for _, invalid := range []string{"12345", "1234567", "12345a"} {
		if _, err := buildSessionRequestPayload(device, "session-1", "controller-1", invalid, false); err == nil {
			t.Fatalf("invalid PIN %q accepted", invalid)
		}
	}
	if _, err := buildSessionRequestPayload(client.Device{ID: "target-2"}, "session-1", "controller-1", pin, false); err == nil {
		t.Fatal("device without public key accepted")
	}
}

func TestFormatSignalingError(t *testing.T) {
	origLocale := appLocale
	t.Cleanup(func() { appLocale = origLocale })

	appLocale = func() string { return "zh-Hans" }
	gotZh := formatSignalingError(" target device is offline ")
	if gotZh == "target device is offline" || gotZh == "" {
		t.Fatalf("expected localized zh offline guidance, got %q", gotZh)
	}

	appLocale = func() string { return "en" }
	gotEn := formatSignalingError("target device is offline")
	if gotEn != "Target device is offline (not connected to the signaling server). Check the remote PC's network, proxy, or DeskPeer status." {
		t.Fatalf("unexpected en offline guidance: %q", gotEn)
	}

	if other := formatSignalingError(" some other error "); other != "some other error" {
		t.Fatalf("unexpected passthrough error: %q", other)
	}
}
