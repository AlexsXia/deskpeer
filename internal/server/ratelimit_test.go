package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestAttemptLimiterWindow(t *testing.T) {
	now := time.Date(2026, time.November, 29, 12, 0, 0, 0, time.UTC)
	limiter := newAttemptLimiter(2, time.Minute)
	limiter.now = func() time.Time { return now }

	if !limiter.Allow("198.51.100.10") || !limiter.Allow("198.51.100.10") {
		t.Fatal("first two attempts should be allowed")
	}
	if limiter.Allow("198.51.100.10") {
		t.Fatal("third attempt inside the window should be rejected")
	}
	if !limiter.Allow("198.51.100.11") {
		t.Fatal("limiter keys must be isolated")
	}

	now = now.Add(61 * time.Second)
	if !limiter.Allow("198.51.100.10") {
		t.Fatal("attempt should be allowed after the window expires")
	}
}

func TestWriteRateLimited(t *testing.T) {
	rec := httptest.NewRecorder()
	writeRateLimited(rec, 5*time.Minute, "try again later")

	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := rec.Header().Get("Retry-After"); got != "300" {
		t.Fatalf("Retry-After = %q", got)
	}
}
