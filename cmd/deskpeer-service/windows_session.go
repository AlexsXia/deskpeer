//go:build windows

package main

import (
	"fmt"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

type windowsSessionSource struct{}

func (windowsSessionSource) ActiveSession() (uint32, bool, error) {
	sessionID := windows.WTSGetActiveConsoleSessionId()
	if sessionID == 0 || sessionID == 0xFFFFFFFF {
		return 0, false, nil
	}
	return sessionID, true, nil
}

type windowsLauncher struct {
	config serviceConfig
}

func (l windowsLauncher) Launch(sessionID uint32) (childProcess, error) {
	var selfToken windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_DUPLICATE|windows.TOKEN_QUERY|windows.TOKEN_ASSIGN_PRIMARY, &selfToken); err != nil {
		return nil, fmt.Errorf("open service token: %w", err)
	}
	defer selfToken.Close()
	var primary windows.Token
	if err := windows.DuplicateTokenEx(selfToken, windows.TOKEN_ALL_ACCESS, nil, windows.SecurityImpersonation, windows.TokenPrimary, &primary); err != nil {
		return nil, fmt.Errorf("duplicate service token: %w", err)
	}
	defer primary.Close()
	if err := windows.SetTokenInformation(primary, windows.TokenSessionId, (*byte)(unsafe.Pointer(&sessionID)), uint32(unsafe.Sizeof(sessionID))); err != nil {
		return nil, fmt.Errorf("set session id %d on token: %w", sessionID, err)
	}
	command, err := buildAgentCommand(l.config)
	if err != nil {
		return nil, err
	}
	appName, err := windows.UTF16PtrFromString(l.config.AgentPath)
	if err != nil {
		return nil, err
	}
	commandLine, err := windows.UTF16PtrFromString(command)
	if err != nil {
		return nil, err
	}
	desktop, err := windows.UTF16PtrFromString(`winsta0\default`)
	if err != nil {
		return nil, err
	}
	var environment *uint16
	if err := windows.CreateEnvironmentBlock(&environment, primary, false); err != nil {
		return nil, fmt.Errorf("create service environment block: %w", err)
	}
	defer windows.DestroyEnvironmentBlock(environment)
	startup := windows.StartupInfo{
		Cb:      uint32(unsafe.Sizeof(windows.StartupInfo{})),
		Desktop: desktop,
	}
	var process windows.ProcessInformation
	flags := uint32(windows.CREATE_NO_WINDOW | windows.CREATE_UNICODE_ENVIRONMENT)
	if err := windows.CreateProcessAsUser(primary, appName, commandLine, nil, nil, false, flags, environment, nil, &startup, &process); err != nil {
		return nil, fmt.Errorf("create agent process: %w", err)
	}
	_ = windows.CloseHandle(process.Thread)
	return newWindowsChild(process.Process), nil
}

type windowsChild struct {
	mu          sync.Mutex
	handle      windows.Handle
	exited      bool
	exitCode    uint32
	hasExitCode bool
	done        chan struct{}
	doneOnce    sync.Once
}

func newWindowsChild(handle windows.Handle) *windowsChild {
	child := &windowsChild{handle: handle, done: make(chan struct{})}
	go func() {
		_, _ = windows.WaitForSingleObject(handle, windows.INFINITE)
		var code uint32
		hasCode := windows.GetExitCodeProcess(handle, &code) == nil
		child.mu.Lock()
		child.exited = true
		child.exitCode = code
		child.hasExitCode = hasCode
		h := child.handle
		child.handle = 0
		child.mu.Unlock()
		if h != 0 {
			_ = windows.CloseHandle(h)
		}
		child.doneOnce.Do(func() { close(child.done) })
	}()
	return child
}

func (c *windowsChild) Done() <-chan struct{} { return c.done }

func (c *windowsChild) ExitCode() (uint32, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.exitCode, c.hasExitCode
}

func (c *windowsChild) Kill() error {
	c.mu.Lock()
	var err error
	if !c.exited && c.handle != 0 {
		err = windows.TerminateProcess(c.handle, 1)
	}
	c.mu.Unlock()
	select {
	case <-c.done:
	case <-time.After(5 * time.Second):
	}
	return err
}
