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
	guestCodeTTL      = 10 * time.Minute
	guestSessionTTL   = 12 * time.Hour
	guestJoinWindow   = 5 * time.Minute
	guestJoinAttempt  = 20
	maxCodesPerTarget = 2
	maxGuestCodes     = 4096
	maxGuestTokens    = 4096
)

var errGuestCode = errors.New("guest code is invalid or expired")

type guestPair struct {
	targetUserID    string
	target          store.Device
	allowUnattended bool
	expiresAt       time.Time
}

type guestMember struct {
	pair      *guestPair
	deviceID  string
	expiresAt time.Time
	mu        sync.Mutex
	remoteIP  string
}

func (m *guestMember) ensureRemoteIP(ip string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.remoteIP == "" && ip != "" {
		m.remoteIP = ip
	}
	return m.remoteIP
}

func (m *guestMember) clientRemoteIP() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.remoteIP
}

type guestRegistry struct {
	mu        sync.Mutex
	byCode    map[string]*guestPair
	byToken   map[string]*guestMember
	codeKey   [32]byte
	lastPrune time.Time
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
	DeviceID        string     `json:"device_id"`
	Token           string     `json:"token"`
	ExpiresAt       int64      `json:"expires_at"`
	AllowUnattended bool       `json:"allow_unattended,omitempty"`
	Target          deviceJSON `json:"target"`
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

func (g *guestRegistry) create(device store.Device, targetUserID string, codeTaken func(string) bool) (guestCodeResult, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now().UTC()
	if now.Sub(g.lastPrune) >= registryPruneEvery || len(g.byCode) >= maxGuestCodes {
		g.pruneLocked(now)
	}
	g.evictTargetCodesLocked(device.ID)
	if len(g.byCode) >= maxGuestCodes {
		return guestCodeResult{}, errors.New("too many active guest codes")
	}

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
		if codeTaken != nil && codeTaken(code) {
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

func (g *guestRegistry) evictTargetCodesLocked(targetID string) {
	if targetID == "" {
		return
	}
	for {
		count := 0
		oldestKey := ""
		var oldestExpiry time.Time
		for key, pair := range g.byCode {
			if pair.target.ID != targetID {
				continue
			}
			count++
			if oldestKey == "" || pair.expiresAt.Before(oldestExpiry) {
				oldestKey = key
				oldestExpiry = pair.expiresAt
			}
		}
		if count < maxCodesPerTarget || oldestKey == "" {
			return
		}
		delete(g.byCode, oldestKey)
	}
}

func (g *guestRegistry) lookupActiveCodeTarget(rawCode string) (store.Device, bool) {
	code := normalizeGuestCode(rawCode)
	if len(code) != 9 {
		return store.Device{}, false
	}
	hash := g.codeHash(code)
	g.mu.Lock()
	defer g.mu.Unlock()
	pair, ok := g.byCode[hash]
	if !ok || !time.Now().UTC().Before(pair.expiresAt) {
		return store.Device{}, false
	}
	return pair.target, true
}

func (g *guestRegistry) join(rawCode, remoteIP string) (guestJoinResult, error) {
	code := normalizeGuestCode(rawCode)
	if len(code) != 9 {
		return guestJoinResult{}, errGuestCode
	}
	hash := g.codeHash(code)
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now().UTC()
	if now.Sub(g.lastPrune) >= registryPruneEvery || len(g.byToken) >= maxGuestTokens {
		g.pruneLocked(now)
	}

	pair, ok := g.byCode[hash]
	if !ok {
		return guestJoinResult{}, errGuestCode
	}
	if !now.Before(pair.expiresAt) {
		delete(g.byCode, hash)
		return guestJoinResult{}, errGuestCode
	}
	return g.createGuestMemberLocked(pair, remoteIP, now)
}

func (g *guestRegistry) joinFixedTarget(device store.Device, remoteIP string) (guestJoinResult, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now().UTC()
	if now.Sub(g.lastPrune) >= registryPruneEvery || len(g.byToken) >= maxGuestTokens {
		g.pruneLocked(now)
	}
	pair := &guestPair{
		targetUserID:    device.UserID,
		target:          sanitizeGuestTarget(device),
		allowUnattended: true,
		expiresAt:       now.Add(guestSessionTTL),
	}
	return g.createGuestMemberLocked(pair, remoteIP, now)
}

func (g *guestRegistry) createGuestMemberLocked(pair *guestPair, remoteIP string, now time.Time) (guestJoinResult, error) {
	if len(g.byToken) >= maxGuestTokens {
		return guestJoinResult{}, errors.New("too many active guest sessions")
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
		remoteIP:  remoteIP,
		expiresAt: now.Add(guestSessionTTL),
	}
	g.byToken[auth.HashToken(token)] = member
	return guestJoinResult{
		DeviceID:        member.deviceID,
		Token:           token,
		ExpiresAt:       member.expiresAt.Unix(),
		AllowUnattended: pair.allowUnattended,
		Target:          toDeviceJSON(sanitizeGuestTarget(pair.target)),
	}, nil
}

func (g *guestRegistry) lookupToken(token string) (*guestMember, bool) {
	key := auth.HashToken(token)
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now().UTC()
	if now.Sub(g.lastPrune) >= registryPruneEvery {
		g.pruneLocked(now)
	}
	member, ok := g.byToken[key]
	if !ok {
		return nil, false
	}
	if !now.Before(member.expiresAt) {
		delete(g.byToken, key)
		return nil, false
	}
	return member, true
}

func (g *guestRegistry) pruneLocked(now time.Time) {
	g.lastPrune = now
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

func (s *Server) deviceCodeTakenFunc(ctx context.Context) func(string) bool {
	if s.store == nil {
		return nil
	}
	return func(code string) bool {
		exists, err := s.store.DeviceCodeExists(ctx, code)
		return err == nil && exists
	}
}

func (s *Server) handleGuestCode(w http.ResponseWriter, r *http.Request) {
	if !s.codeLimiter.Allow(s.rateLimitIP(r)) {
		writeRateLimited(w, codeAttemptWindow, "too many remote code requests; try again later")
		return
	}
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
	result, err := s.guests.create(device, user.ID, s.deviceCodeTakenFunc(r.Context()))
	if err != nil {
		s.log.Error("create guest code", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "could not create remote code")
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleGuestJoin(w http.ResponseWriter, r *http.Request) {
	ip := s.rateLimitIP(r)
	if !s.guestJoinLimiter.Allow(ip) {
		writeRateLimited(w, guestJoinWindow, "too many remote code attempts; try again later")
		return
	}
	var req guestJoinRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	code := normalizeGuestCode(req.Code)
	if len(code) != 9 {
		writeError(w, http.StatusBadRequest, "invalid_guest_code", "remote code is invalid or expired")
		return
	}
	result, err := s.guests.join(code, ip)
	if err == nil {
		_, online := s.hub.get(result.Target.ID)
		result.Target.Online = online
		writeJSON(w, http.StatusOK, result)
		return
	}
	if errors.Is(err, errGuestCode) && s.store != nil {
		dev, _, dbErr := s.lookupTargetByCodeAny(r.Context(), code)
		if dbErr == nil {
			fixedResult, joinErr := s.guests.joinFixedTarget(dev, ip)
			if joinErr != nil {
				writeError(w, http.StatusServiceUnavailable, "guest_unavailable", joinErr.Error())
				return
			}
			_, online := s.hub.get(dev.ID)
			fixedResult.Target.Online = online
			writeJSON(w, http.StatusOK, fixedResult)
			return
		}
	}
	writeError(w, http.StatusBadRequest, "invalid_guest_code", "remote code is invalid or expired")
}

func (s *Server) handleGuestICE(w http.ResponseWriter, r *http.Request) {
	if !s.iceLimiter.Allow(s.rateLimitIP(r)) {
		writeRateLimited(w, iceAttemptWindow, "too many ICE requests; try again later")
		return
	}
	member, _ := guestFromContext(r.Context())
	now := time.Now().UTC()
	ttl := clampTTL(s.cfg.TURNTTL, member.expiresAt, now)
	if ttl <= 0 {
		writeError(w, http.StatusUnauthorized, "unauthorized", "guest token expired")
		return
	}
	if member.pair.targetUserID == "" {
		if _, online := s.hub.get(member.pair.target.ID); !online {
			writeJSON(w, http.StatusOK, iceResponse{
				URLs:      s.stunOnlyURLs(),
				ExpiresAt: now.Add(ttl).Unix(),
			})
			return
		}
	}
	writeJSON(w, http.StatusOK, s.buildICEResponseForUser(r.Context(), member.pair.targetUserID, member.deviceID, ttl, now))
}

func (s *Server) handleGuestWebSocket(w http.ResponseWriter, r *http.Request) {
	member, ok := guestFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "missing guest")
		return
	}
	member.ensureRemoteIP(s.rateLimitIP(r))
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		Subprotocols: []string{"deskpeer.v1"},
	})
	if err != nil {
		s.log.Warn("guest websocket accept failed", "err", err)
		return
	}

	s.wsWG.Add(1)
	defer s.wsWG.Done()

	conn.SetReadLimit(wsReadLimit)
	baseCtx, cancel := context.WithDeadline(s.lifecycleCtx, member.expiresAt)
	defer cancel()
	wsCtx, stopKeepalive := startWSKeepalive(baseCtx, conn)
	defer stopKeepalive()
	helloDeadline := time.Now().Add(wsHelloTimeout)
	c := &client{hub: s.hub, conn: conn, guest: member}
	defer func() {
		s.hub.remove(c)
		_ = conn.Close(websocket.StatusNormalClosure, "bye")
	}()

	for {
		messageType, data, err := readWSFrame(wsCtx, conn, c, helloDeadline)
		if err != nil {
			return
		}
		if messageType != websocket.MessageText {
			continue
		}
		var env protocol.Envelope
		if err := json.Unmarshal(data, &env); err != nil {
			s.reportWSError(wsCtx, c, env, "invalid_json", "message must be valid JSON", err)
			continue
		}
		if err := env.Validate(); err != nil {
			s.reportWSError(wsCtx, c, env, "invalid_message", err.Error(), err)
			continue
		}
		if err := s.handleGuestWSMessage(wsCtx, c, env); err != nil {
			s.reportWSError(wsCtx, c, env, "message_failed", err.Error(), err)
		}
	}
}

func (s *Server) handleGuestWSMessage(ctx context.Context, c *client, env protocol.Envelope) error {
	if c.guest == nil || !time.Now().UTC().Before(c.guest.expiresAt) {
		return errors.New("guest token expired")
	}
	switch env.Type {
	case protocol.TypeClientHello:
		return s.handleGuestHello(c, env)
	case protocol.TypePing:
		pong, err := protocol.NewEnvelope(protocol.TypePong, env.SessionID, c.deviceID, env.DeviceID, nil)
		if err != nil {
			return err
		}
		return c.send(ctx, pong)
	case protocol.TypeSessionRequest:
		var payload protocol.SessionRequestPayload
		if err := env.DecodePayload(&payload); err != nil {
			return err
		}
		if payload.Mode == protocol.SessionModeTrusted {
			return errors.New("guest sessions require local approval")
		}
		if payload.Mode == protocol.SessionModeUnattended {
			if !c.guest.pair.allowUnattended {
				return errors.New("guest sessions require local approval")
			}
			if strings.TrimSpace(payload.Unattended) == "" {
				return errors.New("unattended PIN payload is required")
			}
			if !s.unattendedIPLimiter.Allow(c.guest.clientRemoteIP()) || !s.unattendedTargetLimiter.Allow(c.guest.pair.target.ID) {
				return errors.New("too many unattended attempts; try again later")
			}
		}
		return s.forwardToTarget(ctx, c, env, true)
	case protocol.TypeSessionAccept, protocol.TypeSignalOffer, protocol.TypeSignalAnswer, protocol.TypeSignalICE:
		return s.forwardToTarget(ctx, c, env, false)
	case protocol.TypeSessionReject, protocol.TypeSessionEnd:
		err := s.forwardToTarget(ctx, c, env, false)
		s.hub.removeSession(env.SessionID, c.deviceID)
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
