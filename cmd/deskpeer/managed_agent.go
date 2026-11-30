package main

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"syngnat.top/deskpeer/internal/hostsession"
	"syngnat.top/deskpeer/internal/identity"
	"syngnat.top/deskpeer/internal/mediaexec"
	"syngnat.top/deskpeer/internal/permission"
	"syngnat.top/deskpeer/internal/sessionstore"
)

type managedAgentState struct {
	mu     sync.Mutex
	cmd    *exec.Cmd
	wanted bool
	err    string
}

func managedAgentIdentityPath() string {
	if path := strings.TrimSpace(os.Getenv("DESKPEER_MANAGED_AGENT_IDENTITY_PATH")); path != "" {
		if absolute, err := filepath.Abs(path); err == nil {
			return absolute
		}
		return path
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "DeskPeer", "managed-agent-identity.json")
}

func managedAgentGuestCodePath() string {
	if path := strings.TrimSpace(os.Getenv("DESKPEER_MANAGED_AGENT_GUEST_CODE_PATH")); path != "" {
		if absolute, err := filepath.Abs(path); err == nil {
			return absolute
		}
		return path
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "DeskPeer", "managed-guest-code.json")
}

func managedAgentLogPath() string {
	if path := strings.TrimSpace(os.Getenv("DESKPEER_MANAGED_AGENT_LOG_PATH")); path != "" {
		if absolute, err := filepath.Abs(path); err == nil {
			return absolute
		}
		return path
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "DeskPeer", "managed-agent.log")
}

func managedTargetDeviceName() string {
	if name := strings.TrimSpace(os.Getenv("DESKPEER_DEVICE_NAME")); name != "" {
		return name
	}
	if name, err := os.Hostname(); err == nil && strings.TrimSpace(name) != "" {
		return name
	}
	return "DeskPeer PC"
}

func managedAgentExecutable() (string, error) {
	var candidates []string
	platformDir := runtime.GOOS + "-" + runtime.GOARCH
	if path := strings.TrimSpace(os.Getenv("DESKPEER_AGENT_EXE")); path != "" {
		candidates = append(candidates, path)
	}
	if dir, err := mygo.App.Path(mygo.PathResources); err == nil && strings.TrimSpace(dir) != "" {
		candidates = append(candidates,
			filepath.Join(dir, "DeskPeerAgent.app", "Contents", "MacOS", "deskpeer-agent"),
			filepath.Join(dir, "deskpeer-agent.exe"),
			filepath.Join(dir, "deskpeer-agent"),
			filepath.Join(dir, "windows-amd64", "deskpeer-agent.exe"),
			filepath.Join(dir, "windows-amd64", "deskpeer-agent"),
		)
	}
	if executable, err := os.Executable(); err == nil {
		dir := filepath.Dir(executable)
		candidates = append(candidates,
			filepath.Join(dir, "deskpeer-agent.exe"),
			filepath.Join(dir, "deskpeer-agent"),
			filepath.Join(dir, "..", "Resources", "deskpeer-agent.exe"),
			filepath.Join(dir, "..", "Resources", "deskpeer-agent"),
		)
	}
	if cwd, err := os.Getwd(); err == nil {
		candidates = append(candidates,
			filepath.Join(cwd, "resources", platformDir, "DeskPeerAgent.app", "Contents", "MacOS", "deskpeer-agent"),
			filepath.Join(cwd, "resources", platformDir, "deskpeer-agent.exe"),
			filepath.Join(cwd, "resources", platformDir, "deskpeer-agent"),
			filepath.Join(cwd, "resources", "windows-amd64", "deskpeer-agent.exe"),
			filepath.Join(cwd, "resources", "windows-amd64", "deskpeer-agent"),
			filepath.Join(cwd, "build", platformDir, "deskpeer-agent.exe"),
			filepath.Join(cwd, "build", platformDir, "deskpeer-agent"),
			filepath.Join(cwd, "build", "windows-amd64", "deskpeer-agent.exe"),
			filepath.Join(cwd, "build", "windows-amd64", "deskpeer-agent"),
		)
	}
	seen := make(map[string]bool, len(candidates))
	for _, candidate := range candidates {
		candidate = filepath.Clean(candidate)
		if seen[candidate] {
			continue
		}
		seen[candidate] = true
		info, err := os.Stat(candidate)
		if err == nil && !info.IsDir() {
			return candidate, nil
		}
	}
	return "", errors.New("deskpeer-agent is missing from the DeskPeer client package")
}

func (a *app) newManagedAgentCommand(executable string, shareOnly bool) (*exec.Cmd, error) {
	launchExecutable := executable
	if appIsDev() {
		if runtime.GOOS != "darwin" {
			if repoRoot, ok := devAgentRepoRoot(); ok {
				stale := executable == ""
				if !stale {
					stale, _ = devAgentStale(repoRoot, executable)
				}
				if stale {
					staged, buildErr := stageBuiltManagedAgent(repoRoot)
					if buildErr == nil {
						launchExecutable = staged
					} else {
						if executable == "" {
							return nil, fmt.Errorf("build development agent: %w", buildErr)
						}
						log.Printf("build development agent failed (%v); falling back to %s", buildErr, executable)
					}
				}
			}
		}
		if launchExecutable == executable && shouldStageManagedAgent() {
			staged, err := stageManagedAgentExecutable(executable)
			if err != nil {
				return nil, fmt.Errorf("stage development agent: %w", err)
			}
			launchExecutable = staged
		}
	}
	cmd := exec.Command(launchExecutable)
	env := []string{
		"DESKPEER_URL=" + a.client.BaseURL(),
		"DESKPEER_PARENT_BUNDLE_ID=" + permission.BundleIdentifier(),
		"DESKPEER_SESSION_PATH=" + sessionstore.DefaultPath(),
		"DESKPEER_IDENTITY_PATH=" + managedAgentIdentityPath(),
		"DESKPEER_GUEST_CODE_PATH=" + managedAgentGuestCodePath(),
		"DESKPEER_LOG_FILE=" + managedAgentLogPath(),
		"DESKPEER_HOST_SESSION_PATH=" + hostsession.StatePath(),
		"DESKPEER_HOST_SESSION_COMMAND_PATH=" + hostsession.CommandPath(),
		"DESKPEER_HOST_APPROVAL_PATH=" + hostsession.ApprovalStatePath(),
		"DESKPEER_HOST_APPROVAL_COMMAND_PATH=" + hostsession.ApprovalCommandPath(),
		"DESKPEER_PERMISSION_STATUS_PATH=" + permission.StatusPath(),
		"DESKPEER_DEVICE_NAME=" + managedTargetDeviceName(),
		"DESKPEER_PARENT_PID=" + strconv.Itoa(os.Getpid()),
	}
	if ffmpeg, ffmpegErr := mediaexec.FindFFmpeg(); ffmpegErr == nil {
		env = append(env, "DESKPEER_FFMPEG_PATH="+ffmpeg)
	}
	if shareOnly {
		env = append(env, "DESKPEER_SHARE_ONLY=1")
	}
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	configureManagedAgentProcess(cmd)
	return cmd, nil
}

func (a *app) startManagedAgent() {
	if a.guestMode {
		return
	}
	a.managed.mu.Lock()
	if a.managed.cmd != nil {
		a.managed.mu.Unlock()
		return
	}
	a.managed.wanted = true
	a.managed.err = ""
	a.managed.mu.Unlock()

	fail := func(err error) {
		a.managed.mu.Lock()
		a.managed.wanted = false
		a.managed.err = err.Error()
		a.managed.mu.Unlock()
		log.Printf("start managed agent: %v", err)
	}

	if warning := staleDevMacAgentWarning(); warning != "" {
		log.Printf("WARNING: %s", warning)
	}
	executable, err := managedAgentExecutable()
	if err != nil {
		if appIsDev() && runtime.GOOS != "darwin" {
			if _, ok := devAgentRepoRoot(); ok {
				executable = ""
				err = nil
			}
		}
		if err != nil {
			fail(err)
			return
		}
	}
	shareOnly := a.user.ID == ""
	cmd, err := a.newManagedAgentCommand(executable, shareOnly)
	if err != nil {
		fail(err)
		return
	}

	a.managed.mu.Lock()
	if !a.managed.wanted || a.managed.cmd != nil {
		a.managed.mu.Unlock()
		cleanupStagedAgentCommand(cmd)
		return
	}
	a.managed.cmd = cmd
	a.managed.mu.Unlock()

	if err := cmd.Start(); err != nil {
		cleanupStagedAgentCommand(cmd)
		a.managed.mu.Lock()
		if a.managed.cmd == cmd {
			a.managed.cmd = nil
		}
		a.managed.wanted = false
		a.managed.err = err.Error()
		a.managed.mu.Unlock()
		log.Printf("start managed agent process: %v", err)
		return
	}
	log.Printf("managed agent started: %s", cmd.Path)
	go a.waitManagedAgent(cmd)
	if !shareOnly {
		go a.watchManagedAgentIdentity()
	}
}
func (a *app) waitManagedAgent(cmd *exec.Cmd) {
	err := cmd.Wait()
	cleanupStagedAgentCommand(cmd)
	a.managed.mu.Lock()
	current := a.managed.cmd == cmd
	if current {
		a.managed.cmd = nil
	}
	wanted := a.managed.wanted
	a.managed.mu.Unlock()
	if err != nil {
		log.Printf("managed agent exited: %v", err)
	}
	if current && !a.quitting {
		_ = hostsession.ClearState(hostsession.StatePath())
		_ = hostsession.ClearApproval(hostsession.ApprovalStatePath())
		_ = hostsession.ClearApprovalCommand(hostsession.ApprovalCommandPath())
		a.update(func() {
			a.clearHostSessionUI()
		})
	}
	if !wanted || a.quitting {
		return
	}
	time.Sleep(2 * time.Second)
	a.update(func() {
		a.startManagedAgent()
	})
}

func (a *app) stopManagedAgent() {
	_ = hostsession.ClearState(hostsession.StatePath())
	_ = hostsession.ClearApproval(hostsession.ApprovalStatePath())
	_ = hostsession.ClearApprovalCommand(hostsession.ApprovalCommandPath())
	a.managed.mu.Lock()
	a.managed.wanted = false
	cmd := a.managed.cmd
	a.managed.cmd = nil
	a.managed.mu.Unlock()
	if cmd != nil && cmd.Process != nil {
		if err := cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
			log.Printf("stop managed agent: %v", err)
		}
	}
}

func (a *app) restartManagedAgent() {
	a.managed.mu.Lock()
	wanted := a.managed.wanted
	a.managed.mu.Unlock()
	if !wanted {
		return
	}
	a.stopManagedAgent()
	a.startManagedAgent()
}

func (a *app) watchManagedAgentIdentity() {
	for attempt := 0; attempt < 40; attempt++ {
		a.managed.mu.Lock()
		wanted := a.managed.wanted
		a.managed.mu.Unlock()
		if !wanted {
			return
		}
		id, err := identity.Load(managedAgentIdentityPath())
		if err == nil && id.DeviceID != "" {
			a.update(func() {
				a.refreshLocalAgentState()
				a.refreshDevices()
			})
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
}
