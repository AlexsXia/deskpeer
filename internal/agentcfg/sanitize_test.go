package agentcfg

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSanitizeSystemEnvAllowsDesktopServiceKeysAndRejectsHijackKeys(t *testing.T) {
	legit := map[string]string{
		"DESKPEER_URL":                        "https://43.139.148.5",
		"DESKPEER_DPAPI_SCOPE":                "machine",
		"DESKPEER_SESSION_PATH":               `C:\ProgramData\DeskPeer\service-session.json`,
		"DESKPEER_IDENTITY_PATH":              `C:\Users\alice\AppData\Roaming\DeskPeer\managed-agent-identity.json`,
		"DESKPEER_GUEST_CODE_PATH":            `C:\Users\alice\AppData\Roaming\DeskPeer\managed-guest-code.json`,
		"DESKPEER_UNATTENDED_PATH":            `C:\Users\alice\AppData\Roaming\DeskPeer\unattended.json`,
		"DESKPEER_DOWNLOAD_DIR":               `C:\Users\alice\Downloads\DeskPeer`,
		"DESKPEER_HOST_SESSION_PATH":          `C:\Users\alice\AppData\Roaming\DeskPeer\host-session.json`,
		"DESKPEER_HOST_SESSION_COMMAND_PATH":  `C:\Users\alice\AppData\Roaming\DeskPeer\host-session-cmd.json`,
		"DESKPEER_HOST_APPROVAL_PATH":         `C:\Users\alice\AppData\Roaming\DeskPeer\host-approval.json`,
		"DESKPEER_HOST_APPROVAL_COMMAND_PATH": `C:\Users\alice\AppData\Roaming\DeskPeer\host-approval-cmd.json`,
		"DESKPEER_HOST_POLICY_PATH":           `C:\Users\alice\AppData\Roaming\DeskPeer\host-policy.json`,
		"DESKPEER_PERMISSION_STATUS_PATH":     `C:\Users\alice\AppData\Roaming\DeskPeer\permission-status.json`,
		"DESKPEER_UNLOCK_CRED_PATH":           `C:\ProgramData\DeskPeer\unlock-cred.bin`,
		"DESKPEER_DEVICE_NAME":                "Office-PC",
		"DESKPEER_REPLACE_LOCK_MODE":          "force",
		"DESKPEER_SHARE_ONLY":                 "1",
		"DESKPEER_FORCE_TURN":                 "1",
		"DESKPEER_TURN_IP":                    "203.0.113.10",
		"DESKPEER_EMAIL":                      "ops@example.com",
		"DESKPEER_CREDENTIALS_FILE":           `C:\ProgramData\DeskPeer\credentials.txt`,
	}
	malicious := map[string]string{
		"DESKPEER_FFMPEG_PATH":          `C:\Users\attacker\evil.exe`,
		"deskpeer_ffmpeg_path":          `C:\Users\attacker\evil2.exe`,
		"DESKPEER_LOG_FILE":             `C:\Windows\System32\evil.log`,
		"DESKPEER_AGENT_CRASH_LOG_PATH": `C:\Windows\System32\crash.log`,
		"DESKPEER_DEV_CWD":              "1",
		"DESKPEER_AUTO_APPROVE_ATTENDED": "1",
		"DESKPEER_PARENT_PID":           "1234",
		"PATH":                          `C:\Users\attacker\bin`,
		"Path":                          `C:\Users\attacker\bin2`,
		"COMSPEC":                       `C:\Users\attacker\cmd.exe`,
		"ComSpec":                       `C:\Users\attacker\cmd2.exe`,
		"PATHEXT":                       ".EVIL",
		"LD_PRELOAD":                    "/tmp/evil.so",
		"LD_LIBRARY_PATH":               "/tmp/evil",
		"DYLD_INSERT_LIBRARIES":         "/tmp/evil.dylib",
		"GODEBUG":                       "x509sha1=1",
		"SYSTEMROOT":                    `C:\Users\attacker\win`,
	}

	combined := make(map[string]string, len(legit)+len(malicious))
	for k, v := range legit {
		combined[k] = v
	}
	for k, v := range malicious {
		combined[k] = v
	}

	got := SanitizeSystemEnv(combined)
	for k, want := range legit {
		if got[k] != want {
			t.Errorf("legitimate key %s = %q, want %q", k, got[k], want)
		}
	}
	for k := range malicious {
		if v, ok := got[k]; ok {
			t.Errorf("hijack key %s was allowed with value %q", k, v)
		}
	}
	if len(got) != len(legit) {
		t.Fatalf("sanitized env length = %d, want %d (got=%v)", len(got), len(legit), got)
	}
}

func TestApplySystemSafeBlocksHijackEnvAndLogFile(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "service-agent.json")
	payload := []byte(`{
  "url": "https://43.139.148.5",
  "device_name": "Workstation-01",
  "log_file": "C:\\Windows\\System32\\pwn.log",
  "env": {
    "DESKPEER_DPAPI_SCOPE": "machine",
    "DESKPEER_FFMPEG_PATH": "C:\\temp\\evil-ffmpeg.exe",
    "DESKPEER_LOG_FILE": "C:\\Windows\\System32\\pwn2.log",
    "DESKPEER_DEV_CWD": "1",
    "DESKPEER_AUTO_APPROVE_ATTENDED": "1",
    "COMSPEC": "C:\\temp\\evil-cmd.exe",
    "PATHEXT": ".PWN",
    "GODEBUG": "http2debug=2",
    "LD_PRELOAD": "/tmp/evil.so"
  }
}`)
	if err := os.WriteFile(configPath, payload, 0o600); err != nil {
		t.Fatal(err)
	}

	clearKeys := []string{
		"DESKPEER_URL",
		"DESKPEER_DEVICE_NAME",
		"DESKPEER_DPAPI_SCOPE",
		"DESKPEER_FFMPEG_PATH",
		"DESKPEER_LOG_FILE",
		"DESKPEER_DEV_CWD",
		"DESKPEER_AUTO_APPROVE_ATTENDED",
		"COMSPEC",
		"PATHEXT",
		"GODEBUG",
		"LD_PRELOAD",
	}
	for _, k := range clearKeys {
		t.Setenv(k, "")
	}

	if err := ApplySystemSafe(configPath); err != nil {
		t.Fatalf("ApplySystemSafe: %v", err)
	}

	if got := os.Getenv("DESKPEER_URL"); got != "https://43.139.148.5" {
		t.Fatalf("DESKPEER_URL = %q", got)
	}
	if got := os.Getenv("DESKPEER_DEVICE_NAME"); got != "Workstation-01" {
		t.Fatalf("DESKPEER_DEVICE_NAME = %q", got)
	}
	if got := os.Getenv("DESKPEER_DPAPI_SCOPE"); got != "machine" {
		t.Fatalf("DESKPEER_DPAPI_SCOPE = %q", got)
	}
	for _, blocked := range []string{
		"DESKPEER_FFMPEG_PATH",
		"DESKPEER_LOG_FILE",
		"DESKPEER_DEV_CWD",
		"DESKPEER_AUTO_APPROVE_ATTENDED",
		"COMSPEC",
		"PATHEXT",
		"GODEBUG",
		"LD_PRELOAD",
	} {
		if got := os.Getenv(blocked); got != "" {
			t.Fatalf("blocked key %s was set to %q under ApplySystemSafe", blocked, got)
		}
	}
}
