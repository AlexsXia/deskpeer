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
	var userToken windows.Token
	if err := windows.WTSQueryUserToken(sessionID, &userToken); err != nil {
		return nil, fmt.Errorf("query user token for session %d: %w", sessionID, err)
	}
	defer userToken.Close()
	sourceToken := userToken
	var linked windows.Token
	var returned uint32
	if err := windows.GetTokenInformation(
		userToken,
		windows.TokenLinkedToken,
		(*byte)(unsafe.Pointer(&linked)),
		uint32(unsafe.Sizeof(linked)),
		&returned,
	); err == nil && linked != 0 {
		defer linked.Close()
		sourceToken = linked
	}
	var primary windows.Token
	if err := windows.DuplicateTokenEx(sourceToken, windows.TOKEN_ALL_ACCESS, nil, windows.SecurityImpersonation, windows.TokenPrimary, &primary); err != nil {
		if sourceToken != userToken {
			err = windows.DuplicateTokenEx(userToken, windows.TOKEN_ALL_ACCESS, nil, windows.SecurityImpersonation, windows.TokenPrimary, &primary)
		}
		if err != nil {
			return nil, fmt.Errorf("duplicate user token: %w", err)
		}
	}
	defer primary.Close()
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
		return nil, fmt.Errorf("create user environment block: %w", err)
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
	mu       sync.Mutex
	handle   windows.Handle
	exited   bool
	done     chan struct{}
	doneOnce sync.Once
}

func newWindowsChild(handle windows.Handle) *windowsChild {
	child := &windowsChild{handle: handle, done: make(chan struct{})}
	go func() {
		_, _ = windows.WaitForSingleObject(handle, windows.INFINITE)
		child.mu.Lock()
		child.exited = true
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
