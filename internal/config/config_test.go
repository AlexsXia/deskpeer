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

func TestTCPRelayConfigDefaultsAutoDeriveAndValidation(t *testing.T) {
	clearRelayEnv := func(t *testing.T) {
		t.Helper()
		for _, k := range []string{
			"DESKPEER_DEV",
			"DESKPEER_LISTEN",
			"DESKPEER_PUBLIC_URL",
			"DESKPEER_TLS_CERT",
			"DESKPEER_TLS_KEY",
			"DESKPEER_TURN_SECRET",
			"DESKPEER_TURN_URLS",
			"DESKPEER_TCP_RELAY_MUX",
			"DESKPEER_TCP_RELAY_LISTEN",
			"DESKPEER_TCP_RELAY_TLS_CERT",
			"DESKPEER_TCP_RELAY_TLS_KEY",
			"DESKPEER_TCP_RELAY_PUBLIC_IP",
			"DESKPEER_TCP_RELAY_MAX_KBPS",
			"DESKPEER_TCP_RELAY_REALM",
		} {
			t.Setenv(k, "")
		}
	}

	t.Run("off by default preserves legacy TURNURLs", func(t *testing.T) {
		clearRelayEnv(t)
		t.Setenv("DESKPEER_TURN_SECRET", "sec")
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.TCPRelayMux || cfg.TCPRelayListen != "" || cfg.TCPRelayMaxKbps != 0 || cfg.TCPRelayRealm != "deskpeer" {
			t.Fatalf("unexpected TCP relay defaults: %+v", cfg)
		}
		if len(cfg.TURNURLs) != 3 {
			t.Fatalf("expected 3 legacy default TURN URLs, got %v", cfg.TURNURLs)
		}
	})

	t.Run("mux with TLS auto-derives turns URL from PublicURL", func(t *testing.T) {
		clearRelayEnv(t)
		t.Setenv("DESKPEER_TURN_SECRET", "sec")
		t.Setenv("DESKPEER_PUBLIC_URL", "https://signal.example.com")
		t.Setenv("DESKPEER_TLS_CERT", "/tmp/a.crt")
		t.Setenv("DESKPEER_TLS_KEY", "/tmp/a.key")
		t.Setenv("DESKPEER_TCP_RELAY_MUX", "true")
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"turns:signal.example.com:443?transport=tcp"}
		if !reflect.DeepEqual(cfg.TURNURLs, want) {
			t.Fatalf("TURNURLs = %v, want %v", cfg.TURNURLs, want)
		}
	})

	t.Run("mux with custom port PublicURL auto-derives matching port", func(t *testing.T) {
		clearRelayEnv(t)
		t.Setenv("DESKPEER_TURN_SECRET", "sec")
		t.Setenv("DESKPEER_PUBLIC_URL", "https://43.139.148.5:8443")
		t.Setenv("DESKPEER_TLS_CERT", "/tmp/a.crt")
		t.Setenv("DESKPEER_TLS_KEY", "/tmp/a.key")
		t.Setenv("DESKPEER_TCP_RELAY_MUX", "1")
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"turns:43.139.148.5:8443?transport=tcp"}
		if !reflect.DeepEqual(cfg.TURNURLs, want) {
			t.Fatalf("TURNURLs = %v, want %v", cfg.TURNURLs, want)
		}
	})

	t.Run("mux without TLS auto-derives plain turn tcp URL", func(t *testing.T) {
		clearRelayEnv(t)
		t.Setenv("DESKPEER_TURN_SECRET", "sec")
		t.Setenv("DESKPEER_LISTEN", "127.0.0.1:8080")
		t.Setenv("DESKPEER_TCP_RELAY_MUX", "1")
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"turn:127.0.0.1:8080?transport=tcp"}
		if !reflect.DeepEqual(cfg.TURNURLs, want) {
			t.Fatalf("TURNURLs = %v, want %v", cfg.TURNURLs, want)
		}
	})

	t.Run("dedicated TCPRelayListen derives plain or TLS turn URL", func(t *testing.T) {
		clearRelayEnv(t)
		t.Setenv("DESKPEER_TURN_SECRET", "sec")
		t.Setenv("DESKPEER_PUBLIC_URL", "https://signal.example.com")
		t.Setenv("DESKPEER_TCP_RELAY_LISTEN", ":3478")
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"turn:signal.example.com:3478?transport=tcp"}
		if !reflect.DeepEqual(cfg.TURNURLs, want) {
			t.Fatalf("TURNURLs = %v, want %v", cfg.TURNURLs, want)
		}

		t.Setenv("DESKPEER_TCP_RELAY_LISTEN", ":5349")
		t.Setenv("DESKPEER_TCP_RELAY_TLS_CERT", "/tmp/r.crt")
		t.Setenv("DESKPEER_TCP_RELAY_TLS_KEY", "/tmp/r.key")
		t.Setenv("DESKPEER_TCP_RELAY_PUBLIC_IP", "43.139.148.5")
		cfgTLS, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		wantTLS := []string{"turns:43.139.148.5:5349?transport=tcp"}
		if !reflect.DeepEqual(cfgTLS.TURNURLs, wantTLS) {
			t.Fatalf("TLS TURNURLs = %v, want %v", cfgTLS.TURNURLs, wantTLS)
		}
	})

	t.Run("explicit DESKPEER_TURN_URLS is never overridden", func(t *testing.T) {
		clearRelayEnv(t)
		t.Setenv("DESKPEER_TURN_SECRET", "sec")
		t.Setenv("DESKPEER_PUBLIC_URL", "https://signal.example.com")
		t.Setenv("DESKPEER_TCP_RELAY_MUX", "1")
		t.Setenv("DESKPEER_TURN_URLS", "turns:custom.example.com:5349?transport=tcp")
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"turns:custom.example.com:5349?transport=tcp"}
		if !reflect.DeepEqual(cfg.TURNURLs, want) {
			t.Fatalf("explicit TURNURLs overridden: got %v, want %v", cfg.TURNURLs, want)
		}
	})

	t.Run("validation errors on unpaired TLS or negative max kbps", func(t *testing.T) {
		clearRelayEnv(t)
		t.Setenv("DESKPEER_TURN_SECRET", "sec")
		t.Setenv("DESKPEER_TCP_RELAY_TLS_CERT", "/tmp/only-cert.pem")
		if _, err := Load(); err == nil {
			t.Fatal("expected error for unpaired DESKPEER_TCP_RELAY_TLS_CERT")
		}

		clearRelayEnv(t)
		t.Setenv("DESKPEER_TURN_SECRET", "sec")
		t.Setenv("DESKPEER_TCP_RELAY_MAX_KBPS", "-10")
		if _, err := Load(); err == nil {
			t.Fatal("expected error for negative DESKPEER_TCP_RELAY_MAX_KBPS")
		}
	})

	t.Run("LoadRelay standalone config", func(t *testing.T) {
		clearRelayEnv(t)
		if _, err := LoadRelay(); err == nil {
			t.Fatal("LoadRelay must require DESKPEER_TURN_SECRET outside dev mode")
		}

		t.Setenv("DESKPEER_DEV", "1")
		devCfg, err := LoadRelay()
		if err != nil {
			t.Fatalf("LoadRelay dev: %v", err)
		}
		if devCfg.Listen != ":3478" || devCfg.TURNSecret == "" || devCfg.Realm != "deskpeer" || devCfg.MaxKbps != 0 {
			t.Fatalf("unexpected dev RelayConfig: %+v", devCfg)
		}

		clearRelayEnv(t)
		t.Setenv("DESKPEER_TURN_SECRET", "relay-secret")
		t.Setenv("DESKPEER_TCP_RELAY_LISTEN", ":5349")
		t.Setenv("DESKPEER_TCP_RELAY_TLS_CERT", "/tmp/c.pem")
		t.Setenv("DESKPEER_TCP_RELAY_TLS_KEY", "/tmp/k.pem")
		t.Setenv("DESKPEER_TCP_RELAY_PUBLIC_IP", "203.0.113.7")
		t.Setenv("DESKPEER_TCP_RELAY_MAX_KBPS", "8000")
		t.Setenv("DESKPEER_TCP_RELAY_REALM", "custom-realm")
		rc, err := LoadRelay()
		if err != nil {
			t.Fatalf("LoadRelay prod: %v", err)
		}
		if rc.Listen != ":5349" || !rc.TLSConfigured() || rc.PublicIP != "203.0.113.7" || rc.MaxKbps != 8000 || rc.Realm != "custom-realm" {
			t.Fatalf("unexpected RelayConfig: %+v", rc)
		}

		t.Setenv("DESKPEER_TCP_RELAY_TLS_KEY", "")
		if _, err := LoadRelay(); err == nil {
			t.Fatal("LoadRelay must reject unpaired TLS cert/key")
		}
		t.Setenv("DESKPEER_TCP_RELAY_TLS_CERT", "")
		t.Setenv("DESKPEER_TCP_RELAY_MAX_KBPS", "-1")
		if _, err := LoadRelay(); err == nil {
			t.Fatal("LoadRelay must reject negative max kbps")
		}
	})
}
