package unattended

import (
	"errors"
	"sync"
	"time"
)

var (
	ErrTooManyAttempts = errors.New("too many unattended password attempts")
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

// Gate limits unattended password attempts and remembers which session
// requests the agent approved. Approval is single-use so a later offer cannot
// reuse an earlier request.
type Gate struct {
	mu           sync.Mutex
	failures     int
	blockedUntil time.Time
	approvals    map[string]approval
	now          func() time.Time
}

func NewGate() *Gate {
	return &Gate{approvals: make(map[string]approval), now: time.Now}
}

func (g *Gate) BeginAttempt() error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.now().Before(g.blockedUntil) {
		return ErrTooManyAttempts
	}
	return nil
}

func (g *Gate) FailedAttempt() {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	if now.Before(g.blockedUntil) {
		return
	}
	g.failures++
	if g.failures >= maxFailuresBeforeBlock {
		g.failures = 0
		g.blockedUntil = now.Add(failureBlockDuration)
	}
}

func (g *Gate) SucceededAttempt() {
	g.mu.Lock()
	g.failures = 0
	g.blockedUntil = time.Time{}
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
