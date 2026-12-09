package server

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"syngnat.top/deskpeer/internal/auth"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/store"
)

const (
	grantRequestTTL          = 60 * time.Second
	grantRequestAttemptLimit = 12
	grantRequestWindow       = 5 * time.Minute
	maxPendingGrantRequests  = 2048
	maxExternalGrantsPerUser = 128
)

type pendingGrantRequest struct {
	ID                 string
	ControllerUserID   string
	ControllerEmail    string
	ControllerDeviceID string
	ControllerName     string
	ControllerOS       string
	TargetDeviceID     string
	TargetOwnerUserID  string
	TargetName         string
	TargetDeviceCode   string
	Note               string
	Status             string // "pending", "approved", "denied", "expired"
	GrantMode          string
	GrantID            string
	Reason             string
	CreatedAt          time.Time
	ExpiresAt          time.Time
}

type grantRegistry struct {
	mu        sync.Mutex
	byID      map[string]*pendingGrantRequest
	lastPrune time.Time
}

func newGrantRegistry() *grantRegistry {
	return &grantRegistry{byID: make(map[string]*pendingGrantRequest)}
}

func (g *grantRegistry) create(req *pendingGrantRequest) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now().UTC()
	if now.Sub(g.lastPrune) >= registryPruneEvery || len(g.byID) >= maxPendingGrantRequests {
		g.pruneLocked(now)
	}
	if len(g.byID) >= maxPendingGrantRequests {
		return errors.New("too many pending device grant requests")
	}
	g.byID[req.ID] = req
	return nil
}

func (g *grantRegistry) get(id string) (*pendingGrantRequest, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	req, ok := g.byID[id]
	if !ok {
		return nil, false
	}
	if req.Status == "pending" && !time.Now().UTC().Before(req.ExpiresAt) {
		req.Status = "expired"
		req.Reason = "request timed out"
	}
	copyReq := *req
	return &copyReq, true
}

func (g *grantRegistry) resolve(id, targetDeviceID string, allowed bool, grantMode, grantID, reason string) (*pendingGrantRequest, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	req, ok := g.byID[id]
	if !ok {
		return nil, errors.New("grant request not found or expired")
	}
	if req.TargetDeviceID != targetDeviceID {
		return nil, errors.New("grant request does not belong to this host")
	}
	if req.Status != "pending" {
		return nil, errors.New("grant request already resolved")
	}
	if !time.Now().UTC().Before(req.ExpiresAt) {
		req.Status = "expired"
		req.Reason = "request timed out"
		return nil, errors.New("grant request expired")
	}
	if allowed {
		req.Status = "approved"
		req.GrantMode = grantMode
		req.GrantID = grantID
	} else {
		req.Status = "denied"
		req.Reason = reason
	}
	copyReq := *req
	return &copyReq, nil
}

func (g *grantRegistry) pruneLocked(now time.Time) {
	g.lastPrune = now
	for id, req := range g.byID {
		// Keep resolved entries briefly (5 minutes) so controllers polling GET /grants/request/{id} observe the outcome.
		if now.Sub(req.ExpiresAt) > 5*time.Minute {
			delete(g.byID, id)
		}
	}
}

type addExternalDeviceRequest struct {
	Code  string `json:"code"`
	Alias string `json:"alias,omitempty"`
}

type createGrantRequestBody struct {
	TargetDeviceID string `json:"target_device_id,omitempty"`
	Code           string `json:"code,omitempty"`
	GuestToken     string `json:"guest_token,omitempty"`
	Note           string `json:"note,omitempty"`
}

type grantRequestStatusJSON struct {
	RequestID        string      `json:"request_id"`
	Status           string      `json:"status"`
	TargetDeviceID   string      `json:"target_device_id"`
	TargetName       string      `json:"target_name,omitempty"`
	TargetDeviceCode string      `json:"target_device_code,omitempty"`
	GrantMode        string      `json:"grant_mode,omitempty"`
	GrantID          string      `json:"grant_id,omitempty"`
	Reason           string      `json:"reason,omitempty"`
	ExpiresAt        int64       `json:"expires_at"`
	Device           *deviceJSON `json:"device,omitempty"`
}

type deviceGrantJSON struct {
	ID               string `json:"id"`
	ControllerUserID string `json:"controller_user_id"`
	ControllerEmail  string `json:"controller_email"`
	TargetDeviceID   string `json:"target_device_id"`
	TargetName       string `json:"target_name,omitempty"`
	GrantMode        string `json:"grant_mode"`
	CreatedAt        string `json:"created_at"`
	UpdatedAt        string `json:"updated_at"`
}

func (s *Server) lookupTargetDeviceAny(ctx context.Context, deviceID string) (store.Device, bool, error) {
	if s.store == nil {
		return store.Device{}, false, store.ErrNotFound
	}
	if dev, err := s.store.GetDevice(ctx, deviceID); err == nil {
		return dev, false, nil
	} else if !errors.Is(err, store.ErrNotFound) {
		return store.Device{}, false, err
	}
	if sh, err := s.store.GetShareDeviceByID(ctx, deviceID); err == nil {
		return sh.ToDevice(), true, nil
	} else if !errors.Is(err, store.ErrNotFound) {
		return store.Device{}, false, err
	}
	return store.Device{}, false, store.ErrNotFound
}

func (s *Server) lookupTargetByCodeAny(ctx context.Context, code string) (store.Device, bool, error) {
	code = normalizeGuestCode(code)
	if len(code) != 9 || s.store == nil {
		return store.Device{}, false, store.ErrNotFound
	}
	if dev, err := s.store.GetDeviceByCode(ctx, code); err == nil {
		return dev, false, nil
	} else if !errors.Is(err, store.ErrNotFound) {
		return store.Device{}, false, err
	}
	if sh, err := s.store.GetShareDeviceByCode(ctx, code); err == nil {
		return sh.ToDevice(), true, nil
	} else if !errors.Is(err, store.ErrNotFound) {
		return store.Device{}, false, err
	}
	return store.Device{}, false, store.ErrNotFound
}

func (s *Server) externalDeviceJSON(dev store.Device, grant store.ExternalDeviceGrant) deviceJSON {
	sanitized := sanitizeGuestTarget(dev)
	item := toDeviceJSON(sanitized)
	if strings.TrimSpace(grant.Alias) != "" {
		item.Name = strings.TrimSpace(grant.Alias)
	}
	item.DeviceCode = dev.DeviceCode
	item.GroupName = grant.GroupName
	item.Favorite = grant.Favorite
	item.AccessScope = protocol.AccessScopeExternal
	item.GrantMode = grant.GrantMode
	item.GrantID = grant.ID
	if grant.GrantMode == protocol.GrantModeTrusted {
		item.AuthPolicy = "trusted"
	} else {
		item.AuthPolicy = "attended"
	}
	if _, online := s.hub.get(dev.ID); online {
		item.Online = true
	}
	return item
}

func (s *Server) handleAddExternalDevice(w http.ResponseWriter, r *http.Request) {
	if !s.grantRequestLimiter.Allow(s.rateLimitIP(r)) {
		writeRateLimited(w, grantRequestWindow, "too many external device requests; try again later")
		return
	}
	user, _ := userFromContext(r.Context())
	var req addExternalDeviceRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	code := normalizeGuestCode(req.Code)
	if len(code) != 9 {
		writeError(w, http.StatusBadRequest, "invalid_request", "enter a valid 9-digit permanent device code")
		return
	}
	alias := strings.TrimSpace(req.Alias)
	if len(alias) > maxDeviceNameLength {
		writeError(w, http.StatusBadRequest, "invalid_request", "device alias exceeds maximum length")
		return
	}
	target, _, err := s.lookupTargetByCodeAny(r.Context(), code)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "no permanent device found for this 9-digit code")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "could not look up device code")
		return
	}
	if target.UserID != "" && target.UserID == user.ID {
		writeError(w, http.StatusConflict, "already_owned", "this device already belongs to your account")
		return
	}
	if existing, err := s.store.ListExternalGrantsForController(r.Context(), user.ID); err == nil && len(existing) >= maxExternalGrantsPerUser {
		found := false
		for _, g := range existing {
			if g.TargetDeviceID == target.ID {
				found = true
				break
			}
		}
		if !found {
			writeError(w, http.StatusTooManyRequests, "device_limit_reached", "maximum external device limit reached")
			return
		}
	}
	grant, err := s.store.UpsertExternalGrant(r.Context(), store.ExternalDeviceGrant{
		ControllerUserID:  user.ID,
		ControllerEmail:   user.Email,
		TargetDeviceID:    target.ID,
		TargetOwnerUserID: target.UserID,
		TargetDeviceCode:  target.DeviceCode,
		Alias:             alias,
		GrantMode:         protocol.GrantModeApproval,
	}, true)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "could not add external device")
		return
	}
	s.audit(r, user.ID, target.ID, "external_device.added", `{"mode":"`+grant.GrantMode+`"}`)
	writeJSON(w, http.StatusCreated, s.externalDeviceJSON(target, grant))
}

func (s *Server) handleCreateGrantRequest(w http.ResponseWriter, r *http.Request) {
	if !s.grantRequestLimiter.Allow(s.rateLimitIP(r)) {
		writeRateLimited(w, grantRequestWindow, "too many device grant requests; try again later")
		return
	}
	user, _ := userFromContext(r.Context())
	var req createGrantRequestBody
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	note := strings.TrimSpace(req.Note)
	if len(note) > 200 {
		note = note[:200]
	}

	var target store.Device
	authorized := false

	// Proof 1: Active/recent guest token issued by JoinGuest for this target.
	if tok := strings.TrimSpace(req.GuestToken); tok != "" {
		if member, ok := s.guests.lookupToken(tok); ok {
			if dev, _, err := s.lookupTargetDeviceAny(r.Context(), member.pair.target.ID); err == nil {
				target = dev
				authorized = true
			}
		}
	}

	// Proof 2: Valid 9-digit permanent code (or active temporary guest code).
	if !authorized && strings.TrimSpace(req.Code) != "" {
		code := normalizeGuestCode(req.Code)
		if dev, _, err := s.lookupTargetByCodeAny(r.Context(), code); err == nil {
			target = dev
			authorized = true
		} else if pairTarget, ok := s.guests.lookupActiveCodeTarget(code); ok {
			if dev, _, err := s.lookupTargetDeviceAny(r.Context(), pairTarget.ID); err == nil {
				target = dev
				authorized = true
			}
		}
	}

	// Proof 3: Already has an external grant (e.g. upgrading approval -> trusted).
	if !authorized && strings.TrimSpace(req.TargetDeviceID) != "" {
		tid := strings.TrimSpace(req.TargetDeviceID)
		if _, err := s.store.GetExternalGrant(r.Context(), user.ID, tid); err == nil {
			if dev, _, err := s.lookupTargetDeviceAny(r.Context(), tid); err == nil {
				target = dev
				authorized = true
			}
		}
	}

	if !authorized || target.ID == "" {
		writeError(w, http.StatusForbidden, "grant_unauthorized", "an active guest session or valid 9-digit device code is required to request permanent access")
		return
	}
	if target.UserID != "" && target.UserID == user.ID {
		writeError(w, http.StatusConflict, "already_owned", "this device already belongs to your account")
		return
	}

	targetClient, online := s.hub.get(target.ID)
	if !online {
		writeError(w, http.StatusConflict, "target_offline", "target device must be online to approve a permanent access request")
		return
	}

	reqToken, err := auth.NewOpaqueToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "could not create grant request")
		return
	}
	now := time.Now().UTC()
	expires := now.Add(grantRequestTTL)
	ctrlName := ""
	ctrlOS := ""
	ctrlDevID := ""
	for _, peer := range s.hub.userClients(user.ID) {
		if peer.deviceRole == store.DeviceRoleController || ctrlDevID == "" {
			ctrlDevID = peer.deviceID
			ctrlName = peer.deviceName
		}
	}
	pending := &pendingGrantRequest{
		ID:                 "greq-" + reqToken[:16],
		ControllerUserID:   user.ID,
		ControllerEmail:    user.Email,
		ControllerDeviceID: ctrlDevID,
		ControllerName:     ctrlName,
		ControllerOS:       ctrlOS,
		TargetDeviceID:     target.ID,
		TargetOwnerUserID:  target.UserID,
		TargetName:         target.Name,
		TargetDeviceCode:   target.DeviceCode,
		Note:               note,
		Status:             "pending",
		CreatedAt:          now,
		ExpiresAt:          expires,
	}
	if err := s.grants.create(pending); err != nil {
		writeError(w, http.StatusTooManyRequests, "too_many_requests", err.Error())
		return
	}

	env, err := protocol.NewEnvelope(protocol.TypeGrantRequest, "", ctrlDevID, target.ID, protocol.GrantRequestPayload{
		RequestID:          pending.ID,
		ControllerUserID:   user.ID,
		ControllerEmail:    user.Email,
		ControllerDeviceID: ctrlDevID,
		ControllerName:     ctrlName,
		ControllerOS:       ctrlOS,
		Note:               note,
		ExpiresAt:          expires.Unix(),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "could not encode grant request")
		return
	}
	if err := targetClient.send(r.Context(), env); err != nil {
		writeError(w, http.StatusBadGateway, "target_unreachable", "could not deliver request to target device")
		return
	}
	s.audit(r, user.ID, target.ID, "external_grant.requested", `{"request_id":"`+pending.ID+`"}`)
	writeJSON(w, http.StatusAccepted, grantRequestStatusJSON{
		RequestID:        pending.ID,
		Status:           pending.Status,
		TargetDeviceID:   pending.TargetDeviceID,
		TargetName:       pending.TargetName,
		TargetDeviceCode: pending.TargetDeviceCode,
		ExpiresAt:        pending.ExpiresAt.Unix(),
	})
}

func (s *Server) handleGetGrantRequest(w http.ResponseWriter, r *http.Request) {
	user, _ := userFromContext(r.Context())
	reqID := strings.TrimSpace(r.PathValue("id"))
	pending, ok := s.grants.get(reqID)
	if !ok || pending.ControllerUserID != user.ID {
		writeError(w, http.StatusNotFound, "not_found", "grant request not found")
		return
	}
	resp := grantRequestStatusJSON{
		RequestID:        pending.ID,
		Status:           pending.Status,
		TargetDeviceID:   pending.TargetDeviceID,
		TargetName:       pending.TargetName,
		TargetDeviceCode: pending.TargetDeviceCode,
		GrantMode:        pending.GrantMode,
		GrantID:          pending.GrantID,
		Reason:           pending.Reason,
		ExpiresAt:        pending.ExpiresAt.Unix(),
	}
	if pending.Status == "approved" {
		if target, _, err := s.lookupTargetDeviceAny(r.Context(), pending.TargetDeviceID); err == nil {
			if grant, err := s.store.GetExternalGrant(r.Context(), user.ID, pending.TargetDeviceID); err == nil {
				item := s.externalDeviceJSON(target, grant)
				resp.Device = &item
			}
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleWSGrantDecision(ctx context.Context, c *client, env protocol.Envelope) error {
	if c.deviceID == "" {
		return errors.New("send client.hello first")
	}
	var payload protocol.GrantDecisionPayload
	if err := env.DecodePayload(&payload); err != nil {
		return err
	}
	reqID := strings.TrimSpace(payload.RequestID)
	if reqID == "" {
		return errors.New("request_id is required")
	}
	pending, ok := s.grants.get(reqID)
	if !ok {
		return errors.New("grant request not found or expired")
	}
	if pending.TargetDeviceID != c.deviceID {
		return errors.New("grant request does not belong to this device")
	}
	grantMode := protocol.GrantModeApproval
	if strings.EqualFold(strings.TrimSpace(payload.GrantMode), protocol.GrantModeTrusted) {
		grantMode = protocol.GrantModeTrusted
	}

	grantID := ""
	if payload.Allowed {
		saved, err := s.store.UpsertExternalGrant(ctx, store.ExternalDeviceGrant{
			ControllerUserID:  pending.ControllerUserID,
			ControllerEmail:   pending.ControllerEmail,
			TargetDeviceID:    pending.TargetDeviceID,
			TargetOwnerUserID: pending.TargetOwnerUserID,
			TargetDeviceCode:  pending.TargetDeviceCode,
			GrantMode:         grantMode,
		}, false)
		if err != nil {
			return err
		}
		grantID = saved.ID
	}

	resolved, err := s.grants.resolve(reqID, c.deviceID, payload.Allowed, grantMode, grantID, strings.TrimSpace(payload.Reason))
	if err != nil {
		return err
	}
	resultEnv, err := protocol.NewEnvelope(protocol.TypeGrantResult, "", c.deviceID, resolved.ControllerDeviceID, protocol.GrantResultPayload{
		RequestID:        resolved.ID,
		TargetDeviceID:   resolved.TargetDeviceID,
		TargetName:       resolved.TargetName,
		TargetDeviceCode: resolved.TargetDeviceCode,
		Allowed:          payload.Allowed,
		GrantMode:        resolved.GrantMode,
		GrantID:          resolved.GrantID,
		Reason:           resolved.Reason,
	})
	if err == nil {
		peers := s.hub.userClients(resolved.ControllerUserID)
		if len(peers) > 0 {
			s.fanoutUserEnvelope(peers, resultEnv)
		}
	}
	return nil
}

func (s *Server) handleListIncomingGrants(w http.ResponseWriter, r *http.Request) {
	user, _ := userFromContext(r.Context())
	deviceID := strings.TrimSpace(r.URL.Query().Get("device_id"))
	var grants []store.ExternalDeviceGrant
	var err error
	if deviceID != "" {
		dev, getErr := s.store.GetDevice(r.Context(), deviceID)
		if getErr != nil || dev.UserID != user.ID {
			writeError(w, http.StatusNotFound, "not_found", "device not found")
			return
		}
		grants, err = s.store.ListExternalGrantsForTarget(r.Context(), deviceID)
	} else {
		grants, err = s.store.ListExternalGrantsForOwner(r.Context(), user.ID)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "could not list external grants")
		return
	}
	out := make([]deviceGrantJSON, 0, len(grants))
	for _, g := range grants {
		targetName := ""
		if dev, _, err := s.lookupTargetDeviceAny(r.Context(), g.TargetDeviceID); err == nil {
			targetName = dev.Name
		}
		out = append(out, deviceGrantJSON{
			ID:               g.ID,
			ControllerUserID: g.ControllerUserID,
			ControllerEmail:  g.ControllerEmail,
			TargetDeviceID:   g.TargetDeviceID,
			TargetName:       targetName,
			GrantMode:        g.GrantMode,
			CreatedAt:        g.CreatedAt.UTC().Format(time.RFC3339),
			UpdatedAt:        g.UpdatedAt.UTC().Format(time.RFC3339),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"grants": out})
}

func (s *Server) handleListShareIncomingGrants(w http.ResponseWriter, r *http.Request) {
	target, ok := shareFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "missing share target")
		return
	}
	grants, err := s.store.ListExternalGrantsForTarget(r.Context(), target.target.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "could not list external grants")
		return
	}
	out := make([]deviceGrantJSON, 0, len(grants))
	for _, g := range grants {
		out = append(out, deviceGrantJSON{
			ID:               g.ID,
			ControllerUserID: g.ControllerUserID,
			ControllerEmail:  g.ControllerEmail,
			TargetDeviceID:   g.TargetDeviceID,
			TargetName:       target.target.Name,
			GrantMode:        g.GrantMode,
			CreatedAt:        g.CreatedAt.UTC().Format(time.RFC3339),
			UpdatedAt:        g.UpdatedAt.UTC().Format(time.RFC3339),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"grants": out})
}

func (s *Server) handleRevokeGrant(w http.ResponseWriter, r *http.Request) {
	user, _ := userFromContext(r.Context())
	grantID := strings.TrimSpace(r.PathValue("id"))
	grant, err := s.store.GetExternalGrantByID(r.Context(), grantID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "grant not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "could not load grant")
		return
	}
	if grant.ControllerUserID != user.ID && grant.TargetOwnerUserID != user.ID {
		writeError(w, http.StatusForbidden, "forbidden", "not allowed to revoke this grant")
		return
	}
	if err := s.store.DeleteExternalGrant(r.Context(), grant.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "could not revoke grant")
		return
	}
	s.audit(r, user.ID, grant.TargetDeviceID, "external_grant.revoked", `{"grant_id":"`+grant.ID+`"}`)
	writeJSON(w, http.StatusOK, map[string]any{"revoked": true})
}

func (s *Server) handleRevokeShareGrant(w http.ResponseWriter, r *http.Request) {
	target, ok := shareFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "missing share target")
		return
	}
	grantID := strings.TrimSpace(r.PathValue("id"))
	grant, err := s.store.GetExternalGrantByID(r.Context(), grantID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "grant not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "could not load grant")
		return
	}
	if grant.TargetDeviceID != target.target.ID {
		writeError(w, http.StatusForbidden, "forbidden", "not allowed to revoke this grant")
		return
	}
	if err := s.store.DeleteExternalGrant(r.Context(), grant.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "could not revoke grant")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"revoked": true})
}

func (s *Server) broadcastPresenceToExternalGrants(ctx context.Context, deviceID string, online bool) {
	if s.store == nil || deviceID == "" {
		return
	}
	grants, err := s.store.ListExternalGrantsForTarget(ctx, deviceID)
	if err != nil || len(grants) == 0 {
		return
	}
	env, err := protocol.NewEnvelope(protocol.TypePresenceUpdate, "", deviceID, "", protocol.PresencePayload{
		DeviceID: deviceID,
		Online:   online,
	})
	if err != nil {
		return
	}
	seen := make(map[string]struct{}, len(grants))
	for _, g := range grants {
		if g.ControllerUserID == "" {
			continue
		}
		if _, dup := seen[g.ControllerUserID]; dup {
			continue
		}
		seen[g.ControllerUserID] = struct{}{}
		if peers := s.hub.userClients(g.ControllerUserID); len(peers) > 0 {
			s.fanoutUserEnvelope(peers, env)
		}
	}
}
