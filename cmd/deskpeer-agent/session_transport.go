package main

import "syngnat.top/deskpeer/internal/protocol"

const maxSessionTransports = 128

type peerNATHint struct {
	natType  string
	portStep int
}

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

func (a *agent) setSessionPeerNAT(sessionID, natType string, portStep int) {
	if sessionID == "" {
		return
	}
	normType := protocol.NormalizeNATType(natType)
	normStep := protocol.ClampNATPortStep(portStep)
	if normType == "" && normStep == 0 {
		return
	}
	a.transportMu.Lock()
	if a.peerNATs == nil {
		a.peerNATs = make(map[string]peerNATHint)
	}
	if len(a.peerNATs) >= maxSessionTransports {
		for k := range a.peerNATs {
			if k != sessionID {
				delete(a.peerNATs, k)
				break
			}
		}
	}
	a.peerNATs[sessionID] = peerNATHint{natType: normType, portStep: normStep}
	a.transportMu.Unlock()
}

func (a *agent) takeSessionPeerNAT(sessionID string) (string, int) {
	a.transportMu.Lock()
	defer a.transportMu.Unlock()
	hint := a.peerNATs[sessionID]
	delete(a.peerNATs, sessionID)
	return hint.natType, hint.portStep
}

func (a *agent) clearSessionTransport(sessionID string) {
	a.transportMu.Lock()
	if sessionID == "" {
		clear(a.transports)
		clear(a.peerNATs)
	} else {
		delete(a.transports, sessionID)
		delete(a.peerNATs, sessionID)
	}
	a.transportMu.Unlock()
}
