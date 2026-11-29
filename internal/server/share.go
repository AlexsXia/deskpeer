package server

import (
	"context"
	"encoding/json"
	"errors"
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
	shareSessionTTL      = 7 * 24 * time.Hour
	shareRegisterWindow  = 5 * time.Minute
	shareRegisterAttempt = 12
)

type shareTarget struct {
	target    store.Device
	expiresAt time.Time
}

type shareRegistry struct {
	mu      sync.Mutex
	byToken map[string]*shareTarget
}

type shareRegisterRequest struct {
	Name      string `json:"name"`
	Platform  string `json:"platform"`
	PublicKey string `json:"public_key"`
}

type shareRegistration struct {
	DeviceID  string     `json:"device_id"`
	Token     string     `json:"token"`
	ExpiresAt int64      `json:"expires_at"`
	Target    deviceJSON `json:"target"`
}

type shareContextKey struct{}

func newShareRegistry() *shareRegistry {
	return &shareRegistry{byToken: make(map[string]*shareTarget)}
}

func (r *shareRegistry) create(name, platform, publicKey string) (shareRegistration, error) {
	token, err := auth.NewOpaqueToken()
	if err != nil {
		return shareRegistration{}, err
	}
	deviceToken, err := auth.NewOpaqueToken()
	if err != nil {
		return shareRegistration{}, err
	}
	now := time.Now().UTC()
	device := store.Device{
		ID:        "share-" + deviceToken,
		Name:      name,
		Platform:  platform,
		PublicKey: publicKey,
		Role:      store.DeviceRoleTarget,
		CreatedAt: now,
	}
	expiresAt := now.Add(shareSessionTTL)
	r.mu.Lock()
	r.pruneLocked(now)
	r.byToken[auth.HashToken(token)] = &shareTarget{target: device, expiresAt: expiresAt}
	r.mu.Unlock()
	return shareRegistration{
		DeviceID:  device.ID,
		Token:     token,
		ExpiresAt: expiresAt.Unix(),
		Target:    toDeviceJSON(device),
	}, nil
}

func (r *shareRegistry) lookup(token string) (*shareTarget, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now().UTC()
	r.pruneLocked(now)
	target, ok := r.byToken[auth.HashToken(token)]
	if !ok || !now.Before(target.expiresAt) {
		return nil, false
	}
	return target, true
}

func (r *shareRegistry) pruneLocked(now time.Time) {
	for key, target := range r.byToken {
		if !now.Before(target.expiresAt) {
			delete(r.byToken, key)
		}
	}
}

func (s *Server) requireShare(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := bearerToken(r.Header.Get("Authorization"))
		if token == "" {
			writeError(w, http.StatusUnauthorized, "unauthorized", "missing share token")
			return
		}
		target, ok := s.shares.lookup(token)
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "invalid or expired share token")
			return
		}
		ctx := context.WithValue(r.Context(), shareContextKey{}, target)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func shareFromContext(ctx context.Context) (*shareTarget, bool) {
	target, ok := ctx.Value(shareContextKey{}).(*shareTarget)
	return target, ok
}

func (s *Server) handleShareRegister(w http.ResponseWriter, r *http.Request) {
	if !s.shareRegisterLimiter.Allow(clientIP(r)) {
		writeRateLimited(w, shareRegisterWindow, "too many share registrations; try again later")
		return
	}
	var req shareRegisterRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "DeskPeer PC"
	}
	if len(name) > 128 {
		writeError(w, http.StatusBadRequest, "invalid_request", "device name is too long")
		return
	}
	platform := strings.TrimSpace(req.Platform)
	if platform == "" {
		platform = "unknown"
	}
	if len(platform) > 64 {
		writeError(w, http.StatusBadRequest, "invalid_request", "platform is too long")
		return
	}
	publicKey := strings.TrimSpace(req.PublicKey)
	if publicKey == "" || len(publicKey) > 4096 {
		writeError(w, http.StatusBadRequest, "invalid_request", "public_key is required")
		return
	}
	result, err := s.shares.create(name, platform, publicKey)
	if err != nil {
		s.log.Error("create share device", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "could not create share device")
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

func (s *Server) handleShareCode(w http.ResponseWriter, r *http.Request) {
	target, ok := shareFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "missing share target")
		return
	}
	result, err := s.guests.create(target.target, "")
	if err != nil {
		s.log.Error("create share code", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "could not create remote code")
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleShareICE(w http.ResponseWriter, r *http.Request) {
	target, ok := shareFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "missing share target")
		return
	}
	now := time.Now().UTC()
	username, credential := auth.TURNCredentials(s.cfg.TURNSecret, target.target.ID, s.cfg.TURNTTL, now)
	writeJSON(w, http.StatusOK, iceResponse{
		URLs:       s.cfg.TURNURLs,
		Username:   username,
		Credential: credential,
		ExpiresAt:  now.Add(s.cfg.TURNTTL).Unix(),
	})
}

func (s *Server) handleShareWebSocket(w http.ResponseWriter, r *http.Request) {
	target, ok := shareFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "missing share target")
		return
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		Subprotocols: []string{"deskpeer.v1"},
	})
	if err != nil {
		s.log.Warn("share websocket accept failed", "err", err)
		return
	}
	c := &client{hub: s.hub, conn: conn, share: target}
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
		if err := s.handleShareWSMessage(r, c, env); err != nil {
			c.sendError(r.Context(), env, "message_failed", err.Error())
		}
	}
}

func (s *Server) handleShareWSMessage(r *http.Request, c *client, env protocol.Envelope) error {
	switch env.Type {
	case protocol.TypeClientHello:
		return s.handleShareHello(c, env)
	case protocol.TypePing:
		pong, err := protocol.NewEnvelope(protocol.TypePong, env.SessionID, c.deviceID, env.DeviceID, nil)
		if err != nil {
			return err
		}
		return c.send(r.Context(), pong)
	case protocol.TypeSessionAccept, protocol.TypeSessionReject, protocol.TypeSignalAnswer, protocol.TypeSignalICE:
		return s.forwardToTarget(r, c, env, false)
	case protocol.TypeSessionEnd:
		err := s.forwardToTarget(r, c, env, false)
		s.hub.removeSession(env.SessionID)
		return err
	default:
		return errors.New("unsupported share message type")
	}
}

func (s *Server) handleShareHello(c *client, env protocol.Envelope) error {
	if c.deviceID != "" {
		return errors.New("client already registered")
	}
	if c.share == nil || env.DeviceID != c.share.target.ID {
		return errors.New("share device_id does not match token")
	}
	c.deviceID = c.share.target.ID
	if old := s.hub.add(c); old != nil && old != c {
		old.close(websocket.StatusPolicyViolation, "device connected elsewhere")
	}
	return nil
}
