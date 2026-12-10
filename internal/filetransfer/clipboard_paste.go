package filetransfer

import (
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"syngnat.top/deskpeer/internal/winlock"
)

// NewClipboardBatchID returns a fresh 32-char lowercase hex batch ID.
func NewClipboardBatchID() string {
	return randomID()
}

// IsValidHex32 reports whether s is a 32-character hexadecimal identifier.
func IsValidHex32(s string) bool {
	if len(s) != 32 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

// ClipboardStagingDir returns <baseDir>/.deskpeer-clipboard/<batchID> after
// validating batchID and rejecting symlinks/reparse points.
func ClipboardStagingDir(baseDir, batchID string) (string, error) {
	if strings.TrimSpace(baseDir) == "" {
		return "", errors.New("clipboard staging base directory is required")
	}
	if !IsValidHex32(batchID) {
		return "", errors.New("clipboard batch id must be 32 hex characters")
	}
	root := filepath.Join(filepath.Clean(baseDir), ClipboardStagingSubdir)
	if err := os.MkdirAll(root, 0o700); err != nil {
		return "", err
	}
	if err := ensureSafeDirectoryTarget(root); err != nil {
		return "", err
	}
	stageDir := filepath.Join(root, batchID)
	if err := os.MkdirAll(stageDir, 0o700); err != nil {
		return "", err
	}
	if err := ensureSafeDirectoryTarget(stageDir); err != nil {
		return "", err
	}
	return stageDir, nil
}

// PruneClipboardStagingDirs removes old staged clipboard paste batches under
// <baseDir>/.deskpeer-clipboard, keeping at most keep newest batch directories.
func PruneClipboardStagingDirs(baseDir string, keep int) {
	if strings.TrimSpace(baseDir) == "" {
		return
	}
	if keep < 1 {
		keep = 1
	}
	root := filepath.Join(filepath.Clean(baseDir), ClipboardStagingSubdir)
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) <= keep {
		return
	}
	type dirItem struct {
		path    string
		modTime int64
	}
	dirs := make([]dirItem, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		info, statErr := entry.Info()
		if statErr != nil {
			continue
		}
		dirs = append(dirs, dirItem{
			path:    filepath.Join(root, entry.Name()),
			modTime: info.ModTime().UnixNano(),
		})
	}
	if len(dirs) <= keep {
		return
	}
	sort.Slice(dirs, func(i, j int) bool {
		return dirs[i].modTime > dirs[j].modTime
	})
	for _, old := range dirs[keep:] {
		_ = os.RemoveAll(old.path)
	}
}

func prepareRelSubdirs(baseDir, rel string) (targetDir, fileName string, err error) {
	cleanRel, err := SafeRelPath(rel)
	if err != nil {
		return "", "", err
	}
	parts := strings.Split(cleanRel, "/")
	fileName = parts[len(parts)-1]
	targetDir = baseDir
	if len(parts) > 1 {
		curDir := targetDir
		for _, seg := range parts[:len(parts)-1] {
			curDir = filepath.Join(curDir, seg)
			if linfo, lerr := os.Lstat(curDir); lerr == nil {
				if linfo.Mode()&os.ModeSymlink != 0 || !linfo.IsDir() {
					return "", "", errors.New("refusing to write through symlink or non-directory")
				}
				if err := winlock.RejectReparsePointPath(curDir); err != nil {
					return "", "", err
				}
			} else if errors.Is(lerr, os.ErrNotExist) {
				if err := os.Mkdir(curDir, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
					return "", "", err
				}
			} else {
				return "", "", lerr
			}
		}
		targetDir = curDir
	}
	return targetDir, fileName, nil
}

// AuthorizeClipboardPasteBatch explicitly allows an incoming PurposeClipboardPaste
// batch with the exact 32-hex batchID to write under stageDir.
func (r *Receiver) AuthorizeClipboardPasteBatch(batchID, stageDir string) error {
	if r == nil {
		return errors.New("receiver is nil")
	}
	if !IsValidHex32(batchID) {
		return errors.New("clipboard batch id must be 32 hex characters")
	}
	stageDir = strings.TrimSpace(stageDir)
	if stageDir == "" {
		return errors.New("clipboard staging directory is required")
	}
	if err := os.MkdirAll(stageDir, 0o700); err != nil {
		return err
	}
	if err := ensureSafeDirectoryTarget(stageDir); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return os.ErrClosed
	}
	if r.authorizedPaste == nil {
		r.authorizedPaste = make(map[string]string)
	}
	if _, exists := r.authorizedPaste[batchID]; !exists {
		for len(r.authorizedPaste) >= maxAuthorizedPasteBatches && len(r.authorizedPasteOrder) > 0 {
			oldest := r.authorizedPasteOrder[0]
			r.authorizedPasteOrder = r.authorizedPasteOrder[1:]
			delete(r.authorizedPaste, oldest)
		}
		r.authorizedPasteOrder = append(r.authorizedPasteOrder, batchID)
	}
	r.authorizedPaste[batchID] = filepath.Clean(stageDir)
	return nil
}

// RevokeClipboardPasteBatch revokes authorization for batchID and cancels any
// in-flight incoming files belonging to that batch.
func (r *Receiver) RevokeClipboardPasteBatch(batchID string) {
	if r == nil || strings.TrimSpace(batchID) == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.authorizedPaste, batchID)
	delete(r.batches, batchID)
	for id, state := range r.files {
		if state.manifest.Purpose == PurposeClipboardPaste && state.manifest.BatchID == batchID {
			r.cleanupIncoming(id, state)
			r.recordRejectedClipboardID(id)
		}
	}
}

// CancelAllClipboardPaste revokes all authorized clipboard paste batches and
// aborts any in-flight PurposeClipboardPaste receives.
func (r *Receiver) CancelAllClipboardPaste() {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	clear(r.authorizedPaste)
	r.authorizedPasteOrder = nil
	for id, state := range r.files {
		if state.manifest.Purpose == PurposeClipboardPaste {
			r.cleanupIncoming(id, state)
			r.recordRejectedClipboardID(id)
		}
	}
}

// ClipboardPasteStageDir returns the authorized staging directory for batchID.
func (r *Receiver) ClipboardPasteStageDir(batchID string) string {
	if r == nil || batchID == "" {
		return ""
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.authorizedPaste[batchID]
}

type clipboardPasteBatchEntry struct {
	count    int
	stageDir string
	files    map[int]clipboardPasteItem
}

type clipboardPasteItem struct {
	path    string
	relPath string
}

// ClipboardPasteBatch collects completed PurposeClipboardPaste files for a
// batchID and yields the ordered top-level staged paths (regular files and/or
// top-level directories) ready to place onto the OS clipboard.
type ClipboardPasteBatch struct {
	mu      sync.Mutex
	batches map[string]*clipboardPasteBatchEntry
	order   []string
}

func (b *ClipboardPasteBatch) Add(event Event, stageDir string) ([]string, bool) {
	manifest := event.Manifest
	if event.Type != "complete" || manifest.Purpose != PurposeClipboardPaste || !IsValidHex32(manifest.BatchID) ||
		manifest.BatchCount <= 0 || manifest.BatchIndex < 0 || manifest.BatchIndex >= manifest.BatchCount || event.Path == "" {
		return nil, false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.batches == nil {
		b.batches = make(map[string]*clipboardPasteBatchEntry)
	}
	entry := b.batches[manifest.BatchID]
	if entry == nil {
		for len(b.batches) >= maxPendingClipboardBatches && len(b.order) > 0 {
			oldest := b.order[0]
			b.order = b.order[1:]
			delete(b.batches, oldest)
		}
		entry = &clipboardPasteBatchEntry{
			count:    manifest.BatchCount,
			stageDir: filepath.Clean(stageDir),
			files:    make(map[int]clipboardPasteItem),
		}
		b.batches[manifest.BatchID] = entry
		b.order = append(b.order, manifest.BatchID)
	} else if entry.count != manifest.BatchCount {
		return nil, false
	}
	if entry.stageDir == "" && stageDir != "" {
		entry.stageDir = filepath.Clean(stageDir)
	}
	entry.files[manifest.BatchIndex] = clipboardPasteItem{
		path:    event.Path,
		relPath: strings.TrimSpace(manifest.RelPath),
	}
	if len(entry.files) != entry.count {
		return nil, false
	}
	indexes := make([]int, 0, len(entry.files))
	for index := range entry.files {
		indexes = append(indexes, index)
	}
	sort.Ints(indexes)
	seen := make(map[string]struct{}, len(indexes))
	topPaths := make([]string, 0, len(indexes))
	for _, idx := range indexes {
		item := entry.files[idx]
		top := item.path
		if item.relPath != "" && strings.Contains(item.relPath, "/") && entry.stageDir != "" {
			if cleanRel, err := SafeRelPath(item.relPath); err == nil {
				seg, _, _ := strings.Cut(cleanRel, "/")
				if seg != "" {
					top = filepath.Join(entry.stageDir, seg)
				}
			}
		}
		top = filepath.Clean(top)
		if _, dup := seen[top]; dup {
			continue
		}
		seen[top] = struct{}{}
		topPaths = append(topPaths, top)
	}
	delete(b.batches, manifest.BatchID)
	for i, existing := range b.order {
		if existing == manifest.BatchID {
			b.order = append(b.order[:i], b.order[i+1:]...)
			break
		}
	}
	return topPaths, true
}

func (b *ClipboardPasteBatch) Delete(batchID string) {
	if b == nil || batchID == "" {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.batches, batchID)
}

// CollectClipboardPasteItems expands local file and directory paths into regular
// transfer items bounded by MaxClipboardPasteFiles and MaxClipboardBatchBytes.
func CollectClipboardPasteItems(paths []string) (files []TransferItem, totalBytes int64, err error) {
	if len(paths) == 0 {
		return nil, 0, errors.New("clipboard file list is empty")
	}
	if len(paths) > MaxClipboardFiles {
		return nil, 0, errors.New("clipboard has too many items")
	}
	items, _, err := CollectTransferItems(paths)
	if err != nil {
		return nil, 0, err
	}
	files = make([]TransferItem, 0, len(items))
	for _, it := range items {
		if it.IsDir {
			continue
		}
		if len(files) >= MaxClipboardPasteFiles {
			return nil, 0, fmt.Errorf("clipboard paste exceeds %d files limit", MaxClipboardPasteFiles)
		}
		if it.Size > MaxFileSize {
			return nil, 0, errors.New("clipboard file exceeds 2 GiB")
		}
		totalBytes += it.Size
		if totalBytes > MaxClipboardBatchBytes {
			return nil, 0, errors.New("clipboard files exceed 2 GiB in total")
		}
		files = append(files, it)
	}
	if len(files) == 0 {
		return nil, 0, errors.New("selected folder has no regular files to copy")
	}
	return files, totalBytes, nil
}

// SendClipboardPasteBatchWithOpener streams files (and directory trees via
// RelPath) under PurposeClipboardPaste using batchID and openFn.
func SendClipboardPasteBatchWithOpener(
	ctxDone <-chan struct{},
	batchID string,
	paths []string,
	openFn func(string) (*os.File, error),
	send SendFunc,
	buffered BufferedFunc,
	progress ProgressFunc,
) error {
	files, totalBytes, err := CollectClipboardPasteItems(paths)
	if err != nil {
		return err
	}
	return SendCollectedClipboardPasteBatchWithOpener(ctxDone, batchID, files, totalBytes, openFn, send, buffered, progress)
}

// SendCollectedClipboardPasteBatchWithOpener streams pre-collected TransferItems
// so callers running as Windows LocalSystem can collect under user impersonation
// and stream outside the impersonated OS thread (see L-058).
func SendCollectedClipboardPasteBatchWithOpener(
	ctxDone <-chan struct{},
	batchID string,
	files []TransferItem,
	totalBytes int64,
	openFn func(string) (*os.File, error),
	send SendFunc,
	buffered BufferedFunc,
	progress ProgressFunc,
) error {
	if !IsValidHex32(batchID) {
		return errors.New("clipboard batch id must be 32 hex characters")
	}
	if len(files) == 0 {
		return errors.New("clipboard file list is empty")
	}
	if len(files) > MaxClipboardPasteFiles {
		return fmt.Errorf("clipboard paste exceeds %d files limit", MaxClipboardPasteFiles)
	}
	if openFn == nil {
		openFn = os.Open
	}
	var baseSent int64
	for idx, item := range files {
		select {
		case <-ctxDone:
			return errors.New("file transfer canceled")
		default:
		}
		f, oerr := openFn(item.LocalPath)
		if oerr != nil {
			return fmt.Errorf("clipboard file is unavailable: %w", oerr)
		}
		var itemProgress ProgressFunc
		if progress != nil {
			curBase := baseSent
			itemProgress = func(ev Event) {
				progress(Event{
					Type:     ev.Type,
					Manifest: ev.Manifest,
					Sent:     curBase + ev.Sent,
					Total:    totalBytes,
				})
			}
		}
		_, sendErr := SendOpenedFileWithOptions(ctxDone, f, filepath.Base(item.LocalPath), send, buffered, itemProgress, SendOptions{
			Purpose:    PurposeClipboardPaste,
			BatchID:    batchID,
			BatchIndex: idx,
			BatchCount: len(files),
			RelPath:    item.RelPath,
		})
		_ = f.Close()
		if sendErr != nil {
			return sendErr
		}
		baseSent += item.Size
	}
	return nil
}
