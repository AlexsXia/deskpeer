package agentcfg

import (
	"os"
	"path/filepath"
	"testing"
)

func TestApplySetsMissingEnvironment(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "agent.json")
	data := []byte(`{
  "url": "https://signal.example:8443",
  "email": "agent@example.com",
  "credentials_file": "credentials.txt",
  "device_name": "Office-PC",
  "download_dir": "received",
  "unattended_path": "state/unattended.json",
  "identity_path": "state/identity.json",
  "force_turn": true,
  "turn_ip": "203.0.113.10",
  "log_file": "agent.log"
}`)
	if err := os.WriteFile(configPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DESKPEER_URL", "https://existing.example")
	for _, name := range []string{"DESKPEER_EMAIL", "DESKPEER_CREDENTIALS_FILE", "DESKPEER_DEVICE_NAME", "DESKPEER_DOWNLOAD_DIR", "DESKPEER_UNATTENDED_PATH", "DESKPEER_IDENTITY_PATH", "DESKPEER_FORCE_TURN", "DESKPEER_TURN_IP", "DESKPEER_LOG_FILE"} {
		t.Setenv(name, "")
	}
	if err := Apply(configPath); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("DESKPEER_URL"); got != "https://existing.example" {
		t.Fatalf("existing URL was overwritten: %q", got)
	}
	if got := os.Getenv("DESKPEER_EMAIL"); got != "agent@example.com" {
		t.Fatalf("email = %q", got)
	}
	if got := os.Getenv("DESKPEER_CREDENTIALS_FILE"); got != filepath.Join(dir, "credentials.txt") {
		t.Fatalf("credentials = %q", got)
	}
	if got := os.Getenv("DESKPEER_DOWNLOAD_DIR"); got != filepath.Join(dir, "received") {
		t.Fatalf("download dir = %q", got)
	}
	if got := os.Getenv("DESKPEER_UNATTENDED_PATH"); got != filepath.Join(dir, "state", "unattended.json") {
		t.Fatalf("unattended path = %q", got)
	}
	if got := os.Getenv("DESKPEER_IDENTITY_PATH"); got != filepath.Join(dir, "state", "identity.json") {
		t.Fatalf("identity path = %q", got)
	}
	if got := os.Getenv("DESKPEER_FORCE_TURN"); got != "1" {
		t.Fatalf("force turn = %q", got)
	}
	if got := os.Getenv("DESKPEER_TURN_IP"); got != "203.0.113.10" {
		t.Fatalf("turn ip = %q", got)
	}
	if got := os.Getenv("DESKPEER_LOG_FILE"); got != filepath.Join(dir, "agent.log") {
		t.Fatalf("log file = %q", got)
	}
}

func TestApplyRejectsInvalidJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agent.json")
	if err := os.WriteFile(path, []byte("{bad"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Apply(path); err == nil {
		t.Fatal("invalid JSON was accepted")
	}
}
