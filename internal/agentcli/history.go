package agentcli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/winlock"
)

const (
	MaxHistoryItems      = 50
	maxHistoryTitleRunes = 120
)

type historyFile struct {
	Version int                         `json:"version"`
	Items   []protocol.AgentHistoryItem `json:"items"`
}

var historyMu sync.Mutex

// HistoryPath returns the local path to agent-cli-sessions.json.
func HistoryPath() string {
	if path := strings.TrimSpace(os.Getenv("DESKPEER_AGENT_CLI_HISTORY_PATH")); path != "" {
		if abs, err := filepath.Abs(path); err == nil {
			return abs
		}
		return path
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "DeskPeer", "agent-cli-sessions.json")
}

// EffectiveHistoryPath resolves the host history path, redirecting Windows
// LocalSystem service processes away from systemprofile to the active console
// user's Roaming AppData directory when no explicit env override is set.
func EffectiveHistoryPath() string {
	configured := HistoryPath()
	if strings.TrimSpace(os.Getenv("DESKPEER_AGENT_CLI_HISTORY_PATH")) != "" {
		return configured
	}
	if !winlock.IsRunningAsSystem() {
		return configured
	}
	home, _ := winlock.ActiveConsoleUserHomeDir()
	return ResolveHistoryPathForAgent(configured, home, true)
}

// ResolveHistoryPathForAgent redirects LocalSystem paths to the active console
// user's DeskPeer directory.
func ResolveHistoryPathForAgent(configuredPath, activeConsoleHome string, isSystem bool) string {
	return resolveUserConfigFileForAgent(configuredPath, activeConsoleHome, isSystem, "agent-cli-sessions.json")
}

// LoadHistory reads host-local session history from path. Missing files return
// an empty slice and nil error.
func LoadHistory(path string) ([]protocol.AgentHistoryItem, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("agent cli history path is required")
	}
	historyMu.Lock()
	defer historyMu.Unlock()
	return loadHistoryLocked(path)
}

func loadHistoryLocked(path string) ([]protocol.AgentHistoryItem, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read agent cli history: %w", err)
	}
	var hf historyFile
	if err := json.Unmarshal(data, &hf); err != nil {
		return nil, fmt.Errorf("decode agent cli history: %w", err)
	}
	if len(hf.Items) > MaxHistoryItems {
		hf.Items = hf.Items[:MaxHistoryItems]
	}
	return hf.Items, nil
}

// SaveHistory atomically writes items (capped at MaxHistoryItems) with 0600 permissions.
func SaveHistory(path string, items []protocol.AgentHistoryItem) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("agent cli history path is required")
	}
	historyMu.Lock()
	defer historyMu.Unlock()
	return saveHistoryLocked(path, items)
}

func saveHistoryLocked(path string, items []protocol.AgentHistoryItem) error {
	if len(items) > MaxHistoryItems {
		items = items[:MaxHistoryItems]
	}
	return writeJSONAtomic(path, ".agent-cli-sessions-*.tmp", historyFile{
		Version: PolicyVersion,
		Items:   items,
	})
}

// RecordHistory upserts one session into the local index, moves it to the top,
// enforces the MaxHistoryItems cap (50), and persists atomically with 0600 mode.
func RecordHistory(path string, item protocol.AgentHistoryItem) ([]protocol.AgentHistoryItem, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("agent cli history path is required")
	}
	item.AgentID = strings.ToLower(strings.TrimSpace(item.AgentID))
	item.ConversationID = strings.TrimSpace(item.ConversationID)
	item.Cwd = strings.TrimSpace(item.Cwd)
	item.Title = sanitizeHistoryTitle(item.Title)
	if item.AgentID == "" || item.ConversationID == "" {
		return LoadHistory(path)
	}
	if item.UpdatedAt <= 0 {
		item.UpdatedAt = time.Now().UTC().Unix()
	}

	historyMu.Lock()
	defer historyMu.Unlock()

	items, err := loadHistoryLocked(path)
	if err != nil {
		items = nil
	}
	updated := make([]protocol.AgentHistoryItem, 0, min(len(items)+1, MaxHistoryItems))
	var existingTitle string
	for _, prev := range items {
		if strings.EqualFold(prev.AgentID, item.AgentID) && prev.ConversationID == item.ConversationID {
			if existingTitle == "" {
				existingTitle = prev.Title
			}
			continue
		}
		updated = append(updated, prev)
	}
	if item.Title == "" && existingTitle != "" {
		item.Title = existingTitle
	}
	out := make([]protocol.AgentHistoryItem, 0, min(len(updated)+1, MaxHistoryItems))
	out = append(out, item)
	out = append(out, updated...)
	if len(out) > MaxHistoryItems {
		out = out[:MaxHistoryItems]
	}
	if err := saveHistoryLocked(path, out); err != nil {
		return nil, err
	}
	return out, nil
}

// FilterHistoryForRoots returns only history entries whose working directory
// remains inside allowedRoots.
func FilterHistoryForRoots(items []protocol.AgentHistoryItem, allowedRoots []string) []protocol.AgentHistoryItem {
	if len(items) == 0 || len(allowedRoots) == 0 {
		return nil
	}
	out := make([]protocol.AgentHistoryItem, 0, len(items))
	for _, item := range items {
		if strings.TrimSpace(item.Cwd) == "" {
			continue
		}
		if _, err := ValidateWorkspaceDir(item.Cwd, allowedRoots); err != nil {
			continue
		}
		out = append(out, item)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func sanitizeHistoryTitle(raw string) string {
	fields := strings.Fields(strings.TrimSpace(raw))
	if len(fields) == 0 {
		return ""
	}
	joined := strings.Join(fields, " ")
	if utf8.RuneCountInString(joined) <= maxHistoryTitleRunes {
		return joined
	}
	runes := []rune(joined)
	return string(runes[:maxHistoryTitleRunes-1]) + "…"
}
