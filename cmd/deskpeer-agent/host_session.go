package main

import (
	"context"
	"time"

	"syngnat.top/deskpeer/internal/hostsession"
	"syngnat.top/deskpeer/internal/protocol"
)

func (a *agent) watchHostCommands(ctx context.Context) {
	if a.hostCommandPath == "" {
		return
	}
	queueDir := hostsession.CommandQueueDir(a.hostCommandPath)
	dispatch := func(command hostsession.Command) {
		if command.SessionID == "" {
			return
		}
		switch command.Action {
		case hostsession.ActionDisconnect:
			a.disconnectFromHost(command.SessionID)
		case hostsession.ActionSendFile:
			a.sendFileFromHost(command.SessionID, command.Path)
		}
	}
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if queued, err := hostsession.LoadQueuedCommands(queueDir); err == nil {
			for _, item := range queued {
				_ = hostsession.RemoveQueuedCommand(item.Path)
				dispatch(item.Command)
			}
		}
		command, err := hostsession.LoadCommand(a.hostCommandPath)
		if err != nil {
			continue
		}
		_ = hostsession.ClearCommand(a.hostCommandPath)
		dispatch(command)
	}
}

func (a *agent) sendFileFromHost(sessionID, path string) {
	a.mu.Lock()
	current := a.current
	a.mu.Unlock()
	if current == nil || current.id != sessionID {
		return
	}
	go current.sendFileToController(path)
}

func (a *agent) disconnectFromHost(sessionID string) {
	a.mu.Lock()
	current := a.current
	a.mu.Unlock()
	if current == nil || current.id != sessionID {
		return
	}
	a.log.Info("local user disconnected remote session", "session_id", sessionID)
	a.sendSessionEnd(current, "local user disconnected")
	a.endSession(sessionID)
}

func (a *agent) sendSessionEnd(s *liveSession, reason string) {
	ws := a.signalConn()
	if ws == nil || s == nil {
		return
	}
	env, err := protocol.NewEnvelope(protocol.TypeSessionEnd, s.id, a.localDeviceID(), s.controllerID, protocol.SessionEndPayload{Reason: reason})
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := ws.Send(ctx, env); err != nil {
		a.log.Debug("send session end", "session_id", s.id, "err", err)
	}
}

func (s *liveSession) startHostPresence() {
	s.hostPresenceOnce.Do(func() {
		s.hostStartedAt = time.Now().UTC()
		s.publishHostPresence()
		go func() {
			ticker := time.NewTicker(3 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-s.done:
					return
				case <-ticker.C:
					s.publishHostPresence()
				}
			}
		}()
	})
}

func (s *liveSession) publishHostPresence() {
	if s.agent.hostStatePath == "" {
		return
	}
	transport := "p2p"
	if s.relayTransport.Load() {
		transport = "relay"
	}
	state := hostsession.State{
		Active:       true,
		SessionID:    s.id,
		ControllerID: s.controllerID,
		Transport:    transport,
		StartedAt:    s.hostStartedAt.Unix(),
		UpdatedAt:    time.Now().UTC().Unix(),
	}
	if err := hostsession.SaveState(s.agent.hostStatePath, state); err != nil {
		s.agent.log.Warn("save host session state", "err", err)
	}
}

func (a *agent) sessionClosed(s *liveSession) {
	a.mu.Lock()
	if a.current == s {
		a.current = nil
	}
	a.mu.Unlock()
	if a.hostStatePath == "" {
		return
	}
	state, err := hostsession.LoadState(a.hostStatePath)
	if err == nil && state.SessionID == s.id {
		if err := hostsession.ClearState(a.hostStatePath); err != nil {
			a.log.Debug("clear host session state", "err", err)
		}
	}
}
