package auth

import (
	"strings"
	"testing"
	"time"
)

func TestPasswordHashAndVerify(t *testing.T) {
	hash, err := HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$") {
		t.Fatalf("unexpected hash format: %s", hash)
	}

	ok, err := VerifyPassword(hash, "correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("expected password to match")
	}

	ok, err = VerifyPassword(hash, "wrong password")
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("expected password not to match")
	}
}

func TestHashSecretAllowsSixDigitPIN(t *testing.T) {
	hash, err := HashSecret("012345")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$") {
		t.Fatalf("unexpected hash format: %s", hash)
	}
	ok, err := VerifyPassword(hash, "012345")
	if err != nil || !ok {
		t.Fatalf("PIN verification: ok=%v err=%v", ok, err)
	}
	if _, err := HashSecret(""); err == nil {
		t.Fatal("empty secret accepted")
	}
}

func TestTURNCredentials(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	username, password := TURNCredentialsWithNonce("secret", "user-1", "nonce-1", 10*time.Minute, now)
	if username != "1800000600:user-1:nonce-1" {
		t.Fatalf("username = %q", username)
	}
	if password == "" {
		t.Fatal("password is empty")
	}
	againUser, againPassword := TURNCredentialsWithNonce("secret", "user-1", "nonce-1", 10*time.Minute, now)
	if username != againUser || password != againPassword {
		t.Fatal("credentials are not deterministic for a fixed nonce")
	}
	randomUser, _ := TURNCredentials("secret", "user-1", 10*time.Minute, now)
	if randomUser == username {
		t.Fatal("random nonce did not change credentials")
	}
}

func TestOpaqueToken(t *testing.T) {
	token, err := NewOpaqueToken()
	if err != nil {
		t.Fatal(err)
	}
	if len(token) < 40 {
		t.Fatalf("token too short: %d", len(token))
	}
	if HashToken(token) == token {
		t.Fatal("token hash must differ from token")
	}
}
