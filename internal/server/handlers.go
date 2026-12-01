package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/coder/websocket"

	"syngnat.top/deskpeer/internal/auth"
	"syngnat.top/deskpeer/internal/store"
)

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type registerRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type createDeviceRequest struct {
	Name      string `json:"name"`
	Platform  string `json:"platform"`
	PublicKey string `json:"public_key"`
	Role      string `json:"role"`
}

const (
	maxAuthEmailLength    = 254
	maxAuthPasswordLength = 1024
	maxDeviceNameLength   = 128
	maxDevicePlatformLen  = 64
	maxDevicePublicKeyLen = 4096
	maxDevicesPerUser     = 128
)

func (s *Server) acquireArgon(ctx context.Context) bool {
	if s.argonSem == nil {
		return true
	}
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	select {
	case s.argonSem <- struct{}{}:
		return true
	case <-ctx.Done():
		return false
	case <-timer.C:
		return false
	}
}

func (s *Server) releaseArgon() {
	if s.argonSem != nil {
		<-s.argonSem
	}
}

func (s *Server) dummyPassword() string {
	s.dummyHashOnce.Do(func() {
		hash, err := auth.HashPassword("deskpeer-dummy-constant-password")
		if err == nil {
			s.dummyPasswordHash = hash
		}
	})
	return s.dummyPasswordHash
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if !s.loginLimiter.Allow(rateLimitIP(r)) {
		writeRateLimited(w, loginAttemptWindow, "too many sign-in attempts; try again later")
		return
	}
	var req loginRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	if req.Password == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "email and password are required")
		return
	}
	email, ok := normalizeAuthEmail(req.Email)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_email", "enter a valid email address")
		return
	}
	if len(req.Password) > maxAuthPasswordLength {
		writeError(w, http.StatusBadRequest, "invalid_request", "password is too long")
		return
	}

	user, err := s.store.GetUserByEmail(r.Context(), email)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			if s.acquireArgon(r.Context()) {
				if dummy := s.dummyPassword(); dummy != "" {
					_, _ = auth.VerifyPassword(dummy, req.Password)
				}
				s.releaseArgon()
			}
			writeError(w, http.StatusUnauthorized, "invalid_credentials", "invalid email or password")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "login failed")
		return
	}
	if !s.acquireArgon(r.Context()) {
		writeError(w, http.StatusServiceUnavailable, "server_busy", "authentication service is busy; try again")
		return
	}
	valid, err := auth.VerifyPassword(user.PasswordHash, req.Password)
	s.releaseArgon()
	if err != nil || !valid || user.DisabledAt != nil {
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "invalid email or password")
		return
	}

	body, err := s.tokenResponse(r.Context(), user)
	if err != nil {
		s.log.Error("issue tokens", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "could not issue tokens")
		return
	}
	s.audit(r, user.ID, "", "auth.login", "{}")
	writeJSON(w, http.StatusOK, body)
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.RegistrationOpen {
		writeError(w, http.StatusForbidden, "registration_disabled", "registration is disabled")
		return
	}
	if !s.registerLimiter.Allow(rateLimitIP(r)) {
		writeRateLimited(w, registerAttemptWindow, "too many registration attempts; try again later")
		return
	}
	var req registerRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	email, ok := normalizeAuthEmail(req.Email)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_email", "enter a valid email address")
		return
	}
	if isDisposableEmail(email) {
		writeError(w, http.StatusBadRequest, "disposable_email", "use a permanent email address instead")
		return
	}
	if len(req.Password) < 10 {
		writeError(w, http.StatusBadRequest, "weak_password", "password must be at least 10 characters")
		return
	}
	if len(req.Password) > maxAuthPasswordLength {
		writeError(w, http.StatusBadRequest, "invalid_request", "password is too long")
		return
	}
	if !s.acquireArgon(r.Context()) {
		writeError(w, http.StatusServiceUnavailable, "server_busy", "authentication service is busy; try again")
		return
	}
	hash, err := auth.HashPassword(req.Password)
	s.releaseArgon()
	if err != nil {
		writeError(w, http.StatusBadRequest, "weak_password", err.Error())
		return
	}
	user, err := s.store.CreateUser(r.Context(), email, hash, "user")
	if err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, http.StatusConflict, "email_taken", "email is already registered")
			return
		}
		s.log.Error("register user", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "could not create account")
		return
	}
	body, err := s.tokenResponse(r.Context(), user)
	if err != nil {
		s.log.Error("issue tokens after register", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "could not create account")
		return
	}
	s.audit(r, user.ID, "", "auth.register", "{}")
	writeJSON(w, http.StatusCreated, body)
}

func normalizeAuthEmail(raw string) (string, bool) {
	email := strings.TrimSpace(strings.ToLower(raw))
	if email == "" || len(email) > maxAuthEmailLength {
		return "", false
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || !strings.EqualFold(addr.Address, email) {
		return "", false
	}
	return email, true
}

func (s *Server) handleRefresh(w http.ResponseWriter, r *http.Request) {
	var req refreshRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	access, refresh, user, err := s.store.RotateRefreshToken(r.Context(), req.RefreshToken, s.cfg.AccessTTL, s.cfg.RefreshTTL)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusUnauthorized, "invalid_refresh_token", "refresh token is invalid or expired")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "could not rotate refresh token")
		return
	}
	s.audit(r, user.ID, "", "auth.refresh", "{}")
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token":  access,
		"refresh_token": refresh,
		"token_type":    "Bearer",
		"expires_in":    int64(s.cfg.AccessTTL.Seconds()),
		"user":          publicUser(user),
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	var req refreshRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	var auditUserID string
	if access := bearerToken(r.Header.Get("Authorization")); access != "" {
		if user, err := s.store.LookupAuthToken(r.Context(), access, store.TokenAccess); err == nil {
			auditUserID = user.ID
		}
		if err := s.store.RevokeAuthToken(r.Context(), access); err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "could not revoke access token")
			return
		}
	}
	if err := s.store.RevokeAuthToken(r.Context(), req.RefreshToken); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "could not revoke refresh token")
		return
	}
	if auditUserID != "" {
		s.audit(r, auditUserID, "", "auth.logout", "{}")
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	user, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "missing user")
		return
	}
	writeJSON(w, http.StatusOK, publicUser(user))
}

type deviceJSON struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Platform   string `json:"platform"`
	PublicKey  string `json:"public_key,omitempty"`
	Role       string `json:"role"`
	Online     bool   `json:"online"`
	CreatedAt  string `json:"created_at"`
	LastSeenAt string `json:"last_seen_at,omitempty"`
}

func toDeviceJSON(device store.Device) deviceJSON {
	out := deviceJSON{
		ID:        device.ID,
		Name:      device.Name,
		Platform:  device.Platform,
		PublicKey: device.PublicKey,
		Role:      device.Role,
		CreatedAt: device.CreatedAt.UTC().Format(time.RFC3339),
	}
	if device.LastSeenAt != nil {
		out.LastSeenAt = device.LastSeenAt.UTC().Format(time.RFC3339)
	}
	return out
}

func (s *Server) handleListDevices(w http.ResponseWriter, r *http.Request) {
	user, _ := userFromContext(r.Context())
	devices, err := s.store.ListDevices(r.Context(), user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "could not list devices")
		return
	}
	out := make([]deviceJSON, 0, len(devices))
	for _, device := range devices {
		item := toDeviceJSON(device)
		if _, online := s.hub.get(device.ID); online {
			item.Online = true
		}
		out = append(out, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": out})
}

func (s *Server) handleCreateDevice(w http.ResponseWriter, r *http.Request) {
	user, _ := userFromContext(r.Context())
	var req createDeviceRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	name := strings.TrimSpace(req.Name)
	platform := strings.TrimSpace(req.Platform)
	publicKey := strings.TrimSpace(req.PublicKey)
	if name == "" || platform == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "name and platform are required")
		return
	}
	if len(name) > maxDeviceNameLength || len(platform) > maxDevicePlatformLen || len(publicKey) > maxDevicePublicKeyLen {
		writeError(w, http.StatusBadRequest, "invalid_request", "device field exceeds maximum length")
		return
	}
	role := strings.ToLower(strings.TrimSpace(req.Role))
	if role != store.DeviceRoleController {
		role = store.DeviceRoleTarget
	}
	if existing, err := s.store.ListDevices(r.Context(), user.ID); err == nil && len(existing) >= maxDevicesPerUser {
		if role == store.DeviceRoleController {
			evictedID, evictErr := s.store.DeleteOldestControllerDevice(r.Context(), user.ID, func(id string) bool {
				_, online := s.hub.get(id)
				return online
			})
			if evictErr == nil {
				s.audit(r, user.ID, evictedID, "device.evicted", "{}")
			} else {
				writeError(w, http.StatusTooManyRequests, "device_limit_reached", "maximum device limit reached")
				return
			}
		} else {
			writeError(w, http.StatusTooManyRequests, "device_limit_reached", "maximum device limit reached")
			return
		}
	}
	device, err := s.store.CreateDevice(r.Context(), user.ID, name, platform, publicKey, role)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "could not create device")
		return
	}
	s.audit(r, user.ID, device.ID, "device.created", "{}")
	writeJSON(w, http.StatusCreated, toDeviceJSON(device))
}

func (s *Server) handleGetDevice(w http.ResponseWriter, r *http.Request) {
	user, _ := userFromContext(r.Context())
	device, err := s.store.GetDevice(r.Context(), r.PathValue("id"))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "device not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "could not get device")
		return
	}
	if device.UserID != user.ID {
		writeError(w, http.StatusNotFound, "not_found", "device not found")
		return
	}
	item := toDeviceJSON(device)
	if _, online := s.hub.get(device.ID); online {
		item.Online = true
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) handleDeleteDevice(w http.ResponseWriter, r *http.Request) {
	user, _ := userFromContext(r.Context())
	deviceID := strings.TrimSpace(r.PathValue("id"))
	if deviceID == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "device id is required")
		return
	}
	if err := s.store.DeleteDevice(r.Context(), user.ID, deviceID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "device not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "could not delete device")
		return
	}
	if live, online := s.hub.get(deviceID); online {
		live.close(websocket.StatusPolicyViolation, "device removed")
	}
	s.audit(r, user.ID, deviceID, "device.deleted", "{}")
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

type iceResponse struct {
	URLs       []string `json:"urls"`
	Username   string   `json:"username"`
	Credential string   `json:"credential"`
	ExpiresAt  int64    `json:"expires_at"`
}

func (s *Server) handleICE(w http.ResponseWriter, r *http.Request) {
	if !s.iceLimiter.Allow(rateLimitIP(r)) {
		writeRateLimited(w, iceAttemptWindow, "too many ICE requests; try again later")
		return
	}
	user, _ := userFromContext(r.Context())
	now := time.Now().UTC()
	username, credential := auth.TURNCredentials(s.cfg.TURNSecret, user.ID, s.cfg.TURNTTL, now)
	writeJSON(w, http.StatusOK, iceResponse{
		URLs:       s.iceURLs(),
		Username:   username,
		Credential: credential,
		ExpiresAt:  now.Add(s.cfg.TURNTTL).Unix(),
	})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	if err := http.NewResponseController(w).SetReadDeadline(time.Now().Add(15 * time.Second)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return err
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return err
	}
	return nil
}
