package agentcfg

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// systemSafeEnvAllowlist enumerates the exact DESKPEER_* environment keys that a
// LocalSystem-privileged deskpeer-agent may accept from a user-writable
// service-agent.json. Executable, loader, PATH, shell, CWD, auto-approve, and
// arbitrary log-file keys are intentionally excluded to prevent Standard User ->
// LocalSystem privilege escalation.
var systemSafeEnvAllowlist = map[string]struct{}{
	"DESKPEER_URL":                        {},
	"DESKPEER_EMAIL":                      {},
	"DESKPEER_CREDENTIALS_FILE":           {},
	"DESKPEER_DPAPI_SCOPE":                {},
	"DESKPEER_SESSION_PATH":               {},
	"DESKPEER_IDENTITY_PATH":              {},
	"DESKPEER_GUEST_CODE_PATH":            {},
	"DESKPEER_UNATTENDED_PATH":            {},
	"DESKPEER_DOWNLOAD_DIR":               {},
	"DESKPEER_HOST_SESSION_PATH":          {},
	"DESKPEER_HOST_SESSION_COMMAND_PATH":  {},
	"DESKPEER_HOST_APPROVAL_PATH":         {},
	"DESKPEER_HOST_APPROVAL_COMMAND_PATH": {},
	"DESKPEER_HOST_POLICY_PATH":           {},
	"DESKPEER_PERMISSION_STATUS_PATH":     {},
	"DESKPEER_UNLOCK_CRED_PATH":           {},
	"DESKPEER_DEVICE_NAME":                {},
	"DESKPEER_REPLACE_LOCK_MODE":          {},
	"DESKPEER_SHARE_ONLY":                 {},
	"DESKPEER_FORCE_TURN":                 {},
	"DESKPEER_TURN_IP":                    {},
	"DESKPEER_WOL_IFACE":                  {},
	"DESKPEER_WOL_MAC":                    {},
	"DESKPEER_DISABLE_WOL_RELAY":          {},
}

// IsSystemSafeEnvKey reports whether name is permitted in a LocalSystem agent
// environment loaded from untrusted/user-writable configuration.
func IsSystemSafeEnvKey(name string) bool {
	upper := strings.ToUpper(strings.TrimSpace(name))
	if upper == "" {
		return false
	}
	_, ok := systemSafeEnvAllowlist[upper]
	return ok
}

// SanitizeSystemEnv returns a copy of env retaining only strictly allowlisted
// keys, normalized to uppercase canonical names.
func SanitizeSystemEnv(env map[string]string) map[string]string {
	if len(env) == 0 {
		return nil
	}
	clean := make(map[string]string, len(env))
	for rawKey, value := range env {
		key := strings.ToUpper(strings.TrimSpace(rawKey))
		if !IsSystemSafeEnvKey(key) {
			continue
		}
		clean[key] = value
	}
	if len(clean) == 0 {
		return nil
	}
	return clean
}

// SanitizeSystemConfig strips privileged-sink fields (such as LogFile) and
// non-allowlisted Env entries from cfg before applying under LocalSystem.
func SanitizeSystemConfig(cfg Config) Config {
	cfg.LogFile = ""
	cfg.WoLRelay = false
	cfg.Env = SanitizeSystemEnv(cfg.Env)
	return cfg
}

// ApplySystemSafe loads the agent configuration file at path and applies only
// fields and environment variables that are safe for a LocalSystem process.
func ApplySystemSafe(path string) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("resolve agent config: %w", err)
	}
	data, err := os.ReadFile(absolute)
	if err != nil {
		return fmt.Errorf("read agent config: %w", err)
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return fmt.Errorf("decode agent config: %w", err)
	}
	applySystemSafeConfig(cfg, filepath.Dir(absolute))
	return nil
}

func applySystemSafeConfig(cfg Config, base string) {
	safe := SanitizeSystemConfig(cfg)
	for name, value := range safe.Env {
		setEnv(name, value)
	}
	setEnv("DESKPEER_URL", safe.URL)
	setEnv("DESKPEER_EMAIL", safe.Email)
	setEnvPath("DESKPEER_CREDENTIALS_FILE", safe.CredentialsFile, base)
	setEnv("DESKPEER_DEVICE_NAME", safe.DeviceName)
	setEnvPath("DESKPEER_DOWNLOAD_DIR", safe.DownloadDir, base)
	setEnvPath("DESKPEER_UNATTENDED_PATH", safe.UnattendedPath, base)
	setEnvPath("DESKPEER_IDENTITY_PATH", safe.IdentityPath, base)
	setEnv("DESKPEER_TURN_IP", safe.TurnIP)
	setEnv("DESKPEER_WOL_IFACE", safe.WoLInterface)
	setEnv("DESKPEER_WOL_MAC", safe.WoLMAC)
	if safe.ForceTurn {
		setEnv("DESKPEER_FORCE_TURN", "1")
	}
}
