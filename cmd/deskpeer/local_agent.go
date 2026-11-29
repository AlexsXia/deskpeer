package main

import (
	"strings"

	"syngnat.top/deskpeer/internal/identity"
)

type localAgentState struct {
	Configured   bool
	Registered   bool
	Managed      bool
	DeviceID     string
	Email        string
	IdentityPath string
}

func (s localAgentState) accountMatches(email string) bool {
	if !s.Registered || s.DeviceID == "" {
		return false
	}
	agentEmail := strings.ToLower(strings.TrimSpace(s.Email))
	userEmail := strings.ToLower(strings.TrimSpace(email))
	return agentEmail == "" || agentEmail == userEmail
}

func (a *app) refreshLocalAgentState() {
	a.localAgent = loadLocalAgentState(a.user.Email)
}

func loadLocalAgentState(email string) localAgentState {
	identityPath := managedAgentIdentityPath()
	state := localAgentState{
		Configured:   true,
		Managed:      true,
		Email:        strings.TrimSpace(email),
		IdentityPath: identityPath,
	}
	id, err := identity.Load(identityPath)
	if err != nil {
		return state
	}
	state.Registered = id.DeviceID != ""
	state.DeviceID = id.DeviceID
	return state
}
