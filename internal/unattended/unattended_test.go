package unattended

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"syngnat.top/deskpeer/internal/identity"
	"syngnat.top/deskpeer/internal/securemsg"
)

func TestSetVerifyDisable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "unattended.json")
	if ok, err := Verify(path, "123456"); err != nil || ok {
		t.Fatalf("missing state: ok=%v err=%v", ok, err)
	}
	for _, pin := range []string{"", "12345", "1234567", "12345a"} {
		if err := SetPassword(path, pin); err == nil {
			t.Fatalf("invalid PIN %q accepted", pin)
		}
	}
	const pin = "012345"
	if err := SetPassword(path, pin); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %o", info.Mode().Perm())
	}
	if ok, err := Verify(path, "654321"); err != nil || ok {
		t.Fatalf("wrong PIN: ok=%v err=%v", ok, err)
	}
	if ok, err := Verify(path, pin); err != nil || !ok {
		t.Fatalf("correct PIN: ok=%v err=%v", ok, err)
	}
	if err := Disable(path); err != nil {
		t.Fatal(err)
	}
	if ok, err := Verify(path, pin); err != nil || ok {
		t.Fatalf("disabled state: ok=%v err=%v", ok, err)
	}
}

func TestNormalizePIN(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"012345", "012345"},
		{"123 456", "123456"},
		{"PIN: 123-456", "123456"},
		{"1234567", "123456"},
		{"abc", ""},
	}
	for _, tt := range tests {
		if got := NormalizePIN(tt.in); got != tt.want {
			t.Errorf("NormalizePIN(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestAllowExternalStateAndVerify(t *testing.T) {
	dir := t.TempDir()
	legacyPath := filepath.Join(dir, "legacy.json")
	if err := os.WriteFile(legacyPath, []byte(`{"enabled":true,"password_hash":"$argon2id$v=19$m=65536,t=3,p=2$abc$def"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	legacyState, err := Load(legacyPath)
	if err != nil {
		t.Fatal(err)
	}
	if !legacyState.ExternalAllowed() {
		t.Fatal("legacy JSON without allow_external must default to ExternalAllowed() == true")
	}

	target, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := target.PublicBundle()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "unattended.json")
	const pin = "012345"
	if err := SetPassword(path, pin); err != nil {
		t.Fatal(err)
	}
	state, err := Load(path)
	if err != nil || !state.ExternalAllowed() {
		t.Fatalf("initial ExternalAllowed() = %v, err=%v", state.ExternalAllowed(), err)
	}
	if err := SetAllowExternal(path, false); err != nil {
		t.Fatal(err)
	}
	state, err = Load(path)
	if err != nil || state.ExternalAllowed() || !state.Enabled || state.PasswordHash == "" {
		t.Fatalf("after SetAllowExternal(false): %+v err=%v", state, err)
	}

	// Disable and re-enable should preserve allow_external=false.
	if err := Disable(path); err != nil {
		t.Fatal(err)
	}
	state, err = Load(path)
	if err != nil || state.Enabled || state.ExternalAllowed() {
		t.Fatalf("after Disable: %+v err=%v", state, err)
	}
	if err := SetPassword(path, pin); err != nil {
		t.Fatal(err)
	}
	state, err = Load(path)
	if err != nil || !state.Enabled || state.ExternalAllowed() {
		t.Fatalf("after re-enabling SetPassword: %+v err=%v", state, err)
	}

	ctxExt := securemsg.SessionContext("s-ext", "guest-1", "target-1")
	encExt, err := securemsg.Encrypt(bundle, []byte(pin), ctxExt)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyEncryptedForController(path, target, encExt, "s-ext", "guest-1", "target-1", true); !errors.Is(err, ErrExternalDisabled) {
		t.Fatalf("external verify when disabled = %v, want ErrExternalDisabled", err)
	}

	ctxInt := securemsg.SessionContext("s-int", "ctrl-1", "target-1")
	encInt, err := securemsg.Encrypt(bundle, []byte(pin), ctxInt)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyEncryptedForController(path, target, encInt, "s-int", "ctrl-1", "target-1", false); err != nil {
		t.Fatalf("internal verify when allow_external=false failed: %v", err)
	}

	if err := SetAllowExternal(path, true); err != nil {
		t.Fatal(err)
	}
	if err := VerifyEncryptedForController(path, target, encExt, "s-ext", "guest-1", "target-1", true); err != nil {
		t.Fatalf("external verify after SetAllowExternal(true) failed: %v", err)
	}
}

func TestGateExponentialBackoffAndBucketIsolation(t *testing.T) {
	now := time.Unix(10000, 0)
	g := NewGate()
	g.now = func() time.Time { return now }

	expectedWaits := []time.Duration{
		30 * time.Second,
		2 * time.Minute,
		10 * time.Minute,
		30 * time.Minute,
		30 * time.Minute,
	}

	for wave, wait := range expectedWaits {
		for i := 0; i < maxFailuresBeforeBlock; i++ {
			if err := g.BeginAttemptFor(true); err != nil {
				t.Fatalf("wave %d attempt %d unexpected block: %v", wave+1, i, err)
			}
			g.FailedAttemptFor(true)
		}
		if err := g.BeginAttemptFor(true); !errors.Is(err, ErrTooManyAttempts) {
			t.Fatalf("wave %d expected ErrTooManyAttempts, got %v", wave+1, err)
		}
		// Internal bucket must remain unaffected by external lockout.
		if err := g.BeginAttemptFor(false); err != nil {
			t.Fatalf("wave %d internal bucket should stay unblocked: %v", wave+1, err)
		}
		now = now.Add(wait - time.Second)
		if err := g.BeginAttemptFor(true); !errors.Is(err, ErrTooManyAttempts) {
			t.Fatalf("wave %d should still be blocked 1s before %v", wave+1, wait)
		}
		now = now.Add(time.Second)
		if err := g.BeginAttemptFor(true); err != nil {
			t.Fatalf("wave %d should unblock after %v: %v", wave+1, wait, err)
		}
	}

	// Success resets backoff wave counter back to 30s.
	g.SucceededAttemptFor(true)
	for i := 0; i < maxFailuresBeforeBlock; i++ {
		g.FailedAttemptFor(true)
	}
	if err := g.BeginAttemptFor(true); !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("expected ErrTooManyAttempts after reset wave, got %v", err)
	}
	now = now.Add(30 * time.Second)
	if err := g.BeginAttemptFor(true); err != nil {
		t.Fatalf("expected 30s backoff after SucceededAttemptFor reset, got %v", err)
	}
}
