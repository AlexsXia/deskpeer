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

func TestParseTURNLabelsFromEnv(t *testing.T) {
	t.Setenv("DESKPEER_TURN_SECRET", "test-secret")
	t.Setenv("DESKPEER_TURN_LABELS", " 43.139.148.5 = 广州 1 , [2001:DB8::1]=IPv6 Node , invalid , 129.204.155.85=广州 MH ")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"43.139.148.5":   "广州 1",
		"2001:db8::1":    "IPv6 Node",
		"129.204.155.85": "广州 MH",
	}
	if !reflect.DeepEqual(cfg.TURNLabels, want) {
		t.Fatalf("TURNLabels = %v, want %v", cfg.TURNLabels, want)
	}
}

func TestParseTURNMaxKbpsFromEnv(t *testing.T) {
	t.Setenv("DESKPEER_TURN_SECRET", "test-secret")
	t.Setenv("DESKPEER_TURN_MAX_KBPS", " 43.139.148.5=3200 , 129.204.155.85=2400 , hk-200m.example=160000 , sg-1g.example=800000 , bad=500 , nope=abc ")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{
		"43.139.148.5":    3200,
		"129.204.155.85":  2400,
		"hk-200m.example": 160000,
		"sg-1g.example":   800000,
	}
	if !reflect.DeepEqual(cfg.TURNMaxKbps, want) {
		t.Fatalf("TURNMaxKbps = %v, want %v", cfg.TURNMaxKbps, want)
	}
}
