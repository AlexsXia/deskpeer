package server

import (
	"net/http"
	"strings"
	"sync"
	"time"

	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/store"
)

const (
	qrAuthTTL          = 60 * time.Second
	qrAuthStartLimit   = 30
	qrAuthStartWindow  = 5 * time.Minute
	qrAuthPollLimit    = 120
	qrAuthPollWindow   = time.Minute
	maxPendingQRChallenges = 4096
)

type qrChallenge struct {
	ID         string
	Challenge  string
	Status     string // "pending" | "approved"
	ExpiresAt  time.Time
	TokenBody  map[string]any
	ConsumedAt time.Time
}

type qrAuthRegistry struct {
	mu    sync.Mutex
	items map[string]*qrChallenge
	now   func() time.Time
}

func newQRAuthRegistry() *qrAuthRegistry {
	return &qrAuthRegistry{
		items: make(map[string]*qrChallenge),
		now:   time.Now,
	}
}

func (r *qrAuthRegistry) start() qrChallenge {
	now := r.now().UTC()
	r.mu.Lock()
	defer r.mu.Unlock()
	r.pruneLocked(now)
	if len(r.items) >= maxPendingQRChallenges {
		for k := range r.items {
			delete(r.items, k)
			if len(r.items) < maxPendingQRChallenges {
				break
			}
		}
	}
	ch := qrChallenge{
		ID:        protocol.NewID(),
		Challenge: protocol.NewID(),
		Status:    "pending",
		ExpiresAt: now.Add(qrAuthTTL),
	}
	r.items[ch.ID] = &ch
	return ch
}

func (r *qrAuthRegistry) approve(id string, tokenBody map[string]any) bool {
	now := r.now().UTC()
	r.mu.Lock()
	defer r.mu.Unlock()
	r.pruneLocked(now)
	ch, ok := r.items[id]
	if !ok || ch.Status != "pending" || now.After(ch.ExpiresAt) {
		return false
	}
	ch.Status = "approved"
	ch.TokenBody = tokenBody
	return true
}

func (r *qrAuthRegistry) poll(id string) (status string, expiresAt time.Time, tokenBody map[string]any, found bool) {
	now := r.now().UTC()
	r.mu.Lock()
	defer r.mu.Unlock()
	r.pruneLocked(now)
	ch, ok := r.items[id]
	if !ok {
		return "expired", time.Time{}, nil, false
	}
	if now.After(ch.ExpiresAt) {
		delete(r.items, id)
		return "expired", ch.ExpiresAt, nil, true
	}
	if ch.Status == "approved" {
		body := ch.TokenBody
		// Single consumption once polled after approval
		delete(r.items, id)
		return "approved", ch.ExpiresAt, body, true
	}
	return "pending", ch.ExpiresAt, nil, true
}

func (r *qrAuthRegistry) pruneLocked(now time.Time) {
	for id, ch := range r.items {
		if now.After(ch.ExpiresAt) {
			delete(r.items, id)
		}
	}
}

func (s *Server) handleQRAuthStart(w http.ResponseWriter, r *http.Request) {
	if !s.qrStartLimiter.Allow(rateLimitIP(r)) {
		writeRateLimited(w, qrAuthStartWindow, "too many QR login requests; try again later")
		return
	}
	ch := s.qrAuth.start()
	writeJSON(w, http.StatusCreated, map[string]any{
		"qr_id":      ch.ID,
		"challenge":  ch.Challenge,
		"status":     ch.Status,
		"expires_at": ch.ExpiresAt.UTC().Format(time.RFC3339),
	})
}

func (s *Server) handleQRAuthPoll(w http.ResponseWriter, r *http.Request) {
	if !s.qrPollLimiter.Allow(rateLimitIP(r)) {
		writeRateLimited(w, qrAuthPollWindow, "too many QR status checks; try again later")
		return
	}
	qrID := strings.TrimSpace(r.PathValue("id"))
	if qrID == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "qr id is required")
		return
	}
	status, expiresAt, tokenBody, found := s.qrAuth.poll(qrID)
	if !found || status == "expired" {
		writeJSON(w, http.StatusOK, map[string]any{
			"status": "expired",
		})
		return
	}
	if status == "approved" && tokenBody != nil {
		out := make(map[string]any, len(tokenBody)+1)
		for k, v := range tokenBody {
			out[k] = v
		}
		out["status"] = "approved"
		writeJSON(w, http.StatusOK, out)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":     "pending",
		"expires_at": expiresAt.UTC().Format(time.RFC3339),
	})
}

func (s *Server) handleQRAuthApprove(w http.ResponseWriter, r *http.Request) {
	user, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "missing user")
		return
	}
	qrID := strings.TrimSpace(r.PathValue("id"))
	if qrID == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "qr id is required")
		return
	}
	var tokenUser store.User = user
	body, err := s.tokenResponse(r.Context(), tokenUser)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "could not issue tokens")
		return
	}
	if !s.qrAuth.approve(qrID, body) {
		writeError(w, http.StatusGone, "qr_expired", "QR challenge is invalid or expired")
		return
	}
	s.audit(r, user.ID, "", "auth.qr.approve", `{"qr_id":"`+qrID+`"}`)
	writeJSON(w, http.StatusOK, map[string]any{"approved": true})
}
