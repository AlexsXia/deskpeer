package server

import (
	"net/http"
	"strconv"
	"sync"
	"time"
)

const (
	loginAttemptLimit         = 20
	loginAttemptWindow        = 5 * time.Minute
	loginAccountAttemptLimit  = 20
	loginAccountAttemptWindow = 10 * time.Minute
	registerAttemptLimit  = 10
	registerAttemptWindow = 30 * time.Minute
	iceAttemptLimit       = 60
	iceAttemptWindow      = time.Minute
	codeAttemptLimit             = 30
	codeAttemptWindow            = time.Minute
	unattendedIPAttemptLimit     = 10
	unattendedTargetAttemptLimit = 15
	unattendedAttemptWindow      = 5 * time.Minute
	agentSessionAttemptLimit     = 30
	agentSessionAttemptWindow    = 5 * time.Minute
	maxLimiterEntries            = 10_000
)

type attemptLimiter struct {
	mu      sync.Mutex
	entries map[string][]time.Time
	limit   int
	window  time.Duration
	now     func() time.Time
	calls   int
}

func newAttemptLimiter(limit int, window time.Duration) *attemptLimiter {
	return &attemptLimiter{
		entries: make(map[string][]time.Time),
		limit:   limit,
		window:  window,
		now:     time.Now,
	}
}

func (l *attemptLimiter) Allow(key string) bool {
	if l == nil || l.limit <= 0 || l.window <= 0 {
		return true
	}
	if key == "" {
		key = "unknown"
	}
	now := l.now()
	cutoff := now.Add(-l.window)

	l.mu.Lock()
	defer l.mu.Unlock()

	l.calls++
	if l.calls%256 == 0 {
		for k, times := range l.entries {
			kept := pruneTimes(times, cutoff)
			if len(kept) == 0 {
				delete(l.entries, k)
			} else {
				l.entries[k] = kept
			}
		}
	}

	times := pruneTimes(l.entries[key], cutoff)
	if _, exists := l.entries[key]; !exists && len(l.entries) >= maxLimiterEntries {
		for k, existing := range l.entries {
			kept := pruneTimes(existing, cutoff)
			if len(kept) == 0 {
				delete(l.entries, k)
			} else {
				l.entries[k] = kept
			}
		}
		if len(l.entries) >= maxLimiterEntries {
			var oldestKey string
			var oldestTime time.Time
			hasOldest := false
			for k, existing := range l.entries {
				if len(existing) == 0 {
					oldestKey = k
					hasOldest = true
					break
				}
				last := existing[len(existing)-1]
				if !hasOldest || last.Before(oldestTime) {
					oldestKey = k
					oldestTime = last
					hasOldest = true
				}
			}
			if hasOldest {
				delete(l.entries, oldestKey)
			}
		}
	}
	if len(times) >= l.limit {
		l.entries[key] = times
		return false
	}
	l.entries[key] = append(times, now)
	return true
}

func pruneTimes(times []time.Time, cutoff time.Time) []time.Time {
	i := 0
	for i < len(times) && !times[i].After(cutoff) {
		i++
	}
	if i == 0 {
		return times
	}
	return times[i:]
}

func writeRateLimited(w http.ResponseWriter, window time.Duration, message string) {
	w.Header().Set("Retry-After", strconv.FormatInt(int64(window.Seconds()), 10))
	writeError(w, http.StatusTooManyRequests, "rate_limited", message)
}
