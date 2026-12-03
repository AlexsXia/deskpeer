package auth

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestPasswordHashAndVerify(t *testing.T) {
	hash, err := HashPassword("correct-horse-battery-staple")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$") {
		t.Fatalf("unexpected hash format: %s", hash)
	}

	ok, err := VerifyPassword(hash, "correct-horse-battery-staple")
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("expected password to match")
	}

	ok, err = VerifyPassword(hash, "wrong-password")
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("expected password not to match")
	}
}

func TestValidatePasswordAndHashPolicy(t *testing.T) {
	for _, valid := range []string{"123456", "abcdef", "!@#$%^", "密码测试12"} {
		if err := ValidatePassword(valid); err != nil {
			t.Fatalf("ValidatePassword(%q) unexpected err = %v", valid, err)
		}
		if _, err := HashPassword(valid); err != nil {
			t.Fatalf("HashPassword(%q) unexpected err = %v", valid, err)
		}
	}

	for _, tooShort := range []string{"", "12345", "密码测试1"} {
		err := ValidatePassword(tooShort)
		if !errors.Is(err, ErrPasswordTooShort) {
			t.Fatalf("ValidatePassword(%q) = %v, want ErrPasswordTooShort", tooShort, err)
		}
		if _, err := HashPassword(tooShort); !errors.Is(err, ErrPasswordTooShort) {
			t.Fatalf("HashPassword(%q) = %v, want ErrPasswordTooShort", tooShort, err)
		}
	}

	for _, withSpace := range []string{"abc 123", " 123456", "123456 ", "abc\t123", "abc\u3000123", "      "} {
		err := ValidatePassword(withSpace)
		if !errors.Is(err, ErrPasswordWhitespace) {
			t.Fatalf("ValidatePassword(%q) = %v, want ErrPasswordWhitespace", withSpace, err)
		}
		if _, err := HashPassword(withSpace); !errors.Is(err, ErrPasswordWhitespace) {
			t.Fatalf("HashPassword(%q) = %v, want ErrPasswordWhitespace", withSpace, err)
		}
	}

	// Legacy accounts created under older policies (e.g. passphrases containing spaces)
	// remain verifiable via VerifyPassword.
	legacyHash, err := HashSecret("legacy pass 123")
	if err != nil {
		t.Fatal(err)
	}
	ok, err := VerifyPassword(legacyHash, "legacy pass 123")
	if err != nil || !ok {
		t.Fatalf("VerifyPassword legacy passphrase = (%v, %v), want (true, nil)", ok, err)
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
