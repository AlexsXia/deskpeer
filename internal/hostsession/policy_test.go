package hostsession

import (
	"path/filepath"
	"testing"
)

func TestPolicyDefaultsRoundTripAndEnvOverride(t *testing.T) {
	path := filepath.Join(t.TempDir(), "host-policy.json")

	policy, err := LoadPolicy(path)
	if err != nil {
		t.Fatalf("LoadPolicy missing file: %v", err)
	}
	if policy.PrivacyCurtain || policy.AutoUnlock || policy.AutoLockOnDisconnect {
		t.Fatal("expected PrivacyCurtain, AutoUnlock, and AutoLockOnDisconnect false by default")
	}

	if err := SavePolicy(path, Policy{PrivacyCurtain: true, AutoUnlock: true, AutoLockOnDisconnect: true}); err != nil {
		t.Fatalf("SavePolicy(true): %v", err)
	}
	loaded, err := LoadPolicy(path)
	if err != nil {
		t.Fatalf("LoadPolicy(true): %v", err)
	}
	if !loaded.PrivacyCurtain || !loaded.AutoUnlock || !loaded.AutoLockOnDisconnect || loaded.Version != Version || loaded.UpdatedAt <= 0 {
		t.Fatalf("loaded = %#v", loaded)
	}

	if err := SavePolicy(path, Policy{PrivacyCurtain: false, AutoLockOnDisconnect: false}); err != nil {
		t.Fatalf("SavePolicy(false): %v", err)
	}
	loaded, err = LoadPolicy(path)
	if err != nil {
		t.Fatalf("LoadPolicy(false): %v", err)
	}
	if loaded.PrivacyCurtain || loaded.AutoLockOnDisconnect {
		t.Fatalf("expected PrivacyCurtain and AutoLockOnDisconnect false after disable, got %#v", loaded)
	}

	custom := filepath.Join(t.TempDir(), "custom-policy.json")
	t.Setenv("DESKPEER_HOST_POLICY_PATH", custom)
	if got := PolicyPath(); got != custom {
		t.Fatalf("PolicyPath() = %q, want %q", got, custom)
	}
}

func TestResolvePolicyPathForAgentFallsBackFromSystemProfileToConsoleUser(t *testing.T) {
	wantUserPolicy := `C:\Users\alice\AppData\Roaming\DeskPeer\host-policy.json`
	if got := ResolvePolicyPathForAgent(`C:\Windows\System32\config\systemprofile\AppData\Roaming\DeskPeer\host-policy.json`, `C:\Users\alice`, true); got != wantUserPolicy {
		t.Fatalf("systemprofile fallback = %q, want %q", got, wantUserPolicy)
	}
	if got := ResolvePolicyPathForAgent("", `C:\Users\alice\`, true); got != wantUserPolicy {
		t.Fatalf("empty configured path fallback = %q, want %q", got, wantUserPolicy)
	}
	explicit := `D:\DeskPeer\host-policy.json`
	if got := ResolvePolicyPathForAgent(explicit, `C:\Users\alice`, true); got != explicit {
		t.Fatalf("explicit non-systemprofile path = %q, want %q", got, explicit)
	}
	if got := ResolvePolicyPathForAgent(`C:\Windows\System32\config\systemprofile\host-policy.json`, `C:\Users\alice`, false); got != `C:\Windows\System32\config\systemprofile\host-policy.json` {
		t.Fatalf("non-system process should keep configured path, got %q", got)
	}
}

func TestPolicyDefaultShellRoundTripAndNormalization(t *testing.T) {
	path := filepath.Join(t.TempDir(), "host-policy.json")
	if err := SavePolicy(path, Policy{DefaultShell: "  PWSH  "}); err != nil {
		t.Fatalf("SavePolicy: %v", err)
	}
	loaded, err := LoadPolicy(path)
	if err != nil {
		t.Fatalf("LoadPolicy: %v", err)
	}
	if loaded.DefaultShell != "pwsh" {
		t.Fatalf("DefaultShell = %q, want pwsh", loaded.DefaultShell)
	}
	if err := SavePolicy(path, Policy{DefaultShell: ""}); err != nil {
		t.Fatalf("SavePolicy clear: %v", err)
	}
	loaded, err = LoadPolicy(path)
	if err != nil {
		t.Fatalf("LoadPolicy clear: %v", err)
	}
	if loaded.DefaultShell != "" {
		t.Fatalf("DefaultShell after clear = %q, want empty", loaded.DefaultShell)
	}
}
