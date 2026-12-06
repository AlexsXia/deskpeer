package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/pion/webrtc/v4"

	"syngnat.top/deskpeer/internal/agentcli"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/session"
)

const (
	// agentSafeFrameBytes keeps every JSON frame sent over DataChannelAgent
	// strictly below 56 KiB (well under the 58 KiB protocol limit and 64 KiB
	// WebRTC SCTP limit per LESSONS.md L-010).
	agentSafeFrameBytes = 56 * 1024
	// agentPTYReadChunk is capped at 32 KiB raw (~43.7 KiB base64) so framed
	// pty_output JSON always stays comfortably below agentSafeFrameBytes.
	agentPTYReadChunk = 32 * 1024
	// agentMaxBufferedBytes applies SCTP backpressure before queueing more
	// frames onto DataChannelAgent on slow links.
	agentMaxBufferedBytes = 512 * 1024
	// agentMaxConcurrentMetaReqs caps concurrent catalog/list_dirs/history_list
	// handler goroutines per session.
	agentMaxConcurrentMetaReqs = 4
	// agentPtyInputQueueCap bounds buffered async stdin chunks per active PTY.
	agentPtyInputQueueCap = 64
)

var (
	errAgentPTYBackpressure        = errors.New("agent PTY input queue is full")
	errAgentConversationNotAllowed = errors.New("external guests may only resume conversations started in the current session")
)

func (a *agent) effectiveAgentPolicyPath() string {
	if a != nil && strings.TrimSpace(a.agentPolicyPath) != "" {
		return strings.TrimSpace(a.agentPolicyPath)
	}
	return agentcli.EffectivePolicyPath()
}

func (a *agent) effectiveAgentHistoryPath() string {
	if a != nil && strings.TrimSpace(a.agentHistoryPath) != "" {
		return strings.TrimSpace(a.agentHistoryPath)
	}
	return agentcli.EffectiveHistoryPath()
}

func (a *agent) loadAgentCLIPolicy() (agentcli.Policy, error) {
	return agentcli.LoadPolicy(a.effectiveAgentPolicyPath())
}

func (a *agent) agentHelloCapabilities(base []string) []string {
	caps := append([]string(nil), base...)
	policy, err := a.loadAgentCLIPolicy()
	if err == nil && policy.Enabled {
		for _, c := range caps {
			if c == protocol.CapabilityAgentCLI {
				return caps
			}
		}
		caps = append(caps, protocol.CapabilityAgentCLI)
	}
	return caps
}

func (a *agent) agentHelloCapabilitiesForShare(base []string) []string {
	caps := append([]string(nil), base...)
	policy, err := a.loadAgentCLIPolicy()
	if err == nil && policy.Enabled && policy.AllowExternalGuest {
		for _, c := range caps {
			if c == protocol.CapabilityAgentCLI {
				return caps
			}
		}
		caps = append(caps, protocol.CapabilityAgentCLI)
	}
	return caps
}

// validateAgentSessionRequest enforces host policy before accepting or
// prompting for a session_kind="agent" request.
func (a *agent) validateAgentSessionRequest(env protocol.Envelope, req protocol.SessionRequestPayload) error {
	if protocol.NormalizeSessionKind(req.SessionKind) != protocol.SessionKindAgent {
		return nil
	}
	policy, err := a.loadAgentCLIPolicy()
	if err != nil {
		a.sendReject(env, "Agent CLI policy could not be loaded on this device.")
		return err
	}
	if !policy.Enabled {
		a.sendReject(env, "Remote Agent CLI mode is not enabled on this device.")
		return errors.New("agent cli mode is disabled")
	}
	if strings.HasPrefix(env.DeviceID, "guest-") && !policy.AllowExternalGuest {
		a.sendReject(env, "External guest access to Agent CLI is disabled on this device.")
		return errors.New("external guest agent cli access is disabled")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	detected := a.detectAgentCLIs(ctx, policy, false)
	cancel()
	if len(agentcli.EnabledAvailableAgents(detected)) == 0 {
		a.sendReject(env, "No enabled and available Agent CLIs on this device.")
		return errors.New("no enabled agent clis available")
	}
	return nil
}

func (s *liveSession) isExternalGuest() bool {
	return s != nil && strings.HasPrefix(s.controllerID, "guest-")
}

func (s *liveSession) recordGuestConvID(convID string) {
	convID = strings.TrimSpace(convID)
	if convID == "" || !s.isExternalGuest() {
		return
	}
	s.agentMu.Lock()
	if s.agentGuestConvs == nil {
		s.agentGuestConvs = make(map[string]bool)
	}
	s.agentGuestConvs[convID] = true
	s.agentMu.Unlock()
}

func (s *liveSession) validateGuestConversationResume(convID string) error {
	convID = strings.TrimSpace(convID)
	if convID == "" || !s.isExternalGuest() {
		return nil
	}
	s.agentMu.Lock()
	allowed := s.agentGuestConvs != nil && s.agentGuestConvs[convID]
	s.agentMu.Unlock()
	if !allowed {
		return errAgentConversationNotAllowed
	}
	return nil
}

func (s *liveSession) agentChannel() *webrtc.DataChannel {
	s.channelsMu.RLock()
	defer s.channelsMu.RUnlock()
	return s.channels.Agent
}

func (s *liveSession) isAgentClosed() bool {
	if s == nil || s.sessionContext().Err() != nil {
		return true
	}
	s.agentMu.Lock()
	closed := s.agentClosed
	s.agentMu.Unlock()
	return closed
}

// ensureAgentRunner returns the session's Runner, or nil if the session has
// already been closed (tombstone check prevents post-close runner resurrection).
func (s *liveSession) ensureAgentRunner() *agentcli.Runner {
	if s == nil || s.sessionContext().Err() != nil {
		return nil
	}
	s.agentMu.Lock()
	defer s.agentMu.Unlock()
	if s.agentClosed {
		return nil
	}
	if s.agentRunner == nil {
		s.agentRunner = agentcli.NewRunner()
	}
	return s.agentRunner
}

func (s *liveSession) tryAcquireAgentReqSlot() bool {
	s.agentMu.Lock()
	if s.agentReqSem == nil {
		s.agentReqSem = make(chan struct{}, agentMaxConcurrentMetaReqs)
	}
	sem := s.agentReqSem
	s.agentMu.Unlock()
	select {
	case sem <- struct{}{}:
		return true
	default:
		return false
	}
}

func (s *liveSession) releaseAgentReqSlot() {
	s.agentMu.Lock()
	sem := s.agentReqSem
	s.agentMu.Unlock()
	if sem != nil {
		<-sem
	}
}

func (s *liveSession) sendAgentMode() {
	control := s.controlChannel()
	if control == nil {
		return
	}
	enabled := true
	_ = session.SendControl(control, protocol.ControlMessage{
		Type:    protocol.ControlAgentMode,
		Enabled: &enabled,
		Message: protocol.SessionKindAgent,
	})
}

func (s *liveSession) attachAgentChannel(dc *webrtc.DataChannel) {
	if !s.agentOnly || !s.currentPermissions().AgentCLI {
		dc.OnMessage(func(webrtc.DataChannelMessage) {
			s.sendAgentRawError(dc, "", "", "agent_not_enabled", "Agent CLI channel is only available in agent sessions.")
		})
		return
	}
	s.channelsMu.Lock()
	s.channels.Agent = dc
	s.channelsMu.Unlock()

	dc.OnOpen(func() {
		go s.sendAgentCatalog("", false)
	})
	dc.OnMessage(func(msg webrtc.DataChannelMessage) {
		s.handleAgentMessage(msg.Data)
	})
	dc.OnClose(func() {
		go s.stopAgentCLI()
	})
}

func (s *liveSession) attachRejectedAgentOnlyTerminalChannel(dc *webrtc.DataChannel) {
	dc.OnMessage(func(webrtc.DataChannelMessage) {
		raw, err := json.Marshal(protocol.TerminalMessage{
			Type:  protocol.TerminalMsgError,
			Error: "Free shell terminal is disabled in agent-only sessions.",
		})
		if err == nil && dc.ReadyState() == webrtc.DataChannelStateOpen {
			_ = dc.SendText(string(raw))
		}
	})
}

func (s *liveSession) sendAgentRawError(dc *webrtc.DataChannel, reqID, runID, code, errText string) {
	if dc == nil || dc.ReadyState() != webrtc.DataChannelStateOpen {
		return
	}
	msg := protocol.AgentMessage{
		Type:      protocol.AgentMsgError,
		RequestID: reqID,
		RunID:     runID,
		ErrorCode: code,
		Error:     errText,
	}
	wire, err := protocol.MarshalAgentMessage(msg)
	if err != nil {
		return
	}
	s.agentSendMu.Lock()
	defer s.agentSendMu.Unlock()
	_ = dc.SendText(string(wire))
}

func (s *liveSession) sendAgentError(reqID, runID, agentID, code, errText string) {
	s.sendAgentMsg(protocol.AgentMessage{
		Type:      protocol.AgentMsgError,
		RequestID: reqID,
		RunID:     runID,
		AgentID:   agentID,
		ErrorCode: code,
		Error:     errText,
	})
}

func (s *liveSession) waitAgentChannelBackpressure(dc *webrtc.DataChannel) bool {
	if dc == nil || dc.ReadyState() != webrtc.DataChannelStateOpen {
		return false
	}
	if dc.BufferedAmount() <= agentMaxBufferedBytes {
		return true
	}
	deadline := time.Now().Add(5 * time.Second)
	for dc.BufferedAmount() > agentMaxBufferedBytes {
		if dc.ReadyState() != webrtc.DataChannelStateOpen || time.Now().After(deadline) {
			return dc.ReadyState() == webrtc.DataChannelStateOpen
		}
		timer := time.NewTimer(10 * time.Millisecond)
		select {
		case <-s.done:
			timer.Stop()
			return false
		case <-s.sessionContext().Done():
			timer.Stop()
			return false
		case <-timer.C:
		}
	}
	return dc.ReadyState() == webrtc.DataChannelStateOpen
}

func (s *liveSession) sendAgentMsg(msg protocol.AgentMessage) {
	dc := s.agentChannel()
	if dc == nil || dc.ReadyState() != webrtc.DataChannelStateOpen {
		return
	}
	frames := splitAgentMessageToFit(msg, agentSafeFrameBytes)
	s.agentSendMu.Lock()
	defer s.agentSendMu.Unlock()
	for _, wire := range frames {
		if !s.waitAgentChannelBackpressure(dc) {
			return
		}
		_ = dc.SendText(string(wire))
	}
}

func splitAgentMessageToFit(msg protocol.AgentMessage, maxBytes int) [][]byte {
	if wire, err := protocol.MarshalAgentMessage(msg); err == nil && len(wire) <= maxBytes {
		return [][]byte{wire}
	}
	switch msg.Type {
	case protocol.AgentMsgEvent:
		if msg.Event != nil {
			chunkCap := maxBytes / 2
			for chunkCap >= 512 {
				parts := agentcli.SplitStreamEvent(*msg.Event, chunkCap)
				frames := make([][]byte, 0, len(parts))
				allFit := true
				for i := range parts {
					sub := msg
					evCopy := parts[i]
					sub.Event = &evCopy
					wire, err := protocol.MarshalAgentMessage(sub)
					if err != nil || len(wire) > maxBytes {
						allFit = false
						break
					}
					frames = append(frames, wire)
				}
				if allFit {
					return frames
				}
				chunkCap /= 2
			}
		}
	case protocol.AgentMsgDirs:
		trimmed := msg
		for len(trimmed.Dirs) > 0 {
			trimmed.Dirs = trimmed.Dirs[:len(trimmed.Dirs)/2]
			if wire, err := protocol.MarshalAgentMessage(trimmed); err == nil && len(wire) <= maxBytes {
				return [][]byte{wire}
			}
		}
	case protocol.AgentMsgHistory:
		trimmed := msg
		for len(trimmed.Sessions) > 0 {
			trimmed.Sessions = trimmed.Sessions[:len(trimmed.Sessions)/2]
			if wire, err := protocol.MarshalAgentMessage(trimmed); err == nil && len(wire) <= maxBytes {
				return [][]byte{wire}
			}
		}
	case protocol.AgentMsgCatalog:
		if msg.Catalog != nil {
			catCopy := *msg.Catalog
			trimmed := msg
			trimmed.Catalog = &catCopy
			for len(catCopy.RecentSessions) > 0 {
				catCopy.RecentSessions = catCopy.RecentSessions[:len(catCopy.RecentSessions)/2]
				if wire, err := protocol.MarshalAgentMessage(trimmed); err == nil && len(wire) <= maxBytes {
					return [][]byte{wire}
				}
			}
			for len(catCopy.DiscoveredWorkspaces) > 0 {
				catCopy.DiscoveredWorkspaces = catCopy.DiscoveredWorkspaces[:len(catCopy.DiscoveredWorkspaces)/2]
				if wire, err := protocol.MarshalAgentMessage(trimmed); err == nil && len(wire) <= maxBytes {
					return [][]byte{wire}
				}
			}
		}
	}
	fallback, err := protocol.MarshalAgentMessage(protocol.AgentMessage{
		Type:      protocol.AgentMsgError,
		RequestID: msg.RequestID,
		RunID:     msg.RunID,
		AgentID:   msg.AgentID,
		ErrorCode: "frame_too_large",
		Error:     "agent response exceeded frame size limit",
	})
	if err != nil {
		return nil
	}
	return [][]byte{fallback}
}

func (s *liveSession) handleAgentMessage(raw []byte) {
	if !s.agentOnly || !s.currentPermissions().AgentCLI || s.isAgentClosed() {
		return
	}
	msg, err := protocol.UnmarshalAgentMessage(raw)
	if err != nil {
		s.sendAgentError("", "", "", "invalid_message", err.Error())
		return
	}
	switch msg.Type {
	case protocol.AgentMsgCatalog:
		if !s.tryAcquireAgentReqSlot() {
			s.sendAgentError(msg.RequestID, "", "", "too_many_requests", "too many concurrent agent requests")
			return
		}
		go func() {
			defer s.releaseAgentReqSlot()
			s.sendAgentCatalog(msg.RequestID, msg.Refresh)
		}()
	case protocol.AgentMsgAddRoot:
		if !s.tryAcquireAgentReqSlot() {
			s.sendAgentError(msg.RequestID, "", "", "too_many_requests", "too many concurrent agent requests")
			return
		}
		go func() {
			defer s.releaseAgentReqSlot()
			s.handleAgentAddRoot(msg)
		}()
	case protocol.AgentMsgListDirs:
		if !s.tryAcquireAgentReqSlot() {
			s.sendAgentError(msg.RequestID, "", "", "too_many_requests", "too many concurrent agent requests")
			return
		}
		go func() {
			defer s.releaseAgentReqSlot()
			s.handleAgentListDirs(msg)
		}()
	case protocol.AgentMsgHistoryList:
		if !s.tryAcquireAgentReqSlot() {
			s.sendAgentError(msg.RequestID, "", msg.AgentID, "too_many_requests", "too many concurrent agent requests")
			return
		}
		go func() {
			defer s.releaseAgentReqSlot()
			s.handleAgentHistoryList(msg)
		}()
	case protocol.AgentMsgRun:
		runID := strings.TrimSpace(msg.RunID)
		if runID == "" {
			runID = protocol.NewID()
		}
		msg.RunID = runID
		runGen := s.captureAgentRunGen()
		go s.handleAgentRun(msg, runGen)
	case protocol.AgentMsgCancel:
		s.recordAgentCancelSync(msg.RunID)
	case protocol.AgentMsgPtyOpen:
		if !s.enqueueAgentPtyOp(agentPtyOpOpen, msg) {
			s.sendAgentError(msg.RequestID, "", msg.AgentID, "too_many_requests", "too many pending PTY operations")
		}
	case protocol.AgentMsgPtyInput:
		s.handleAgentPtyInput(msg)
	case protocol.AgentMsgPtyResize:
		if !s.enqueueAgentPtyOp(agentPtyOpResize, msg) {
			s.sendAgentError(msg.RequestID, "", msg.AgentID, "too_many_requests", "too many pending PTY operations")
		}
	case protocol.AgentMsgPtyClose:
		if !s.enqueueAgentPtyOp(agentPtyOpClose, msg) {
			s.sendAgentError(msg.RequestID, "", msg.AgentID, "too_many_requests", "too many pending PTY operations")
		}
	}
}

func (s *liveSession) sendAgentCatalog(requestID string, forceRefresh bool) {
	if s == nil || s.agent == nil || s.isAgentClosed() {
		return
	}
	policy, err := s.agent.loadAgentCLIPolicy()
	if err != nil {
		s.sendAgentError(requestID, "", "", "policy_error", err.Error())
		return
	}
	if !policy.Enabled {
		s.stopActiveAgentWorkload()
		s.sendAgentError(requestID, "", "", "disabled", "Remote Agent CLI mode is disabled on this device.")
		return
	}
	if s.isExternalGuest() && !policy.AllowExternalGuest {
		s.stopActiveAgentWorkload()
		s.sendAgentError(requestID, "", "", "disabled", "External guest access to Agent CLI is disabled on this device.")
		return
	}
	if forceRefresh {
		agentcli.InvalidateDetectCache()
	}
	ctx, cancel := context.WithTimeout(s.sessionContext(), 5*time.Second)
	detected := s.agent.detectAgentCLIs(ctx, policy, forceRefresh)
	cancel()
	var history []protocol.AgentHistoryItem
	if !s.isExternalGuest() {
		history = s.agent.agentHistoryStore().ListWithNative(policy, "", agentcli.MaxHistoryItems)
	}
	canManage := s.canManageAgentRoots()
	discovered := s.agent.discoverNativeWorkspaces(policy)
	catalog := agentcli.BuildCatalogWithWorkspaces(policy, detected, history, discovered, canManage, canManage)
	s.sendAgentMsg(protocol.AgentMessage{
		Type:      protocol.AgentMsgCatalog,
		RequestID: requestID,
		Catalog:   &catalog,
	})
}

func (s *liveSession) handleAgentListDirs(msg protocol.AgentMessage) {
	if s.isAgentClosed() {
		return
	}
	policy, err := s.agent.loadAgentCLIPolicy()
	if err != nil {
		s.sendAgentError(msg.RequestID, "", "", "policy_error", err.Error())
		return
	}
	if !policy.Enabled {
		s.stopActiveAgentWorkload()
		s.sendAgentError(msg.RequestID, "", "", "disabled", "Remote Agent CLI mode is disabled on this device.")
		return
	}
	if s.isExternalGuest() && !policy.AllowExternalGuest {
		s.stopActiveAgentWorkload()
		s.sendAgentError(msg.RequestID, "", "", "disabled", "External guest access to Agent CLI is disabled on this device.")
		return
	}
	dirs, err := agentcli.ListSubdirs(msg.Cwd, policy.AllowedRoots)
	if err != nil {
		s.sendAgentError(msg.RequestID, "", "", agentCLIErrorCode(err), err.Error())
		return
	}
	s.sendAgentMsg(protocol.AgentMessage{
		Type:      protocol.AgentMsgDirs,
		RequestID: msg.RequestID,
		Cwd:       msg.Cwd,
		Dirs:      dirs,
	})
}

func (s *liveSession) handleAgentHistoryList(msg protocol.AgentMessage) {
	if s.isAgentClosed() {
		return
	}
	policy, err := s.agent.loadAgentCLIPolicy()
	if err != nil {
		s.sendAgentError(msg.RequestID, "", "", "policy_error", err.Error())
		return
	}
	if !policy.Enabled {
		s.stopActiveAgentWorkload()
		s.sendAgentError(msg.RequestID, "", msg.AgentID, "disabled", "Remote Agent CLI mode is disabled on this device.")
		return
	}
	if s.isExternalGuest() && !policy.AllowExternalGuest {
		s.stopActiveAgentWorkload()
		s.sendAgentError(msg.RequestID, "", msg.AgentID, "disabled", "External guest access to Agent CLI is disabled on this device.")
		return
	}
	// Never expose host owner's local history or prompt titles to external guests.
	if s.isExternalGuest() {
		s.sendAgentMsg(protocol.AgentMessage{
			Type:      protocol.AgentMsgHistory,
			RequestID: msg.RequestID,
			AgentID:   msg.AgentID,
		})
		return
	}
	filtered := s.agent.agentHistoryStore().ListWithNative(policy, msg.AgentID, agentcli.MaxHistoryItems)
	s.sendAgentMsg(protocol.AgentMessage{
		Type:      protocol.AgentMsgHistory,
		RequestID: msg.RequestID,
		AgentID:   msg.AgentID,
		Sessions:  filtered,
	})
}

func (s *liveSession) resolveAgentAndCwd(agentID, rawCwd string) (agentcli.Policy, agentcli.DetectedAgent, string, error) {
	policy, err := s.agent.loadAgentCLIPolicy()
	if err != nil {
		return agentcli.Policy{}, agentcli.DetectedAgent{}, "", err
	}
	if !policy.Enabled {
		s.stopActiveAgentWorkload()
		return agentcli.Policy{}, agentcli.DetectedAgent{}, "", errAgentCLIDisabled
	}
	if s.isExternalGuest() && !policy.AllowExternalGuest {
		s.stopActiveAgentWorkload()
		return agentcli.Policy{}, agentcli.DetectedAgent{}, "", errAgentCLIGuestDisabled
	}
	ctx, cancel := context.WithTimeout(s.sessionContext(), 5*time.Second)
	detected := s.agent.detectAgentCLIs(ctx, policy, false)
	cancel()
	resolvedAgent, err := agentcli.ResolveEnabledAgent(detected, agentID)
	if err != nil {
		return agentcli.Policy{}, agentcli.DetectedAgent{}, "", err
	}
	cwd := strings.TrimSpace(rawCwd)
	if cwd == "" && len(policy.AllowedRoots) > 0 {
		cwd = policy.AllowedRoots[0]
	}
	realCwd, err := agentcli.ValidateWorkspaceDir(cwd, policy.AllowedRoots)
	if err != nil {
		return agentcli.Policy{}, agentcli.DetectedAgent{}, "", err
	}
	return policy, resolvedAgent, realCwd, nil
}

var (
	errAgentCLIDisabled      = errors.New("Remote Agent CLI mode is disabled on this device.")
	errAgentCLIGuestDisabled = errors.New("External guest access to Agent CLI is disabled on this device.")
)

func (s *liveSession) handleAgentRun(msg protocol.AgentMessage, runGen uint64) {
	runner := s.ensureAgentRunner()
	if runner == nil {
		return
	}
	runID := strings.TrimSpace(msg.RunID)
	if runID == "" {
		runID = protocol.NewID()
	}
	if s.isAgentRunCancelled(runID, runGen) {
		if !s.isAgentClosed() {
			s.sendAgentCancelledTurnDone(runID, msg.AgentID, msg.ConversationID)
		}
		return
	}
	if err := s.validateGuestConversationResume(msg.ConversationID); err != nil {
		s.sendAgentError(msg.RequestID, runID, msg.AgentID, "conversation_not_allowed", err.Error())
		return
	}
	policy, resolvedAgent, realCwd, err := s.resolveAgentAndCwd(msg.AgentID, msg.Cwd)
	if err != nil {
		s.sendAgentError(msg.RequestID, runID, msg.AgentID, agentCLIErrorCode(err), err.Error())
		return
	}
	runCtx, cleanupRun, ok := s.beginAgentPendingRun(runID, runGen)
	if !ok {
		if !s.isAgentClosed() {
			s.sendAgentCancelledTurnDone(runID, resolvedAgent.ID, msg.ConversationID)
		}
		return
	}
	defer cleanupRun()

	// Closing any active PTY happens inside runner.RunStream; clear the PTY
	// writer reference early so concurrent pty_input does not race.
	s.agentMu.Lock()
	oldWriter := s.agentPtyWriter
	s.agentPtyWriter = nil
	s.agentPtyActiveEpoch = 0
	s.agentPtyReqID = ""
	s.agentPtyAgentID = ""
	s.agentPtyCwd = ""
	s.agentMu.Unlock()
	if oldWriter != nil {
		oldWriter.close()
	}

	s.addHostAudit("agent", fmt.Sprintf("正在远程使用 Agent CLI（%s）", resolvedAgent.ID))
	s.publishHostPresence()

	historyPath := s.agent.effectiveAgentHistoryPath()
	recordedConv := ""
	recordConv := func(convID string) {
		convID = strings.TrimSpace(convID)
		if convID == "" || convID == recordedConv {
			return
		}
		recordedConv = convID
		if s.isExternalGuest() {
			s.recordGuestConvID(convID)
			return
		}
		_, _ = agentcli.RecordHistory(historyPath, protocol.AgentHistoryItem{
			AgentID:        resolvedAgent.ID,
			Cwd:            realCwd,
			ConversationID: convID,
			Title:          msg.Prompt,
			UpdatedAt:      time.Now().UTC().Unix(),
		})
	}

	res, err := runner.RunStream(runCtx, agentcli.StreamRunRequest{
		RunID:          runID,
		Agent:          resolvedAgent,
		Cwd:            realCwd,
		AllowedRoots:   policy.AllowedRoots,
		Prompt:         msg.Prompt,
		ConversationID: msg.ConversationID,
		Mode:           msg.Mode,
		Model:          msg.Model,
		OnEvent: func(ev protocol.AgentStreamEvent) {
			if !s.checkAgentPolicyStillAllowedThrottled(msg.RequestID, resolvedAgent.ID, realCwd) {
				return
			}
			if ev.ConversationID != "" {
				recordConv(ev.ConversationID)
			}
			evCopy := ev
			s.sendAgentMsg(protocol.AgentMessage{
				Type:    protocol.AgentMsgEvent,
				RunID:   runID,
				AgentID: resolvedAgent.ID,
				Event:   &evCopy,
			})
		},
	})
	if err != nil {
		if errors.Is(err, context.Canceled) && s.isAgentRunCancelled(runID, runGen) && !s.isAgentClosed() {
			s.sendAgentCancelledTurnDone(runID, resolvedAgent.ID, msg.ConversationID)
			return
		}
		s.sendAgentError(msg.RequestID, runID, resolvedAgent.ID, agentCLIErrorCode(err), err.Error())
		return
	}
	if res.ConversationID != "" {
		recordConv(res.ConversationID)
	}
}

func (s *liveSession) sessionContext() context.Context {
	if s != nil && s.ctx != nil {
		return s.ctx
	}
	return context.Background()
}

func agentCLIErrorCode(err error) string {
	switch {
	case errors.Is(err, errAgentCLIDisabled), errors.Is(err, errAgentCLIGuestDisabled):
		return "disabled"
	case errors.Is(err, errAgentConversationNotAllowed):
		return "conversation_not_allowed"
	case errors.Is(err, errAgentPTYBackpressure):
		return "pty_input_backpressure"
	case errors.Is(err, agentcli.ErrNoAllowedRoots):
		return "no_allowed_roots"
	case errors.Is(err, agentcli.ErrWorkspaceNotAllowed), errors.Is(err, agentcli.ErrWorkspaceInvalid):
		return "workspace_not_allowed"
	case errors.Is(err, agentcli.ErrAgentNotAllowed):
		return "agent_not_allowed"
	case errors.Is(err, agentcli.ErrStreamNotSupported):
		return "stream_not_supported"
	case errors.Is(err, agentcli.ErrPTYNotSupported):
		return "pty_not_supported"
	case errors.Is(err, agentcli.ErrRunAlreadyActive):
		return "run_already_active"
	case errors.Is(err, agentcli.ErrPTYNotActive):
		return "pty_not_active"
	case errors.Is(err, agentcli.ErrNoActiveConsoleUser):
		return "no_active_console_user"
	default:
		return string(protocol.ErrorCodeAgentCLI)
	}
}
