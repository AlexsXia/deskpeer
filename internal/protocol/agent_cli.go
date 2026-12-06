package protocol

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
)

const (
	// AgentMaxMessageBytes caps a single JSON frame sent over DataChannelAgent
	// strictly below the 64 KiB WebRTC SCTP safe frame limit (LESSONS.md L-010).
	AgentMaxMessageBytes = 58 * 1024

	// AgentMaxPtyChunk caps raw binary PTY bytes per pty_input/pty_output frame.
	// 42 KiB base64-encodes to exactly 56 KiB, leaving 2 KiB for JSON framing
	// inside AgentMaxMessageBytes.
	AgentMaxPtyChunk = 42 * 1024

	// AgentMaxEventTextBytes is a recommended safe upper bound for a single
	// AgentStreamEvent text or tool_output chunk before JSON escaping overhead.
	AgentMaxEventTextBytes = 40 * 1024
)

const (
	AgentMsgCatalog     = "catalog"
	AgentMsgListDirs    = "list_dirs"
	AgentMsgDirs        = "dirs"
	AgentMsgAddRoot     = "add_root"
	AgentMsgRun         = "run"
	AgentMsgCancel      = "cancel"
	AgentMsgEvent       = "event"
	AgentMsgHistoryList = "history_list"
	AgentMsgHistory     = "history"
	AgentMsgPtyOpen     = "pty_open"
	AgentMsgPtyReady    = "pty_ready"
	AgentMsgPtyInput    = "pty_input"
	AgentMsgPtyOutput   = "pty_output"
	AgentMsgPtyResize   = "pty_resize"
	AgentMsgPtyClose    = "pty_close"
	AgentMsgPtyExit     = "pty_exit"
	AgentMsgError       = "error"
)

const (
	AgentEventSessionInit   = "session_init"
	AgentEventThinkingDelta = "thinking_delta"
	AgentEventTextDelta     = "text_delta"
	AgentEventToolStart     = "tool_start"
	AgentEventToolUpdate    = "tool_update"
	AgentEventToolEnd       = "tool_end"
	AgentEventStatus        = "status"
	AgentEventTurnDone      = "turn_done"
	AgentEventError         = "error"
)

var validAgentMessageTypes = map[string]struct{}{
	AgentMsgCatalog:     {},
	AgentMsgListDirs:    {},
	AgentMsgDirs:        {},
	AgentMsgAddRoot:     {},
	AgentMsgRun:         {},
	AgentMsgCancel:      {},
	AgentMsgEvent:       {},
	AgentMsgHistoryList: {},
	AgentMsgHistory:     {},
	AgentMsgPtyOpen:     {},
	AgentMsgPtyReady:    {},
	AgentMsgPtyInput:    {},
	AgentMsgPtyOutput:   {},
	AgentMsgPtyResize:   {},
	AgentMsgPtyClose:    {},
	AgentMsgPtyExit:     {},
	AgentMsgError:       {},
}

var validAgentEventKinds = map[string]struct{}{
	AgentEventSessionInit:   {},
	AgentEventThinkingDelta: {},
	AgentEventTextDelta:     {},
	AgentEventToolStart:     {},
	AgentEventToolUpdate:    {},
	AgentEventToolEnd:       {},
	AgentEventStatus:        {},
	AgentEventTurnDone:      {},
	AgentEventError:         {},
}

// IsValidAgentMessageType reports whether msgType is a recognized DataChannelAgent
// message type.
func IsValidAgentMessageType(msgType string) bool {
	_, ok := validAgentMessageTypes[msgType]
	return ok
}

// IsValidAgentEventKind reports whether kind is a recognized AgentStreamEvent kind.
func IsValidAgentEventKind(kind string) bool {
	_, ok := validAgentEventKinds[kind]
	return ok
}

// AgentDescriptor describes one whitelisted Agent CLI installed on the host.
type AgentDescriptor struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Kind           string   `json:"kind,omitempty"`
	Version        string   `json:"version,omitempty"`
	Available      bool     `json:"available"`
	Disabled       bool     `json:"disabled,omitempty"`
	StatusReason   string   `json:"status_reason,omitempty"`
	SupportsStream bool     `json:"supports_stream"`
	SupportsPty    bool     `json:"supports_pty"`
	Modes          []string `json:"modes,omitempty"`
	DefaultMode    string   `json:"default_mode,omitempty"`
}

// AgentDiscoveredWorkspace describes an existing local workspace directory
// discovered from host-native Agent CLI metadata (Claude Code, Codex, etc.).
type AgentDiscoveredWorkspace struct {
	Path         string   `json:"path"`
	AgentIDs     []string `json:"agent_ids,omitempty"`
	Allowed      bool     `json:"allowed,omitempty"`
	SessionCount int      `json:"session_count,omitempty"`
	LastUsedAt   int64    `json:"last_used_at,omitempty"`
}

// AgentCatalog summarizes the host's enabled Agent CLIs, allowed workspace roots,
// defaults, recent local sessions, and discovered native workspaces.
type AgentCatalog struct {
	Agents               []AgentDescriptor          `json:"agents,omitempty"`
	AllowedRoots         []string                   `json:"allowed_roots,omitempty"`
	DefaultAgentID       string                     `json:"default_agent_id,omitempty"`
	DefaultCwd           string                     `json:"default_cwd,omitempty"`
	RecentSessions       []AgentHistoryItem         `json:"recent_sessions,omitempty"`
	DiscoveredWorkspaces []AgentDiscoveredWorkspace `json:"discovered_workspaces,omitempty"`
	CanManageRoots       bool                       `json:"can_manage_roots,omitempty"`
}

// AgentDirEntry represents one immediate subdirectory inside an allowed root.
type AgentDirEntry struct {
	Name        string `json:"name"`
	Path        string `json:"path"`
	HasChildren bool   `json:"has_children,omitempty"`
}

// AgentHistoryItem records one resumable host-local Agent CLI conversation.
// UpdatedAt is a Unix timestamp in seconds.
type AgentHistoryItem struct {
	AgentID        string `json:"agent_id"`
	Cwd            string `json:"cwd"`
	ConversationID string `json:"conversation_id"`
	Title          string `json:"title,omitempty"`
	UpdatedAt      int64  `json:"updated_at,omitempty"`
	Source         string `json:"source,omitempty"`
}

// AgentStreamEvent normalizes streaming NDJSON and plain-text output from
// heterogeneous Agent CLIs into a single cross-platform event contract.
type AgentStreamEvent struct {
	Kind           string `json:"kind"`
	Text           string `json:"text,omitempty"`
	ConversationID string `json:"conversation_id,omitempty"`
	Model          string `json:"model,omitempty"`
	ToolID         string `json:"tool_id,omitempty"`
	ToolName       string `json:"tool_name,omitempty"`
	ToolSummary    string `json:"tool_summary,omitempty"`
	ToolOutput     string `json:"tool_output,omitempty"`
	ToolSuccess    *bool  `json:"tool_success,omitempty"`
	Status         string `json:"status,omitempty"`
	DurationMs     int64  `json:"duration_ms,omitempty"`
	InputTokens    int    `json:"input_tokens,omitempty"`
	OutputTokens   int    `json:"output_tokens,omitempty"`
	ExitCode       int    `json:"exit_code,omitempty"`
	Error          string `json:"error,omitempty"`
}

// AgentMessage is exchanged over the reliable, ordered "agent" WebRTC
// DataChannel during remote Agent CLI sessions.
type AgentMessage struct {
	Type           string             `json:"type"`
	RequestID      string             `json:"request_id,omitempty"`
	RunID          string             `json:"run_id,omitempty"`
	AgentID        string             `json:"agent_id,omitempty"`
	Cwd            string             `json:"cwd,omitempty"`
	Prompt         string             `json:"prompt,omitempty"`
	ConversationID string             `json:"conversation_id,omitempty"`
	Mode           string             `json:"mode,omitempty"`
	Model          string             `json:"model,omitempty"`
	Refresh        bool               `json:"refresh,omitempty"`
	Catalog        *AgentCatalog      `json:"catalog,omitempty"`
	Dirs           []AgentDirEntry    `json:"dirs,omitempty"`
	Event          *AgentStreamEvent  `json:"event,omitempty"`
	Sessions       []AgentHistoryItem `json:"sessions,omitempty"`
	Data           string             `json:"data,omitempty"`
	Cols           int                `json:"cols,omitempty"`
	Rows           int                `json:"rows,omitempty"`
	ExitCode       int                `json:"exit_code,omitempty"`
	Error          string             `json:"error,omitempty"`
	ErrorCode      string             `json:"error_code,omitempty"`
}

// EncodeAgentPtyData encodes raw PTY stdin/stdout bytes into base64 for
// AgentMessage.Data.
func EncodeAgentPtyData(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	return base64.StdEncoding.EncodeToString(raw)
}

// DecodeAgentPtyData decodes base64-encoded PTY bytes from AgentMessage.Data
// and enforces the AgentMaxPtyChunk size limit.
func DecodeAgentPtyData(encoded string) ([]byte, error) {
	if encoded == "" {
		return nil, nil
	}
	if base64.StdEncoding.DecodedLen(len(encoded)) > AgentMaxPtyChunk+4 {
		return nil, fmt.Errorf("agent pty payload exceeds %d bytes", AgentMaxPtyChunk)
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("decode agent pty payload: %w", err)
	}
	if len(raw) > AgentMaxPtyChunk {
		return nil, fmt.Errorf("agent pty payload exceeds %d bytes", AgentMaxPtyChunk)
	}
	return raw, nil
}

// ValidateAgentMessage validates the structural and safety invariants of an
// AgentMessage before sending or after receiving it over DataChannelAgent.
func ValidateAgentMessage(msg AgentMessage) error {
	if !IsValidAgentMessageType(msg.Type) {
		return fmt.Errorf("unknown agent message type %q", msg.Type)
	}
	if len(msg.RequestID) > 256 || len(msg.RunID) > 256 || len(msg.AgentID) > 256 ||
		len(msg.ConversationID) > 256 || len(msg.Mode) > 128 || len(msg.Model) > 256 ||
		len(msg.ErrorCode) > 128 {
		return errors.New("agent message identifier exceeds maximum length")
	}
	if len(msg.Cwd) > 4096 {
		return errors.New("agent message cwd exceeds maximum length")
	}
	if len(msg.Prompt) > AgentMaxMessageBytes {
		return fmt.Errorf("agent prompt exceeds %d bytes", AgentMaxMessageBytes)
	}
	if msg.Cols < 0 || msg.Rows < 0 {
		return errors.New("agent pty dimensions must be non-negative")
	}

	switch msg.Type {
	case AgentMsgAddRoot:
		if msg.Cwd == "" {
			return errors.New("agent add_root requires cwd")
		}
	case AgentMsgRun:
		if msg.AgentID == "" {
			return errors.New("agent run requires agent_id")
		}
		if msg.Prompt == "" {
			return errors.New("agent run requires prompt")
		}
	case AgentMsgEvent:
		if msg.Event == nil {
			return errors.New("agent event message requires event payload")
		}
		if !IsValidAgentEventKind(msg.Event.Kind) {
			return fmt.Errorf("unknown agent event kind %q", msg.Event.Kind)
		}
		if len(msg.Event.Text) > AgentMaxMessageBytes || len(msg.Event.ToolOutput) > AgentMaxMessageBytes {
			return fmt.Errorf("agent event payload exceeds %d bytes", AgentMaxMessageBytes)
		}
	case AgentMsgPtyOpen:
		if msg.AgentID == "" {
			return errors.New("agent pty_open requires agent_id")
		}
	case AgentMsgPtyInput, AgentMsgPtyOutput:
		if _, err := DecodeAgentPtyData(msg.Data); err != nil {
			return err
		}
	case AgentMsgPtyResize:
		if msg.Cols <= 0 || msg.Rows <= 0 {
			return errors.New("agent pty_resize requires positive cols and rows")
		}
	}
	return nil
}

// MarshalAgentMessage validates and marshals msg into a single DataChannelAgent
// JSON frame, rejecting frames larger than AgentMaxMessageBytes.
func MarshalAgentMessage(msg AgentMessage) ([]byte, error) {
	if err := ValidateAgentMessage(msg); err != nil {
		return nil, err
	}
	wire, err := json.Marshal(msg)
	if err != nil {
		return nil, fmt.Errorf("marshal agent message: %w", err)
	}
	if len(wire) > AgentMaxMessageBytes {
		return nil, fmt.Errorf("agent message frame size %d exceeds %d bytes", len(wire), AgentMaxMessageBytes)
	}
	return wire, nil
}

// UnmarshalAgentMessage decodes and validates a single DataChannelAgent JSON frame.
func UnmarshalAgentMessage(data []byte) (AgentMessage, error) {
	if len(data) == 0 {
		return AgentMessage{}, errors.New("agent message frame is empty")
	}
	if len(data) > AgentMaxMessageBytes {
		return AgentMessage{}, fmt.Errorf("agent message frame size %d exceeds %d bytes", len(data), AgentMaxMessageBytes)
	}
	var msg AgentMessage
	if err := json.Unmarshal(data, &msg); err != nil {
		return AgentMessage{}, fmt.Errorf("decode agent message: %w", err)
	}
	if err := ValidateAgentMessage(msg); err != nil {
		return AgentMessage{}, err
	}
	return msg, nil
}
