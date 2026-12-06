package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"syngnat.top/deskpeer/internal/agentcli"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/winlock"
)

const agentCancelledRunsCap = 64

type agentDetectCall struct {
	done   chan struct{}
	result []agentcli.DetectedAgent
}

func agentDetectFlightKey(policy agentcli.Policy) string {
	var b strings.Builder
	fmt.Fprintf(&b, "v=%d|u=%d|e=%t|g=%t|r=%d|", policy.Version, policy.UpdatedAt, policy.Enabled, policy.AllowExternalGuest, len(policy.AllowedRoots))
	for _, a := range policy.Agents {
		fmt.Fprintf(&b, "%s:%t:%s:%s:%s;", a.ID, a.Enabled, a.BinaryPath, a.DefaultMode, a.DefaultModel)
	}
	return b.String()
}

func (a *agent) detectAgentCLIs(ctx context.Context, policy agentcli.Policy, forceRefresh bool) []agentcli.DetectedAgent {
	if a == nil {
		return agentcli.DetectCached(ctx, policy, forceRefresh)
	}
	runDetect := func(c context.Context) []agentcli.DetectedAgent {
		if a.agentDetectFn != nil {
			return a.agentDetectFn(c, policy)
		}
		return agentcli.DetectCached(c, policy, forceRefresh)
	}
	if forceRefresh {
		return runDetect(ctx)
	}
	key := agentDetectFlightKey(policy)
	a.agentDetectMu.Lock()
	if a.agentDetectFlight == nil {
		a.agentDetectFlight = make(map[string]*agentDetectCall)
	}
	if call, ok := a.agentDetectFlight[key]; ok {
		a.agentDetectMu.Unlock()
		select {
		case <-call.done:
			return append([]agentcli.DetectedAgent(nil), call.result...)
		case <-ctx.Done():
			return nil
		}
	}
	call := &agentDetectCall{done: make(chan struct{})}
	a.agentDetectFlight[key] = call
	a.agentDetectMu.Unlock()

	scanCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	res := runDetect(scanCtx)
	cancel()
	call.result = res
	close(call.done)

	a.agentDetectMu.Lock()
	if a.agentDetectFlight[key] == call {
		delete(a.agentDetectFlight, key)
	}
	a.agentDetectMu.Unlock()
	return append([]agentcli.DetectedAgent(nil), res...)
}

func (s *liveSession) canManageAgentRoots() bool {
	return s != nil && s.trusted && !s.isExternalGuest()
}

func (a *agent) discoverNativeWorkspaces(policy agentcli.Policy) []protocol.AgentDiscoveredWorkspace {
	if a != nil && strings.TrimSpace(a.agentNativeHome) != "" {
		return agentcli.DiscoverNativeWorkspacesForHome(a.agentNativeHome, policy)
	}
	return agentcli.DiscoverNativeWorkspaces(policy)
}

func (a *agent) agentHistoryStore() *agentcli.HistoryStore {
	histPath := a.effectiveAgentHistoryPath()
	if a != nil && strings.TrimSpace(a.agentNativeHome) != "" {
		return agentcli.NewHistoryStoreForHome(histPath, a.agentNativeHome)
	}
	return agentcli.NewHistoryStore(histPath)
}

func resolveAddRootHomeFor(
	goos string,
	homeOverride string,
	isSystem bool,
	userHomeFn func() (string, error),
	activeConsoleHomeFn func() (string, error),
) (string, error) {
	if home := strings.TrimSpace(homeOverride); home != "" {
		return home, nil
	}
	var home string
	if userHomeFn != nil {
		home, _ = userHomeFn()
		home = strings.TrimSpace(home)
	}
	if goos == "windows" && (isSystem || winlock.IsSystemProfileDir(home)) {
		if activeConsoleHomeFn != nil {
			if activeHome, err := activeConsoleHomeFn(); err == nil {
				activeHome = strings.TrimSpace(activeHome)
				if activeHome != "" && !winlock.IsSystemProfileDir(activeHome) {
					return activeHome, nil
				}
			}
		}
		return "", agentcli.ErrNoActiveConsoleUser
	}
	if home == "" {
		return "", errors.New("unable to resolve user home directory")
	}
	return home, nil
}

func resolveAddRootDir(raw string, homeOverride string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.ContainsRune(trimmed, 0) {
		return "", errors.New("workspace directory path is required")
	}
	if trimmed == "~" || strings.HasPrefix(trimmed, "~/") || strings.HasPrefix(trimmed, `~\`) {
		home, err := resolveAddRootHomeFor(
			runtime.GOOS,
			homeOverride,
			winlock.IsRunningAsSystem(),
			os.UserHomeDir,
			winlock.ActiveConsoleUserHomeDir,
		)
		if err != nil {
			return "", err
		}
		if trimmed == "~" {
			trimmed = home
		} else {
			trimmed = filepath.Join(home, trimmed[2:])
		}
	}
	if !filepath.IsAbs(trimmed) {
		return "", errors.New("workspace directory path must be absolute")
	}
	cleaned := filepath.Clean(trimmed)
	realPath, err := filepath.EvalSymlinks(cleaned)
	if err != nil {
		return "", fmt.Errorf("resolve workspace directory: %w", err)
	}
	realPath, err = filepath.Abs(filepath.Clean(realPath))
	if err != nil {
		return "", fmt.Errorf("resolve workspace directory: %w", err)
	}
	info, err := os.Stat(realPath)
	if err != nil {
		return "", fmt.Errorf("stat workspace directory: %w", err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s is not a directory", realPath)
	}
	return realPath, nil
}

func (s *liveSession) handleAgentAddRoot(msg protocol.AgentMessage) {
	if s == nil || s.agent == nil || s.isAgentClosed() {
		return
	}
	if !s.canManageAgentRoots() {
		s.sendAgentError(msg.RequestID, "", "", "forbidden", "Only a trusted same-account owner may add allowed workspace roots.")
		return
	}
	s.agent.agentPolicyMu.Lock()
	policy, err := s.agent.loadAgentCLIPolicy()
	if err != nil {
		s.agent.agentPolicyMu.Unlock()
		s.sendAgentError(msg.RequestID, "", "", "policy_error", err.Error())
		return
	}
	if !policy.Enabled {
		s.agent.agentPolicyMu.Unlock()
		s.stopActiveAgentWorkload()
		s.sendAgentError(msg.RequestID, "", "", "forbidden", "Remote Agent CLI mode is disabled on this device.")
		return
	}
	realDir, err := resolveAddRootDir(msg.Cwd, s.agent.agentNativeHome)
	if err != nil {
		s.agent.agentPolicyMu.Unlock()
		code := "invalid_workspace"
		if errors.Is(err, agentcli.ErrNoActiveConsoleUser) {
			code = agentCLIErrorCode(err)
		}
		s.sendAgentError(msg.RequestID, "", "", code, err.Error())
		return
	}
	addedRoot, err := policy.AddAllowedRoot(realDir)
	if err != nil {
		s.agent.agentPolicyMu.Unlock()
		s.sendAgentError(msg.RequestID, "", "", "invalid_workspace", err.Error())
		return
	}
	if err := agentcli.SavePolicy(s.agent.effectiveAgentPolicyPath(), policy); err != nil {
		s.agent.agentPolicyMu.Unlock()
		s.sendAgentError(msg.RequestID, "", "", "policy_error", err.Error())
		return
	}
	s.agent.agentPolicyMu.Unlock()

	agentcli.InvalidateDetectCache()
	s.addHostAudit("agent", fmt.Sprintf("已添加 Agent CLI 允许目录：%s", addedRoot))
	s.publishHostPresence()
	s.sendAgentCatalog(msg.RequestID, true)
}

func (s *liveSession) stopAgentCLI() {
	if s == nil {
		return
	}
	s.agentMu.Lock()
	s.agentClosed = true
	s.agentPtyOps = nil
	s.agentPtySeq++
	s.agentPtyCutoffEpoch = s.agentPtySeq
	s.agentPtyActiveEpoch = 0
	s.agentPtyReqID = ""
	s.agentPtyAgentID = ""
	s.agentPtyCwd = ""
	s.agentRunGen++
	var pendingCancels []context.CancelFunc
	for _, fn := range s.agentPendingRuns {
		if fn != nil {
			pendingCancels = append(pendingCancels, fn)
		}
	}
	clear(s.agentPendingRuns)
	runner := s.agentRunner
	s.agentRunner = nil
	writer := s.agentPtyWriter
	s.agentPtyWriter = nil
	s.agentMu.Unlock()
	for _, fn := range pendingCancels {
		fn()
	}
	if writer != nil {
		writer.close()
	}
	if runner != nil {
		_ = runner.Close()
	}
}

// stopActiveAgentWorkload terminates any running stream process and active PTY
// when the host revokes Agent CLI policy, agent, or workspace mid-session.
func (s *liveSession) stopActiveAgentWorkload() {
	if s == nil {
		return
	}
	s.agentMu.Lock()
	s.agentPtySeq++
	s.agentPtyCutoffEpoch = s.agentPtySeq
	s.agentPtyActiveEpoch = 0
	s.agentPtyReqID = ""
	s.agentPtyAgentID = ""
	s.agentPtyCwd = ""
	s.agentRunGen++
	var pendingCancels []context.CancelFunc
	for _, fn := range s.agentPendingRuns {
		if fn != nil {
			pendingCancels = append(pendingCancels, fn)
		}
	}
	runner := s.agentRunner
	writer := s.agentPtyWriter
	s.agentPtyWriter = nil
	s.agentMu.Unlock()
	for _, fn := range pendingCancels {
		fn()
	}
	if writer != nil {
		writer.close()
	}
	if runner != nil {
		runner.Cancel("")
		_ = runner.ClosePTY()
	}
}

func (s *liveSession) captureAgentRunGen() uint64 {
	s.agentMu.Lock()
	defer s.agentMu.Unlock()
	return s.agentRunGen
}

func (s *liveSession) recordAgentCancelSync(runID string) {
	trimmed := strings.TrimSpace(runID)
	var cancels []context.CancelFunc

	s.agentMu.Lock()
	if trimmed == "" {
		s.agentRunGen++
		for _, fn := range s.agentPendingRuns {
			if fn != nil {
				cancels = append(cancels, fn)
			}
		}
	} else {
		if s.agentCancelledRuns == nil {
			s.agentCancelledRuns = make(map[string]struct{})
		}
		if _, exists := s.agentCancelledRuns[trimmed]; !exists {
			if len(s.agentCancelledOrder) >= agentCancelledRunsCap {
				oldest := s.agentCancelledOrder[0]
				s.agentCancelledOrder = s.agentCancelledOrder[1:]
				delete(s.agentCancelledRuns, oldest)
			}
			s.agentCancelledRuns[trimmed] = struct{}{}
			s.agentCancelledOrder = append(s.agentCancelledOrder, trimmed)
		}
		if fn := s.agentPendingRuns[trimmed]; fn != nil {
			cancels = append(cancels, fn)
		}
	}
	s.agentMu.Unlock()

	for _, fn := range cancels {
		fn()
	}
	if runner := s.ensureAgentRunner(); runner != nil {
		runner.Cancel(trimmed)
	}
}

func (s *liveSession) isAgentRunCancelled(runID string, runGen uint64) bool {
	s.agentMu.Lock()
	defer s.agentMu.Unlock()
	return s.isAgentRunCancelledLocked(runID, runGen)
}

func (s *liveSession) isAgentRunCancelledLocked(runID string, runGen uint64) bool {
	if s.agentClosed || s.agentRunGen != runGen {
		return true
	}
	if trimmed := strings.TrimSpace(runID); trimmed != "" && s.agentCancelledRuns != nil {
		if _, ok := s.agentCancelledRuns[trimmed]; ok {
			return true
		}
	}
	return false
}

// beginAgentPendingRun atomically checks whether runID was cancelled before
// spawn and registers a per-run cancel context so a cancel arriving between
// resolveAgentAndCwd and runner.RunStream immediately aborts before exec.
func (s *liveSession) beginAgentPendingRun(runID string, runGen uint64) (context.Context, func(), bool) {
	runCtx, runCancel := context.WithCancel(s.sessionContext())
	s.agentMu.Lock()
	if s.isAgentRunCancelledLocked(runID, runGen) {
		s.agentMu.Unlock()
		runCancel()
		return nil, nil, false
	}
	if s.agentPendingRuns == nil {
		s.agentPendingRuns = make(map[string]context.CancelFunc)
	}
	s.agentPendingRuns[runID] = runCancel
	s.agentMu.Unlock()

	cleanup := func() {
		runCancel()
		s.agentMu.Lock()
		delete(s.agentPendingRuns, runID)
		s.agentMu.Unlock()
	}
	return runCtx, cleanup, true
}

func (s *liveSession) sendAgentCancelledTurnDone(runID, agentID, conversationID string) {
	s.sendAgentMsg(protocol.AgentMessage{
		Type:    protocol.AgentMsgEvent,
		RunID:   runID,
		AgentID: agentID,
		Event: &protocol.AgentStreamEvent{
			Kind:           protocol.AgentEventTurnDone,
			ConversationID: conversationID,
			Status:         "cancelled",
		},
	})
}

func isBuiltInAgentID(id string) bool {
	switch strings.ToLower(strings.TrimSpace(id)) {
	case agentcli.KindAgy, agentcli.KindCodex, agentcli.KindClaude, agentcli.KindGemini:
		return true
	default:
		return false
	}
}

func (s *liveSession) checkAgentPolicyStillEnabledThrottled(requestID, agentID string) bool {
	s.agentMu.Lock()
	activeAgentID := s.agentPtyAgentID
	activeCwd := s.agentPtyCwd
	s.agentMu.Unlock()
	if strings.TrimSpace(agentID) == "" {
		agentID = activeAgentID
	}
	return s.checkAgentPolicyStillAllowedThrottled(requestID, agentID, activeCwd)
}

func (s *liveSession) checkAgentPolicyStillAllowedThrottled(requestID, agentID, cwd string) bool {
	if s == nil || s.agent == nil {
		return false
	}
	if time.Now().UnixMilli()-s.agentPolicyChkAt.Load() < 1000 {
		return true
	}
	s.agentPolicyChkMu.Lock()
	defer s.agentPolicyChkMu.Unlock()
	nowMs := time.Now().UnixMilli()
	if nowMs-s.agentPolicyChkAt.Load() < 1000 {
		return true
	}
	if !s.checkAgentPolicyStillAllowed(requestID, agentID, cwd) {
		return false
	}
	s.agentPolicyChkAt.Store(nowMs)
	return true
}

func (s *liveSession) checkAgentPolicyStillAllowed(requestID, agentID, cwd string) bool {
	if s == nil || s.agent == nil {
		return false
	}
	policy, err := s.agent.loadAgentCLIPolicy()
	if err != nil {
		s.stopActiveAgentWorkload()
		s.sendAgentError(requestID, "", agentID, "policy_error", err.Error())
		return false
	}
	if !policy.Enabled {
		s.stopActiveAgentWorkload()
		s.sendAgentError(requestID, "", agentID, "disabled", "Remote Agent CLI mode is disabled on this device.")
		return false
	}
	if s.isExternalGuest() && !policy.AllowExternalGuest {
		s.stopActiveAgentWorkload()
		s.sendAgentError(requestID, "", agentID, "disabled", "External guest access to Agent CLI is disabled on this device.")
		return false
	}
	trimmedAgent := strings.ToLower(strings.TrimSpace(agentID))
	if trimmedAgent != "" {
		if cfg, ok := policy.FindAgentConfig(trimmedAgent); ok {
			if !cfg.Enabled {
				s.stopActiveAgentWorkload()
				s.sendAgentError(requestID, "", agentID, "agent_not_allowed", fmt.Sprintf("Agent %s is disabled on this device.", agentID))
				return false
			}
		} else if !isBuiltInAgentID(trimmedAgent) {
			s.stopActiveAgentWorkload()
			s.sendAgentError(requestID, "", agentID, "agent_not_allowed", fmt.Sprintf("Agent %s is no longer allowed on this device.", agentID))
			return false
		}
	}
	if strings.TrimSpace(cwd) != "" {
		if _, err := agentcli.ValidateWorkspaceDir(cwd, policy.AllowedRoots); err != nil {
			s.stopActiveAgentWorkload()
			s.sendAgentError(requestID, "", agentID, agentCLIErrorCode(err), err.Error())
			return false
		}
	}
	return true
}
