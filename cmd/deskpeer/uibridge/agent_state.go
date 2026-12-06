package uibridge

// AgentCLISettingsItem represents one built-in or custom Agent CLI on this host.
type AgentCLISettingsItem struct {
	ID             string
	Name           string
	Kind           string
	BinaryPath     string
	Version        string
	Detected       bool
	Enabled        bool
	Custom         bool
	SupportsStream bool
	SupportsPty    bool
	Mode           string
}

// AgentCLISettingsState holds the host-side Remote Agent CLI policy & discovery UI snapshot.
type AgentCLISettingsState struct {
	Enabled            bool
	AllowExternalGuest bool
	Detecting          bool
	Agents             []AgentCLISettingsItem
	AllowedRoots       []string
	AddFormOpen        bool
	DraftName          string
	DraftBinary        string
	DraftMode          int // 0=pty_only, 1=prompt_flag
	DraftPromptArgs    string
	DraftPtyArgs       string
	Status             string
	Error              string
}

// AgentCLISettingsActions exposes callbacks for the host Remote Agent CLI settings card.
type AgentCLISettingsActions struct {
	SetEnabled            func(bool)
	SetAllowExternalGuest func(bool)
	Redetect              func()
	ToggleAgent           func(id string, on bool)
	RemoveCustomAgent     func(id string)
	SetAddFormOpen        func(bool)
	SetDraftName          func(string)
	SetDraftBinary        func(string)
	SetDraftMode          func(int)
	SetDraftPromptArgs    func(string)
	SetDraftPtyArgs       func(string)
	AddCustomAgent        func()
	PickAllowedDir        func()
	RemoveAllowedDir      func(path string)
}

func (a AgentCLISettingsActions) safe() AgentCLISettingsActions {
	out := a
	if out.SetEnabled == nil {
		out.SetEnabled = func(bool) {}
	}
	if out.SetAllowExternalGuest == nil {
		out.SetAllowExternalGuest = func(bool) {}
	}
	if out.Redetect == nil {
		out.Redetect = func() {}
	}
	if out.ToggleAgent == nil {
		out.ToggleAgent = func(string, bool) {}
	}
	if out.RemoveCustomAgent == nil {
		out.RemoveCustomAgent = func(string) {}
	}
	if out.SetAddFormOpen == nil {
		out.SetAddFormOpen = func(bool) {}
	}
	if out.SetDraftName == nil {
		out.SetDraftName = func(string) {}
	}
	if out.SetDraftBinary == nil {
		out.SetDraftBinary = func(string) {}
	}
	if out.SetDraftMode == nil {
		out.SetDraftMode = func(int) {}
	}
	if out.SetDraftPromptArgs == nil {
		out.SetDraftPromptArgs = func(string) {}
	}
	if out.SetDraftPtyArgs == nil {
		out.SetDraftPtyArgs = func(string) {}
	}
	if out.AddCustomAgent == nil {
		out.AddCustomAgent = func() {}
	}
	if out.PickAllowedDir == nil {
		out.PickAllowedDir = func() {}
	}
	if out.RemoveAllowedDir == nil {
		out.RemoveAllowedDir = func(string) {}
	}
	return out
}

// AgentOption describes one whitelisted remote Agent CLI selectable in a session.
type AgentOption struct {
	ID             string
	Name           string
	Kind           string
	Version        string
	Available      bool
	SupportsStream bool
	SupportsPty    bool
	Modes          []string
	DefaultMode    string
}

// AgentDirItem represents an allowed root or immediate subdirectory returned by the host.
type AgentDirItem struct {
	Name        string
	Path        string
	HasChildren bool
}

// AgentHistoryOption describes one host-local resumable Agent conversation.
type AgentHistoryOption struct {
	AgentID        string
	Cwd            string
	ConversationID string
	Title          string
	UpdatedLabel   string
}

// AgentToolCardState describes a single tool call inside an assistant turn.
type AgentToolCardState struct {
	ID       string
	Name     string
	Summary  string
	Output   string
	Status   string // "running", "success", "error"
	Expanded bool
}

// AgentChatMessageState describes one user or assistant message in the chat timeline.
type AgentChatMessageState struct {
	ID               string
	Role             string // "user" or "assistant"
	Text             string
	Thinking         string
	ThinkingExpanded bool
	Tools            []AgentToolCardState
	Streaming        bool
	Model            string
	StatusText       string
	ErrorText        string
	DurationMs       int64
	InputTokens      int
	OutputTokens     int
}

// AgentSessionState carries the read-only snapshot for a dual-mode Remote Agent CLI session.
type AgentSessionState struct {
	Active          bool
	Ready           bool
	ViewMode        int // 0=chat stream, 1=raw CLI PTY
	Agents          []AgentOption
	SelectedAgentID string
	SelectedMode    string
	AllowedRoots    []string
	CurrentCwd      string
	BrowseDir       string
	DirEntries      []AgentDirItem
	DirPickerOpen   bool
	HistoryOpen     bool
	ConversationID  string
	RecentSessions  []AgentHistoryOption
	Messages        []AgentChatMessageState
	Draft           string
	Running         bool
	StatusBanner    string
	ErrorText       string

	// Constrained Agent PTY mode state
	PtyReady    bool
	PtyTitle    string
	PtyLines    []string
	PtyDraft    string
	PtyExited   bool
	PtyExitCode int
	PtyError    string
}

// AgentSessionActions exposes nil-safe callbacks for the dual-mode Agent CLI session UI.
type AgentSessionActions struct {
	SelectAgent      func(agentID string)
	SelectMode       func(mode string)
	SwitchViewMode   func(mode int) // 0=chat, 1=pty
	ToggleDirPicker  func()
	SelectCwd        func(path string)
	BrowseSubdir     func(path string)
	ToggleHistory    func()
	SelectHistory    func(conversationID string)
	NewChat          func()
	ChangeDraft      func(string)
	SendPrompt       func()
	CancelRun        func()
	ToggleToolCard   func(msgID, toolID string)
	ToggleThinking   func(msgID string)
	CopyText         func(text string)
	ChangePtyDraft   func(string)
	SubmitPtyDraft   func()
	SendPtyKey       func(key string)
	PastePty         func()
	ClearPty         func()
	RestartPty       func()
}

func (a AgentSessionActions) Safe() AgentSessionActions {
	out := a
	if out.SelectAgent == nil {
		out.SelectAgent = func(string) {}
	}
	if out.SelectMode == nil {
		out.SelectMode = func(string) {}
	}
	if out.SwitchViewMode == nil {
		out.SwitchViewMode = func(int) {}
	}
	if out.ToggleDirPicker == nil {
		out.ToggleDirPicker = func() {}
	}
	if out.SelectCwd == nil {
		out.SelectCwd = func(string) {}
	}
	if out.BrowseSubdir == nil {
		out.BrowseSubdir = func(string) {}
	}
	if out.ToggleHistory == nil {
		out.ToggleHistory = func() {}
	}
	if out.SelectHistory == nil {
		out.SelectHistory = func(string) {}
	}
	if out.NewChat == nil {
		out.NewChat = func() {}
	}
	if out.ChangeDraft == nil {
		out.ChangeDraft = func(string) {}
	}
	if out.SendPrompt == nil {
		out.SendPrompt = func() {}
	}
	if out.CancelRun == nil {
		out.CancelRun = func() {}
	}
	if out.ToggleToolCard == nil {
		out.ToggleToolCard = func(string, string) {}
	}
	if out.ToggleThinking == nil {
		out.ToggleThinking = func(string) {}
	}
	if out.CopyText == nil {
		out.CopyText = func(string) {}
	}
	if out.ChangePtyDraft == nil {
		out.ChangePtyDraft = func(string) {}
	}
	if out.SubmitPtyDraft == nil {
		out.SubmitPtyDraft = func() {}
	}
	if out.SendPtyKey == nil {
		out.SendPtyKey = func(string) {}
	}
	if out.PastePty == nil {
		out.PastePty = func() {}
	}
	if out.ClearPty == nil {
		out.ClearPty = func() {}
	}
	if out.RestartPty == nil {
		out.RestartPty = func() {}
	}
	return out
}
