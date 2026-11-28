package config

import (
	"testing"
	"time"
)

func TestDefaultTURNTTLSupportsLongSessions(t *testing.T) {
	t.Setenv("DESKPEER_TURN_TTL", "")
	t.Setenv("DESKPEER_TURN_SECRET", "test-secret")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.TURNTTL != 12*time.Hour {
		t.Fatalf("default TURN TTL = %s, want 12h", cfg.TURNTTL)
	}
}
