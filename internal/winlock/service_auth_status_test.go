package winlock

import (
	"os"
	"path/filepath"
	"testing"
)

func TestServiceAuthStatusLifecycleAndFingerprintInvalidation(t *testing.T) {
	dir := t.TempDir()
	sessionPath := filepath.Join(dir, "service-session.json")
	statusPath := filepath.Join(dir, "service-auth-status.json")

	if err := os.WriteFile(sessionPath, []byte(`{"token":"r1"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, expired := ReadServiceAuthStatusForSession(statusPath, sessionPath); expired {
		t.Fatal("expected no expired status before writing marker")
	}

	if err := WriteServiceAuthStatus(statusPath, sessionPath, "agent session expired (401)"); err != nil {
		t.Fatal(err)
	}
	st, expired := ReadServiceAuthStatusForSession(statusPath, sessionPath)
	if !expired || !st.AuthExpired || st.SessionFP == "" {
		t.Fatalf("ReadServiceAuthStatusForSession = (%+v, %v), want expired with fingerprint", st, expired)
	}

	// Updating service-session.json automatically invalidates the stale 401 marker.
	if err := os.WriteFile(sessionPath, []byte(`{"token":"r2"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, stillExpired := ReadServiceAuthStatusForSession(statusPath, sessionPath); stillExpired {
		t.Fatal("expected updated session file to invalidate previous auth-expired marker")
	}

	if err := ClearServiceAuthStatus(statusPath); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(statusPath); !os.IsNotExist(err) {
		t.Fatalf("expected status file removed, stat err = %v", err)
	}
}
