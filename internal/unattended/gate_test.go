package unattended

import (
	"errors"
	"testing"
	"time"
)

func TestGateRateLimitAndApproval(t *testing.T) {
	now := time.Unix(1000, 0)
	g := NewGate()
	g.now = func() time.Time { return now }

	for i := 0; i < maxFailuresBeforeBlock; i++ {
		if err := g.BeginAttempt(); err != nil {
			t.Fatalf("attempt %d: %v", i, err)
		}
		g.FailedAttempt()
	}
	if err := g.BeginAttempt(); !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("blocked attempt error = %v", err)
	}
	now = now.Add(failureBlockDuration)
	if err := g.BeginAttempt(); err != nil {
		t.Fatalf("attempt after block: %v", err)
	}

	g.Approve("session", "controller")
	if err := g.Consume("session", "other"); !errors.Is(err, ErrNotApproved) {
		t.Fatalf("wrong controller error = %v", err)
	}
	g.Approve("session", "controller")
	if err := g.Consume("session", "controller"); err != nil {
		t.Fatalf("consume approval: %v", err)
	}
	if err := g.Consume("session", "controller"); !errors.Is(err, ErrNotApproved) {
		t.Fatalf("reused approval error = %v", err)
	}

	g.Approve("expired", "controller")
	now = now.Add(approvalTTL)
	if err := g.Consume("expired", "controller"); !errors.Is(err, ErrNotApproved) {
		t.Fatalf("expired approval error = %v", err)
	}
}
