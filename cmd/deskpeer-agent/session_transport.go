package main

import "syngnat.top/deskpeer/internal/protocol"

func (a *agent) setSessionTransport(sessionID, transport string) {
	if sessionID == "" {
		return
	}
	a.transportMu.Lock()
	if a.transports == nil {
		a.transports = make(map[string]string)
	}
	a.transports[sessionID] = protocol.NormalizeSessionTransport(transport)
	a.transportMu.Unlock()
}

func (a *agent) takeSessionTransport(sessionID string) string {
	a.transportMu.Lock()
	defer a.transportMu.Unlock()
	transport := protocol.NormalizeSessionTransport(a.transports[sessionID])
	delete(a.transports, sessionID)
	return transport
}
