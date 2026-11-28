package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"syngnat.top/deskpeer/internal/auth"
	"syngnat.top/deskpeer/internal/store"
)

type loginRequest struct {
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
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	if req.Email == "" || req.Password == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "email and password are required")
		return
	}

	user, err := s.store.GetUserByEmail(r.Context(), req.Email)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusUnauthorized, "invalid_credentials", "invalid email or password")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "login failed")
		return
	}
	ok, err := auth.VerifyPassword(user.PasswordHash, req.Password)
	if err != nil || !ok || user.DisabledAt != nil {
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

func (s *Server) handleRefresh(w http.ResponseWriter, r *http.Request) {
	var req refreshRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	user, err := s.store.LookupAuthToken(r.Context(), req.RefreshToken, store.TokenRefresh)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid_refresh_token", "refresh token is invalid or expired")
		return
	}
	if err := s.store.RevokeAuthToken(r.Context(), req.RefreshToken); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "could not rotate refresh token")
		return
	}
	body, err := s.tokenResponse(r.Context(), user)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "could not issue tokens")
		return
	}
	s.audit(r, user.ID, "", "auth.refresh", "{}")
	writeJSON(w, http.StatusOK, body)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	var req refreshRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	if err := s.store.RevokeAuthToken(r.Context(), req.RefreshToken); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "could not revoke refresh token")
		return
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
	CreatedAt  string `json:"created_at"`
	LastSeenAt string `json:"last_seen_at,omitempty"`
}

func toDeviceJSON(device store.Device) deviceJSON {
	out := deviceJSON{
		ID:        device.ID,
		Name:      device.Name,
		Platform:  device.Platform,
		PublicKey: device.PublicKey,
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
		out = append(out, toDeviceJSON(device))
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
	if strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.Platform) == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "name and platform are required")
		return
	}
	device, err := s.store.CreateDevice(r.Context(), user.ID, req.Name, req.Platform, req.PublicKey)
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
	writeJSON(w, http.StatusOK, toDeviceJSON(device))
}

type iceResponse struct {
	URLs       []string `json:"urls"`
	Username   string   `json:"username"`
	Credential string   `json:"credential"`
	ExpiresAt  int64    `json:"expires_at"`
}

func (s *Server) handleICE(w http.ResponseWriter, r *http.Request) {
	user, _ := userFromContext(r.Context())
	now := time.Now().UTC()
	username, credential := auth.TURNCredentials(s.cfg.TURNSecret, user.ID, s.cfg.TURNTTL, now)
	writeJSON(w, http.StatusOK, iceResponse{
		URLs:       s.cfg.TURNURLs,
		Username:   username,
		Credential: credential,
		ExpiresAt:  now.Add(s.cfg.TURNTTL).Unix(),
	})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return err
	}
	return nil
}
