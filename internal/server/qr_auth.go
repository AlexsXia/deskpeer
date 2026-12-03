package server

import (
	"crypto/subtle"
	"net/http"
	"strings"
	"sync"
	"time"

	"syngnat.top/deskpeer/internal/protocol"
)

const (
	qrAuthTTL              = 60 * time.Second
	qrAuthClaimWindow      = 15 * time.Second
	qrAuthStartLimit       = 30
	qrAuthStartWindow      = 5 * time.Minute
	qrAuthPollLimit        = 120
	qrAuthPollWindow       = time.Minute
	qrAuthApproveLimit     = 30
	qrAuthApproveWindow    = 5 * time.Minute
	maxPendingQRChallenges = 4096
)

type qrChallenge struct {
	ID             string
	Challenge      string
	Status         string // "pending" | "approved"
	ExpiresAt      time.Time
	ApprovedUserID string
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

func (r *qrAuthRegistry) start() (qrChallenge, bool) {
	now := r.now().UTC()
	r.mu.Lock()
	defer r.mu.Unlock()
	r.pruneLocked(now)
	if len(r.items) >= maxPendingQRChallenges {
		return qrChallenge{}, false
	}
	ch := qrChallenge{
		ID:        protocol.NewID(),
		Challenge: protocol.NewID(),
		Status:    "pending",
		ExpiresAt: now.Add(qrAuthTTL),
	}
	r.items[ch.ID] = &ch
	return ch, true
}

func (r *qrAuthRegistry) approve(id, userID string) bool {
	now := r.now().UTC()
	r.mu.Lock()
	defer r.mu.Unlock()
	r.pruneLocked(now)
	ch, ok := r.items[id]
	if !ok || ch.Status != "pending" || now.After(ch.ExpiresAt) || strings.TrimSpace(userID) == "" {
		return false
	}
	ch.Status = "approved"
	ch.ApprovedUserID = userID
	if minClaimExpiry := now.Add(qrAuthClaimWindow); minClaimExpiry.After(ch.ExpiresAt) {
		ch.ExpiresAt = minClaimExpiry
	}
	return true
}

func (r *qrAuthRegistry) poll(id, challenge string) (status string, expiresAt time.Time, approvedUserID string, challengeOK bool, found bool) {
	now := r.now().UTC()
	r.mu.Lock()
	defer r.mu.Unlock()
	r.pruneLocked(now)
	ch, ok := r.items[id]
	if !ok {
		return "expired", time.Time{}, "", true, false
	}
	if subtle.ConstantTimeCompare([]byte(ch.Challenge), []byte(challenge)) != 1 {
		return "", time.Time{}, "", false, true
	}
	if now.After(ch.ExpiresAt) {
		delete(r.items, id)
		return "expired", ch.ExpiresAt, "", true, true
	}
	if ch.Status == "approved" {
		userID := ch.ApprovedUserID
		// Single consumption once polled by the verified initiator after approval.
		delete(r.items, id)
		return "approved", ch.ExpiresAt, userID, true, true
	}
	return "pending", ch.ExpiresAt, "", true, true
}

func (r *qrAuthRegistry) pruneLocked(now time.Time) {
	for id, ch := range r.items {
		if now.After(ch.ExpiresAt) {
			delete(r.items, id)
		}
	}
}

func (s *Server) handleQRAuthStart(w http.ResponseWriter, r *http.Request) {
	if !s.qrStartLimiter.Allow(s.rateLimitIP(r)) {
		writeRateLimited(w, qrAuthStartWindow, "too many QR login requests; try again later")
		return
	}
	ch, ok := s.qrAuth.start()
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "qr_capacity_full", "too many active QR login challenges; try again shortly")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"qr_id":      ch.ID,
		"challenge":  ch.Challenge,
		"status":     ch.Status,
		"expires_at": ch.ExpiresAt.UTC().Format(time.RFC3339),
	})
}

type qrPollRequest struct {
	Challenge string `json:"challenge"`
}

func (s *Server) handleQRAuthPoll(w http.ResponseWriter, r *http.Request) {
	if !s.qrPollLimiter.Allow(s.rateLimitIP(r)) {
		writeRateLimited(w, qrAuthPollWindow, "too many QR status checks; try again later")
		return
	}
	qrID := strings.TrimSpace(r.PathValue("id"))
	if qrID == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "qr id is required")
		return
	}
	var req qrPollRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	if strings.TrimSpace(req.Challenge) == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "challenge is required")
		return
	}
	status, expiresAt, approvedUserID, challengeOK, found := s.qrAuth.poll(qrID, strings.TrimSpace(req.Challenge))
	if found && !challengeOK {
		writeError(w, http.StatusForbidden, "forbidden", "invalid QR challenge")
		return
	}
	if !found || status == "expired" {
		writeJSON(w, http.StatusOK, map[string]any{
			"status": "expired",
		})
		return
	}
	if status == "approved" && approvedUserID != "" {
		user, err := s.store.GetUserByID(r.Context(), approvedUserID)
		if err != nil || user.DisabledAt != nil {
			writeError(w, http.StatusForbidden, "account_disabled", "account is unavailable")
			return
		}
		out, err := s.tokenResponse(r.Context(), user)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "could not issue tokens")
			return
		}
		out["status"] = "approved"
		s.audit(r, user.ID, "", "auth.qr_login", `{"qr_id":"`+qrID+`"}`)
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
	if s.qrApproveLimiter != nil && !s.qrApproveLimiter.Allow(s.rateLimitIP(r)+"|"+user.ID) {
		writeRateLimited(w, qrAuthApproveWindow, "too many QR approval requests; try again later")
		return
	}
	qrID := strings.TrimSpace(r.PathValue("id"))
	if qrID == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "qr id is required")
		return
	}
	if !s.qrAuth.approve(qrID, user.ID) {
		writeError(w, http.StatusGone, "qr_expired", "QR challenge is invalid or expired")
		return
	}
	s.audit(r, user.ID, "", "auth.qr.approve", `{"qr_id":"`+qrID+`"}`)
	writeJSON(w, http.StatusOK, map[string]any{"approved": true, "qr_id": qrID})
}
