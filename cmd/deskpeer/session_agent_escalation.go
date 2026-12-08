package main

import (
	"strings"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/protocol"
)

func (cs *controllerSession) canEscalateAgentSession() bool {
	if cs == nil || cs.app == nil || cs.closed.Load() || cs.ended.Load() {
		return false
	}
	return strings.TrimSpace(cs.targetID) != ""
}

func (cs *controllerSession) escalateAgentSession(target string) {
	if !cs.canEscalateAgentSession() {
		return
	}
	var sessionKind string
	var initialCwd string
	switch strings.ToLower(strings.TrimSpace(target)) {
	case protocol.AgentEscalateDesktop:
		sessionKind = protocol.SessionKindDesktop
	case protocol.AgentEscalateFiles:
		sessionKind = protocol.SessionKindFiles
	case protocol.AgentEscalateShell:
		sessionKind = protocol.SessionKindShell
	default:
		return
	}

	if cs.agent != nil {
		cs.agent.mu.Lock()
		initialCwd = strings.TrimSpace(cs.agent.currentCwd)
		cs.agent.mu.Unlock()
	}
	if sessionKind == protocol.SessionKindDesktop {
		initialCwd = ""
	}

	targetDev := client.Device{
		ID:        cs.targetID,
		Name:      cs.targetName,
		Platform:  cs.targetPlatform,
		PublicKey: cs.targetPublicKey,
		Online:    true,
	}
	pin := cs.getUnattendedPIN()
	if pin == "" {
		cs.mu.Lock()
		pin = cs.reconnectPIN
		cs.mu.Unlock()
	}

	cs.app.startSessionInTab(sessionStartParams{
		attempt:         1,
		targetID:        cs.targetID,
		targetOverride:  &targetDev,
		pinOverride:     pin,
		unattended:      pin != "",
		sessionKind:     sessionKind,
		initialCwd:      initialCwd,
		forceGuestMode:  cs.guestMode,
		guestLocalID:    cs.getLocalID(),
		guestClient:     cs.guestClient,
		forceRelayState: cs.forceRelay,
	})
}
