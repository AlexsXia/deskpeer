package main

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/agentcli"
)

type agentCLISettingsState struct {
	mu              sync.Mutex
	loaded          bool
	detecting       bool
	detectedOnce    bool
	redetectPending bool
	redetectForce   bool
	policy          agentcli.Policy
	detected        []agentcli.DetectedAgent

	addFormOpen     bool
	draftName       string
	draftBinary     string
	draftMode       int // 0=pty_only, 1=prompt_flag
	draftPromptArgs string
	draftPtyArgs    string
	statusText      string
	errText         string

	detectFn  func(context.Context, agentcli.Policy, bool) []agentcli.DetectedAgent
	pickDirFn func() ([]string, error)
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
	st.mu.Unlock()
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
	st.mu.Unlock()

	if detectFn == nil {
		detectFn = agentcli.DetectCached
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		found := detectFn(ctx, pol, force)
		a.update(func() {
			st.mu.Lock()
			st.detected = found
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
		}
	}
	st.mu.Unlock()

	if reDetect {
		agentcli.ClearDetectionCache()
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
		items = append(items, uibridge.AgentCLISettingsItem{
			ID:             d.ID,
			Name:           d.Name,
			Kind:           d.Kind,
			BinaryPath:     d.BinaryPath,
			Version:        d.Version,
			Detected:       d.Available,
			Enabled:        d.Enabled,
			Custom:         d.Custom,
			SupportsStream: d.SupportsStream,
			SupportsPty:    d.SupportsPTY,
			Mode:           d.CustomMode,
		})
	}
	return uibridge.AgentCLISettingsState{
		Enabled:            st.policy.Enabled,
		AllowExternalGuest: st.policy.AllowExternalGuest,
		Detecting:          st.detecting,
		Agents:             items,
		AllowedRoots:       append([]string(nil), st.policy.AllowedRoots...),
		AddFormOpen:        st.addFormOpen,
		DraftName:          st.draftName,
		DraftBinary:        st.draftBinary,
		DraftMode:          st.draftMode,
		DraftPromptArgs:    st.draftPromptArgs,
		DraftPtyArgs:       st.draftPtyArgs,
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
		SetAddFormOpen: func(open bool) {
			st.mu.Lock()
			st.addFormOpen = open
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
		AddCustomAgent:   a.addCustomAgentCLI,
		PickAllowedDir:   a.pickAllowedAgentDir,
		RemoveAllowedDir: a.removeAllowedAgentDir,
	}
}

func (a *app) renderLegacyAgentCLISettingsCard(c *ui.Context, p palette) {
	s := a.buildBridgeAgentCLISettingsState()
	act := a.buildBridgeAgentCLISettingsActions()

	elevatedCard(c, p, 16, 18, 12, func() {
		ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(8).Children(func() {
			tText(c, "Remote Agent CLI").FontSize(13).FontWeight(700).TextColor(p.Text)
			ui.Box(c).Grow(1)
			if s.Enabled {
				ringStatusBadge(c, p, "Enabled", true)
			} else {
				ringStatusBadge(c, p, "Disabled", false)
			}
			detLbl := "Re-detect"
			if s.Detecting {
				detLbl = "Detecting…"
			}
			secondaryButton(c, p, detLbl, refreshSVG, s.Detecting, act.Redetect).Height(26)
		})

		tText(c, "Allow whitelisted AI coding CLIs to run remotely with zero screen streaming and strict workspace boundaries.").
			FontSize(10.5).TextColor(p.TextMuted)

		if s.Error != "" {
			ui.Text(c, s.Error).FontSize(11).TextColor(p.Danger)
		} else if s.Status != "" {
			ui.Text(c, s.Status).FontSize(11).TextColor(p.Success)
		}

		enabled := s.Enabled
		compactToggleRow(c, p, "Enable Remote Agent CLI",
			"Accept agent-only connections without screen capture, mouse/keyboard injection, or unrestricted shell access.",
			&enabled, act.SetEnabled)

		allowGuest := s.AllowExternalGuest
		compactToggleRow(c, p, "Allow external guest access",
			"When off, only trusted devices signed into your account or locally approved requests can run Agent CLIs.",
			&allowGuest, func(on bool) {
				if s.Enabled {
					act.SetAllowExternalGuest(on)
				}
			})

		ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)

		// Whitelisted Agent CLIs
		ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(8).Children(func() {
			tText(c, "Whitelisted Agent CLIs").FontSize(12).FontWeight(650).TextColor(p.Text).Grow(1)
			addLbl := "Add custom CLI"
			if s.AddFormOpen {
				addLbl = "Cancel"
			}
			secondaryButton(c, p, addLbl, nil, false, func() { act.SetAddFormOpen(!s.AddFormOpen) }).Height(26)
		})

		if s.AddFormOpen {
			a.renderLegacyAgentCustomForm(c, p, s, act)
		}

		for _, entry := range s.Agents {
			item := entry
			ui.Row(c).WidthPercent(100).Padding(7, 10).Radius(8).Background(p.SurfaceSubtle).Border(1, p.Border).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, item.Name).FontSize(11.5).FontWeight(650).TextColor(p.Text)
						if item.Detected {
							ver := tr("Detected")
							if strings.TrimSpace(item.Version) != "" {
								ver = item.Version
							}
							pillBadge(c, p, ver, badgeSuccess)
						} else {
							pillBadge(c, p, tr("Not found"), badgeNeutral)
						}
						if item.Custom {
							pillBadge(c, p, tr("Custom"), badgeAccent)
						}
					})
					pathStr := item.BinaryPath
					if pathStr == "" {
						pathStr = tr("Not detected in PATH")
					}
					ui.Text(c, pathStr).Font("monospace").FontSize(10).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
				})
				if item.Custom {
					secondaryButton(c, p, "Remove", nil, false, func() { act.RemoveCustomAgent(item.ID) }).Height(24)
				}
				en := item.Enabled
				tToggle(c, &en, item.Name)
				if en != item.Enabled && (item.Detected || item.Custom || !en) {
					act.ToggleAgent(item.ID, en)
				}
			})
		}

		ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)

		// Allowed Workspace Directories
		ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(8).Children(func() {
			tText(c, "Allowed Workspace Directories").FontSize(12).FontWeight(650).TextColor(p.Text).Grow(1)
			secondaryButton(c, p, "Add directory", nil, false, act.PickAllowedDir).Height(26)
		})
		if len(s.AllowedRoots) == 0 {
			tText(c, "Add at least one folder before running remote Agent CLIs. Home and root directories are never exposed automatically.").
				FontSize(10.5).TextColor(p.Warning)
		} else {
			for _, rootPath := range s.AllowedRoots {
				dir := rootPath
				ui.Row(c).WidthPercent(100).Padding(6, 10).Radius(8).Background(p.SurfaceSubtle).Border(1, p.Border).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Text(c, dir).Font("monospace").FontSize(10.5).TextColor(p.Text).Grow(1).SingleLine().TruncateMiddle()
					secondaryButton(c, p, "Remove", nil, false, func() { act.RemoveAllowedDir(dir) }).Height(24)
				})
			}
		}
	})
}

func (a *app) renderLegacyAgentCustomForm(c *ui.Context, p palette, s uibridge.AgentCLISettingsState, act uibridge.AgentCLISettingsActions) {
	name := s.DraftName
	bin := s.DraftBinary
	mode := s.DraftMode
	pArgs := s.DraftPromptArgs
	ptyArgs := s.DraftPtyArgs

	ui.Column(c).WidthPercent(100).Padding(10, 12).Gap(8).Radius(8).Background(p.SurfaceSubtle).Border(1, p.Border).Children(func() {
		ui.Row(c).WidthPercent(100).Gap(6).Children(func() {
			textInputField(c, p, &name, textInputOptions{
				Label: "Display name", Placeholder: "My Custom CLI", Height: 30,
				OnChange: func() { act.SetDraftName(name) },
			}).Grow(1)
			textInputField(c, p, &bin, textInputOptions{
				Label: "Binary path", Placeholder: "/usr/local/bin/my-agent", Height: 30,
				OnChange: func() { act.SetDraftBinary(bin) },
			}).Grow(2)
		})
		if craftedSegmentedFull(c, p, &mode, tr("Execution mode"), "PTY only", "Prompt flag") {
			act.SetDraftMode(mode)
		}
		if mode == 1 {
			textInputField(c, p, &pArgs, textInputOptions{
				Label: "Prompt arguments", Placeholder: "-p {{prompt}} --output-format stream-json", Height: 30,
				OnChange: func() { act.SetDraftPromptArgs(pArgs) },
			})
		}
		textInputField(c, p, &ptyArgs, textInputOptions{
			Label: "PTY arguments (optional)", Placeholder: "--interactive", Height: 30,
			OnChange: func() { act.SetDraftPtyArgs(ptyArgs) },
		})
		ui.Row(c).WidthPercent(100).Gap(8).Justify(ui.End).Children(func() {
			secondaryButton(c, p, "Cancel", nil, false, func() { act.SetAddFormOpen(false) }).Height(28)
			primaryButton(c, p, "Add CLI", nil, strings.TrimSpace(name) == "" || strings.TrimSpace(bin) == "", act.AddCustomAgent).Height(28)
		})
	})
}
