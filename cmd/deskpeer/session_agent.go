package main

import (
	"errors"
	"fmt"
	"image"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/pion/webrtc/v4"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/audio"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/terminal"
)

const (
	maxAgentToolOutputBytes = 64 * 1024
	maxDiscardedAgentRuns   = 64
	agentCatalogFallbackDur = 600 * time.Millisecond
	agentPtyResizeDebounce  = 140 * time.Millisecond
)

type agentChatTool struct {
	id       string
	name     string
	summary  string
	output   string
	status   string // "running", "success", "error"
	expanded bool
}

type agentMessageBlock struct {
	kind   string // "text" or "tool"
	text   string
	toolID string
}

type agentChatMessage struct {
	id               string
	runID            string
	role             string // "user", "assistant"
	agentID          string
	agentName        string
	text             string
	thinking         string
	thinkingExpanded bool
	tools            []*agentChatTool
	blocks           []agentMessageBlock
	needTextBreak    bool
	streaming        bool
	model            string
	statusText       string
	errorText        string
	durationMs       int64
	inputTokens      int
	outputTokens     int
}

type sessionAgentState struct {
	active         atomic.Bool
	ready          atomic.Bool
	catalogReqSent atomic.Bool
	ptyOpenSent    atomic.Bool
	refreshPending atomic.Bool

	mu                   sync.Mutex
	catalogLoaded        bool
	catalogFallbackTimer *time.Timer
	viewMode             int // 0=chat stream, 1=raw CLI PTY
	agents               []protocol.AgentDescriptor
	selectedAgentID      string
	selectedMode         string
	allowedRoots         []string
	discoveredWorkspaces []protocol.AgentDiscoveredWorkspace
	canManageRoots       bool
	remoteRootDraft      string
	pendingAuthorizeCwd  string
	currentCwd           string
	browseDir            string
	dirReqID             string
	dirEntries           []protocol.AgentDirEntry
	dirPickerOpen        bool
	historyOpen          bool
	conversationID       string
	recentSessions       []protocol.AgentHistoryItem
	messages             []*agentChatMessage
	activeRunID          string
	discardedRuns        map[string]struct{}
	discardedOrder       []string
	draft                string
	statusBanner         string
	errText              string
	msgSeq               int

	ptyScreen          *terminal.Screen
	ptyReady           bool
	ptyExited          bool
	ptyExitCode        int
	ptyError           string
	ptyDraft           string
	ptyActiveRequestID string
	ptyDesiredCols     int
	ptyDesiredRows     int
	ptySentCols        int
	ptySentRows        int
	ptyResizeTimer     *time.Timer
	ptyResizeDelay     time.Duration

	chatScroll            ui.ScrollState
	ptyScroll             ui.ScrollState
	chatScrollSeq         uint64
	chatScrollAppliedSeq  uint64
	chatForceScrollBottom bool
	ptyScrollSeq          uint64
	ptyScrollAppliedSeq   uint64

	sendFn func(protocol.AgentMessage) error
}

func newSessionAgentState() *sessionAgentState {
	return &sessionAgentState{
		ptyScreen:     terminal.NewScreen(protocol.TerminalDefaultCols, protocol.TerminalDefaultRows),
		discardedRuns: make(map[string]struct{}),
	}
}

func newSessionAgentStateForKind(kind string) *sessionAgentState {
	as := newSessionAgentState()
	if protocol.NormalizeSessionKind(kind) == protocol.SessionKindAgent {
		as.active.Store(true)
	}
	return as
}

func newSessionAudioPlayers(kind string) (audio.Player, audio.Player) {
	if protocol.NormalizeSessionKind(kind) == protocol.SessionKindAgent {
		return nil, nil
	}
	return audio.NewPlayer(), audio.NewPlayer()
}

func (cs *controllerSession) initDesktopBitmap() {
	if cs != nil && !cs.isAgentMode() {
		cs.bitmap = ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 1280, 720)))
	}
}

func (cs *controllerSession) ensureAgentState() *sessionAgentState {
	if cs == nil {
		return nil
	}
	if cs.agent == nil {
		cs.agent = newSessionAgentState()
	}
	return cs.agent
}

func (cs *controllerSession) isAgentMode() bool {
	return cs != nil && cs.agent != nil && cs.agent.active.Load()
}

func (cs *controllerSession) isAgentReady() bool {
	return cs != nil && cs.agent != nil && cs.agent.active.Load() && cs.agent.ready.Load()
}

func (cs *controllerSession) sessionKind() string {
	if cs.isAgentMode() {
		return protocol.SessionKindAgent
	}
	return protocol.SessionKindDesktop
}

func (cs *controllerSession) enableAgentMode() {
	as := cs.ensureAgentState()
	if as == nil {
		return
	}
	as.active.Store(true)
	cs.permissionsMu.Lock()
	cs.permissions = protocol.AgentOnlyPermissions()
	cs.permissionsMu.Unlock()
	cs.audioSystemOn.Store(false)
	cs.audioMicOn.Store(false)
	cs.clipboardSyncEnabled.Store(false)
	cs.scheduleAgentCatalogFallback()
}

func (a *app) selectedSessionKind() string {
	if a != nil && a.connectSessionKind == 1 {
		return protocol.SessionKindAgent
	}
	return protocol.SessionKindDesktop
}

func (a *app) selectedQuickConnectSessionKind() string {
	if a != nil && a.quickConnectSessionKind == 1 {
		return protocol.SessionKindAgent
	}
	return protocol.SessionKindDesktop
}

func (cs *controllerSession) applySessionKindToRequest(kind string, req *protocol.SessionRequestPayload) {
	if cs == nil || req == nil {
		return
	}
	if protocol.NormalizeSessionKind(kind) != protocol.SessionKindAgent {
		return
	}
	cs.enableAgentMode()
	req.SessionKind = protocol.SessionKindAgent
	req.VideoCodecs = nil
	req.VideoCodec = ""
	req.MonitorIndex = nil
	perms := protocol.AgentOnlyPermissions()
	req.RequestedPermissions = &perms
}

// applySessionAcceptPayload applies host accept mode and returns false when an
// older host ignores a requested Agent CLI session (stopping negotiation cleanly).
func (cs *controllerSession) applySessionAcceptPayload(payload protocol.SessionAcceptPayload) bool {
	if cs == nil {
		return false
	}
	acceptedKind := protocol.NormalizeSessionKind(payload.SessionKind)
	if cs.isAgentMode() {
		if acceptedKind != protocol.SessionKindAgent {
			cs.failActiveSession(
				tr("Remote host needs an update to support Remote Agent CLI."),
				tr("Agent CLI unsupported"),
			)
			return false
		}
		cs.enableAgentMode()
		return true
	}
	if acceptedKind == protocol.SessionKindAgent {
		cs.enableAgentMode()
		return true
	}
	if payload.Headless {
		cs.enableHeadlessMode("")
	}
	return true
}

func (cs *controllerSession) applyConnectedStatus() {
	if cs == nil || cs.app == nil || cs.app.session != cs {
		return
	}
	if cs.isAgentMode() {
		if !cs.isAgentReady() {
			cs.status = tr("Connected; loading remote Agent CLI catalog…")
		}
		return
	}
	if cs.isHeadlessMode() {
		if !cs.isHeadlessReady() {
			cs.status = "Connected; starting remote shell…"
		}
		return
	}
	if !strings.Contains(cs.status, "fps") {
		cs.status = "Connected; waiting for screen…"
	}
}

func (cs *controllerSession) bindAgentChannel() {
	if cs == nil || cs.channels.Agent == nil {
		return
	}
	dc := cs.channels.Agent
	dc.OnOpen(func() {
		if cs.isAgentMode() {
			// Host pushes the initial catalog on DataChannel open; wait briefly
			// before issuing a fallback request to avoid duplicate scans.
			cs.scheduleAgentCatalogFallback()
		}
	})
	dc.OnClose(func() {
		cs.handleAgentChannelClosed()
	})
	dc.OnMessage(func(msg webrtc.DataChannelMessage) {
		cs.handleAgentMessage(msg.Data)
	})
}

func (cs *controllerSession) handleAgentChannelClosed() {
	as := cs.ensureAgentState()
	if as == nil {
		return
	}
	as.ptyOpenSent.Store(false)
	as.catalogReqSent.Store(false)
	as.mu.Lock()
	if as.catalogFallbackTimer != nil {
		as.catalogFallbackTimer.Stop()
		as.catalogFallbackTimer = nil
	}
	if as.ptyResizeTimer != nil {
		as.ptyResizeTimer.Stop()
		as.ptyResizeTimer = nil
	}
	as.ptyReady = false
	as.ptyActiveRequestID = ""
	if as.activeRunID != "" {
		runID := as.activeRunID
		as.discardRunLocked(runID)
		if m := as.findMessageByRunLocked(runID); m != nil {
			m.streaming = false
			if m.errorText == "" {
				m.errorText = tr("Agent channel is not open. Wait for the connection to recover or reconnect.")
			}
			settleRunningToolsLocked(m, "error")
		}
		as.activeRunID = ""
		as.statusBanner = ""
	}
	as.mu.Unlock()
	if !cs.closed.Load() {
		cs.updateSessionUI(func() {})
	}
}

func (cs *controllerSession) cleanupAgentTimers() {
	if cs == nil || cs.agent == nil {
		return
	}
	as := cs.agent
	as.mu.Lock()
	if as.catalogFallbackTimer != nil {
		as.catalogFallbackTimer.Stop()
		as.catalogFallbackTimer = nil
	}
	if as.ptyResizeTimer != nil {
		as.ptyResizeTimer.Stop()
		as.ptyResizeTimer = nil
	}
	as.mu.Unlock()
}

func (cs *controllerSession) handleAgentModeControl(message protocol.ControlMessage) {
	if message.Enabled != nil && *message.Enabled {
		cs.enableAgentMode()
		cs.updateSessionUI(func() {
			if cs.status == "" || strings.Contains(cs.status, "waiting for screen") {
				cs.status = tr("Remote Agent CLI")
			}
		})
	}
}

func (cs *controllerSession) agentChannelReady(sendFn func(protocol.AgentMessage) error) bool {
	if sendFn != nil {
		return true
	}
	return cs != nil && cs.channels.Agent != nil && cs.channels.Agent.ReadyState() == webrtc.DataChannelStateOpen
}

func (cs *controllerSession) validateAgentMsgWire(msg protocol.AgentMessage, sendFn func(protocol.AgentMessage) error) ([]byte, error) {
	wire, err := protocol.MarshalAgentMessage(msg)
	if err != nil {
		return nil, errors.New(tr("Message exceeds the maximum size (58 KiB). Shorten it and try again."))
	}
	if !cs.agentChannelReady(sendFn) {
		return nil, errors.New(tr("Agent channel is not open. Wait for the connection to recover or reconnect."))
	}
	return wire, nil
}

func (cs *controllerSession) sendAgentMsg(msg protocol.AgentMessage) error {
	as := cs.ensureAgentState()
	if as == nil {
		return errors.New(tr("Agent session is not initialized."))
	}
	as.mu.Lock()
	sendFn := as.sendFn
	as.mu.Unlock()
	wire, err := cs.validateAgentMsgWire(msg, sendFn)
	if err != nil {
		return err
	}
	if sendFn != nil {
		return sendFn(msg)
	}
	return cs.channels.Agent.SendText(string(wire))
}

func (cs *controllerSession) scheduleAgentCatalogFallback() {
	as := cs.ensureAgentState()
	if as == nil {
		return
	}
	as.mu.Lock()
	sendFn := as.sendFn
	loaded := as.catalogLoaded
	if loaded || !cs.agentChannelReady(sendFn) {
		as.mu.Unlock()
		return
	}
	if as.catalogFallbackTimer != nil {
		as.mu.Unlock()
		return
	}
	as.catalogFallbackTimer = time.AfterFunc(agentCatalogFallbackDur, func() {
		if cs.closed.Load() {
			return
		}
		as.mu.Lock()
		as.catalogFallbackTimer = nil
		alreadyLoaded := as.catalogLoaded
		as.mu.Unlock()
		if !alreadyLoaded {
			cs.requestAgentCatalog()
		}
	})
	as.mu.Unlock()
}

func (cs *controllerSession) requestAgentCatalog() {
	as := cs.ensureAgentState()
	if as == nil {
		return
	}
	as.mu.Lock()
	sendFn := as.sendFn
	as.mu.Unlock()
	if !cs.agentChannelReady(sendFn) {
		return
	}
	if !as.catalogReqSent.CompareAndSwap(false, true) {
		return
	}
	if err := cs.sendAgentMsg(protocol.AgentMessage{
		Type:      protocol.AgentMsgCatalog,
		RequestID: protocol.NewID(),
	}); err != nil {
		as.catalogReqSent.Store(false)
	}
}

func (cs *controllerSession) refreshAgentCatalog() {
	as := cs.ensureAgentState()
	if as == nil {
		return
	}
	as.mu.Lock()
	as.statusBanner = tr("Refreshing remote Agent CLI catalog…")
	as.errText = ""
	as.mu.Unlock()
	cs.updateSessionUI(func() {})
	if err := cs.sendAgentMsg(protocol.AgentMessage{
		Type:      protocol.AgentMsgCatalog,
		RequestID: protocol.NewID(),
		Refresh:   true,
	}); err != nil {
		as.mu.Lock()
		as.statusBanner = ""
		as.errText = err.Error()
		as.mu.Unlock()
		cs.updateSessionUI(func() {})
	}
}

func (cs *controllerSession) scheduleAgentUIRefresh() {
	as := cs.ensureAgentState()
	if as == nil {
		return
	}
	if !as.refreshPending.CompareAndSwap(false, true) {
		return
	}
	time.AfterFunc(33*time.Millisecond, func() {
		as.refreshPending.Store(false)
		if cs.closed.Load() {
			return
		}
		cs.updateSessionUI(func() {})
	})
}

func (cs *controllerSession) handleAgentMessage(raw []byte) {
	as := cs.ensureAgentState()
	if as == nil {
		return
	}
	msg, err := protocol.UnmarshalAgentMessage(raw)
	if err != nil {
		return
	}
	as.active.Store(true)

	switch msg.Type {
	case protocol.AgentMsgCatalog:
		cs.handleAgentCatalog(msg.Catalog)
	case protocol.AgentMsgDirs:
		as.mu.Lock()
		if msg.RequestID != "" && as.dirReqID != "" && msg.RequestID != as.dirReqID {
			as.mu.Unlock()
			return
		}
		if strings.TrimSpace(msg.Cwd) != "" {
			as.browseDir = msg.Cwd
		}
		as.dirEntries = append([]protocol.AgentDirEntry(nil), msg.Dirs...)
		as.errText = ""
		as.mu.Unlock()
		cs.updateSessionUI(func() {})
	case protocol.AgentMsgHistory:
		as.mu.Lock()
		as.recentSessions = append([]protocol.AgentHistoryItem(nil), msg.Sessions...)
		as.mu.Unlock()
		cs.updateSessionUI(func() {})
	case protocol.AgentMsgEvent:
		cs.handleAgentStreamEvent(msg.RunID, msg.Event)
	case protocol.AgentMsgPtyReady:
		var needResize bool
		var targetCols, targetRows int
		as.mu.Lock()
		if msg.RequestID != "" && as.ptyActiveRequestID != "" && msg.RequestID != as.ptyActiveRequestID {
			as.mu.Unlock()
			return
		}
		as.ptyReady = true
		as.ptyExited = false
		as.ptyError = ""
		if msg.Cols > 0 && msg.Rows > 0 {
			as.ptySentCols, as.ptySentRows = protocol.ClampTerminalSize(msg.Cols, msg.Rows)
		}
		if as.ptyDesiredCols > 0 && as.ptyDesiredRows > 0 &&
			(as.ptyDesiredCols != as.ptySentCols || as.ptyDesiredRows != as.ptySentRows) {
			needResize = true
			targetCols, targetRows = as.ptyDesiredCols, as.ptyDesiredRows
		}
		if strings.TrimSpace(msg.ConversationID) != "" {
			as.conversationID = strings.TrimSpace(msg.ConversationID)
		}
		as.mu.Unlock()
		as.ready.Store(true)
		if needResize {
			cs.scheduleAgentPtyResize(targetCols, targetRows)
		}
		cs.updateSessionUI(func() {})
	case protocol.AgentMsgPtyOutput:
		if !as.ptyOpenSent.Load() {
			return
		}
		as.mu.Lock()
		stale := msg.RequestID != "" && as.ptyActiveRequestID != "" && msg.RequestID != as.ptyActiveRequestID
		as.mu.Unlock()
		if stale {
			return
		}
		data, err := protocol.DecodeAgentPtyData(msg.Data)
		if err != nil || len(data) == 0 {
			return
		}
		as.ptyScreen.Write(data)
		as.mu.Lock()
		as.ptyReady = true
		as.ptyScrollSeq++
		as.mu.Unlock()
		as.ready.Store(true)
		cs.scheduleAgentUIRefresh()
	case protocol.AgentMsgPtyExit:
		as.mu.Lock()
		if msg.RequestID != "" && as.ptyActiveRequestID != "" && msg.RequestID != as.ptyActiveRequestID {
			as.mu.Unlock()
			return
		}
		as.ptyReady = false
		as.ptyExited = true
		as.ptyExitCode = msg.ExitCode
		if as.ptyResizeTimer != nil {
			as.ptyResizeTimer.Stop()
			as.ptyResizeTimer = nil
		}
		as.ptyScrollSeq++
		as.mu.Unlock()
		as.ptyOpenSent.Store(false)
		as.ptyScreen.Write([]byte(fmt.Sprintf("\r\n[%s: %d]\r\n", tr("Agent exited"), msg.ExitCode)))
		cs.updateSessionUI(func() {})
	case protocol.AgentMsgError:
		cs.handleAgentErrorMsg(msg)
	}
}

func (cs *controllerSession) handleAgentCatalog(cat *protocol.AgentCatalog) {
	as := cs.ensureAgentState()
	if as == nil || cat == nil {
		return
	}
	var openPTY bool
	var reopenPTY bool
	var closePTY bool
	var statusTitle string

	as.mu.Lock()
	if as.catalogFallbackTimer != nil {
		as.catalogFallbackTimer.Stop()
		as.catalogFallbackTimer = nil
	}
	prevRoots := append([]string(nil), as.allowedRoots...)
	as.catalogLoaded = true
	as.catalogReqSent.Store(true)
	as.agents = append([]protocol.AgentDescriptor(nil), cat.Agents...)
	as.allowedRoots = append([]string(nil), cat.AllowedRoots...)
	as.discoveredWorkspaces = append([]protocol.AgentDiscoveredWorkspace(nil), cat.DiscoveredWorkspaces...)
	as.canManageRoots = cat.CanManageRoots
	as.recentSessions = append([]protocol.AgentHistoryItem(nil), cat.RecentSessions...)
	as.errText = ""
	as.statusBanner = ""

	selected := findSelectableAgentDescriptor(as.agents, as.selectedAgentID)
	if selected == nil {
		selected = findSelectableAgentDescriptor(as.agents, cat.DefaultAgentID)
	}
	if selected == nil {
		for i := range as.agents {
			if agentDescriptorSelectable(as.agents[i]) {
				selected = &as.agents[i]
				break
			}
		}
	}
	if selected == nil && len(as.agents) > 0 {
		selected = &as.agents[0]
	}
	if selected != nil {
		as.selectedAgentID = selected.ID
		as.selectedMode = resolveAgentMode(*selected, as.selectedMode)
		statusTitle = selected.Name
		if !selected.SupportsStream && selected.SupportsPty && agentDescriptorSelectable(*selected) {
			as.viewMode = 1
			openPTY = true
		} else if as.viewMode == 1 && !selected.SupportsPty && selected.SupportsStream {
			as.viewMode = 0
			closePTY = true
		}
	} else {
		as.selectedAgentID = ""
		as.selectedMode = ""
	}
	if len(as.allowedRoots) == 0 {
		as.currentCwd = ""
		as.browseDir = ""
		as.dirEntries = nil
	} else {
		if matched := matchAuthorizedRoot(as.pendingAuthorizeCwd, prevRoots, as.allowedRoots); matched != "" {
			as.pendingAuthorizeCwd = ""
			as.remoteRootDraft = ""
			cwdChanged := as.currentCwd != matched
			as.currentCwd = matched
			as.browseDir = matched
			as.dirEntries = nil
			as.dirPickerOpen = false
			if cwdChanged {
				as.conversationID = ""
				if as.viewMode == 1 {
					reopenPTY = true
				}
			}
		}
		if strings.TrimSpace(as.currentCwd) == "" || !uibridge.IsPathWithinAnyRoot(as.currentCwd, as.allowedRoots) {
			defCwd := strings.TrimSpace(cat.DefaultCwd)
			if defCwd != "" && uibridge.IsPathWithinAnyRoot(defCwd, as.allowedRoots) {
				as.currentCwd = defCwd
			} else {
				as.currentCwd = as.allowedRoots[0]
			}
		}
		if strings.TrimSpace(as.browseDir) != "" && !uibridge.IsPathWithinAnyRoot(as.browseDir, as.allowedRoots) {
			as.browseDir = as.currentCwd
			as.dirEntries = nil
		}
	}
	as.mu.Unlock()

	as.ready.Store(true)
	if closePTY {
		cs.closeAgentPTY()
	} else if reopenPTY {
		cs.restartAgentPTY()
	} else if openPTY {
		cs.openAgentPTY()
	}
	cs.updateSessionUI(func() {
		if statusTitle != "" {
			cs.status = "Agent CLI · " + statusTitle
		} else {
			cs.status = tr("Remote Agent CLI")
		}
	})
}

func (cs *controllerSession) handleAgentErrorMsg(msg protocol.AgentMessage) {
	as := cs.ensureAgentState()
	if as == nil {
		return
	}
	errText := strings.TrimSpace(msg.Error)
	if errText == "" {
		errText = tr("Remote Agent CLI reported an error.")
	}
	targetRunID := strings.TrimSpace(msg.RunID)
	as.mu.Lock()
	if targetRunID != "" && as.isRunDiscardedLocked(targetRunID) {
		as.mu.Unlock()
		return
	}
	as.errText = errText
	as.statusBanner = ""
	if targetRunID == "" {
		as.pendingAuthorizeCwd = ""
	}
	if as.viewMode == 1 && targetRunID == "" {
		reqID := strings.TrimSpace(msg.RequestID)
		errCode := strings.ToLower(strings.TrimSpace(msg.ErrorCode))
		isPtyErr := (reqID != "" && reqID == as.ptyActiveRequestID) ||
			(!as.ptyReady && as.ptyOpenSent.Load() && reqID == "") ||
			strings.Contains(errCode, "pty")
		if isPtyErr {
			as.ptyError = errText
			as.ptyReady = false
			as.ptyActiveRequestID = ""
			as.ptyOpenSent.Store(false)
			if as.ptyResizeTimer != nil {
				as.ptyResizeTimer.Stop()
				as.ptyResizeTimer = nil
			}
		}
	}
	if targetRunID != "" {
		if m := as.findMessageByRunLocked(targetRunID); m != nil {
			m.streaming = false
			m.errorText = errText
			settleRunningToolsLocked(m, "error")
		}
		if targetRunID == as.activeRunID {
			as.activeRunID = ""
		}
	}
	as.mu.Unlock()
	as.ready.Store(true)
	cs.updateSessionUI(func() {})
}
