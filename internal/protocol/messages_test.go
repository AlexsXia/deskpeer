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

	monIdx := 1
	reqPerms := Permissions{Screen: true, Mouse: false, Keyboard: false, Files: true}
	reqEnv, err := NewEnvelope(TypeSessionRequest, "sess-1", "ctrl-1", "tgt-1", SessionRequestPayload{
		Mode:                 SessionModeAttended,
		RequestedPermissions: &reqPerms,
		MonitorIndex:         &monIdx,
		ControllerName:       "MacBook-Pro-14",
		ControllerOS:         "darwin",
		ControllerEmail:      "linus@example.com",
		ControllerPublicKey:  "pk-123",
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
	if req.RequestedPermissions == nil || !req.RequestedPermissions.Files || req.RequestedPermissions.Mouse {
		t.Fatalf("decoded requested_permissions = %+v", req.RequestedPermissions)
	}
	if req.MonitorIndex == nil || *req.MonitorIndex != 1 {
		t.Fatalf("decoded monitor_index = %v", req.MonitorIndex)
	}
}

func TestSessionNATHintsNormalizationAndJSON(t *testing.T) {
	if got := NormalizeNATType(" Symmetric-Sequential "); got != NATTypeSymmetricSequential {
		t.Fatalf("NormalizeNATType = %q", got)
	}
	if got := NormalizeNATType("evil-type"); got != "" {
		t.Fatalf("NormalizeNATType unexpected = %q", got)
	}
	if got := ClampNATPortStep(4); got != 4 {
		t.Fatalf("ClampNATPortStep(4) = %d", got)
	}
	if got := ClampNATPortStep(-40); got != 0 {
		t.Fatalf("ClampNATPortStep(-40) = %d", got)
	}
	if got := ClampNATPortStep(100); got != 0 {
		t.Fatalf("ClampNATPortStep(100) = %d", got)
	}

	// Backward compatibility: zero NAT hints are omitted on wire.
	emptyReq, err := json.Marshal(SessionRequestPayload{Mode: SessionModeTrusted})
	if err != nil {
		t.Fatal(err)
	}
	if string(emptyReq) != `{"mode":"trusted"}` {
		t.Fatalf("empty NAT hint JSON = %s", emptyReq)
	}

	// Round-trip populated NAT hints.
	env, err := NewEnvelope(TypeSessionAccept, "sess-2", "tgt-1", "ctrl-1", SessionAcceptPayload{
		Accepted:    true,
		NATType:     NATTypeSymmetricSequential,
		NATPortStep: 4,
	})
	if err != nil {
		t.Fatal(err)
	}
	var acc SessionAcceptPayload
	if err := env.DecodePayload(&acc); err != nil {
		t.Fatal(err)
	}
	if acc.NATType != NATTypeSymmetricSequential || acc.NATPortStep != 4 {
		t.Fatalf("decoded accept = %+v", acc)
	}
}

func TestNormalizeTURNHostAndJSONRoundTrip(t *testing.T) {
	if got := NormalizeTURNHost(" 129.204.155.85 "); got != "129.204.155.85" {
		t.Fatalf("NormalizeTURNHost ip = %q", got)
	}
	if got := NormalizeTURNHost("[2001:DB8::1]"); got != "2001:db8::1" {
		t.Fatalf("NormalizeTURNHost ipv6 = %q", got)
	}
	if got := NormalizeTURNHost("bad host/path"); got != "" {
		t.Fatalf("NormalizeTURNHost invalid = %q, want empty", got)
	}

	env, err := NewEnvelope(TypeSessionRequest, "sess-turn", "ctrl-1", "tgt-1", SessionRequestPayload{
		Mode:      SessionModeTrusted,
		Transport: SessionTransportTURN,
		TURNHost:  "129.204.155.85",
	})
	if err != nil {
		t.Fatal(err)
	}
	var got SessionRequestPayload
	if err := env.DecodePayload(&got); err != nil {
		t.Fatal(err)
	}
	if got.TURNHost != "129.204.155.85" {
		t.Fatalf("decoded turn_host = %q", got.TURNHost)
	}
}

func TestNormalizeSessionKindAndShellCapability(t *testing.T) {
	if CapabilityShell != "shell" {
		t.Fatalf("CapabilityShell = %q, want shell", CapabilityShell)
	}
	cases := []struct {
		in   string
		want string
	}{
		{"", SessionKindDesktop},
		{"desktop", SessionKindDesktop},
		{"unknown", SessionKindDesktop},
		{"agent", SessionKindAgent},
		{" AGENT ", SessionKindAgent},
		{"shell", SessionKindShell},
		{" ShElL ", SessionKindShell},
	}
	for _, tc := range cases {
		if got := NormalizeSessionKind(tc.in); got != tc.want {
			t.Errorf("NormalizeSessionKind(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
