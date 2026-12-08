package agentcli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"syngnat.top/deskpeer/internal/winlock"
)

const maxStoredCheckpoints = 64

// GitCheckpoint captures a non-polluting pre-turn Git workspace snapshot
// using `git stash create` (no ref/branch/stash-list mutation) plus the set of
// pre-existing untracked files.
type GitCheckpoint struct {
	ID               string
	Cwd              string
	HeadSHA          string
	HasHEAD          bool
	StashSHA         string
	PreTurnUntracked map[string]struct{}
	OwnerSessionID   string
	ExternalGuest    bool
	CreatedAt        int64
}

// RollbackResult describes the files restored or removed by RollbackCheckpoint.
type RollbackResult struct {
	RestoredFiles []string
	RemovedFiles  []string
}

// CheckpointStore retains recent per-turn Git checkpoints in bounded FIFO order.
type CheckpointStore struct {
	mu    sync.Mutex
	order []string
	byID  map[string]*GitCheckpoint
}

// NewCheckpointStore creates an empty bounded CheckpointStore.
func NewCheckpointStore() *CheckpointStore {
	return &CheckpointStore{
		byID: make(map[string]*GitCheckpoint),
	}
}

// Put stores a checkpoint, evicting the oldest entry if capacity is reached.
func (s *CheckpointStore) Put(cp *GitCheckpoint) {
	if s == nil || cp == nil || cp.ID == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.byID[cp.ID]; !exists {
		if len(s.order) >= maxStoredCheckpoints {
			oldest := s.order[0]
			s.order = s.order[1:]
			delete(s.byID, oldest)
		}
		s.order = append(s.order, cp.ID)
	}
	s.byID[cp.ID] = cp
}

// Get retrieves a checkpoint by ID.
func (s *CheckpointStore) Get(id string) (*GitCheckpoint, bool) {
	if s == nil || strings.TrimSpace(id) == "" {
		return nil, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	cp, ok := s.byID[strings.TrimSpace(id)]
	return cp, ok
}

// CreateGitCheckpoint captures a lightweight pre-turn checkpoint for realCwd.
// Returns (nil, nil) if realCwd is not a Git repository.
func CreateGitCheckpoint(ctx context.Context, realCwd, checkpointID string) (*GitCheckpoint, error) {
	if !isGitRepo(ctx, realCwd) {
		return nil, nil
	}
	headOut, _, headCode, _ := runGitCommand(ctx, realCwd, "rev-parse", "HEAD")
	hasHEAD := headCode == 0 && strings.TrimSpace(headOut) != ""

	stashSHA := ""
	if hasHEAD {
		out, _, code, err := runGitCommand(ctx, realCwd, "stash", "create")
		if err == nil && code == 0 {
			stashSHA = strings.TrimSpace(out)
		}
	}

	untrackedOut, _, _, err := runGitCommand(ctx, realCwd, "ls-files", "--others", "--exclude-standard")
	if err != nil {
		return nil, err
	}
	untracked := make(map[string]struct{})
	for _, line := range strings.Split(strings.ReplaceAll(untrackedOut, "\r\n", "\n"), "\n") {
		p := filepath.ToSlash(strings.TrimSpace(line))
		if p != "" {
			untracked[p] = struct{}{}
		}
	}

	return &GitCheckpoint{
		ID:               checkpointID,
		Cwd:              realCwd,
		HeadSHA:          strings.TrimSpace(headOut),
		HasHEAD:          hasHEAD,
		StashSHA:         stashSHA,
		PreTurnUntracked: untracked,
		CreatedAt:        time.Now().UTC().Unix(),
	}, nil
}

// RollbackGitCheckpoint restores tracked files to the pre-turn state and
// removes untracked files created after the checkpoint (excluding .deskpeer-attachments).
func RollbackGitCheckpoint(ctx context.Context, cp *GitCheckpoint) (RollbackResult, error) {
	if cp == nil {
		return RollbackResult{}, ErrCheckpointNotFound
	}
	if !isGitRepo(ctx, cp.Cwd) {
		return RollbackResult{}, ErrNotGitRepo
	}

	// Snapshot currently modified tracked files for reporting.
	diffOut, _, _, _ := runGitCommand(ctx, cp.Cwd, "diff", "--name-only", "HEAD")
	var restored []string
	for _, line := range strings.Split(strings.ReplaceAll(diffOut, "\r\n", "\n"), "\n") {
		p := filepath.ToSlash(strings.TrimSpace(line))
		if p != "" {
			restored = append(restored, p)
		}
	}

	switch {
	case cp.StashSHA != "":
		if _, errOut, code, err := runGitCommand(ctx, cp.Cwd, "checkout", cp.StashSHA, "--", "."); err != nil || code != 0 {
			return RollbackResult{}, fmt.Errorf("git checkout stash snapshot failed: %s", strings.TrimSpace(errOut))
		}
	case cp.HasHEAD:
		if _, errOut, code, err := runGitCommand(ctx, cp.Cwd, "checkout", "HEAD", "--", "."); err != nil || code != 0 {
			return RollbackResult{}, fmt.Errorf("git checkout HEAD failed: %s", strings.TrimSpace(errOut))
		}
	default:
		_, _, _, _ = runGitCommand(ctx, cp.Cwd, "checkout", "--", ".")
	}

	untrackedOut, _, _, err := runGitCommand(ctx, cp.Cwd, "ls-files", "--others", "--exclude-standard")
	if err != nil {
		return RollbackResult{RestoredFiles: restored}, err
	}
	var removed []string
	for _, line := range strings.Split(strings.ReplaceAll(untrackedOut, "\r\n", "\n"), "\n") {
		rel := filepath.ToSlash(strings.TrimSpace(line))
		if rel == "" {
			continue
		}
		if strings.HasPrefix(rel, AttachmentsDirName+"/") || rel == AttachmentsDirName {
			continue
		}
		if _, existed := cp.PreTurnUntracked[rel]; existed {
			continue
		}
		absPath, safeRel, rErr := ResolveWorkspaceFile(cp.Cwd, rel)
		if rErr != nil {
			continue
		}
		if rmErr := WithActiveConsoleUserFS(func() error {
			if repErr := winlock.RejectReparsePointPath(absPath); repErr != nil {
				return repErr
			}
			if err := os.Remove(absPath); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			return nil
		}); rmErr == nil {
			removed = append(removed, safeRel)
		}
	}

	return RollbackResult{
		RestoredFiles: restored,
		RemovedFiles:  removed,
	}, nil
}
