package server

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/coder/websocket"

	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/store"
)

const maxSessionsPerClient = 64

type sessionPeers struct {
	controller string
	target     string
}

type client struct {
	hub          *hub
	conn         *websocket.Conn
	user         store.User
	guest        *guestMember
	share        *shareTarget
	deviceID     string
	deviceName   string
	deviceRole   string
	metaMu       sync.RWMutex
	capabilities []string
	hostMode     string
	writeMu      sync.Mutex
}

type wolRelayReply struct {
	deviceID string
	payload  protocol.WoLResultPayload
}

type wolWaiter struct {
	expected map[string]struct{}
	ch       chan wolRelayReply
}

func (c *client) setRuntimeMeta(capabilities []string, hostMode string) {
	caps := protocol.NormalizeCapabilities(capabilities)
	mode := protocol.NormalizeHostMode(hostMode)
	c.metaMu.Lock()
	c.capabilities = caps
	c.hostMode = mode
	c.metaMu.Unlock()
}

func (c *client) mergeRuntimeMeta(capabilities []string, hostMode string) ([]string, string) {
	caps := protocol.NormalizeCapabilities(capabilities)
	mode := protocol.NormalizeHostMode(hostMode)
	c.metaMu.Lock()
	defer c.metaMu.Unlock()
	if len(caps) > 0 {
		c.capabilities = caps
	}
	if mode != "" {
		c.hostMode = mode
	}
	var mergedCaps []string
	if len(c.capabilities) > 0 {
		mergedCaps = make([]string, len(c.capabilities))
		copy(mergedCaps, c.capabilities)
	}
	return mergedCaps, c.hostMode
}

func (c *client) runtimeMeta() ([]string, string) {
	c.metaMu.RLock()
	defer c.metaMu.RUnlock()
	var caps []string
	if len(c.capabilities) > 0 {
		caps = make([]string, len(c.capabilities))
		copy(caps, c.capabilities)
	}
	return caps, c.hostMode
}

type hub struct {
	mu         sync.RWMutex
	clients    map[string]*client
	sessions   map[string]sessionPeers
	wolWaiters map[string]*wolWaiter
}

func newHub() *hub {
	return &hub{
		clients:    make(map[string]*client),
		sessions:   make(map[string]sessionPeers),
		wolWaiters: make(map[string]*wolWaiter),
	}
}

func (h *hub) add(c *client) *client {
	h.mu.Lock()
	defer h.mu.Unlock()
	old := h.clients[c.deviceID]
	if old != nil {
		for sessionID, peers := range h.sessions {
			if peers.controller == c.deviceID || peers.target == c.deviceID {
				delete(h.sessions, sessionID)
			}
		}
	}
	h.clients[c.deviceID] = c
	return old
}

func (h *hub) remove(c *client) bool {
	type orphanedSession struct {
		sessionID string
		peer      *client
	}
	var orphaned []orphanedSession
	h.mu.Lock()
	if current, ok := h.clients[c.deviceID]; ok && current == c {
		delete(h.clients, c.deviceID)
		for sessionID, peers := range h.sessions {
			var otherID string
			if peers.controller == c.deviceID {
				otherID = peers.target
			} else if peers.target == c.deviceID {
				otherID = peers.controller
			}
			if otherID != "" {
				delete(h.sessions, sessionID)
				if peerClient := h.clients[otherID]; peerClient != nil && peerClient != c {
					orphaned = append(orphaned, orphanedSession{sessionID: sessionID, peer: peerClient})
				}
			}
		}
		h.mu.Unlock()
		if len(orphaned) > 0 {
			fromID := c.deviceID
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				defer cancel()
				for _, item := range orphaned {
					if env, err := protocol.NewEnvelope(protocol.TypeSessionEnd, item.sessionID, fromID, item.peer.deviceID, protocol.SessionEndPayload{
						Reason: "peer disconnected",
					}); err == nil {
						_ = item.peer.send(ctx, env)
					}
				}
			}()
		}
		return true
	}
	h.mu.Unlock()
	return false
}

func (h *hub) get(deviceID string) (*client, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	c, ok := h.clients[deviceID]
	return c, ok
}

func (h *hub) addSession(sessionID, controller, target string) error {
	if sessionID == "" {
		return errors.New("session_id is required")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if existing, ok := h.sessions[sessionID]; ok {
		if existing.controller != controller || existing.target != target {
			return errors.New("session_id is already active for other devices")
		}
		return nil
	}
	activeForController := 0
	for _, peers := range h.sessions {
		if peers.controller == controller || peers.target == controller {
			activeForController++
		}
	}
	if activeForController >= maxSessionsPerClient {
		return errors.New("too many active sessions for device")
	}
	h.sessions[sessionID] = sessionPeers{controller: controller, target: target}
	return nil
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

func (h *hub) hasSessionFor(deviceID string) bool {
	if deviceID == "" {
		return false
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, peers := range h.sessions {
		if peers.controller == deviceID || peers.target == deviceID {
			return true
		}
	}
	return false
}

func (h *hub) removeSession(sessionID, requesterDeviceID string) {
	if sessionID == "" || requesterDeviceID == "" {
		return
	}
	h.mu.Lock()
	if peers, ok := h.sessions[sessionID]; ok && (peers.controller == requesterDeviceID || peers.target == requesterDeviceID) {
		delete(h.sessions, sessionID)
	}
	h.mu.Unlock()
}

func (h *hub) closeAll() {
	h.mu.Lock()
	clients := make([]*client, 0, len(h.clients))
	for _, c := range h.clients {
		clients = append(clients, c)
	}
	h.clients = make(map[string]*client)
	h.sessions = make(map[string]sessionPeers)
	h.mu.Unlock()
	for _, c := range clients {
		c.close(websocket.StatusGoingAway, "server shutting down")
	}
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

func (h *hub) onlineWoLRelays(userID, excludeDeviceID string) []*client {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := make([]*client, 0)
	for _, c := range h.clients {
		if c.guest != nil || c.share != nil || c.user.ID != userID {
			continue
		}
		if c.deviceID == "" || c.deviceID == excludeDeviceID {
			continue
		}
		caps, _ := c.runtimeMeta()
		if !protocol.HasCapability(caps, protocol.CapabilityWoLRelay) {
			continue
		}
		out = append(out, c)
	}
	return out
}

func (h *hub) registerWoLWaiter(requestID string, expectedDeviceIDs []string) (<-chan wolRelayReply, func()) {
	expected := make(map[string]struct{}, len(expectedDeviceIDs))
	for _, id := range expectedDeviceIDs {
		if id != "" {
			expected[id] = struct{}{}
		}
	}
	w := &wolWaiter{
		expected: expected,
		ch:       make(chan wolRelayReply, len(expected)+1),
	}
	h.mu.Lock()
	if h.wolWaiters == nil {
		h.wolWaiters = make(map[string]*wolWaiter)
	}
	h.wolWaiters[requestID] = w
	h.mu.Unlock()
	cleanup := func() {
		h.mu.Lock()
		if cur, ok := h.wolWaiters[requestID]; ok && cur == w {
			delete(h.wolWaiters, requestID)
		}
		h.mu.Unlock()
	}
	return w.ch, cleanup
}

func (h *hub) resolveWoLResult(deviceID string, payload protocol.WoLResultPayload) bool {
	if deviceID == "" || payload.RequestID == "" {
		return false
	}
	h.mu.Lock()
	w, ok := h.wolWaiters[payload.RequestID]
	if !ok {
		h.mu.Unlock()
		return false
	}
	if _, expected := w.expected[deviceID]; !expected {
		h.mu.Unlock()
		return false
	}
	delete(w.expected, deviceID)
	ch := w.ch
	h.mu.Unlock()
	select {
	case ch <- wolRelayReply{deviceID: deviceID, payload: payload}:
	default:
	}
	return true
}

func (c *client) send(ctx context.Context, env protocol.Envelope) error {
	data, err := json.Marshal(env)
	if err != nil {
		return err
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	writeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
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
