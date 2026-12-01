package main

import (
	"time"

	"github.com/coder/websocket"
)

const (
	stableSignalDuration   = 30 * time.Second
	conflictInitialBackoff = 10 * time.Second
	maxSignalBackoff       = 30 * time.Second
	maxConflictBackoff     = 60 * time.Second
)

func nextSignalBackoff(current, connectedFor time.Duration, err error) (next time.Duration, policyConflict bool) {
	if websocket.CloseStatus(err) == websocket.StatusPolicyViolation {
		if current < conflictInitialBackoff {
			return conflictInitialBackoff, true
		}
		doubled := current * 2
		if doubled > maxConflictBackoff {
			return maxConflictBackoff, true
		}
		return doubled, true
	}
	if connectedFor >= stableSignalDuration {
		return time.Second, false
	}
	if current < time.Second {
		return time.Second, false
	}
	doubled := current * 2
	if doubled > maxSignalBackoff {
		return maxSignalBackoff, false
	}
	return doubled, false
}
