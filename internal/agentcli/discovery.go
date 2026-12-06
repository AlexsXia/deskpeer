package agentcli

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/winlock"
)

const (
	versionProbeTimeout  = 2 * time.Second
	discoveryCacheTTL    = 30 * time.Second
	maxVersionLineBytes  = 80
	maxVersionProbeBytes = 4096
)

type builtInSpec struct {
	ID             string
	Name           string
	BinaryName     string
	SupportsStream bool
	SupportsPTY    bool
	Modes          []string
	DefaultMode    string
}

var builtInSpecs = []builtInSpec{
	{
		ID:             KindAgy,
		Name:           "Antigravity CLI",
		BinaryName:     "agy",
		SupportsStream: true,
		SupportsPTY:    true,
		Modes:          []string{"accept-edits", "plan", "auto"},
		DefaultMode:    "accept-edits",
	},
	{
		ID:             KindCodex,
		Name:           "OpenAI Codex CLI",
		BinaryName:     "codex",
		SupportsStream: true,
		SupportsPTY:    true,
	},
	{
		ID:             KindClaude,
		Name:           "Claude Code CLI",
		BinaryName:     "claude",
		SupportsStream: true,
		SupportsPTY:    true,
	},
	{
		ID:             KindGemini,
		Name:           "Gemini CLI",
		BinaryName:     "gemini",
		SupportsStream: true,
		SupportsPTY:    true,
	},
}

// DetectedAgent describes a built-in or custom Agent CLI resolved against the
// local host environment and Policy.
type DetectedAgent struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Kind           string   `json:"kind"`
	BinaryPath     string   `json:"binary_path,omitempty"`
	Version        string   `json:"version,omitempty"`
	Available      bool     `json:"available"`
	Enabled        bool     `json:"enabled"`
	SupportsStream bool     `json:"supports_stream"`
	SupportsPTY    bool     `json:"supports_pty"`
	Modes          []string `json:"modes,omitempty"`
	DefaultMode    string   `json:"default_mode,omitempty"`
	DefaultModel   string   `json:"default_model,omitempty"`
	Custom         bool     `json:"custom,omitempty"`
	CustomMode     string   `json:"custom_mode,omitempty"`
	PromptArgs     []string `json:"prompt_args,omitempty"`
	PTYArgs        []string `json:"pty_args,omitempty"`
	ExtraArgs      []string `json:"extra_args,omitempty"`
}

// ToDescriptor converts a DetectedAgent into the wire protocol descriptor sent
// in AgentCatalog.
func (d DetectedAgent) ToDescriptor() protocol.AgentDescriptor {
	return protocol.AgentDescriptor{
		ID:             d.ID,
		Name:           d.Name,
		Kind:           d.Kind,
		Version:        d.Version,
		Available:      d.Available,
		SupportsStream: d.SupportsStream,
		SupportsPty:    d.SupportsPTY,
		Modes:          append([]string(nil), d.Modes...),
		DefaultMode:    d.DefaultMode,
	}
}

type discoveryCacheEntry struct {
	key       string
	fetchedAt time.Time
	agents    []DetectedAgent
}

var (
	discoveryCacheMu sync.Mutex
	discoveryCache   discoveryCacheEntry
)

// ClearDetectionCache invalidates the cached agent detection result.
func ClearDetectionCache() {
	discoveryCacheMu.Lock()
	discoveryCache = discoveryCacheEntry{}
	discoveryCacheMu.Unlock()
}

// Detect discovers built-in Agent CLIs using DefaultPolicy.
func Detect(ctx context.Context) []DetectedAgent {
	return DetectWithPolicy(ctx, DefaultPolicy())
}

// DetectCached returns a cached detection result when fresh and matching
// policy, or runs a fresh scan when forceRefresh is true or the cache expired.
func DetectCached(ctx context.Context, policy Policy, forceRefresh bool) []DetectedAgent {
	key := detectionCacheKey(policy)
	if !forceRefresh {
		discoveryCacheMu.Lock()
		if discoveryCache.key == key && time.Since(discoveryCache.fetchedAt) < discoveryCacheTTL && discoveryCache.agents != nil {
			out := cloneDetectedAgents(discoveryCache.agents)
			discoveryCacheMu.Unlock()
			return out
		}
		discoveryCacheMu.Unlock()
	}
	agents := DetectWithPolicy(ctx, policy)
	discoveryCacheMu.Lock()
	discoveryCache = discoveryCacheEntry{
		key:       key,
		fetchedAt: time.Now(),
		agents:    cloneDetectedAgents(agents),
	}
	discoveryCacheMu.Unlock()
	return agents
}

// DetectWithPolicy discovers all built-in Agent CLIs and custom entries from
// policy, searching both PATH and standard per-platform user bin directories.
func DetectWithPolicy(ctx context.Context, policy Policy) []DetectedAgent {
	searchDirs := candidateSearchDirs()
	return detectWithSearchDirsFor(ctx, policy, searchDirs, runtime.GOOS, func(c context.Context, binPath string) (string, bool) {
		return probeBinaryVersionInDirs(c, binPath, searchDirs)
	})
}

type versionProber func(ctx context.Context, binPath string) (string, bool)

func detectWithSearchDirs(ctx context.Context, policy Policy, searchDirs []string, prober versionProber) []DetectedAgent {
	return detectWithSearchDirsFor(ctx, policy, searchDirs, runtime.GOOS, prober)
}

func detectWithSearchDirsFor(ctx context.Context, policy Policy, searchDirs []string, goos string, prober versionProber) []DetectedAgent {
	if ctx == nil {
		ctx = context.Background()
	}
	if prober == nil {
		prober = func(c context.Context, binPath string) (string, bool) {
			return probeBinaryVersionInDirs(c, binPath, searchDirs)
		}
	}
	policy = normalizePolicy(policy)

	// Collect built-ins plus custom agents from policy.
	type task struct {
		idx     int
		builtIn *builtInSpec
		cfg     *AgentConfig
	}
	tasks := make([]task, 0, len(builtInSpecs)+len(policy.Agents))
	for i := range builtInSpecs {
		spec := builtInSpecs[i]
		var override *AgentConfig
		if cfg, ok := policy.FindAgentConfig(spec.ID); ok {
			copied := cfg
			override = &copied
		}
		tasks = append(tasks, task{idx: len(tasks), builtIn: &spec, cfg: override})
	}
	for i := range policy.Agents {
		cfg := policy.Agents[i]
		if cfg.Kind != KindCustom && isBuiltInKind(cfg.ID) {
			continue
		}
		copied := cfg
		tasks = append(tasks, task{idx: len(tasks), cfg: &copied})
	}

	results := make([]DetectedAgent, len(tasks))
	var wg sync.WaitGroup
	for _, tk := range tasks {
		wg.Add(1)
		go func(tk task) {
			defer wg.Done()
			if tk.builtIn != nil {
				results[tk.idx] = detectBuiltIn(ctx, *tk.builtIn, tk.cfg, searchDirs, goos, prober)
			} else if tk.cfg != nil {
				results[tk.idx] = detectCustom(ctx, *tk.cfg, searchDirs, goos, prober)
			}
		}(tk)
	}
	wg.Wait()
	return results
}

func detectBuiltIn(ctx context.Context, spec builtInSpec, cfg *AgentConfig, searchDirs []string, goos string, prober versionProber) DetectedAgent {
	agent := DetectedAgent{
		ID:             spec.ID,
		Name:           spec.Name,
		Kind:           spec.ID,
		SupportsStream: spec.SupportsStream,
		SupportsPTY:    spec.SupportsPTY,
		Modes:          append([]string(nil), spec.Modes...),
		DefaultMode:    spec.DefaultMode,
	}
	explicitPath := ""
	if cfg != nil {
		if cfg.Name != "" {
			agent.Name = cfg.Name
		}
		if cfg.DefaultMode != "" {
			agent.DefaultMode = cfg.DefaultMode
		}
		agent.DefaultModel = cfg.DefaultModel
		agent.ExtraArgs = append([]string(nil), cfg.ExtraArgs...)
		explicitPath = strings.TrimSpace(cfg.BinaryPath)
	}

	var candidates []string
	if explicitPath != "" {
		candidates = []string{explicitPath}
	} else {
		candidates = findBinaryCandidates(spec.BinaryName, searchDirs, goos)
	}

	var fallbackPath string
	for _, cand := range candidates {
		if !isExecutableFile(cand, goos) {
			continue
		}
		if goos == "windows" && isWindowsBatchExt(cand) {
			if _, _, err := ResolveWindowsNpmShim(cand, searchDirs); err != nil {
				continue
			}
		}
		if fallbackPath == "" {
			fallbackPath = cand
		}
		ver, ok := prober(ctx, cand)
		if ok {
			agent.BinaryPath = cand
			agent.Version = ver
			agent.Available = true
			break
		}
	}
	if !agent.Available && fallbackPath != "" {
		agent.BinaryPath = fallbackPath
		agent.Available = true
	}

	if cfg != nil {
		agent.Enabled = cfg.Enabled
	} else {
		// Built-in agents default to enabled when present on the host until
		// explicitly toggled off in policy.Agents.
		agent.Enabled = agent.Available
	}
	return agent
}

func detectCustom(ctx context.Context, cfg AgentConfig, searchDirs []string, goos string, prober versionProber) DetectedAgent {
	mode := cfg.CustomMode
	if mode == "" {
		mode = CustomModePTYOnly
	}
	name := cfg.Name
	if name == "" {
		name = cfg.ID
	}
	agent := DetectedAgent{
		ID:             cfg.ID,
		Name:           name,
		Kind:           KindCustom,
		BinaryPath:     cfg.BinaryPath,
		Enabled:        cfg.Enabled,
		SupportsStream: mode == CustomModePromptFlag,
		SupportsPTY:    true,
		DefaultMode:    cfg.DefaultMode,
		DefaultModel:   cfg.DefaultModel,
		Custom:         true,
		CustomMode:     mode,
		PromptArgs:     append([]string(nil), cfg.PromptArgs...),
		PTYArgs:        append([]string(nil), cfg.PTYArgs...),
		ExtraArgs:      append([]string(nil), cfg.ExtraArgs...),
	}
	if cfg.BinaryPath != "" && filepath.IsAbs(cfg.BinaryPath) && isExecutableFile(cfg.BinaryPath, goos) {
		if goos == "windows" && isWindowsBatchExt(cfg.BinaryPath) {
			if _, _, err := ResolveWindowsNpmShim(cfg.BinaryPath, searchDirs); err != nil {
				return agent
			}
		}
		agent.Available = true
		if ver, ok := prober(ctx, cfg.BinaryPath); ok {
			agent.Version = ver
		}
	}
	return agent
}

// EnabledAvailableAgents filters detected agents down to those that are both
// enabled by policy and available on disk.
func EnabledAvailableAgents(detected []DetectedAgent) []DetectedAgent {
	out := make([]DetectedAgent, 0, len(detected))
	for _, a := range detected {
		if a.Enabled && a.Available && strings.TrimSpace(a.BinaryPath) != "" {
			out = append(out, a)
		}
	}
	return out
}

// ResolveEnabledAgent looks up agentID among enabled and available agents.
func ResolveEnabledAgent(detected []DetectedAgent, agentID string) (DetectedAgent, error) {
	needle := strings.ToLower(strings.TrimSpace(agentID))
	if needle == "" {
		return DetectedAgent{}, fmt.Errorf("%w: agent_id is required", ErrAgentNotAllowed)
	}
	for _, a := range detected {
		if strings.ToLower(strings.TrimSpace(a.ID)) == needle {
			if !a.Enabled {
				return DetectedAgent{}, fmt.Errorf("%w: %s is disabled", ErrAgentNotAllowed, a.ID)
			}
			if !a.Available || strings.TrimSpace(a.BinaryPath) == "" {
				return DetectedAgent{}, fmt.Errorf("%w: %s is not installed on this host", ErrAgentNotAllowed, a.ID)
			}
			return a, nil
		}
	}
	return DetectedAgent{}, fmt.Errorf("%w: unknown agent %q", ErrAgentNotAllowed, agentID)
}

// BuildCatalog builds the wire AgentCatalog payload containing only enabled
// agents, valid allowed roots, defaults, and filtered recent local sessions.
func BuildCatalog(policy Policy, detected []DetectedAgent, history []protocol.AgentHistoryItem) protocol.AgentCatalog {
	enabled := EnabledAvailableAgents(detected)
	descriptors := make([]protocol.AgentDescriptor, 0, len(enabled))
	for _, a := range enabled {
		descriptors = append(descriptors, a.ToDescriptor())
	}
	validRoots := make([]string, 0, len(policy.AllowedRoots))
	seenRoot := make(map[string]struct{}, len(policy.AllowedRoots))
	for _, root := range policy.AllowedRoots {
		realRoot, err := ValidateWorkspaceDir(root, policy.AllowedRoots)
		if err != nil {
			continue
		}
		key := pathDedupKey(realRoot)
		if _, dup := seenRoot[key]; dup {
			continue
		}
		seenRoot[key] = struct{}{}
		validRoots = append(validRoots, realRoot)
	}
	defaultAgent := ""
	if len(descriptors) > 0 {
		defaultAgent = descriptors[0].ID
	}
	defaultCwd := ""
	if len(validRoots) > 0 {
		defaultCwd = validRoots[0]
	}
	return protocol.AgentCatalog{
		Agents:         descriptors,
		AllowedRoots:   validRoots,
		DefaultAgentID: defaultAgent,
		DefaultCwd:     defaultCwd,
		RecentSessions: FilterHistoryForRoots(history, validRoots),
	}
}

func candidateSearchDirs() []string {
	home, _ := os.UserHomeDir()
	localAppData := os.Getenv("LOCALAPPDATA")
	appData := os.Getenv("APPDATA")
	if runtime.GOOS == "windows" && (winlock.IsRunningAsSystem() || winlock.IsSystemProfileDir(home)) {
		if activeHome, err := winlock.ActiveConsoleUserHomeDir(); err == nil && strings.TrimSpace(activeHome) != "" {
			home = strings.TrimSpace(activeHome)
			localAppData = filepath.Join(home, "AppData", "Local")
			appData = filepath.Join(home, "AppData", "Roaming")
		}
	}
	return candidateSearchDirsFor(runtime.GOOS, os.Getenv("PATH"), home, localAppData, appData)
}

func candidateSearchDirsFor(goos, pathEnv, homeDir, localAppData, appData string) []string {
	var raw []string
	if strings.TrimSpace(pathEnv) != "" {
		raw = append(raw, filepath.SplitList(pathEnv)...)
	}
	raw = append(raw, extraSearchDirsFor(goos, homeDir, localAppData, appData)...)
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, d := range raw {
		trimmed := strings.TrimSpace(d)
		if trimmed == "" {
			continue
		}
		cleaned := filepath.Clean(trimmed)
		key := cleaned
		if goos == "windows" {
			key = strings.ToLower(cleaned)
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, cleaned)
	}
	return out
}

func extraSearchDirsFor(goos, homeDir, localAppData, appData string) []string {
	home := strings.TrimSpace(homeDir)
	if goos == "windows" {
		var dirs []string
		if la := strings.TrimSpace(localAppData); la != "" {
			programs := filepath.Join(la, "Programs")
			dirs = append(dirs, programs)
			if entries, err := os.ReadDir(programs); err == nil {
				for _, entry := range entries {
					if !entry.IsDir() {
						continue
					}
					sub := filepath.Join(programs, entry.Name())
					dirs = append(dirs, sub, filepath.Join(sub, "bin"))
				}
			}
		}
		if ad := strings.TrimSpace(appData); ad != "" {
			dirs = append(dirs, filepath.Join(ad, "npm"))
		}
		if pf := strings.TrimSpace(os.Getenv("ProgramFiles")); pf != "" {
			dirs = append(dirs, filepath.Join(pf, "nodejs"))
		}
		if home != "" {
			dirs = append(dirs,
				filepath.Join(home, ".local", "bin"),
				filepath.Join(home, ".antigravity", "bin"),
				filepath.Join(home, ".cargo", "bin"),
				filepath.Join(home, ".bun", "bin"),
				filepath.Join(home, ".volta", "bin"),
			)
		}
		return dirs
	}

	dirs := []string{
		"/opt/homebrew/bin",
		"/usr/local/bin",
	}
	if home != "" {
		dirs = append(dirs,
			filepath.Join(home, ".local", "bin"),
			filepath.Join(home, ".antigravity", "bin"),
			filepath.Join(home, ".npm-global", "bin"),
			filepath.Join(home, ".volta", "bin"),
			filepath.Join(home, ".bun", "bin"),
			filepath.Join(home, ".cargo", "bin"),
		)
		dirs = append(dirs, latestNVMNodeBinDirs(home)...)
	}
	return dirs
}

func latestNVMNodeBinDirs(home string) []string {
	nvmRoot := filepath.Join(home, ".nvm", "versions", "node")
	entries, err := os.ReadDir(nvmRoot)
	if err != nil {
		return nil
	}
	type verDir struct {
		name string
		ver  [3]int
	}
	var list []verDir
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		list = append(list, verDir{name: entry.Name(), ver: parseSemverTriple(entry.Name())})
	}
	sort.Slice(list, func(i, j int) bool {
		for k := 0; k < 3; k++ {
			if list[i].ver[k] != list[j].ver[k] {
				return list[i].ver[k] > list[j].ver[k]
			}
		}
		return list[i].name > list[j].name
	})
	out := make([]string, 0, len(list))
	for _, item := range list {
		out = append(out, filepath.Join(nvmRoot, item.name, "bin"))
	}
	return out
}

func parseSemverTriple(name string) [3]int {
	trimmed := strings.TrimPrefix(strings.TrimSpace(name), "v")
	if idx := strings.IndexAny(trimmed, "-+"); idx >= 0 {
		trimmed = trimmed[:idx]
	}
	parts := strings.Split(trimmed, ".")
	var out [3]int
	for i := 0; i < len(parts) && i < 3; i++ {
		if n, err := strconv.Atoi(parts[i]); err == nil && n >= 0 {
			out[i] = n
		}
	}
	return out
}

func findBinaryCandidates(name string, searchDirs []string, goos string) []string {
	exts := []string{""}
	if goos == "windows" {
		exts = []string{".exe", ".com", ".cmd", ".bat"}
	}
	seen := make(map[string]struct{})
	var out []string
	for _, dir := range searchDirs {
		for _, ext := range exts {
			cand := filepath.Join(dir, name+ext)
			key := cand
			if goos == "windows" {
				key = strings.ToLower(cand)
			}
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			if isExecutableFile(cand, goos) {
				out = append(out, cand)
			}
		}
	}
	return out
}

func isExecutableFile(path, goos string) bool {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return false
	}
	if goos == "windows" {
		return true
	}
	return info.Mode()&0o111 != 0
}

type versionExecFunc func(ctx context.Context, execBin string, execArgs []string) (string, bool)

func probeBinaryVersionInDirs(ctx context.Context, binPath string, searchDirs []string) (string, bool) {
	return probeBinaryVersionWithPolicy(
		ctx,
		runtime.GOOS,
		binPath,
		searchDirs,
		winlock.IsRunningAsSystem(),
		probeVersionDirect,
		probeVersionAsConsoleUser,
	)
}

// probeBinaryVersionWithPolicy enforces the LocalSystem security invariant:
// when running as NT AUTHORITY\SYSTEM on Windows, --version probes MUST execute
// under the active console user's token (or be skipped if none exists) and MUST
// NEVER execute user-writable binaries under the SYSTEM token.
func probeBinaryVersionWithPolicy(
	ctx context.Context,
	goos string,
	binPath string,
	searchDirs []string,
	isSystem bool,
	directExec versionExecFunc,
	consoleUserExec versionExecFunc,
) (string, bool) {
	execBin, execArgs, err := resolveLaunchTarget(goos, binPath, []string{"--version"}, searchDirs)
	if err != nil {
		return "", false
	}
	probeCtx, cancel := context.WithTimeout(ctx, versionProbeTimeout)
	defer cancel()
	if isSystem {
		if consoleUserExec == nil {
			return "", false
		}
		return consoleUserExec(probeCtx, execBin, execArgs)
	}
	if directExec == nil {
		return "", false
	}
	return directExec(probeCtx, execBin, execArgs)
}

func cleanVersionLine(raw string) string {
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(strings.TrimRight(line, "\r"))
		if line == "" {
			continue
		}
		var b strings.Builder
		for _, r := range line {
			if unicode.IsPrint(r) && !unicode.IsControl(r) {
				b.WriteRune(r)
			}
			if b.Len() >= maxVersionLineBytes {
				break
			}
		}
		if s := strings.TrimSpace(b.String()); s != "" {
			return s
		}
	}
	return ""
}

type limitedBuffer struct {
	buf *bytes.Buffer
	max int
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	remaining := l.max - l.buf.Len()
	if remaining > 0 {
		if len(p) > remaining {
			l.buf.Write(p[:remaining])
		} else {
			l.buf.Write(p)
		}
	}
	return len(p), nil
}

func detectionCacheKey(p Policy) string {
	var b strings.Builder
	fmt.Fprintf(&b, "v=%d|u=%d|", p.Version, p.UpdatedAt)
	for _, a := range p.Agents {
		fmt.Fprintf(&b, "%s:%s:%s:%t:%s:%s:%s:%s:%q:%q:%q;",
			a.ID, a.Name, a.Kind, a.Enabled, a.BinaryPath, a.CustomMode,
			a.DefaultMode, a.DefaultModel, a.PromptArgs, a.PTYArgs, a.ExtraArgs,
		)
	}
	return b.String()
}

func cloneDetectedAgents(in []DetectedAgent) []DetectedAgent {
	out := make([]DetectedAgent, len(in))
	for i, a := range in {
		a.Modes = append([]string(nil), a.Modes...)
		a.PromptArgs = append([]string(nil), a.PromptArgs...)
		a.PTYArgs = append([]string(nil), a.PTYArgs...)
		a.ExtraArgs = append([]string(nil), a.ExtraArgs...)
		out[i] = a
	}
	return out
}
