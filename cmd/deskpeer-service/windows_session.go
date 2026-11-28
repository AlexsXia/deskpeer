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
	var primary windows.Token
	if err := windows.DuplicateTokenEx(userToken, windows.TOKEN_ALL_ACCESS, nil, windows.SecurityImpersonation, windows.TokenPrimary, &primary); err != nil {
		return nil, fmt.Errorf("duplicate user token: %w", err)
	}
	defer primary.Close()
	command, err := buildAgentCommand(l.config)
	if err != nil {
		return nil, err
	}
	commandLine, err := windows.UTF16PtrFromString(command)
	if err != nil {
		return nil, err
	}
	var environment *uint16
	if err := windows.CreateEnvironmentBlock(&environment, primary, false); err != nil {
		environment = nil
	} else {
		defer windows.DestroyEnvironmentBlock(environment)
	}
	startup := windows.StartupInfo{Cb: uint32(unsafe.Sizeof(windows.StartupInfo{}))}
	var process windows.ProcessInformation
	flags := uint32(windows.CREATE_NO_WINDOW)
	if environment != nil {
		flags |= windows.CREATE_UNICODE_ENVIRONMENT
	}
	if err := windows.CreateProcessAsUser(primary, nil, commandLine, nil, nil, false, flags, environment, nil, &startup, &process); err != nil {
		return nil, fmt.Errorf("create agent process: %w", err)
	}
	_ = windows.CloseHandle(process.Thread)
	return newWindowsChild(process.Process), nil
}

type windowsChild struct {
	handle    windows.Handle
	done      chan struct{}
	doneOnce  sync.Once
	closeOnce sync.Once
}

func newWindowsChild(handle windows.Handle) *windowsChild {
	child := &windowsChild{handle: handle, done: make(chan struct{})}
	go func() {
		_, _ = windows.WaitForSingleObject(handle, windows.INFINITE)
		child.doneOnce.Do(func() { close(child.done) })
		child.closeHandle()
	}()
	return child
}

func (c *windowsChild) Done() <-chan struct{} { return c.done }

func (c *windowsChild) Kill() error {
	err := windows.TerminateProcess(c.handle, 1)
	select {
	case <-c.done:
	case <-time.After(5 * time.Second):
	}
	c.closeHandle()
	return err
}

func (c *windowsChild) closeHandle() {
	c.closeOnce.Do(func() { _ = windows.CloseHandle(c.handle) })
}
