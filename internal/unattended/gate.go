package unattended

import (
	"errors"
	"sync"
	"time"
)

var (
	ErrTooManyAttempts = errors.New("too many unattended PIN attempts")
	ErrNotApproved     = errors.New("session request was not approved")
)

const (
	maxFailuresBeforeBlock = 5
	failureBlockDuration   = 30 * time.Second
	approvalTTL            = 30 * time.Second
)

type approval struct {
	controllerID string
	expiresAt    time.Time
}

type attemptBucket struct {
	failures     int
	waves        int
	blockedUntil time.Time
}

// Gate limits unattended PIN attempts and remembers which session
// requests the agent approved. Approval is single-use so a later offer cannot
// reuse an earlier request.
type Gate struct {
	mu        sync.Mutex
	internal  attemptBucket
	external  attemptBucket
	approvals map[string]approval
	now       func() time.Time
}

func NewGate() *Gate {
	return &Gate{approvals: make(map[string]approval), now: time.Now}
}

func (g *Gate) bucket(external bool) *attemptBucket {
	if external {
		return &g.external
	}
	return &g.internal
}

func lockoutDurationForWave(wave int) time.Duration {
	switch {
	case wave <= 1:
		return failureBlockDuration
	case wave == 2:
		return 2 * time.Minute
	case wave == 3:
		return 10 * time.Minute
	default:
		return 30 * time.Minute
	}
}

func (g *Gate) BeginAttempt() error {
	return g.BeginAttemptFor(false)
}

func (g *Gate) BeginAttemptFor(external bool) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.now().Before(g.bucket(external).blockedUntil) {
		return ErrTooManyAttempts
	}
	return nil
}

func (g *Gate) FailedAttempt() {
	g.FailedAttemptFor(false)
}

func (g *Gate) FailedAttemptFor(external bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	b := g.bucket(external)
	if now.Before(b.blockedUntil) {
		return
	}
	b.failures++
	if b.failures >= maxFailuresBeforeBlock {
		b.failures = 0
		b.waves++
		b.blockedUntil = now.Add(lockoutDurationForWave(b.waves))
	}
}

func (g *Gate) SucceededAttempt() {
	g.SucceededAttemptFor(false)
}

func (g *Gate) SucceededAttemptFor(external bool) {
	g.mu.Lock()
	b := g.bucket(external)
	b.failures = 0
	b.waves = 0
	b.blockedUntil = time.Time{}
	g.mu.Unlock()
}

func (g *Gate) Approve(sessionID, controllerID string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	for id, item := range g.approvals {
		if !now.Before(item.expiresAt) {
			delete(g.approvals, id)
		}
	}
	g.approvals[sessionID] = approval{controllerID: controllerID, expiresAt: now.Add(approvalTTL)}
}

func (g *Gate) Consume(sessionID, controllerID string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	item, ok := g.approvals[sessionID]
	if !ok {
		return ErrNotApproved
	}
	delete(g.approvals, sessionID)
	if !g.now().Before(item.expiresAt) || item.controllerID != controllerID {
		return ErrNotApproved
	}
	return nil
}

func (g *Gate) Revoke(sessionID string) {
	g.mu.Lock()
	delete(g.approvals, sessionID)
	g.mu.Unlock()
}
