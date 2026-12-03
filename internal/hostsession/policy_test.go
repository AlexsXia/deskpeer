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
