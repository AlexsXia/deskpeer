package agentcli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/terminal"
	"syngnat.top/deskpeer/internal/winlock"
)

const (
	maxGitCommandTimeout = 15 * time.Second
	maxGitOutputBytes    = 2 * 1024 * 1024
	maxGitDiffPayload    = 36 * 1024
	maxGitDiffFiles      = 80
	maxGitHunkLines      = 120
)

var (
	ErrNotGitRepo         = errors.New("workspace is not a git repository")
	ErrCheckpointNotFound = errors.New("git checkpoint not found")
)

func resolveGitBinary() (string, error) {
	var resolved string
	err := WithActiveConsoleUserFS(func() error {
		if p, err := exec.LookPath("git"); err == nil && strings.TrimSpace(p) != "" {
			if abs, aErr := filepath.Abs(p); aErr == nil {
				if rErr := winlock.RejectReparsePointPath(abs); rErr == nil {
					resolved = abs
					return nil
				}
			}
		}
		for _, dir := range candidateSearchDirs() {
			for _, name := range []string{"git", "git.exe"} {
				cand := filepath.Join(dir, name)
				if rErr := winlock.RejectReparsePointPath(cand); rErr != nil {
					continue
				}
				if info, sErr := os.Stat(cand); sErr == nil && !info.IsDir() {
					resolved = cand
					return nil
				}
			}
		}
		return errors.New("git executable not found on host")
	})
	if err != nil {
		return "", err
	}
	return resolved, nil
}

func stripGitRepoOverrideEnv(env []string) []string {
	out := make([]string, 0, len(env)+2)
	for _, kv := range env {
		key, _, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		switch strings.ToUpper(key) {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE",
			"GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES",
			"GIT_PREFIX", "GIT_SUPER_PREFIX", "GIT_CONFIG_PARAMETERS", "GIT_CONFIG_COUNT":
			continue
		}
		out = append(out, kv)
	}
	return append(out, "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
}

func runGitCommand(ctx context.Context, realCwd string, args ...string) (string, string, int, error) {
	cleanCwd := stripWindowsVerbatimPrefix(strings.TrimSpace(realCwd))
	if cleanCwd == "" || !filepath.IsAbs(cleanCwd) {
		return "", "", -1, ErrWorkspaceInvalid
	}
	if err := WithActiveConsoleUserFS(func() error {
		return winlock.RejectReparsePointPath(cleanCwd)
	}); err != nil {
		return "", "", -1, ErrWorkspaceNotAllowed
	}
	gitBin, err := resolveGitBinary()
	if err != nil {
		return "", "", -1, err
	}
	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.Background(), maxGitCommandTimeout)
		defer cancel()
	} else if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, maxGitCommandTimeout)
		defer cancel()
	}
	fullArgs := append([]string{"-C", cleanCwd}, args...)
	env := stripGitRepoOverrideEnv(terminal.SanitizeChildEnv(os.Environ()))
	proc, err := startStreamProcess(gitBin, fullArgs, cleanCwd, env)
	if err != nil {
		return "", "", -1, err
	}

	doneCh := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			proc.Terminate()
		case <-doneCh:
		}
	}()

	var stdoutBuf, stderrBuf bytes.Buffer
	outDone := make(chan struct{})
	errDone := make(chan struct{})
	go func() {
		defer close(outDone)
		_, _ = io.Copy(&stdoutBuf, io.LimitReader(proc.Stdout(), maxGitOutputBytes))
		_, _ = io.Copy(io.Discard, proc.Stdout())
	}()
	go func() {
		defer close(errDone)
		_, _ = io.Copy(&stderrBuf, io.LimitReader(proc.Stderr(), 64*1024))
		_, _ = io.Copy(io.Discard, proc.Stderr())
	}()
	<-outDone
	<-errDone
	code, waitErr := proc.Wait()
	close(doneCh)
	if ctx.Err() != nil {
		return stdoutBuf.String(), stderrBuf.String(), code, ctx.Err()
	}
	return stdoutBuf.String(), stderrBuf.String(), code, waitErr
}

func isGitRepo(ctx context.Context, realCwd string) bool {
	out, _, code, err := runGitCommand(ctx, realCwd, "rev-parse", "--is-inside-work-tree")
	return err == nil && code == 0 && strings.TrimSpace(out) == "true"
}

// GitDiff returns a structured, bounded Git diff for realCwd (optionally
// filtered to a single validated workspace-relative path).
func GitDiff(ctx context.Context, realCwd, filterRelPath string) (protocol.AgentGitDiff, error) {
	if !isGitRepo(ctx, realCwd) {
		return protocol.AgentGitDiff{IsGitRepo: false}, ErrNotGitRepo
	}
	var relFilter string
	if strings.TrimSpace(filterRelPath) != "" {
		_, rel, err := ResolveWorkspaceFile(realCwd, filterRelPath)
		if err != nil && !errors.Is(err, ErrFileNotFound) {
			return protocol.AgentGitDiff{}, err
		}
		relFilter = rel
	}

	branchOut, _, _, _ := runGitCommand(ctx, realCwd, "rev-parse", "--abbrev-ref", "HEAD")
	headOut, _, headCode, _ := runGitCommand(ctx, realCwd, "rev-parse", "--short", "HEAD")
	hasHead := headCode == 0 && strings.TrimSpace(headOut) != ""

	statusArgs := []string{"status", "--porcelain=v1", "-uall"}
	if relFilter != "" {
		statusArgs = append(statusArgs, "--", relFilter)
	}
	statusOut, _, _, err := runGitCommand(ctx, realCwd, statusArgs...)
	if err != nil {
		return protocol.AgentGitDiff{}, err
	}

	statusByPath := make(map[string]protocol.AgentGitFileDiff)
	var orderedPaths []string
	for _, rawLine := range strings.Split(strings.ReplaceAll(statusOut, "\r\n", "\n"), "\n") {
		if len(rawLine) < 4 {
			continue
		}
		xy := rawLine[:2]
		pathPart := strings.TrimSpace(rawLine[3:])
		if strings.HasPrefix(pathPart, `"`) && strings.HasSuffix(pathPart, `"`) && len(pathPart) >= 2 {
			if unq, uErr := strconv.Unquote(pathPart); uErr == nil {
				pathPart = unq
			}
		}
		oldPath := ""
		if idx := strings.Index(pathPart, " -> "); idx >= 0 {
			oldPath = filepath.ToSlash(pathPart[:idx])
			pathPart = filepath.ToSlash(pathPart[idx+4:])
		} else {
			pathPart = filepath.ToSlash(pathPart)
		}
		if strings.HasPrefix(pathPart, AttachmentsDirName+"/") || pathPart == AttachmentsDirName {
			continue
		}
		st := normalizePorcelainStatus(xy)
		if _, exists := statusByPath[pathPart]; !exists {
			orderedPaths = append(orderedPaths, pathPart)
		}
		statusByPath[pathPart] = protocol.AgentGitFileDiff{
			Path:    pathPart,
			OldPath: oldPath,
			Status:  st,
		}
	}

	diffArgs := []string{"diff", "--no-color", "--unified=3"}
	if hasHead {
		diffArgs = append(diffArgs, "HEAD")
	}
	if relFilter != "" {
		diffArgs = append(diffArgs, "--", relFilter)
	}
	diffOut, _, _, _ := runGitCommand(ctx, realCwd, diffArgs...)
	parsedDiffs := parseUnifiedGitDiff(diffOut)
	for _, pf := range parsedDiffs {
		if strings.HasPrefix(pf.Path, AttachmentsDirName+"/") || pf.Path == AttachmentsDirName {
			continue
		}
		existing, ok := statusByPath[pf.Path]
		if !ok {
			orderedPaths = append(orderedPaths, pf.Path)
			statusByPath[pf.Path] = pf
		} else {
			existing.Additions = pf.Additions
			existing.Deletions = pf.Deletions
			existing.Binary = pf.Binary
			existing.Truncated = pf.Truncated
			existing.Hunks = pf.Hunks
			if pf.OldPath != "" && existing.OldPath == "" {
				existing.OldPath = pf.OldPath
			}
			statusByPath[pf.Path] = existing
		}
	}

	result := protocol.AgentGitDiff{
		IsGitRepo: true,
		Branch:    strings.TrimSpace(branchOut),
		HeadSHA:   strings.TrimSpace(headOut),
	}
	usedBytes := 0
	for _, p := range orderedPaths {
		f := statusByPath[p]
		result.TotalFiles++
		result.TotalAdditions += f.Additions
		result.TotalDeletions += f.Deletions
		if len(result.Files) >= maxGitDiffFiles {
			result.Truncated = true
			continue
		}
		f, usedBytes, _ = clampFileDiffToBudget(f, usedBytes, maxGitDiffPayload)
		if f.Truncated {
			result.Truncated = true
		}
		result.Files = append(result.Files, f)
	}
	return result, nil
}

func clampFileDiffToBudget(f protocol.AgentGitFileDiff, usedBytes, budget int) (protocol.AgentGitFileDiff, int, bool) {
	baseBytes := len(f.Path) + len(f.OldPath) + 64
	if usedBytes+baseBytes > budget {
		f.Hunks = nil
		f.Truncated = true
		return f, usedBytes + baseBytes, true
	}
	usedBytes += baseBytes
	var kept []protocol.AgentGitDiffHunk
	for _, h := range f.Hunks {
		hCost := len(h.Header) + 32
		var keptLines []string
		for _, l := range h.Lines {
			lCost := len(l) + 4
			if usedBytes+hCost+lCost > budget {
				f.Truncated = true
				break
			}
			hCost += lCost
			keptLines = append(keptLines, l)
		}
		if len(keptLines) > 0 {
			h.Lines = keptLines
			kept = append(kept, h)
			usedBytes += hCost
		}
		if f.Truncated {
			break
		}
	}
	f.Hunks = kept
	return f, usedBytes, f.Truncated
}

// GitRevertFile reverts a single validated workspace file back to HEAD (or
// removes it if it is an untracked newly created file).
func GitRevertFile(ctx context.Context, realCwd, rawRelPath string) error {
	if !isGitRepo(ctx, realCwd) {
		return ErrNotGitRepo
	}
	absPath, relSlash, err := ResolveWorkspaceFile(realCwd, rawRelPath)
	if err != nil && !errors.Is(err, ErrFileNotFound) {
		return err
	}
	if strings.HasPrefix(relSlash, AttachmentsDirName+"/") || relSlash == AttachmentsDirName {
		return ErrWorkspaceNotAllowed
	}
	// Check if file is tracked in HEAD/index.
	_, _, lsCode, _ := runGitCommand(ctx, realCwd, "ls-files", "--error-unmatch", "--", relSlash)
	if lsCode == 0 {
		_, errOut, code, cErr := runGitCommand(ctx, realCwd, "checkout", "HEAD", "--", relSlash)
		if cErr != nil || code != 0 {
			// Fallback to index checkout if HEAD does not exist yet.
			_, errOut2, code2, cErr2 := runGitCommand(ctx, realCwd, "checkout", "--", relSlash)
			if cErr2 != nil || code2 != 0 {
				msg := strings.TrimSpace(errOut2)
				if msg == "" {
					msg = strings.TrimSpace(errOut)
				}
				return fmt.Errorf("git checkout failed: %s", msg)
			}
		}
		return nil
	}
	// Untracked file: remove safely under console user FS.
	return WithActiveConsoleUserFS(func() error {
		if rErr := winlock.RejectReparsePointPath(absPath); rErr != nil {
			return ErrWorkspaceNotAllowed
		}
		if err := os.Remove(absPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	})
}

func normalizePorcelainStatus(xy string) string {
	switch {
	case xy == "??":
		return "?"
	case strings.Contains(xy, "R"):
		return "R"
	case strings.Contains(xy, "A"):
		return "A"
	case strings.Contains(xy, "D"):
		return "D"
	default:
		return "M"
	}
}

func parseUnifiedGitDiff(raw string) []protocol.AgentGitFileDiff {
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	var files []protocol.AgentGitFileDiff
	var cur *protocol.AgentGitFileDiff
	var curHunk *protocol.AgentGitDiffHunk

	flushHunk := func() {
		if cur != nil && curHunk != nil {
			cur.Hunks = append(cur.Hunks, *curHunk)
			curHunk = nil
		}
	}
	flushFile := func() {
		flushHunk()
		if cur != nil {
			files = append(files, *cur)
			cur = nil
		}
	}

	for _, line := range lines {
		if strings.HasPrefix(line, "diff --git ") {
			flushFile()
			aPath, bPath := parseDiffGitHeader(line)
			cur = &protocol.AgentGitFileDiff{
				Path:   bPath,
				Status: "M",
			}
			if aPath != "" && aPath != bPath {
				cur.OldPath = aPath
				cur.Status = "R"
			}
			continue
		}
		if cur == nil {
			continue
		}
		switch {
		case strings.HasPrefix(line, "new file mode "):
			cur.Status = "A"
		case strings.HasPrefix(line, "deleted file mode "):
			cur.Status = "D"
		case strings.HasPrefix(line, "Binary files ") || line == "GIT binary patch":
			cur.Binary = true
		case strings.HasPrefix(line, "--- ") || strings.HasPrefix(line, "+++ ") || strings.HasPrefix(line, "index "):
			continue
		case strings.HasPrefix(line, "@@ "):
			flushHunk()
			os, ol, ns, nl := parseHunkHeader(line)
			curHunk = &protocol.AgentGitDiffHunk{
				Header:   line,
				OldStart: os,
				OldLines: ol,
				NewStart: ns,
				NewLines: nl,
			}
		default:
			if curHunk != nil {
				if strings.HasPrefix(line, "+") {
					cur.Additions++
				} else if strings.HasPrefix(line, "-") {
					cur.Deletions++
				}
				if len(curHunk.Lines) < maxGitHunkLines {
					curHunk.Lines = append(curHunk.Lines, line)
				} else {
					cur.Truncated = true
				}
			}
		}
	}
	flushFile()
	return files
}

func parseDiffGitHeader(line string) (string, string) {
	rest := strings.TrimPrefix(line, "diff --git ")
	idx := strings.Index(rest, " b/")
	if idx < 0 {
		fields := strings.Fields(rest)
		if len(fields) >= 2 {
			return strings.TrimPrefix(fields[0], "a/"), strings.TrimPrefix(fields[1], "b/")
		}
		return "", ""
	}
	aPath := strings.TrimPrefix(rest[:idx], "a/")
	bPath := rest[idx+3:]
	return filepath.ToSlash(aPath), filepath.ToSlash(bPath)
}

func parseHunkHeader(header string) (oldStart, oldLines, newStart, newLines int) {
	end := strings.Index(header[3:], " @@")
	if end < 0 {
		return 0, 0, 0, 0
	}
	body := header[3 : 3+end]
	parts := strings.Fields(body)
	if len(parts) < 2 {
		return 0, 0, 0, 0
	}
	oldStart, oldLines = parseHunkRange(strings.TrimPrefix(parts[0], "-"))
	newStart, newLines = parseHunkRange(strings.TrimPrefix(parts[1], "+"))
	return oldStart, oldLines, newStart, newLines
}

func parseHunkRange(r string) (int, int) {
	if idx := strings.IndexByte(r, ','); idx >= 0 {
		s, _ := strconv.Atoi(r[:idx])
		l, _ := strconv.Atoi(r[idx+1:])
		return s, l
	}
	s, _ := strconv.Atoi(r)
	return s, 1
}

func estimateFileDiffBytes(f protocol.AgentGitFileDiff) int {
	total := len(f.Path) + len(f.OldPath) + 64
	for _, h := range f.Hunks {
		total += len(h.Header) + 32
		for _, l := range h.Lines {
			total += len(l) + 4
		}
	}
	return total
}
