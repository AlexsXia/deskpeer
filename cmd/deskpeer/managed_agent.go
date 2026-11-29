package main

import (
	"context"
	"errors"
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

	"syngnat.top/deskpeer/internal/identity"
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
	if path := strings.TrimSpace(os.Getenv("DESKPEER_AGENT_EXE")); path != "" {
		candidates = append(candidates, path)
	}
	if dir, err := mygo.App.Path(mygo.PathResources); err == nil && strings.TrimSpace(dir) != "" {
		candidates = append(candidates,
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
		)
	}
	if cwd, err := os.Getwd(); err == nil {
		candidates = append(candidates,
			filepath.Join(cwd, "resources", "windows-amd64", "deskpeer-agent.exe"),
			filepath.Join(cwd, "resources", "windows-amd64", "deskpeer-agent"),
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
	return "", errors.New("deskpeer-agent.exe is missing from the DeskPeer client package")
}

func (a *app) ensureManagedTargetDevice(ctx context.Context) (string, error) {
	path := managedAgentIdentityPath()
	id, err := identity.LoadOrCreate(path)
	if err != nil {
		return "", err
	}
	devices, err := a.client.ListDevices(ctx)
	if err != nil {
		return "", err
	}
	if id.DeviceID != "" {
		for _, device := range devices {
			if device.ID == id.DeviceID && device.Role == "target" {
				return device.ID, nil
			}
		}
	}
	publicKey, err := id.PublicBundle()
	if err != nil {
		return "", err
	}
	device, err := a.client.CreateDevice(ctx, managedTargetDeviceName(), runtime.GOOS, publicKey, "target")
	if err != nil {
		return "", err
	}
	id.DeviceID = device.ID
	if err := id.Save(path); err != nil {
		return "", err
	}
	return device.ID, nil
}

func (a *app) newManagedAgentCommand(executable string) *exec.Cmd {
	cmd := exec.Command(executable)
	cmd.Env = append(os.Environ(),
		"DESKPEER_URL="+a.client.BaseURL(),
		"DESKPEER_SESSION_PATH="+sessionstore.DefaultPath(),
		"DESKPEER_IDENTITY_PATH="+managedAgentIdentityPath(),
		"DESKPEER_GUEST_CODE_PATH="+managedAgentGuestCodePath(),
		"DESKPEER_LOG_FILE="+managedAgentLogPath(),
		"DESKPEER_DEVICE_NAME="+managedTargetDeviceName(),
		"DESKPEER_PARENT_PID="+strconv.Itoa(os.Getpid()),
	)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	configureManagedAgentProcess(cmd)
	return cmd
}

func (a *app) startManagedAgent() {
	if a.user.ID == "" || a.guestMode {
		return
	}
	executable, err := managedAgentExecutable()
	if err != nil {
		a.managed.mu.Lock()
		a.managed.err = err.Error()
		a.managed.mu.Unlock()
		log.Printf("start managed agent: %v", err)
		return
	}
	cmd := a.newManagedAgentCommand(executable)

	a.managed.mu.Lock()
	if a.managed.cmd != nil {
		a.managed.mu.Unlock()
		return
	}
	a.managed.err = ""
	a.managed.wanted = true
	a.managed.cmd = cmd
	a.managed.mu.Unlock()

	if err := cmd.Start(); err != nil {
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
	log.Printf("managed agent started: %s", executable)
	go a.waitManagedAgent(cmd)
	go a.watchManagedAgentIdentity()
}

func (a *app) waitManagedAgent(cmd *exec.Cmd) {
	err := cmd.Wait()
	a.managed.mu.Lock()
	if a.managed.cmd == cmd {
		a.managed.cmd = nil
	}
	wanted := a.managed.wanted
	a.managed.mu.Unlock()
	if err != nil {
		log.Printf("managed agent exited: %v", err)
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
