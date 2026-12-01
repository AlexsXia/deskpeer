package session

import (
	"testing"
	"time"
)

func TestRelayAcceptanceMinWait(t *testing.T) {
	t.Setenv("DESKPEER_RELAY_ACCEPTANCE_MS", "")
	if got := relayAcceptanceMinWait(); got != time.Second {
		t.Fatalf("default relay wait = %s, want 1s", got)
	}

	t.Setenv("DESKPEER_RELAY_ACCEPTANCE_MS", "750")
	if got := relayAcceptanceMinWait(); got != 750*time.Millisecond {
		t.Fatalf("configured relay wait = %s, want 750ms", got)
	}

	t.Setenv("DESKPEER_RELAY_ACCEPTANCE_MS", "invalid")
	if got := relayAcceptanceMinWait(); got != time.Second {
		t.Fatalf("invalid relay wait = %s, want 1s", got)
	}
}
