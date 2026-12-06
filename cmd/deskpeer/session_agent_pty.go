package main

import (
	"path/filepath"
	"strings"
	"time"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/clipboard"
	"syngnat.top/deskpeer/internal/protocol"
)

func (cs *controllerSession) switchAgentViewMode(nextMode int) {
	as := cs.ensureAgentState()
	if as == nil {
		return
	}
	if nextMode != 1 {
		nextMode = 0
	}
	var cancelRunID string
	as.mu.Lock()
	if as.viewMode == nextMode {
		as.mu.Unlock()
		return
	}
	desc := findAgentDescriptor(as.agents, as.selectedAgentID)
	if nextMode == 0 && desc != nil && !desc.SupportsStream {
		as.errText = tr("This Agent CLI only supports Raw CLI Terminal mode.")
		as.mu.Unlock()
		cs.updateSessionUI(func() {})
		return
	}
	if nextMode == 1 && desc != nil && !desc.SupportsPty {
		as.errText = tr("This Agent CLI only supports Chat Stream mode.")
		as.mu.Unlock()
		cs.updateSessionUI(func() {})
		return
	}
	if nextMode == 1 {
		cancelRunID = as.discardActiveRunLocked()
	}
	as.viewMode = nextMode
	as.errText = ""
	as.mu.Unlock()

	if cancelRunID != "" {
		_ = cs.sendAgentMsg(protocol.AgentMessage{Type: protocol.AgentMsgCancel, RunID: cancelRunID})
	}
	if nextMode == 1 {
		cs.openAgentPTY()
	} else {
		cs.closeAgentPTY()
	}
	cs.updateSessionUI(func() {})
}

func (cs *controllerSession) openAgentPTY() {
	as := cs.ensureAgentState()
	if as == nil {
		return
	}
	as.mu.Lock()
	agentID := as.selectedAgentID
	cwd := as.currentCwd
	convID := as.conversationID
	sendFn := as.sendFn
	as.mu.Unlock()

	if agentID == "" {
		return
	}
	if !cs.agentChannelReady(sendFn) {
		return
	}
	if !as.ptyOpenSent.CompareAndSwap(false, true) {
		return
	}
	as.mu.Lock()
	as.ptyExited = false
	as.ptyError = ""
	as.mu.Unlock()
	if err := cs.sendAgentMsg(protocol.AgentMessage{
		Type:           protocol.AgentMsgPtyOpen,
		AgentID:        agentID,
		Cwd:            cwd,
		ConversationID: convID,
		Cols:           protocol.TerminalDefaultCols,
		Rows:           protocol.TerminalDefaultRows,
	}); err != nil {
		as.ptyOpenSent.Store(false)
		as.mu.Lock()
		as.ptyError = err.Error()
		as.mu.Unlock()
	}
}

func (cs *controllerSession) closeAgentPTY() {
	as := cs.ensureAgentState()
	if as == nil {
		return
	}
	if !as.ptyOpenSent.Swap(false) {
		return
	}
	_ = cs.sendAgentMsg(protocol.AgentMessage{Type: protocol.AgentMsgPtyClose})
}

func (cs *controllerSession) restartAgentPTY() {
	as := cs.ensureAgentState()
	if as == nil {
		return
	}
	cs.closeAgentPTY()
	as.ptyScreen.Clear()
	cs.openAgentPTY()
	cs.updateSessionUI(func() {})
}

func (cs *controllerSession) sendAgentPtyBytes(raw []byte) {
	if cs == nil || len(raw) == 0 {
		return
	}
	for len(raw) > 0 {
		n := len(raw)
		if n > protocol.AgentMaxPtyChunk {
			n = protocol.AgentMaxPtyChunk
		}
		chunk := raw[:n]
		raw = raw[n:]
		if err := cs.sendAgentMsg(protocol.AgentMessage{
			Type: protocol.AgentMsgPtyInput,
			Data: protocol.EncodeAgentPtyData(chunk),
		}); err != nil {
			as := cs.ensureAgentState()
			if as != nil {
				as.mu.Lock()
				as.ptyError = err.Error()
				as.mu.Unlock()
				cs.updateSessionUI(func() {})
			}
			return
		}
	}
}

func (cs *controllerSession) sendAgentPtySpecialKey(key string) {
	if seq, ok := terminalSpecialKeySeq[key]; ok {
		cs.sendAgentPtyBytes([]byte(seq))
	}
}

func (cs *controllerSession) setAgentPtyDraft(val string) {
	as := cs.ensureAgentState()
	if as == nil {
		return
	}
	as.mu.Lock()
	as.ptyDraft = val
	as.mu.Unlock()
}

func (cs *controllerSession) submitAgentPtyDraft() {
	as := cs.ensureAgentState()
	if as == nil {
		return
	}
	as.mu.Lock()
	cmd := as.ptyDraft
	as.ptyDraft = ""
	as.mu.Unlock()
	cs.sendAgentPtyBytes([]byte(cmd + "\r"))
	cs.updateSessionUI(func() {})
}

func (cs *controllerSession) pasteToAgentPty() {
	kind, data, err := clipboard.New().Read()
	if err != nil || kind != clipboard.KindText || len(data) == 0 {
		return
	}
	cs.sendAgentPtyBytes(data)
}

func (cs *controllerSession) clearAgentPtyScreen() {
	as := cs.ensureAgentState()
	if as == nil {
		return
	}
	as.ptyScreen.Clear()
	cs.updateSessionUI(func() {})
}

func (cs *controllerSession) agentSnapshot() uibridge.AgentSessionState {
	if cs == nil || cs.agent == nil || !cs.agent.active.Load() {
		return uibridge.AgentSessionState{}
	}
	as := cs.agent
	ptyLines, _, _, _, _, ptyTitle := as.ptyScreen.Snapshot()
	if len(ptyLines) > 400 {
		ptyLines = ptyLines[len(ptyLines)-400:]
	}

	as.mu.Lock()
	defer as.mu.Unlock()

	agents := make([]uibridge.AgentOption, 0, len(as.agents))
	for _, a := range as.agents {
		agents = append(agents, uibridge.AgentOption{
			ID:             a.ID,
			Name:           a.Name,
			Kind:           a.Kind,
			Version:        a.Version,
			Available:      a.Available,
			SupportsStream: a.SupportsStream,
			SupportsPty:    a.SupportsPty,
			Modes:          append([]string(nil), a.Modes...),
			DefaultMode:    a.DefaultMode,
		})
	}
	dirs := make([]uibridge.AgentDirItem, 0, len(as.dirEntries))
	for _, d := range as.dirEntries {
		dirs = append(dirs, uibridge.AgentDirItem{
			Name:        d.Name,
			Path:        d.Path,
			HasChildren: d.HasChildren,
		})
	}
	hist := make([]uibridge.AgentHistoryOption, 0, len(as.recentSessions))
	for _, h := range as.recentSessions {
		lbl := ""
		if h.UpdatedAt > 0 {
			lbl = time.Unix(h.UpdatedAt, 0).Local().Format("01-02 15:04")
		}
		hist = append(hist, uibridge.AgentHistoryOption{
			AgentID:        h.AgentID,
			Cwd:            h.Cwd,
			ConversationID: h.ConversationID,
			Title:          h.Title,
			UpdatedLabel:   lbl,
		})
	}
	msgs := make([]uibridge.AgentChatMessageState, 0, len(as.messages))
	for _, m := range as.messages {
		tools := make([]uibridge.AgentToolCardState, 0, len(m.tools))
		for _, tc := range m.tools {
			tools = append(tools, uibridge.AgentToolCardState{
				ID:       tc.id,
				Name:     tc.name,
				Summary:  tc.summary,
				Output:   tc.output,
				Status:   tc.status,
				Expanded: tc.expanded,
			})
		}
		msgs = append(msgs, uibridge.AgentChatMessageState{
			ID:               m.id,
			Role:             m.role,
			Text:             m.text,
			Thinking:         m.thinking,
			ThinkingExpanded: m.thinkingExpanded,
			Tools:            tools,
			Streaming:        m.streaming,
			Model:            m.model,
			StatusText:       m.statusText,
			ErrorText:        m.errorText,
			DurationMs:       m.durationMs,
			InputTokens:      m.inputTokens,
			OutputTokens:     m.outputTokens,
		})
	}
	return uibridge.AgentSessionState{
		Active:          true,
		Ready:           as.ready.Load(),
		ViewMode:        as.viewMode,
		Agents:          agents,
		SelectedAgentID: as.selectedAgentID,
		SelectedMode:    as.selectedMode,
		AllowedRoots:    append([]string(nil), as.allowedRoots...),
		CurrentCwd:      as.currentCwd,
		BrowseDir:       as.browseDir,
		DirEntries:      dirs,
		DirPickerOpen:   as.dirPickerOpen,
		HistoryOpen:     as.historyOpen,
		ConversationID:  as.conversationID,
		RecentSessions:  hist,
		Messages:        msgs,
		Draft:           as.draft,
		Running:         as.activeRunID != "",
		StatusBanner:    as.statusBanner,
		ErrorText:       as.errText,
		PtyReady:        as.ptyReady,
		PtyTitle:        ptyTitle,
		PtyLines:        ptyLines,
		PtyDraft:        as.ptyDraft,
		PtyExited:       as.ptyExited,
		PtyExitCode:     as.ptyExitCode,
		PtyError:        as.ptyError,
	}
}

func (a *app) buildN4AgentSessionActions(cs *controllerSession) uibridge.AgentSessionActions {
	return uibridge.AgentSessionActions{
		SelectAgent:     func(id string) { cs.selectAgent(id) },
		SelectMode:      func(m string) { cs.selectAgentMode(m) },
		SwitchViewMode:  func(m int) { cs.switchAgentViewMode(m) },
		ToggleDirPicker: func() { cs.toggleAgentDirPicker() },
		SelectCwd:       func(p string) { cs.selectAgentCwd(p) },
		BrowseSubdir:    func(p string) { cs.browseAgentSubdirs(p) },
		ToggleHistory:   func() { cs.toggleAgentHistory() },
		SelectHistory:   func(id string) { cs.selectAgentHistory(id) },
		NewChat:         func() { cs.startNewAgentChat() },
		ChangeDraft:     func(v string) { cs.setAgentDraft(v) },
		SendPrompt:      func() { cs.sendAgentPrompt() },
		CancelRun:       func() { cs.cancelAgentRun() },
		ToggleToolCard:  func(mid, tid string) { cs.toggleAgentToolCard(mid, tid) },
		ToggleThinking:  func(mid string) { cs.toggleAgentThinking(mid) },
		CopyText:        func(txt string) { cs.copyAgentText(txt) },
		ChangePtyDraft:  func(v string) { cs.setAgentPtyDraft(v) },
		SubmitPtyDraft:  func() { cs.submitAgentPtyDraft() },
		SendPtyKey:      func(k string) { cs.sendAgentPtySpecialKey(k) },
		PastePty:        func() { cs.pasteToAgentPty() },
		ClearPty:        func() { cs.clearAgentPtyScreen() },
		RestartPty:      func() { cs.restartAgentPTY() },
	}
}

func formatAgentCwdShort(cwd string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(cwd), `/\`)
	if trimmed == "" {
		return tr("Select workspace")
	}
	base := filepath.Base(trimmed)
	if base == "" || base == "." || base == string(filepath.Separator) {
		return trimmed
	}
	return base
}

func (cs *controllerSession) toggleAgentDirPicker() {
	as := cs.ensureAgentState()
	if as == nil {
		return
	}
	var browse string
	as.mu.Lock()
	as.dirPickerOpen = !as.dirPickerOpen
	if as.dirPickerOpen {
		as.historyOpen = false
		if as.browseDir == "" {
			if as.currentCwd != "" {
				as.browseDir = as.currentCwd
			} else if len(as.allowedRoots) > 0 {
				as.browseDir = as.allowedRoots[0]
			}
		}
		browse = as.browseDir
	}
	as.mu.Unlock()
	if browse != "" {
		cs.browseAgentSubdirs(browse)
	} else {
		cs.updateSessionUI(func() {})
	}
}

func (cs *controllerSession) browseAgentSubdirs(dir string) {
	as := cs.ensureAgentState()
	if as == nil || strings.TrimSpace(dir) == "" {
		return
	}
	as.mu.Lock()
	as.browseDir = strings.TrimSpace(dir)
	as.mu.Unlock()
	_ = cs.sendAgentMsg(protocol.AgentMessage{
		Type:      protocol.AgentMsgListDirs,
		RequestID: protocol.NewID(),
		Cwd:       strings.TrimSpace(dir),
	})
	cs.updateSessionUI(func() {})
}

func (cs *controllerSession) selectAgentCwd(path string) {
	as := cs.ensureAgentState()
	if as == nil || strings.TrimSpace(path) == "" {
		return
	}
	var cancelRunID string
	var reopenPTY bool
	as.mu.Lock()
	trimmed := strings.TrimSpace(path)
	changed := as.currentCwd != trimmed
	as.currentCwd = trimmed
	as.dirPickerOpen = false
	if changed {
		cancelRunID = as.discardActiveRunLocked()
		as.conversationID = ""
		reopenPTY = as.viewMode == 1
	}
	as.mu.Unlock()
	if cancelRunID != "" {
		_ = cs.sendAgentMsg(protocol.AgentMessage{Type: protocol.AgentMsgCancel, RunID: cancelRunID})
	}
	if reopenPTY {
		cs.restartAgentPTY()
		return
	}
	cs.updateSessionUI(func() {})
}

func (cs *controllerSession) toggleAgentHistory() {
	as := cs.ensureAgentState()
	if as == nil {
		return
	}
	var open bool
	as.mu.Lock()
	as.historyOpen = !as.historyOpen
	open = as.historyOpen
	if open {
		as.dirPickerOpen = false
	}
	as.mu.Unlock()
	if open {
		_ = cs.sendAgentMsg(protocol.AgentMessage{
			Type:      protocol.AgentMsgHistoryList,
			RequestID: protocol.NewID(),
		})
	}
	cs.updateSessionUI(func() {})
}

func (cs *controllerSession) selectAgentHistory(convID string) {
	as := cs.ensureAgentState()
	if as == nil || strings.TrimSpace(convID) == "" {
		return
	}
	var cancelRunID string
	var reopenPTY bool
	var closePTY bool
	as.mu.Lock()
	for _, h := range as.recentSessions {
		if h.ConversationID == convID {
			cancelRunID = as.discardActiveRunLocked()
			as.discardVisibleRunsLocked()
			if h.AgentID != "" {
				as.selectedAgentID = h.AgentID
			}
			if h.Cwd != "" {
				as.currentCwd = h.Cwd
			}
			if desc := findAgentDescriptor(as.agents, as.selectedAgentID); desc != nil {
				as.selectedMode = resolveAgentMode(*desc, "")
				if !desc.SupportsStream && desc.SupportsPty {
					as.viewMode = 1
					reopenPTY = true
				} else if !desc.SupportsPty && desc.SupportsStream && as.viewMode == 1 {
					as.viewMode = 0
					closePTY = true
				} else if as.viewMode == 1 {
					reopenPTY = true
				}
			} else if as.viewMode == 1 {
				reopenPTY = true
			}
			as.conversationID = h.ConversationID
			title := strings.TrimSpace(h.Title)
			if title == "" {
				title = h.ConversationID
			}
			as.messages = nil
			as.errText = ""
			as.statusBanner = trf("Resuming session: %s", title)
			as.historyOpen = false
			break
		}
	}
	as.mu.Unlock()
	if cancelRunID != "" {
		_ = cs.sendAgentMsg(protocol.AgentMessage{Type: protocol.AgentMsgCancel, RunID: cancelRunID})
	}
	if closePTY {
		cs.closeAgentPTY()
		cs.updateSessionUI(func() {})
		return
	}
	if reopenPTY {
		cs.restartAgentPTY()
		return
	}
	cs.updateSessionUI(func() {})
}

func (cs *controllerSession) startNewAgentChat() {
	as := cs.ensureAgentState()
	if as == nil {
		return
	}
	as.mu.Lock()
	cancelRunID := as.discardActiveRunLocked()
	as.discardVisibleRunsLocked()
	inPTY := as.viewMode == 1
	as.conversationID = ""
	as.messages = nil
	as.statusBanner = ""
	as.errText = ""
	as.historyOpen = false
	as.mu.Unlock()
	if cancelRunID != "" {
		_ = cs.sendAgentMsg(protocol.AgentMessage{Type: protocol.AgentMsgCancel, RunID: cancelRunID})
	}
	if inPTY {
		cs.restartAgentPTY()
		return
	}
	cs.updateSessionUI(func() {})
}
