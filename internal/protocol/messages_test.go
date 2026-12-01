package protocol

import (
	"encoding/json"
	"testing"
)

func TestNewEnvelopeRoundTrip(t *testing.T) {
	env, err := NewEnvelope(TypeSessionRequest, "session-1", "device-a", "device-b", SessionRequestPayload{
		Mode:         SessionModeUnattended,
		Unattended:   "encrypted-password",
		Capabilities: []string{"video", "audio"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := env.Validate(); err != nil {
		t.Fatal(err)
	}

	data, err := json.Marshal(env)
	if err != nil {
		t.Fatal(err)
	}

	var decoded Envelope
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Type != TypeSessionRequest {
		t.Fatalf("type = %q", decoded.Type)
	}
	if decoded.TargetDeviceID != "device-b" {
		t.Fatalf("target = %q", decoded.TargetDeviceID)
	}

	var payload SessionRequestPayload
	if err := decoded.DecodePayload(&payload); err != nil {
		t.Fatal(err)
	}
	if payload.Mode != SessionModeUnattended {
		t.Fatalf("mode = %q", payload.Mode)
	}
}

func TestEnvelopeValidate(t *testing.T) {
	tests := []struct {
		name string
		env  Envelope
	}{
		{name: "version", env: Envelope{ID: "a", Type: TypePing, TS: 1}},
		{name: "id", env: Envelope{V: Version, Type: TypePing, TS: 1}},
		{name: "type", env: Envelope{V: Version, ID: "a", Type: "nope", TS: 1}},
		{name: "timestamp", env: Envelope{V: Version, ID: "a", Type: TypePing}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.env.Validate(); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestPreferencesUpdateEnvelopeAndCallerMetadata(t *testing.T) {
	env, err := NewEnvelope(TypePreferencesUpdate, "", "", "", PreferencesUpdatePayload{
		ThemePreset:    "12t",
		ColorMode:      "dark",
		DefaultCodec:   "vp8",
		BitrateCapMbps: 24,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := env.Validate(); err != nil {
		t.Fatal(err)
	}
	var got PreferencesUpdatePayload
	if err := env.DecodePayload(&got); err != nil {
		t.Fatal(err)
	}
	if got.ThemePreset != "12t" || got.BitrateCapMbps != 24 {
		t.Fatalf("decoded prefs = %+v", got)
	}

	reqEnv, err := NewEnvelope(TypeSessionRequest, "sess-1", "ctrl-1", "tgt-1", SessionRequestPayload{
		Mode:                SessionModeAttended,
		ControllerName:      "MacBook-Pro-14",
		ControllerOS:        "darwin",
		ControllerEmail:     "linus@example.com",
		ControllerPublicKey: "pk-123",
	})
	if err != nil {
		t.Fatal(err)
	}
	var req SessionRequestPayload
	if err := reqEnv.DecodePayload(&req); err != nil {
		t.Fatal(err)
	}
	if req.ControllerName != "MacBook-Pro-14" || req.ControllerPublicKey != "pk-123" {
		t.Fatalf("decoded session request = %+v", req)
	}
}
