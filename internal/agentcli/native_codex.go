package agentcli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"syngnat.top/deskpeer/internal/protocol"
)

type codexIndexMeta struct {
	title     string
	updatedAt int64
	cwd       string
}

func scanCodexMetadata(home string, res *nativeDiscoveryResult, wantWorkspaces, wantSessions bool) {
	codexDir := filepath.Join(home, ".codex")
	if wantWorkspaces {
		scanCodexConfigTOML(filepath.Join(codexDir, "config.toml"), res)
		scanCodexGlobalState(filepath.Join(codexDir, ".codex-global-state.json"), res)
	}

	indexByID := make(map[string]codexIndexMeta)
	if data, err := readBoundedTail(filepath.Join(codexDir, "session_index.jsonl"), maxNativeJSONLFileBytes); err == nil {
		scanner := bufio.NewScanner(bytes.NewReader(data))
		scanner.Buffer(make([]byte, 0, 64*1024), 512*1024)
		for scanner.Scan() {
			line := bytes.TrimSpace(scanner.Bytes())
			if len(line) == 0 || line[0] != '{' {
				continue
			}
			var row struct {
				ID         string          `json:"id"`
				ThreadID   string          `json:"thread_id"`
				ThreadName string          `json:"thread_name"`
				Title      string          `json:"title"`
				Cwd        string          `json:"cwd"`
				UpdatedAt  json.RawMessage `json:"updated_at"`
			}
			if err := json.Unmarshal(line, &row); err != nil {
				continue
			}
			id := strings.TrimSpace(row.ID)
			if id == "" {
				id = strings.TrimSpace(row.ThreadID)
			}
			if id == "" {
				continue
			}
			title := sanitizeHistoryTitle(row.ThreadName)
			if title == "" {
				title = sanitizeHistoryTitle(row.Title)
			}
			ts := parseFlexibleTimestamp(row.UpdatedAt)
			cwd := strings.TrimSpace(row.Cwd)
			prev := indexByID[id]
			if ts >= prev.updatedAt {
				prev.updatedAt = ts
			}
			if title != "" {
				prev.title = title
			}
			if cwd != "" {
				prev.cwd = cwd
			}
			indexByID[id] = prev
			if cwd != "" && wantWorkspaces {
				res.addWorkspace(cwd, KindCodex, id, ts)
			}
		}
	}

	seenFromFiles := make(map[string]bool)
	scanCodexSessionHeaders(filepath.Join(codexDir, "sessions"), indexByID, seenFromFiles, res, wantWorkspaces, wantSessions)

	if wantSessions {
		for id, meta := range indexByID {
			if seenFromFiles[id] || meta.cwd == "" {
				continue
			}
			res.sessions = append(res.sessions, protocol.AgentHistoryItem{
				AgentID:        KindCodex,
				Cwd:            meta.cwd,
				ConversationID: id,
				Title:          meta.title,
				UpdatedAt:      meta.updatedAt,
				Source:         HistorySourceNative,
			})
		}
	}
}

func scanCodexConfigTOML(path string, res *nativeDiscoveryResult) {
	data, err := readBoundedHead(path, maxNativeJSONFileBytes)
	if err != nil || len(data) == 0 {
		return
	}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "[projects.") {
			continue
		}
		if projPath, ok := parseTOMLProjectHeader(line); ok {
			res.addWorkspace(projPath, KindCodex, "", 0)
		}
	}
}

func parseTOMLProjectHeader(line string) (string, bool) {
	rest := strings.TrimPrefix(line, "[projects.")
	if len(rest) < 3 {
		return "", false
	}
	quote := rest[0]
	if quote != '"' && quote != '\'' {
		return "", false
	}
	rest = rest[1:]
	if quote == '\'' {
		end := strings.IndexByte(rest, '\'')
		if end <= 0 {
			return "", false
		}
		return rest[:end], true
	}
	// Basic quoted TOML string with backslash escapes (e.g. Windows paths).
	var b strings.Builder
	escaped := false
	for i := 0; i < len(rest); i++ {
		ch := rest[i]
		if escaped {
			switch ch {
			case '\\', '"':
				b.WriteByte(ch)
			case 't':
				b.WriteByte('\t')
			default:
				b.WriteByte('\\')
				b.WriteByte(ch)
			}
			escaped = false
			continue
		}
		if ch == '\\' {
			escaped = true
			continue
		}
		if ch == '"' {
			return b.String(), b.Len() > 0
		}
		b.WriteByte(ch)
	}
	return "", false
}

func scanCodexGlobalState(path string, res *nativeDiscoveryResult) {
	data, err := readBoundedHead(path, maxNativeJSONFileBytes)
	if err != nil || len(data) == 0 {
		return
	}
	var state struct {
		LocalProjects json.RawMessage `json:"local-projects"`
		SavedRoots    []string        `json:"electron-saved-workspace-roots"`
		ActiveRoots   []string        `json:"active-workspace-roots"`
	}
	if err := json.Unmarshal(data, &state); err != nil {
		return
	}
	for _, r := range state.SavedRoots {
		res.addWorkspace(r, KindCodex, "", 0)
	}
	for _, r := range state.ActiveRoots {
		res.addWorkspace(r, KindCodex, "", 0)
	}
	type localProject struct {
		RootPaths []string        `json:"rootPaths"`
		RootPath  string          `json:"rootPath"`
		Path      string          `json:"path"`
		UpdatedAt json.RawMessage `json:"updatedAt"`
	}
	addProject := func(lp localProject) {
		ts := parseFlexibleTimestamp(lp.UpdatedAt)
		for _, p := range lp.RootPaths {
			res.addWorkspace(p, KindCodex, "", ts)
		}
		if lp.RootPath != "" {
			res.addWorkspace(lp.RootPath, KindCodex, "", ts)
		}
		if lp.Path != "" {
			res.addWorkspace(lp.Path, KindCodex, "", ts)
		}
	}
	rawLP := bytes.TrimSpace(state.LocalProjects)
	if len(rawLP) == 0 {
		return
	}
	switch rawLP[0] {
	case '{':
		var byID map[string]localProject
		if err := json.Unmarshal(rawLP, &byID); err == nil {
			for _, lp := range byID {
				addProject(lp)
			}
		}
	case '[':
		var list []localProject
		if err := json.Unmarshal(rawLP, &list); err == nil {
			for _, lp := range list {
				addProject(lp)
			}
		}
	}
}

func scanCodexSessionHeaders(
	sessionsDir string,
	indexByID map[string]codexIndexMeta,
	seenFromFiles map[string]bool,
	res *nativeDiscoveryResult,
	wantWorkspaces, wantSessions bool,
) {
	info, err := os.Stat(sessionsDir)
	if err != nil || !info.IsDir() {
		return
	}
	type fileCandidate struct {
		path  string
		mtime int64
	}
	var files []fileCandidate
	_ = filepath.WalkDir(sessionsDir, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".jsonl") {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return nil
		}
		files = append(files, fileCandidate{path: path, mtime: fi.ModTime().Unix()})
		return nil
	})
	sort.Slice(files, func(i, j int) bool { return files[i].mtime > files[j].mtime })
	if len(files) > maxNativeSessionScanFiles {
		files = files[:maxNativeSessionScanFiles]
	}

	for _, f := range files {
		scanBoundedHeadLines(f.path, maxNativeSessionFileBytes, 6, func(line []byte) bool {
			if len(line) == 0 || line[0] != '{' {
				return true
			}
			var env struct {
				Timestamp json.RawMessage `json:"timestamp"`
				Type      string          `json:"type"`
				Payload   struct {
					ID                    string          `json:"id"`
					SessionID             string          `json:"session_id"`
					Cwd                   string          `json:"cwd"`
					Timestamp             json.RawMessage `json:"timestamp"`
					RuntimeWorkspaceRoots []string        `json:"runtime_workspace_roots"`
				} `json:"payload"`
			}
			if err := json.Unmarshal(line, &env); err != nil {
				return true
			}
			id := strings.TrimSpace(env.Payload.ID)
			if id == "" {
				id = strings.TrimSpace(env.Payload.SessionID)
			}
			cwd := strings.TrimSpace(env.Payload.Cwd)
			if cwd == "" && len(env.Payload.RuntimeWorkspaceRoots) > 0 {
				cwd = strings.TrimSpace(env.Payload.RuntimeWorkspaceRoots[0])
			}
			if id == "" && cwd == "" {
				return true
			}
			ts := parseFlexibleTimestamp(env.Payload.Timestamp)
			if ts == 0 {
				ts = parseFlexibleTimestamp(env.Timestamp)
			}
			if ts == 0 {
				ts = f.mtime
			}
			var title string
			if meta, ok := indexByID[id]; ok {
				if meta.title != "" {
					title = meta.title
				}
				if meta.updatedAt > ts {
					ts = meta.updatedAt
				}
				if cwd == "" {
					cwd = meta.cwd
				}
			}
			if wantWorkspaces {
				if cwd != "" {
					res.addWorkspace(cwd, KindCodex, id, ts)
				}
				for _, r := range env.Payload.RuntimeWorkspaceRoots {
					res.addWorkspace(r, KindCodex, id, ts)
				}
			}
			if wantSessions && id != "" && cwd != "" {
				seenFromFiles[id] = true
				res.sessions = append(res.sessions, protocol.AgentHistoryItem{
					AgentID:        KindCodex,
					Cwd:            cwd,
					ConversationID: id,
					Title:          title,
					UpdatedAt:      ts,
					Source:         HistorySourceNative,
				})
			}
			return false
		})
	}
}
