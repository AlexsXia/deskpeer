package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/coder/websocket"

	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/store"
)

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

	c := &client{hub: s.hub, conn: conn, user: user}
	defer func() {
		if c.deviceID != "" && s.hub.remove(c) {
			s.broadcastPresence(r.Context(), c.user.ID, c.deviceID, false)
		}
		_ = conn.Close(websocket.StatusNormalClosure, "bye")
	}()

	for {
		messageType, data, err := conn.Read(r.Context())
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
			c.sendError(r.Context(), env, "invalid_json", "message must be valid JSON")
			continue
		}
		if err := env.Validate(); err != nil {
			c.sendError(r.Context(), env, "invalid_message", err.Error())
			continue
		}
		if err := s.handleWSMessage(r, c, env); err != nil {
			c.sendError(r.Context(), env, "message_failed", err.Error())
		}
	}
}

func (s *Server) handleWSMessage(r *http.Request, c *client, env protocol.Envelope) error {
	switch env.Type {
	case protocol.TypeClientHello:
		return s.handleHello(r, c, env)
	case protocol.TypePing:
		pong, err := protocol.NewEnvelope(protocol.TypePong, env.SessionID, c.deviceID, env.DeviceID, nil)
		if err != nil {
			return err
		}
		return c.send(r.Context(), pong)
	case protocol.TypeSessionRequest:
		return s.forwardToTarget(r, c, env, true)
	case protocol.TypeSessionAccept, protocol.TypeSessionReject, protocol.TypeSignalOffer, protocol.TypeSignalAnswer, protocol.TypeSignalICE:
		return s.forwardToTarget(r, c, env, false)
	case protocol.TypeSessionEnd:
		err := s.forwardToTarget(r, c, env, false)
		s.hub.removeSession(env.SessionID)
		return err
	case protocol.TypePresenceUpdate:
		return s.forwardPresence(r, c, env)
	case protocol.TypeAuthResume:
		return nil
	default:
		return errors.New("unsupported message type")
	}
}

func (s *Server) handleHello(r *http.Request, c *client, env protocol.Envelope) error {
	if c.deviceID != "" {
		return errors.New("client already registered")
	}
	if env.DeviceID == "" {
		return errors.New("device_id is required for client.hello")
	}
	device, err := s.store.GetDevice(r.Context(), env.DeviceID)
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
	if old := s.hub.add(c); old != nil && old != c {
		old.close(websocket.StatusPolicyViolation, "device connected elsewhere")
	}
	if err := s.store.TouchDevice(r.Context(), device.ID); err != nil {
		s.log.Warn("touch device", "device_id", device.ID, "err", err)
	}
	s.broadcastPresence(r.Context(), c.user.ID, device.ID, true)
	s.log.Info("device online", "device_id", device.ID, "platform", payload.Platform, "user_id", c.user.ID)
	return nil
}

func (s *Server) forwardToTarget(r *http.Request, c *client, env protocol.Envelope, registerSession bool) error {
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
	target, ok := s.hub.get(targetID)
	if !ok {
		return errors.New("target device is offline")
	}
	if err := validateTrustedTarget(c, target, env); err != nil {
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
	default:
		if target.user.ID != c.user.ID {
			return errors.New("target device is not available to this user")
		}
	}
	if registerSession {
		s.hub.addSession(env.SessionID, c.deviceID, targetID)
	}

	env.DeviceID = c.deviceID
	env.TargetDeviceID = targetID
	if err := target.send(r.Context(), env); err != nil {
		return err
	}
	return nil
}

func validateTrustedTarget(controller, target *client, env protocol.Envelope) error {
	if env.Type != protocol.TypeSessionRequest || len(env.Payload) == 0 {
		return nil
	}
	var payload protocol.SessionRequestPayload
	if err := env.DecodePayload(&payload); err != nil {
		return err
	}
	if payload.Mode != protocol.SessionModeTrusted {
		return nil
	}
	if controller.guest != nil || controller.share != nil || target.guest != nil || target.share != nil {
		return errors.New("trusted sessions require signed-in devices")
	}
	if controller.user.ID == "" || target.user.ID != controller.user.ID {
		return errors.New("trusted sessions require the same account")
	}
	return nil
}

func (s *Server) forwardPresence(r *http.Request, c *client, env protocol.Envelope) error {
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
	s.broadcastPresence(r.Context(), c.user.ID, payload.DeviceID, payload.Online)
	return nil
}

func (s *Server) broadcastPresence(ctx context.Context, userID, deviceID string, online bool) {
	env, err := protocol.NewEnvelope(protocol.TypePresenceUpdate, "", deviceID, "", protocol.PresencePayload{
		DeviceID: deviceID,
		Online:   online,
	})
	if err != nil {
		return
	}
	for _, peer := range s.hub.userClients(userID) {
		_ = peer.send(ctx, env)
	}
}
