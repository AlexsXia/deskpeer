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

	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/store"
)

const (
	wsHelloTimeout = 10 * time.Second
	wsReadLimit    = 256 << 10
	wsPingInterval = 25 * time.Second
	wsPingTimeout  = 10 * time.Second
)

func startWSKeepalive(parent context.Context, conn *websocket.Conn) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(parent)
	go func() {
		ticker := time.NewTicker(wsPingInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				pingCtx, pingCancel := context.WithTimeout(ctx, wsPingTimeout)
				err := conn.Ping(pingCtx)
				pingCancel()
				if err != nil {
					cancel()
					_ = conn.Close(websocket.StatusGoingAway, "keepalive timeout")
					return
				}
			}
		}
	}()
	return ctx, cancel
}

func readWSFrame(wsCtx context.Context, conn *websocket.Conn, c *client, helloDeadline time.Time) (websocket.MessageType, []byte, error) {
	if c.deviceID == "" && !helloDeadline.IsZero() {
		readCtx, cancel := context.WithDeadline(wsCtx, helloDeadline)
		defer cancel()
		return conn.Read(readCtx)
	}
	return conn.Read(wsCtx)
}

func (s *Server) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	user, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "missing user")
		return
	}

	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		Subprotocols: []string{"deskpeer.v1"},
	})
	if err != nil {
		s.log.Warn("websocket accept failed", "err", err)
		return
	}

	s.wsWG.Add(1)
	defer s.wsWG.Done()

	conn.SetReadLimit(wsReadLimit)
	wsCtx, stopKeepalive := startWSKeepalive(s.lifecycleCtx, conn)
	defer stopKeepalive()
	helloDeadline := time.Now().Add(wsHelloTimeout)
	c := &client{hub: s.hub, conn: conn, user: user}
	defer func() {
		if c.deviceID != "" && s.hub.remove(c) {
			s.broadcastPresence(wsCtx, c.user.ID, c.deviceID, false, nil, "")
		}
		_ = conn.Close(websocket.StatusNormalClosure, "bye")
	}()

	for {
		messageType, data, err := readWSFrame(wsCtx, conn, c, helloDeadline)
		if err != nil {
			if websocket.CloseStatus(err) != -1 {
				return
			}
			s.log.Debug("websocket read ended", "err", err)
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
		if err := s.handleWSMessage(wsCtx, c, env); err != nil {
			s.reportWSError(wsCtx, c, env, "message_failed", err.Error(), err)
		}
	}
}

func (s *Server) reportWSError(ctx context.Context, c *client, env protocol.Envelope, code, message string, err error) {
	s.log.Warn("ws message failed", "type", env.Type, "session_id", env.SessionID, "device_id", c.deviceID, "target_device_id", env.TargetDeviceID, "err", err)
	c.sendError(ctx, env, code, message)
}

func (s *Server) handleWSMessage(ctx context.Context, c *client, env protocol.Envelope) error {
	switch env.Type {
	case protocol.TypeClientHello:
		return s.handleHello(ctx, c, env)
	case protocol.TypePing:
		pong, err := protocol.NewEnvelope(protocol.TypePong, env.SessionID, c.deviceID, env.DeviceID, nil)
		if err != nil {
			return err
		}
		return c.send(ctx, pong)
	case protocol.TypeSessionRequest:
		return s.forwardToTarget(ctx, c, env, true)
	case protocol.TypeSessionAccept, protocol.TypeSignalOffer, protocol.TypeSignalAnswer, protocol.TypeSignalICE:
		return s.forwardToTarget(ctx, c, env, false)
	case protocol.TypeSessionReject, protocol.TypeSessionEnd:
		err := s.forwardToTarget(ctx, c, env, false)
		s.hub.removeSession(env.SessionID, c.deviceID)
		return err
	case protocol.TypePresenceUpdate:
		return s.forwardPresence(ctx, c, env)
	case protocol.TypeWoLResult:
		return s.handleWoLResult(ctx, c, env)
	case protocol.TypeAuthResume:
		return nil
	default:
		return errors.New("unsupported message type")
	}
}

func (s *Server) handleHello(ctx context.Context, c *client, env protocol.Envelope) error {
	if c.deviceID != "" {
		return errors.New("client already registered")
	}
	if env.DeviceID == "" {
		return errors.New("device_id is required for client.hello")
	}
	device, err := s.store.GetDevice(ctx, env.DeviceID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return errors.New("device is not registered")
		}
		return err
	}
	if device.UserID != c.user.ID {
		return errors.New("device does not belong to this user")
	}

	var payload protocol.ClientHelloPayload
	if len(env.Payload) > 0 {
		if err := env.DecodePayload(&payload); err != nil {
			return err
		}
	}
	c.deviceID = device.ID
	c.deviceName = device.Name
	c.deviceRole = device.Role
	c.setRuntimeMeta(payload.Capabilities, payload.HostMode)
	caps, hostMode := c.runtimeMeta()
	if old := s.hub.add(c); old != nil && old != c {
		s.log.Warn("device connection replaced", "device_id", device.ID, "platform", payload.Platform, "user_id", c.user.ID)
		old.close(websocket.StatusPolicyViolation, "device connected elsewhere")
	}
	if err := s.store.TouchDevice(ctx, device.ID); err != nil {
		s.log.Warn("touch device", "device_id", device.ID, "err", err)
	}
	s.broadcastPresence(ctx, c.user.ID, device.ID, true, caps, hostMode)
	s.log.Info("device online", "device_id", device.ID, "platform", payload.Platform, "host_mode", hostMode, "user_id", c.user.ID)
	return nil
}

func (s *Server) forwardToTarget(ctx context.Context, c *client, env protocol.Envelope, registerSession bool) error {
	if c.deviceID == "" {
		return errors.New("send client.hello first")
	}
	if env.SessionID == "" {
		return errors.New("session_id is required")
	}

	targetID := env.TargetDeviceID
	if targetID == "" {
		peer, ok := s.hub.peer(env.SessionID, c.deviceID)
		if !ok {
			return errors.New("session peer is not known")
		}
		targetID = peer
	}
	if targetID == c.deviceID {
		return errors.New("cannot target self")
	}
	target, ok := s.hub.get(targetID)
	if !ok {
		return errors.New("target device is offline")
	}
	if err := s.prepareAndValidateSessionRequest(ctx, c, target, &env); err != nil {
		return err
	}
	switch {
	case c.guest != nil:
		if targetID != c.guest.pair.target.ID {
			return errors.New("target device is not available to this guest")
		}
	case target.guest != nil:
		if target.guest.pair.target.ID != c.deviceID {
			return errors.New("guest device is not paired with this target")
		}
	case c.share != nil || target.share != nil:
		return errors.New("share devices may only communicate with paired guests")
	default:
		if c.user.ID == "" || target.user.ID != c.user.ID {
			return errors.New("target device is not available to this user")
		}
	}
	if registerSession {
		if err := s.hub.addSession(env.SessionID, c.deviceID, targetID); err != nil {
			return err
		}
	} else {
		peer, ok := s.hub.peer(env.SessionID, c.deviceID)
		if !ok || peer != targetID {
			if env.Type == protocol.TypeSessionEnd || env.Type == protocol.TypeSessionReject {
				return nil
			}
			return errors.New("session is no longer active; remote signaling connection was reset")
		}
	}

	env.DeviceID = c.deviceID
	env.TargetDeviceID = targetID
	if err := target.send(ctx, env); err != nil {
		return err
	}
	return nil
}

func (s *Server) prepareAndValidateSessionRequest(ctx context.Context, controller, target *client, env *protocol.Envelope) error {
	if env.Type != protocol.TypeSessionRequest || len(env.Payload) == 0 {
		return nil
	}
	var payload protocol.SessionRequestPayload
	if err := env.DecodePayload(&payload); err != nil {
		return err
	}
	if payload.Mode == protocol.SessionModeTrusted {
		if controller.guest != nil || controller.share != nil || target.guest != nil || target.share != nil {
			return errors.New("trusted sessions require signed-in devices")
		}
		if controller.user.ID == "" || target.user.ID != controller.user.ID {
			return errors.New("trusted sessions require the same account")
		}
	}

	// Enforce target device's persisted auth_policy when targeting an account device.
	if s.store != nil && target.share == nil && target.guest == nil && target.deviceID != "" {
		if targetDev, err := s.store.GetDevice(ctx, target.deviceID); err == nil {
			switch targetDev.AuthPolicy {
			case "pin":
				if payload.Mode == protocol.SessionModeTrusted {
					return errors.New("target device requires PIN or local approval")
				}
			case "attended":
				if payload.Mode == protocol.SessionModeTrusted || payload.Mode == protocol.SessionModeUnattended {
					return errors.New("target device requires local attended approval")
				}
			}
		}
	}

	// Preserve all existing and future/unknown JSON fields (such as session_kind)
	// by patching only server-authenticated controller_* keys into the raw JSON
	// object rather than re-marshaling through a typed struct.
	var rawFields map[string]json.RawMessage
	if err := json.Unmarshal(env.Payload, &rawFields); err != nil || rawFields == nil {
		return errors.New("session request payload must be a JSON object")
	}
	deleteRawFieldFold := func(key string) {
		for k := range rawFields {
			if strings.EqualFold(k, key) {
				delete(rawFields, k)
			}
		}
	}
	setRawStringField := func(key, value string) error {
		deleteRawFieldFold(key)
		if value == "" {
			return nil
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			return err
		}
		rawFields[key] = encoded
		return nil
	}

	// Overwrite controller identity fields from server-authenticated state so spoofed
	// SessionRequestPayload metadata (including mixed-case variants) cannot impersonate
	// another device or account.
	if controller.guest != nil {
		deleteRawFieldFold("controller_email")
		deleteRawFieldFold("controller_public_key")
	} else if controller.user.ID != "" {
		if err := setRawStringField("controller_email", controller.user.Email); err != nil {
			return err
		}
		deleteRawFieldFold("controller_public_key")
		if s.store != nil && controller.deviceID != "" {
			if ctrlDev, err := s.store.GetDevice(ctx, controller.deviceID); err == nil {
				if err := setRawStringField("controller_name", ctrlDev.Name); err != nil {
					return err
				}
				if err := setRawStringField("controller_os", ctrlDev.Platform); err != nil {
					return err
				}
				if err := setRawStringField("controller_public_key", ctrlDev.PublicKey); err != nil {
					return err
				}
			}
		}
	}
	raw, err := json.Marshal(rawFields)
	if err != nil {
		return err
	}
	env.Payload = raw
	return nil
}

func (s *Server) forwardPresence(ctx context.Context, c *client, env protocol.Envelope) error {
	if c.deviceID == "" {
		return errors.New("send client.hello first")
	}
	var payload protocol.PresencePayload
	if err := env.DecodePayload(&payload); err != nil {
		return err
	}
	if payload.DeviceID == "" {
		payload.DeviceID = c.deviceID
	}
	if payload.DeviceID != c.deviceID {
		return errors.New("cannot update presence for another device")
	}
	var caps []string
	var hostMode string
	if payload.Online {
		if len(payload.Capabilities) > 0 || strings.TrimSpace(payload.HostMode) != "" {
			caps, hostMode = c.mergeRuntimeMeta(payload.Capabilities, payload.HostMode)
		} else {
			caps, hostMode = c.runtimeMeta()
		}
	}
	s.broadcastPresence(ctx, c.user.ID, payload.DeviceID, payload.Online, caps, hostMode)
	return nil
}

func (s *Server) broadcastPresence(_ context.Context, userID, deviceID string, online bool, capabilities []string, hostMode string) {
	if userID == "" {
		return
	}
	var caps []string
	var mode string
	if online {
		caps = protocol.NormalizeCapabilities(capabilities)
		mode = protocol.NormalizeHostMode(hostMode)
	}
	env, err := protocol.NewEnvelope(protocol.TypePresenceUpdate, "", deviceID, "", protocol.PresencePayload{
		DeviceID:     deviceID,
		Online:       online,
		Capabilities: caps,
		HostMode:     mode,
	})
	if err != nil {
		return
	}
	peers := s.hub.userClients(userID)
	if len(peers) == 0 {
		return
	}
	s.fanoutUserEnvelope(peers, env)
}

func (s *Server) broadcastPreferences(_ context.Context, userID string, prefs store.AccountPreferences) {
	if userID == "" {
		return
	}
	env, err := protocol.NewEnvelope(protocol.TypePreferencesUpdate, "", "", "", protocol.PreferencesUpdatePayload{
		ThemePreset:           prefs.ThemePreset,
		ColorMode:             prefs.ColorMode,
		Language:              prefs.Language,
		DefaultCodec:          prefs.DefaultCodec,
		BitrateCapMbps:        prefs.BitrateCapMbps,
		DefaultTurn:           prefs.DefaultTurn,
		AutoLockOnDisconnect:  prefs.AutoLockOnDisconnect,
		DefaultAllowClipboard: prefs.DefaultAllowClipboard,
		DefaultAllowFiles:     prefs.DefaultAllowFiles,
		UpdatedAt:             prefs.UpdatedAt.UTC().Format(time.RFC3339),
	})
	if err != nil {
		return
	}
	peers := s.hub.userClients(userID)
	if len(peers) == 0 {
		return
	}
	s.fanoutUserEnvelope(peers, env)
}

func (s *Server) fanoutUserEnvelope(peers []*client, env protocol.Envelope) {
	s.spawnBackground(func() {
		var wg sync.WaitGroup
		for _, peer := range peers {
			wg.Add(1)
			go func(p *client) {
				defer wg.Done()
				_ = p.send(s.lifecycleCtx, env)
			}(peer)
		}
		wg.Wait()
	})
}
