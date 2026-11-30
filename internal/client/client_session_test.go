package client

import (
	"testing"
	"time"
)

func TestAuthTokensRememberExpiry(t *testing.T) {
	c := New("http://127.0.0.1")
	c.setAuthTokens("access", "refresh", 60)
	if !c.AccessValid(time.Now(), time.Second) {
		t.Fatal("new access token should be valid")
	}
	access, refresh, expiresAt := c.Session()
	if access != "access" || refresh != "refresh" || expiresAt.IsZero() {
		t.Fatalf("session = %q %q %v", access, refresh, expiresAt)
	}
	c.SetTokens("access", "refresh")
	if c.AccessValid(time.Now(), time.Second) {
		t.Fatal("SetTokens must not invent an access expiry")
	}
}
