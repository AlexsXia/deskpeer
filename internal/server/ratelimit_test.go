package server

import (
	"fmt"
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

func TestAttemptLimiterLRUEviction(t *testing.T) {
	now := time.Date(2026, time.December, 1, 12, 0, 0, 0, time.UTC)
	limiter := newAttemptLimiter(2, time.Hour)
	limiter.now = func() time.Time { return now }

	for i := 0; i < maxLimiterEntries; i++ {
		now = now.Add(time.Millisecond)
		if !limiter.Allow(fmt.Sprintf("k-%d", i)) {
			t.Fatalf("unexpected rejection at %d", i)
		}
	}
	// Refresh k-0 so k-1 becomes the least recently active entry.
	now = now.Add(time.Millisecond)
	if !limiter.Allow("k-0") {
		t.Fatal("second attempt for k-0 should succeed")
	}
	now = now.Add(time.Millisecond)
	if !limiter.Allow("k-overflow") {
		t.Fatal("overflow key should trigger eviction and succeed")
	}
	if _, ok := limiter.entries["k-1"]; ok {
		t.Fatal("expected least recently active entry k-1 to be evicted")
	}
	if _, ok := limiter.entries["k-0"]; !ok {
		t.Fatal("expected recently active entry k-0 to stay")
	}
}
