package main

import (
	"strings"

	"syngnat.top/deskpeer/internal/input"
	"syngnat.top/deskpeer/internal/protocol"
)

func (s *liveSession) handleSystemAction(rawAction string) {
	action := strings.ToLower(strings.TrimSpace(rawAction))
	if !protocol.IsValidSystemAction(action) {
		return
	}
	if !s.inputAllowed("key") {
		return
	}
	if s.agent == nil || s.agent.injector == nil {
		return
	}
	if err := input.PerformSystemAction(s.agent.injector, action); err != nil {
		s.reportInputError(err)
	}
}
