package config

import (
	"reflect"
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

func TestEffectiveSTUNListenAddrsDeduplicatesAndCombines(t *testing.T) {
	t.Setenv("DESKPEER_TURN_SECRET", "test-secret")
	t.Setenv("DESKPEER_STUN_LISTEN", ":3478, :3479, :3478")
	t.Setenv("DESKPEER_STUN_ALT_LISTEN", ":3479")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{":3478", ":3479"}
	if got := cfg.EffectiveSTUNListenAddrs(); !reflect.DeepEqual(got, want) {
		t.Fatalf("EffectiveSTUNListenAddrs = %v, want %v", got, want)
	}
}
