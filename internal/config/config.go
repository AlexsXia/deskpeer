package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Dev                  bool
	Listen               string
	DatabasePath         string
	PublicURL            string
	TLSCert              string
	TLSKey               string
	TURNSecret           string
	DataKey              string
	STUNURLs             []string
	STUNListenAddrs      []string
	STUNAltListen        string
	TURNURLs             []string
	TURNLabels           map[string]string
	TURNMaxKbps          map[string]int
	AccessTTL            time.Duration
	RefreshTTL           time.Duration
	EnrollmentTTL        time.Duration
	TURNTTL              time.Duration
	RegistrationOpen     bool
	TrustCloudflareProxy bool
	TrustedProxies       []string
}

func Load() (Config, error) {
	cfg := Config{
		Dev:                  envBool("DESKPEER_DEV", false),
		Listen:               envString("DESKPEER_LISTEN", "127.0.0.1:8080"),
		DatabasePath:         envString("DESKPEER_DB", "./data/deskpeer.db"),
		PublicURL:            strings.TrimRight(envString("DESKPEER_PUBLIC_URL", ""), "/"),
		TLSCert:              envString("DESKPEER_TLS_CERT", ""),
		TLSKey:               envString("DESKPEER_TLS_KEY", ""),
		TURNSecret:           envString("DESKPEER_TURN_SECRET", ""),
		DataKey:              envString("DESKPEER_DATA_KEY", ""),
		STUNURLs:             splitList(envString("DESKPEER_STUN_URLS", "stun:stun.syngnat.top:3478")),
		STUNListenAddrs:      splitList(envString("DESKPEER_STUN_LISTEN", "")),
		STUNAltListen:        envString("DESKPEER_STUN_ALT_LISTEN", ""),
		TURNURLs:             splitList(envString("DESKPEER_TURN_URLS", "turn:turn.syngnat.top:3478?transport=udp,turn:turn.syngnat.top:3478?transport=tcp,turns:turn.syngnat.top:5349?transport=tcp")),
		TURNLabels:           parseTURNLabels(envString("DESKPEER_TURN_LABELS", "")),
		TURNMaxKbps:          parseTURNMaxKbps(envString("DESKPEER_TURN_MAX_KBPS", "")),
		AccessTTL:            envDuration("DESKPEER_ACCESS_TTL", 15*time.Minute),
		RefreshTTL:           envDuration("DESKPEER_REFRESH_TTL", 30*24*time.Hour),
		EnrollmentTTL:        envDuration("DESKPEER_ENROLLMENT_TTL", 10*time.Minute),
		TURNTTL:              envDuration("DESKPEER_TURN_TTL", 12*time.Hour),
		RegistrationOpen:     envBool("DESKPEER_REGISTRATION_OPEN", true),
		TrustCloudflareProxy: envBool("DESKPEER_TRUST_CF_PROXY", false),
		TrustedProxies:       splitList(envString("DESKPEER_TRUSTED_PROXIES", "")),
	}
	if cfg.PublicURL == "" {
		if cfg.TLSCert != "" {
			cfg.PublicURL = "https://" + cfg.Listen
		} else {
			cfg.PublicURL = "http://" + cfg.Listen
		}
	}
	if cfg.Dev && cfg.TURNSecret == "" {
		cfg.TURNSecret = "deskpeer-dev-turn-secret-change-me"
	}
	if cfg.TURNSecret == "" {
		return Config{}, errors.New("DESKPEER_TURN_SECRET is required outside development mode")
	}
	if len(cfg.TURNURLs) == 0 {
		return Config{}, errors.New("DESKPEER_TURN_URLS must contain at least one URL")
	}
	if cfg.AccessTTL <= 0 || cfg.RefreshTTL <= 0 || cfg.EnrollmentTTL <= 0 || cfg.TURNTTL <= 0 {
		return Config{}, errors.New("token TTLs must be positive")
	}
	if cfg.TLSCert != "" || cfg.TLSKey != "" {
		if cfg.TLSCert == "" || cfg.TLSKey == "" {
			return Config{}, errors.New("both DESKPEER_TLS_CERT and DESKPEER_TLS_KEY are required for TLS")
		}
	}
	return cfg, nil
}

func (c Config) TLSConfigured() bool {
	return c.TLSCert != "" && c.TLSKey != ""
}

// EffectiveDataKey returns the secret material used to derive encryption keys
// for encrypted-at-rest account records such as custom STUN/TURN secrets.
func (c Config) EffectiveDataKey() string {
	if strings.TrimSpace(c.DataKey) != "" {
		return c.DataKey
	}
	return c.TURNSecret
}

// EffectiveSTUNListenAddrs returns deduplicated non-empty UDP STUN listen addresses
// combining DESKPEER_STUN_LISTEN and legacy DESKPEER_STUN_ALT_LISTEN in order.
func (c Config) EffectiveSTUNListenAddrs() []string {
	seen := make(map[string]struct{}, len(c.STUNListenAddrs)+1)
	out := make([]string, 0, len(c.STUNListenAddrs)+1)
	add := func(raw string) {
		addr := strings.TrimSpace(raw)
		if addr == "" {
			return
		}
		if _, ok := seen[addr]; ok {
			return
		}
		seen[addr] = struct{}{}
		out = append(out, addr)
	}
	for _, addr := range c.STUNListenAddrs {
		add(addr)
	}
	add(c.STUNAltListen)
	return out
}

func envString(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}

func envBool(name string, fallback bool) bool {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func envDuration(name string, fallback time.Duration) time.Duration {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func splitList(value string) []string {
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

// parseTURNLabels parses comma-separated "host=label" entries into a lowercase-keyed map.
func parseTURNLabels(value string) map[string]string {
	parts := splitList(value)
	if len(parts) == 0 {
		return nil
	}
	out := make(map[string]string, len(parts))
	for _, part := range parts {
		rawHost, rawLabel, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		host := strings.ToLower(strings.TrimSpace(strings.Trim(rawHost, "[]")))
		label := strings.TrimSpace(rawLabel)
		if host == "" || label == "" {
			continue
		}
		out[host] = label
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// parseTURNMaxKbps parses comma-separated "host=kbps" entries into a lowercase-keyed map.
func parseTURNMaxKbps(value string) map[string]int {
	parts := splitList(value)
	if len(parts) == 0 {
		return nil
	}
	out := make(map[string]int, len(parts))
	for _, part := range parts {
		rawHost, rawVal, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		host := strings.ToLower(strings.TrimSpace(strings.Trim(rawHost, "[]")))
		kbps, err := strconv.Atoi(strings.TrimSpace(rawVal))
		if host == "" || err != nil || kbps < 1000 || kbps > 1_000_000 {
			continue
		}
		out[host] = kbps
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (c Config) String() string {
	return fmt.Sprintf("listen=%s db=%s tls=%t turn_urls=%d", c.Listen, c.DatabasePath, c.TLSConfigured(), len(c.TURNURLs))
}
