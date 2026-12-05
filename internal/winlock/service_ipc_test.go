package winlock

import (
	"strings"
	"testing"
)

func TestServiceControlPipeSDDLIsSystemOnly(t *testing.T) {
	if ServiceControlPipeSDDL != "D:P(A;;GA;;;SY)" {
		t.Fatalf("ServiceControlPipeSDDL = %q, want LocalSystem-only protected DACL", ServiceControlPipeSDDL)
	}
	for _, forbidden := range []string{"WD", "AU", "BU", "BA", "CO"} {
		if strings.Contains(ServiceControlPipeSDDL, forbidden) {
			t.Fatalf("ServiceControlPipeSDDL %q must not grant access to %s", ServiceControlPipeSDDL, forbidden)
		}
	}
}

func TestServiceControlRequestEncodeDecode(t *testing.T) {
	for _, action := range []string{ServiceActionSendSAS, ServiceActionLockSession} {
		raw, err := EncodeServiceControlRequest(action)
		if err != nil {
			t.Fatalf("EncodeServiceControlRequest(%q) failed: %v", action, err)
		}
		if len(raw) == 0 || raw[len(raw)-1] != '\n' {
			t.Fatalf("expected newline-delimited payload, got %q", raw)
		}
		got, err := ParseServiceControlRequest(raw)
		if err != nil {
			t.Fatalf("ParseServiceControlRequest(%q) failed: %v", raw, err)
		}
		if got.Action != action {
			t.Fatalf("Action = %q, want %q", got.Action, action)
		}
	}
	if _, err := ParseServiceControlRequest([]byte(`{"action":"exec"}`)); err == nil {
		t.Fatal("expected unsupported action to be rejected")
	}
	if _, err := ParseServiceControlRequest([]byte(`not-json`)); err == nil {
		t.Fatal("expected malformed JSON to be rejected")
	}
}
