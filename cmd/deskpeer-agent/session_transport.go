package main

import "syngnat.top/deskpeer/internal/protocol"

const maxSessionTransports = 128

func (a *agent) setSessionTransport(sessionID, transport string) {
	if sessionID == "" {
		return
	}
	a.transportMu.Lock()
	if a.transports == nil {
		a.transports = make(map[string]string)
	}
	if len(a.transports) >= maxSessionTransports {
		for k := range a.transports {
			if k != sessionID {
				delete(a.transports, k)
				break
			}
		}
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

func (a *agent) clearSessionTransport(sessionID string) {
	a.transportMu.Lock()
	if sessionID == "" {
		clear(a.transports)
	} else {
		delete(a.transports, sessionID)
	}
	a.transportMu.Unlock()
}
