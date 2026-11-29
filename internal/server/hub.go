package server

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/coder/websocket"

	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/store"
)

type sessionPeers struct {
	controller string
	target     string
}

type client struct {
	hub      *hub
	conn     *websocket.Conn
	user     store.User
	guest    *guestMember
	share    *shareTarget
	deviceID string
	writeMu  sync.Mutex
}

type hub struct {
	mu       sync.RWMutex
	clients  map[string]*client
	sessions map[string]sessionPeers
}

func newHub() *hub {
	return &hub{
		clients:  make(map[string]*client),
		sessions: make(map[string]sessionPeers),
	}
}

func (h *hub) add(c *client) *client {
	h.mu.Lock()
	defer h.mu.Unlock()
	old := h.clients[c.deviceID]
	h.clients[c.deviceID] = c
	return old
}

func (h *hub) remove(c *client) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if current, ok := h.clients[c.deviceID]; ok && current == c {
		delete(h.clients, c.deviceID)
		return true
	}
	return false
}

func (h *hub) get(deviceID string) (*client, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	c, ok := h.clients[deviceID]
	return c, ok
}

func (h *hub) addSession(sessionID, controller, target string) {
	if sessionID == "" {
		return
	}
	h.mu.Lock()
	h.sessions[sessionID] = sessionPeers{controller: controller, target: target}
	h.mu.Unlock()
}

func (h *hub) peer(sessionID, deviceID string) (string, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	peers, ok := h.sessions[sessionID]
	if !ok {
		return "", false
	}
	switch deviceID {
	case peers.controller:
		return peers.target, true
	case peers.target:
		return peers.controller, true
	default:
		return "", false
	}
}

func (h *hub) removeSession(sessionID string) {
	h.mu.Lock()
	delete(h.sessions, sessionID)
	h.mu.Unlock()
}

func (h *hub) userClients(userID string) []*client {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := make([]*client, 0)
	for _, c := range h.clients {
		if c.guest == nil && c.share == nil && c.user.ID == userID {
			out = append(out, c)
		}
	}
	return out
}

func (c *client) send(ctx context.Context, env protocol.Envelope) error {
	data, err := json.Marshal(env)
	if err != nil {
		return err
	}
	writeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	return c.conn.Write(writeCtx, websocket.MessageText, data)
}

func (c *client) sendError(ctx context.Context, request protocol.Envelope, code, message string) {
	env, err := protocol.NewEnvelope(protocol.TypeError, request.SessionID, c.deviceID, request.DeviceID, protocol.ErrorPayload{
		Code:    code,
		Message: message,
	})
	if err != nil {
		return
	}
	_ = c.send(ctx, env)
}

func (c *client) close(code websocket.StatusCode, reason string) {
	_ = c.conn.Close(code, reason)
}
