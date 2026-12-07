package agentcfg

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Config struct {
	URL             string            `json:"url,omitempty"`
	Email           string            `json:"email,omitempty"`
	CredentialsFile string            `json:"credentials_file,omitempty"`
	DeviceName      string            `json:"device_name,omitempty"`
	DownloadDir     string            `json:"download_dir,omitempty"`
	UnattendedPath  string            `json:"unattended_path,omitempty"`
	IdentityPath    string            `json:"identity_path,omitempty"`
	ForceTurn       bool              `json:"force_turn,omitempty"`
	TurnIP          string            `json:"turn_ip,omitempty"`
	LogFile         string            `json:"log_file,omitempty"`
	WoLRelay        bool              `json:"wol_relay,omitempty"`
	WoLInterface    string            `json:"wol_interface,omitempty"`
	WoLMAC          string            `json:"wol_mac,omitempty"`
	Env             map[string]string `json:"env,omitempty"`
}

func Apply(path string) error {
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
	base := filepath.Dir(absolute)
	for name, value := range cfg.Env {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		setEnv(name, value)
	}
	setEnv("DESKPEER_URL", cfg.URL)
	setEnv("DESKPEER_EMAIL", cfg.Email)
	setEnvPath("DESKPEER_CREDENTIALS_FILE", cfg.CredentialsFile, base)
	setEnv("DESKPEER_DEVICE_NAME", cfg.DeviceName)
	setEnvPath("DESKPEER_DOWNLOAD_DIR", cfg.DownloadDir, base)
	setEnvPath("DESKPEER_UNATTENDED_PATH", cfg.UnattendedPath, base)
	setEnvPath("DESKPEER_IDENTITY_PATH", cfg.IdentityPath, base)
	setEnv("DESKPEER_TURN_IP", cfg.TurnIP)
	setEnvPath("DESKPEER_LOG_FILE", cfg.LogFile, base)
	if cfg.ForceTurn {
		setEnv("DESKPEER_FORCE_TURN", "1")
	}
	if cfg.WoLRelay {
		setEnv("DESKPEER_WOL_RELAY", "1")
	}
	setEnv("DESKPEER_WOL_IFACE", cfg.WoLInterface)
	setEnv("DESKPEER_WOL_MAC", cfg.WoLMAC)
	return nil
}

func setEnv(name, value string) {
	value = strings.TrimSpace(value)
	if value == "" || strings.TrimSpace(os.Getenv(name)) != "" {
		return
	}
	_ = os.Setenv(name, value)
}

func setEnvPath(name, value, base string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	if !filepath.IsAbs(value) {
		value = filepath.Join(base, value)
	}
	setEnv(name, value)
}

func Validate(path string) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return errors.New("agent config path is required")
	}
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("agent config: %w", err)
	}
	return nil
}
