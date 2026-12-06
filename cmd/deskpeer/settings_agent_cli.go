package main

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/agentcli"
	"syngnat.top/deskpeer/internal/protocol"
)

type agentCLISettingsState struct {
	mu              sync.Mutex
	loaded          bool
	detecting       bool
	detectedOnce    bool
	redetectPending bool
	redetectForce   bool
	policy               agentcli.Policy
	detected             []agentcli.DetectedAgent
	discoveredWorkspaces []protocol.AgentDiscoveredWorkspace

	draftRootPath    string
	addFormOpen      bool
	draftName        string
	draftBinary      string
	draftMode        int // 0=pty_only, 1=prompt_flag
	draftPromptArgs  string
	draftPtyArgs     string
	editingAgentID   string
	editBinaryPath   string
	editDefaultModel string
	editExtraArgs    string
	statusText       string
	errText          string

	detectFn             func(context.Context, agentcli.Policy, bool) []agentcli.DetectedAgent
	discoverWorkspacesFn func(agentcli.Policy) []protocol.AgentDiscoveredWorkspace
	pickDirFn            func() ([]string, error)
	pickFileFn           func() ([]string, error)
}

func (a *app) ensureAgentCLISettingsState() *agentCLISettingsState {
	if a.agentCLI == nil {
		a.agentCLI = &agentCLISettingsState{
			policy: agentcli.DefaultPolicy(),
		}
	}
	return a.agentCLI
}

func (a *app) loadAgentCLISettings() {
	st := a.ensureAgentCLISettingsState()
	pol, err := agentcli.LoadPolicy(agentcli.PolicyPath())
	st.mu.Lock()
	if err == nil {
		st.policy = pol
		st.errText = ""
	} else {
		st.policy = agentcli.DefaultPolicy()
		st.errText = readableError(err)
	}
	st.loaded = true
	discoverFn := st.discoverWorkspacesFn
	polSnapshot := st.policy
	st.mu.Unlock()
	if discoverFn != nil {
		foundWS := discoverFn(polSnapshot)
		st.mu.Lock()
		st.discoveredWorkspaces = foundWS
		st.mu.Unlock()
	}
}

func (a *app) ensureAgentCLISettingsLoaded() *agentCLISettingsState {
	st := a.ensureAgentCLISettingsState()
	st.mu.Lock()
	loaded := st.loaded
	st.mu.Unlock()
	if !loaded {
		a.loadAgentCLISettings()
	}
	return st
}

func (a *app) detectAgentCLIsAsync(force bool) {
	st := a.ensureAgentCLISettingsLoaded()
	st.mu.Lock()
	if st.detecting {
		if force {
			st.redetectPending = true
			st.redetectForce = true
		}
		st.mu.Unlock()
		return
	}
	if !force && st.detectedOnce {
		st.mu.Unlock()
		return
	}
	st.detecting = true
	st.redetectPending = false
	st.redetectForce = false
	pol := st.policy
	detectFn := st.detectFn
	discoverFn := st.discoverWorkspacesFn
	st.mu.Unlock()

	if detectFn == nil {
		detectFn = agentcli.DetectCached
	}
	if discoverFn == nil {
		discoverFn = agentcli.DiscoverNativeWorkspaces
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		found := detectFn(ctx, pol, force)
		workspaces := discoverFn(pol)
		a.update(func() {
			st.mu.Lock()
			st.detected = found
			for i := range workspaces {
				workspaces[i].Allowed = uibridge.IsPathWithinAnyRoot(workspaces[i].Path, st.policy.AllowedRoots)
			}
			st.discoveredWorkspaces = workspaces
			st.detecting = false
			st.detectedOnce = true
			pending := st.redetectPending
			pendingForce := st.redetectForce
			st.redetectPending = false
			st.redetectForce = false
			if force && !pending {
				avail := 0
				for _, item := range found {
					if item.Available {
						avail++
					}
				}
				st.statusText = trf("Detected %d Agent CLI(s) on this device.", avail)
				st.errText = ""
			}
			st.mu.Unlock()
			if pending {
				a.detectAgentCLIsAsync(pendingForce)
			}
		})
	}()
}

func (a *app) mutateAgentCLIPolicy(mutate func(*agentcli.Policy) error, statusMsg string, reDetect bool) {
	st := a.ensureAgentCLISettingsLoaded()
	st.mu.Lock()
	next := st.policy
	next.AllowedRoots = append([]string(nil), st.policy.AllowedRoots...)
	next.Agents = append([]agentcli.AgentConfig(nil), st.policy.Agents...)
	if err := mutate(&next); err != nil {
		st.errText = err.Error()
		st.statusText = ""
		st.mu.Unlock()
		return
	}
	if err := agentcli.SavePolicy(agentcli.PolicyPath(), next); err != nil {
		st.errText = readableError(err)
		st.statusText = ""
		st.mu.Unlock()
		return
	}
	st.policy = next
	st.errText = ""
	st.statusText = statusMsg
	for i := range st.detected {
		if cfg, ok := next.FindAgentConfig(st.detected[i].ID); ok {
			st.detected[i].Enabled = cfg.Enabled
			st.detected[i].DefaultModel = cfg.DefaultModel
			st.detected[i].ExtraArgs = append([]string(nil), cfg.ExtraArgs...)
		}
	}
	for i := range st.discoveredWorkspaces {
		st.discoveredWorkspaces[i].Allowed = uibridge.IsPathWithinAnyRoot(st.discoveredWorkspaces[i].Path, next.AllowedRoots)
	}
	st.mu.Unlock()

	if reDetect {
		agentcli.InvalidateDetectCache()
		a.detectAgentCLIsAsync(true)
	}
}

func (a *app) setAgentCLIEnabled(on bool) {
	msg := tr("Remote Agent CLI disabled.")
	if on {
		msg = tr("Remote Agent CLI enabled.")
	}
	a.mutateAgentCLIPolicy(func(p *agentcli.Policy) error {
		p.Enabled = on
		return nil
	}, msg, false)
	if on {
		a.detectAgentCLIsAsync(false)
	}
}

func (a *app) setAgentCLIAllowExternalGuest(on bool) {
	msg := tr("External guest Agent CLI access disabled.")
	if on {
		msg = tr("External guest Agent CLI access enabled.")
	}
	a.mutateAgentCLIPolicy(func(p *agentcli.Policy) error {
		p.AllowExternalGuest = on
		return nil
	}, msg, false)
}

func (a *app) toggleAgentCLIEntry(id string, on bool) {
	a.mutateAgentCLIPolicy(func(p *agentcli.Policy) error {
		return p.SetAgentEnabled(id, on)
	}, tr("Agent CLI whitelist updated."), false)
}

func (a *app) removeCustomAgentCLI(id string) {
	a.mutateAgentCLIPolicy(func(p *agentcli.Policy) error {
		if !p.RemoveCustomAgent(id) {
			return fmt.Errorf("custom agent %q not found", id)
		}
		return nil
	}, tr("Custom Agent CLI removed."), true)
}

func (a *app) startEditAgentCLI(id string) {
	st := a.ensureAgentCLISettingsLoaded()
	id = strings.ToLower(strings.TrimSpace(id))
	if id == "" {
		return
	}
	st.mu.Lock()
	if st.editingAgentID == id {
		st.editingAgentID = ""
		st.errText = ""
		st.mu.Unlock()
		return
	}
	st.addFormOpen = false
	st.editingAgentID = id
	st.editBinaryPath = ""
	st.editDefaultModel = ""
	st.editExtraArgs = ""
	if cfg, ok := st.policy.FindAgentConfig(id); ok {
		st.editBinaryPath = cfg.BinaryPath
		st.editDefaultModel = cfg.DefaultModel
		st.editExtraArgs = joinArgvTokens(cfg.ExtraArgs)
	} else {
		for _, d := range st.detected {
			if strings.EqualFold(d.ID, id) {
				st.editDefaultModel = d.DefaultModel
				st.editExtraArgs = joinArgvTokens(d.ExtraArgs)
				break
			}
		}
	}
	st.errText = ""
	st.mu.Unlock()
}

func (a *app) cancelEditAgentCLI() {
	st := a.ensureAgentCLISettingsState()
	st.mu.Lock()
	st.editingAgentID = ""
	st.errText = ""
	st.mu.Unlock()
}

func (a *app) saveAgentCLIConfig() {
	st := a.ensureAgentCLISettingsLoaded()
	st.mu.Lock()
	id := strings.ToLower(strings.TrimSpace(st.editingAgentID))
	bin := strings.TrimSpace(st.editBinaryPath)
	model := strings.TrimSpace(st.editDefaultModel)
	extraRaw := st.editExtraArgs
	detectedEnabled := false
	for _, d := range st.detected {
		if strings.EqualFold(d.ID, id) {
			detectedEnabled = d.Enabled
			break
		}
	}
	st.mu.Unlock()

	if id == "" {
		return
	}
	extraArgs := splitArgvTokens(extraRaw)

	a.mutateAgentCLIPolicy(func(p *agentcli.Policy) error {
		if existing, ok := p.FindAgentConfig(id); ok && existing.Kind == agentcli.KindCustom {
			existing.BinaryPath = bin
			existing.DefaultModel = model
			existing.ExtraArgs = extraArgs
			return p.UpsertCustomAgent(existing)
		}
		override := agentcli.AgentConfig{
			ID:           id,
			Kind:         id,
			Enabled:      detectedEnabled,
			BinaryPath:   bin,
			DefaultModel: model,
			ExtraArgs:    extraArgs,
		}
		if existing, ok := p.FindAgentConfig(id); ok {
			override.Name = existing.Name
			override.Enabled = existing.Enabled
			override.DefaultMode = existing.DefaultMode
		}
		return p.UpsertAgentOverride(override)
	}, tr("Agent CLI configuration saved."), true)

	st.mu.Lock()
	if st.errText == "" {
		st.editingAgentID = ""
	}
	st.mu.Unlock()
}

func (a *app) pickAgentBinaryFile(apply func(string)) {
	st := a.ensureAgentCLISettingsState()
	st.mu.Lock()
	picker := st.pickFileFn
	st.mu.Unlock()
	if picker == nil {
		parent := a.win
		picker = func() ([]string, error) {
			return mygo.Dialog.Open(mygo.OpenDialogOptions{
				Parent: parent,
				Title:  tr("Select Agent CLI executable"),
			})
		}
	}
	go func() {
		paths, err := picker()
		if err != nil {
			a.update(func() {
				st.mu.Lock()
				st.errText = readableError(err)
				st.mu.Unlock()
			})
			return
		}
		if len(paths) == 0 {
			return
		}
		chosen := strings.TrimSpace(paths[0])
		if chosen == "" {
			return
		}
		a.update(func() {
			if apply != nil {
				apply(chosen)
			}
		})
	}()
}

func (a *app) addCustomAgentCLI() {
	st := a.ensureAgentCLISettingsState()
	st.mu.Lock()
	name := strings.TrimSpace(st.draftName)
	bin := strings.TrimSpace(st.draftBinary)
	modeIdx := st.draftMode
	promptArgsRaw := st.draftPromptArgs
	ptyArgsRaw := st.draftPtyArgs
	st.mu.Unlock()

	customMode := agentcli.CustomModePTYOnly
	var promptArgs []string
	if modeIdx == 1 {
		customMode = agentcli.CustomModePromptFlag
		promptArgs = splitArgvTokens(promptArgsRaw)
	}
	ptyArgs := splitArgvTokens(ptyArgsRaw)

	cfg := agentcli.AgentConfig{
		Name:       name,
		Kind:       agentcli.KindCustom,
		Enabled:    true,
		BinaryPath: bin,
		CustomMode: customMode,
		PromptArgs: promptArgs,
		PTYArgs:    ptyArgs,
	}
	a.mutateAgentCLIPolicy(func(p *agentcli.Policy) error {
		return p.UpsertCustomAgent(cfg)
	}, tr("Custom Agent CLI added."), true)

	st.mu.Lock()
	if st.errText == "" {
		st.addFormOpen = false
		st.draftName = ""
		st.draftBinary = ""
		st.draftMode = 0
		st.draftPromptArgs = ""
		st.draftPtyArgs = ""
	}
	st.mu.Unlock()
}

func (a *app) pickAllowedAgentDir() {
	st := a.ensureAgentCLISettingsState()
	st.mu.Lock()
	picker := st.pickDirFn
	st.mu.Unlock()
	if picker == nil {
		parent := a.win
		picker = func() ([]string, error) {
			return mygo.Dialog.Open(mygo.OpenDialogOptions{
				Parent:            parent,
				Title:             tr("Select allowed workspace directory"),
				Directory:         true,
				CreateDirectories: true,
			})
		}
	}
	go func() {
		paths, err := picker()
		if err != nil {
			a.update(func() {
				st.mu.Lock()
				st.errText = readableError(err)
				st.mu.Unlock()
			})
			return
		}
		if len(paths) == 0 {
			return
		}
		chosen := strings.TrimSpace(paths[0])
		if chosen == "" {
			return
		}
		a.update(func() {
			a.addAllowedAgentDir(chosen)
		})
	}()
}

func (a *app) addDraftAllowedAgentDir() {
	st := a.ensureAgentCLISettingsLoaded()
	st.mu.Lock()
	dir := strings.TrimSpace(st.draftRootPath)
	st.mu.Unlock()
	if dir == "" {
		return
	}
	a.addAllowedAgentDir(dir)
	st.mu.Lock()
	if st.errText == "" {
		st.draftRootPath = ""
	}
	st.mu.Unlock()
}

func (a *app) addAllowedAgentDir(dir string) {
	a.mutateAgentCLIPolicy(func(p *agentcli.Policy) error {
		_, err := p.AddAllowedRoot(dir)
		return err
	}, tr("Allowed workspace directory added."), false)
}

func (a *app) removeAllowedAgentDir(dir string) {
	a.mutateAgentCLIPolicy(func(p *agentcli.Policy) error {
		p.RemoveAllowedRoot(dir)
		return nil
	}, tr("Allowed workspace directory removed."), false)
}

func joinArgvTokens(args []string) string {
	if len(args) == 0 {
		return ""
	}
	parts := make([]string, 0, len(args))
	for _, a := range args {
		if strings.ContainsAny(a, " \t\n\"'") {
			parts = append(parts, `"`+strings.ReplaceAll(a, `"`, `\"`)+`"`)
		} else {
			parts = append(parts, a)
		}
	}
	return strings.Join(parts, " ")
}

func splitArgvTokens(raw string) []string {
	var out []string
	var cur strings.Builder
	var quote rune
	escaped := false
	flush := func() {
		if cur.Len() > 0 {
			out = append(out, cur.String())
			cur.Reset()
		}
	}
	for _, r := range raw {
		if escaped {
			cur.WriteRune(r)
			escaped = false
			continue
		}
		if r == '\\' && quote != '\'' {
			escaped = true
			continue
		}
		if quote != 0 {
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
			continue
		}
		if r == '"' || r == '\'' {
			quote = r
			continue
		}
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
			flush()
			continue
		}
		cur.WriteRune(r)
	}
	if escaped {
		cur.WriteRune('\\')
	}
	flush()
	return out
}

func (a *app) buildBridgeAgentCLISettingsState() uibridge.AgentCLISettingsState {
	st := a.ensureAgentCLISettingsLoaded()
	st.mu.Lock()
	defer st.mu.Unlock()

	items := make([]uibridge.AgentCLISettingsItem, 0, len(st.detected))
	for _, d := range st.detected {
		cfgBin := ""
		defModel := d.DefaultModel
		extraArgs := d.ExtraArgs
		if cfg, ok := st.policy.FindAgentConfig(d.ID); ok {
			cfgBin = cfg.BinaryPath
			if cfg.DefaultModel != "" {
				defModel = cfg.DefaultModel
			}
			if len(cfg.ExtraArgs) > 0 {
				extraArgs = cfg.ExtraArgs
			}
		}
		items = append(items, uibridge.AgentCLISettingsItem{
			ID:                   d.ID,
			Name:                 d.Name,
			Kind:                 d.Kind,
			BinaryPath:           d.BinaryPath,
			ConfiguredBinaryPath: cfgBin,
			DefaultModel:         defModel,
			ExtraArgs:            joinArgvTokens(extraArgs),
			Version:              d.Version,
			Detected:             d.Available,
			Enabled:              d.Enabled,
			Custom:               d.Custom,
			SupportsStream:       d.SupportsStream,
			SupportsPty:          d.SupportsPTY,
			Mode:                 d.CustomMode,
			StatusReason:         d.StatusReason,
		})
	}
	discovered := make([]uibridge.AgentDiscoveredWorkspaceOption, 0, len(st.discoveredWorkspaces))
	for _, ws := range st.discoveredWorkspaces {
		discovered = append(discovered, uibridge.AgentDiscoveredWorkspaceOption{
			Path:         ws.Path,
			AgentIDs:     append([]string(nil), ws.AgentIDs...),
			Allowed:      ws.Allowed,
			SessionCount: ws.SessionCount,
			LastUsedAt:   ws.LastUsedAt,
		})
	}
	return uibridge.AgentCLISettingsState{
		Enabled:              st.policy.Enabled,
		AllowExternalGuest:   st.policy.AllowExternalGuest,
		Detecting:            st.detecting,
		Agents:               items,
		AllowedRoots:         append([]string(nil), st.policy.AllowedRoots...),
		DiscoveredWorkspaces: discovered,
		DraftRootPath:      st.draftRootPath,
		AddFormOpen:        st.addFormOpen,
		DraftName:          st.draftName,
		DraftBinary:        st.draftBinary,
		DraftMode:          st.draftMode,
		DraftPromptArgs:    st.draftPromptArgs,
		DraftPtyArgs:       st.draftPtyArgs,
		EditingAgentID:     st.editingAgentID,
		EditBinaryPath:     st.editBinaryPath,
		EditDefaultModel:   st.editDefaultModel,
		EditExtraArgs:      st.editExtraArgs,
		Status:             st.statusText,
		Error:              st.errText,
	}
}

func (a *app) buildBridgeAgentCLISettingsActions() uibridge.AgentCLISettingsActions {
	st := a.ensureAgentCLISettingsState()
	return uibridge.AgentCLISettingsActions{
		SetEnabled:            a.setAgentCLIEnabled,
		SetAllowExternalGuest: a.setAgentCLIAllowExternalGuest,
		Redetect:              func() { a.detectAgentCLIsAsync(true) },
		ToggleAgent:           a.toggleAgentCLIEntry,
		RemoveCustomAgent:     a.removeCustomAgentCLI,
		StartEditAgent:        a.startEditAgentCLI,
		CancelEditAgent:       a.cancelEditAgentCLI,
		SetEditBinaryPath: func(v string) {
			st.mu.Lock()
			st.editBinaryPath = v
			st.mu.Unlock()
		},
		PickEditBinaryPath: func() {
			a.pickAgentBinaryFile(func(path string) {
				st.mu.Lock()
				st.editBinaryPath = path
				st.mu.Unlock()
			})
		},
		SetEditDefaultModel: func(v string) {
			st.mu.Lock()
			st.editDefaultModel = v
			st.mu.Unlock()
		},
		SetEditExtraArgs: func(v string) {
			st.mu.Lock()
			st.editExtraArgs = v
			st.mu.Unlock()
		},
		SaveAgentConfig: a.saveAgentCLIConfig,
		SetAddFormOpen: func(open bool) {
			st.mu.Lock()
			st.addFormOpen = open
			if open {
				st.editingAgentID = ""
			}
			st.errText = ""
			st.mu.Unlock()
		},
		SetDraftName: func(v string) {
			st.mu.Lock()
			st.draftName = v
			st.mu.Unlock()
		},
		SetDraftBinary: func(v string) {
			st.mu.Lock()
			st.draftBinary = v
			st.mu.Unlock()
		},
		PickDraftBinary: func() {
			a.pickAgentBinaryFile(func(path string) {
				st.mu.Lock()
				st.draftBinary = path
				st.mu.Unlock()
			})
		},
		SetDraftMode: func(m int) {
			st.mu.Lock()
			st.draftMode = m
			st.mu.Unlock()
		},
		SetDraftPromptArgs: func(v string) {
			st.mu.Lock()
			st.draftPromptArgs = v
			st.mu.Unlock()
		},
		SetDraftPtyArgs: func(v string) {
			st.mu.Lock()
			st.draftPtyArgs = v
			st.mu.Unlock()
		},
		AddCustomAgent: a.addCustomAgentCLI,
		PickAllowedDir: a.pickAllowedAgentDir,
		SetDraftRootPath: func(v string) {
			st.mu.Lock()
			st.draftRootPath = v
			st.mu.Unlock()
		},
		AddDraftRootPath:  a.addDraftAllowedAgentDir,
		AddAllowedDirPath: a.addAllowedAgentDir,
		RemoveAllowedDir:  a.removeAllowedAgentDir,
	}
}
