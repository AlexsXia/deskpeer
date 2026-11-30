package server

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"syngnat.top/deskpeer/internal/auth"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/store"
)

const (
	guestCodeTTL     = 10 * time.Minute
	guestSessionTTL  = 12 * time.Hour
	guestJoinWindow  = 5 * time.Minute
	guestJoinAttempt = 20
)

var errGuestCode = errors.New("guest code is invalid or expired")

type guestPair struct {
	targetUserID string
	target       store.Device
	expiresAt    time.Time
}

type guestMember struct {
	pair      *guestPair
	deviceID  string
	expiresAt time.Time
}

type guestRegistry struct {
	mu      sync.Mutex
	byCode  map[string]*guestPair
	byToken map[string]*guestMember
	codeKey [32]byte
}

type guestCodeResult struct {
	Code      string     `json:"code"`
	ExpiresAt int64      `json:"expires_at"`
	Target    deviceJSON `json:"target"`
}

type guestJoinRequest struct {
	Code string `json:"code"`
}

type guestJoinResult struct {
	DeviceID  string     `json:"device_id"`
	Token     string     `json:"token"`
	ExpiresAt int64      `json:"expires_at"`
	Target    deviceJSON `json:"target"`
}

type guestContextKey struct{}

func newGuestRegistry() *guestRegistry {
	registry := &guestRegistry{
		byCode:  make(map[string]*guestPair),
		byToken: make(map[string]*guestMember),
	}
	if _, err := rand.Read(registry.codeKey[:]); err != nil {
		panic(fmt.Sprintf("generate guest code key: %v", err))
	}
	return registry
}

func (g *guestRegistry) create(device store.Device, targetUserID string) (guestCodeResult, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now().UTC()
	g.pruneLocked(now)

	for attempt := 0; attempt < 32; attempt++ {
		n, err := rand.Int(rand.Reader, big.NewInt(1_000_000_000))
		if err != nil {
			return guestCodeResult{}, err
		}
		code := fmt.Sprintf("%09d", n.Int64())
		hash := g.codeHash(code)
		if _, exists := g.byCode[hash]; exists {
			continue
		}
		pair := &guestPair{
			targetUserID: targetUserID,
			target:       device,
			expiresAt:    now.Add(guestCodeTTL),
		}
		g.byCode[hash] = pair
		return guestCodeResult{
			Code:      code,
			ExpiresAt: pair.expiresAt.Unix(),
			Target:    toDeviceJSON(pair.target),
		}, nil
	}
	return guestCodeResult{}, errors.New("could not allocate a guest code")
}

func (g *guestRegistry) join(rawCode string) (guestJoinResult, error) {
	code := normalizeGuestCode(rawCode)
	if len(code) != 9 {
		return guestJoinResult{}, errGuestCode
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now().UTC()
	g.pruneLocked(now)

	pair, ok := g.byCode[g.codeHash(code)]
	if !ok || !now.Before(pair.expiresAt) {
		return guestJoinResult{}, errGuestCode
	}
	token, err := auth.NewOpaqueToken()
	if err != nil {
		return guestJoinResult{}, err
	}
	deviceID, err := auth.NewOpaqueToken()
	if err != nil {
		return guestJoinResult{}, err
	}
	member := &guestMember{
		pair:      pair,
		deviceID:  "guest-" + deviceID,
		expiresAt: now.Add(guestSessionTTL),
	}
	g.byToken[auth.HashToken(token)] = member
	return guestJoinResult{
		DeviceID:  member.deviceID,
		Token:     token,
		ExpiresAt: member.expiresAt.Unix(),
		Target:    toDeviceJSON(pair.target),
	}, nil
}

func (g *guestRegistry) lookupToken(token string) (*guestMember, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now().UTC()
	g.pruneLocked(now)
	member, ok := g.byToken[auth.HashToken(token)]
	if !ok || !now.Before(member.expiresAt) {
		return nil, false
	}
	return member, true
}

func (g *guestRegistry) pruneLocked(now time.Time) {
	for key, pair := range g.byCode {
		if !now.Before(pair.expiresAt) {
			delete(g.byCode, key)
		}
	}
	for key, member := range g.byToken {
		if !now.Before(member.expiresAt) {
			delete(g.byToken, key)
		}
	}
}

func (g *guestRegistry) codeHash(code string) string {
	mac := hmac.New(sha256.New, g.codeKey[:])
	_, _ = mac.Write([]byte(code))
	return string(mac.Sum(nil))
}

func normalizeGuestCode(code string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(code) {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (s *Server) requireGuest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := bearerToken(r.Header.Get("Authorization"))
		if token == "" {
			writeError(w, http.StatusUnauthorized, "unauthorized", "missing guest token")
			return
		}
		member, ok := s.guests.lookupToken(token)
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "invalid or expired guest token")
			return
		}
		ctx := context.WithValue(r.Context(), guestContextKey{}, member)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func guestFromContext(ctx context.Context) (*guestMember, bool) {
	member, ok := ctx.Value(guestContextKey{}).(*guestMember)
	return member, ok
}

func (s *Server) handleGuestCode(w http.ResponseWriter, r *http.Request) {
	user, _ := userFromContext(r.Context())
	var req struct {
		DeviceID string `json:"device_id"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	device, err := s.store.GetDevice(r.Context(), strings.TrimSpace(req.DeviceID))
	if err != nil || device.UserID != user.ID || device.Role != store.DeviceRoleTarget {
		writeError(w, http.StatusForbidden, "device_not_available", "device is not available for guest sharing")
		return
	}
	result, err := s.guests.create(device, user.ID)
	if err != nil {
		s.log.Error("create guest code", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "could not create remote code")
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleGuestJoin(w http.ResponseWriter, r *http.Request) {
	if !s.guestJoinLimiter.Allow(clientIP(r)) {
		writeRateLimited(w, guestJoinWindow, "too many remote code attempts; try again later")
		return
	}
	var req guestJoinRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	result, err := s.guests.join(req.Code)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_guest_code", "remote code is invalid or expired")
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleGuestICE(w http.ResponseWriter, r *http.Request) {
	member, _ := guestFromContext(r.Context())
	now := time.Now().UTC()
	username, credential := auth.TURNCredentials(s.cfg.TURNSecret, member.deviceID, s.cfg.TURNTTL, now)
	writeJSON(w, http.StatusOK, iceResponse{
		URLs:       s.cfg.TURNURLs,
		Username:   username,
		Credential: credential,
		ExpiresAt:  now.Add(s.cfg.TURNTTL).Unix(),
	})
}

func (s *Server) handleGuestWebSocket(w http.ResponseWriter, r *http.Request) {
	member, ok := guestFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "missing guest")
		return
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		Subprotocols: []string{"deskpeer.v1"},
	})
	if err != nil {
		s.log.Warn("guest websocket accept failed", "err", err)
		return
	}
	c := &client{hub: s.hub, conn: conn, guest: member}
	defer func() {
		s.hub.remove(c)
		_ = conn.Close(websocket.StatusNormalClosure, "bye")
	}()

	for {
		messageType, data, err := conn.Read(r.Context())
		if err != nil {
			return
		}
		if messageType != websocket.MessageText {
			continue
		}
		var env protocol.Envelope
		if err := json.Unmarshal(data, &env); err != nil {
			c.sendError(r.Context(), env, "invalid_json", "message must be valid JSON")
			continue
		}
		if err := env.Validate(); err != nil {
			c.sendError(r.Context(), env, "invalid_message", err.Error())
			continue
		}
		if err := s.handleGuestWSMessage(r, c, env); err != nil {
			c.sendError(r.Context(), env, "message_failed", err.Error())
		}
	}
}

func (s *Server) handleGuestWSMessage(r *http.Request, c *client, env protocol.Envelope) error {
	switch env.Type {
	case protocol.TypeClientHello:
		return s.handleGuestHello(c, env)
	case protocol.TypePing:
		pong, err := protocol.NewEnvelope(protocol.TypePong, env.SessionID, c.deviceID, env.DeviceID, nil)
		if err != nil {
			return err
		}
		return c.send(r.Context(), pong)
	case protocol.TypeSessionRequest:
		var payload protocol.SessionRequestPayload
		if err := env.DecodePayload(&payload); err != nil {
			return err
		}
		if payload.Mode == protocol.SessionModeUnattended || payload.Mode == protocol.SessionModeTrusted {
			return errors.New("guest sessions require local approval")
		}
		return s.forwardToTarget(r, c, env, true)
	case protocol.TypeSessionAccept, protocol.TypeSessionReject, protocol.TypeSignalOffer, protocol.TypeSignalAnswer, protocol.TypeSignalICE:
		return s.forwardToTarget(r, c, env, false)
	case protocol.TypeSessionEnd:
		err := s.forwardToTarget(r, c, env, false)
		s.hub.removeSession(env.SessionID)
		return err
	default:
		return errors.New("unsupported guest message type")
	}
}

func (s *Server) handleGuestHello(c *client, env protocol.Envelope) error {
	if c.deviceID != "" {
		return errors.New("client already registered")
	}
	if c.guest == nil || env.DeviceID != c.guest.deviceID {
		return errors.New("guest device_id does not match token")
	}
	c.deviceID = c.guest.deviceID
	if old := s.hub.add(c); old != nil && old != c {
		old.close(websocket.StatusPolicyViolation, "device connected elsewhere")
	}
	return nil
}
