//go:build windows

package screenlock

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"syngnat.top/deskpeer/internal/winlock"
)

var (
	user32              = windows.NewLazySystemDLL("user32.dll")
	wtsapi32            = windows.NewLazySystemDLL("wtsapi32.dll")
	procLockWorkStation = user32.NewProc("LockWorkStation")
	procWTSQueryToken   = wtsapi32.NewProc("WTSQueryUserToken")
)

func lockScreen() error {
	if winlock.IsSessionLocked() {
		return nil
	}
	if winlock.IsRunningAsSystem() {
		return lockActiveConsoleSessionAsUser()
	}
	return callLockWorkStation()
}

func lockCurrentUser() error {
	if winlock.IsSessionLocked() {
		return nil
	}
	return callLockWorkStation()
}

func callLockWorkStation() error {
	ok, _, err := procLockWorkStation.Call()
	if ok == 0 {
		return fmt.Errorf("LockWorkStation: %w", err)
	}
	return nil
}

func enableLockPrivileges() {
	var token windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY, &token); err != nil {
		return
	}
	defer token.Close()
	for _, name := range []string{"SeTcbPrivilege", "SeAssignPrimaryTokenPrivilege", "SeIncreaseQuotaPrivilege"} {
		privName, err := windows.UTF16PtrFromString(name)
		if err != nil {
			continue
		}
		var luid windows.LUID
		if err := windows.LookupPrivilegeValue(nil, privName, &luid); err != nil {
			continue
		}
		tp := windows.Tokenprivileges{
			PrivilegeCount: 1,
			Privileges: [1]windows.LUIDAndAttributes{
				{Luid: luid, Attributes: windows.SE_PRIVILEGE_ENABLED},
			},
		}
		_ = windows.AdjustTokenPrivileges(token, false, &tp, 0, nil, nil)
	}
}

func waitUntilSessionLocked(timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		if winlock.IsSessionLocked() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func runAsConsoleUser(primary windows.Token, environment *uint16, exePath, cmdLine string) error {
	appName, err := windows.UTF16PtrFromString(exePath)
	if err != nil {
		return err
	}
	cmdLinePtr, err := windows.UTF16PtrFromString(cmdLine)
	if err != nil {
		return err
	}
	desktop, err := windows.UTF16PtrFromString(`winsta0\default`)
	if err != nil {
		return err
	}
	startup := windows.StartupInfo{
		Cb:      uint32(unsafe.Sizeof(windows.StartupInfo{})),
		Desktop: desktop,
	}
	var proc windows.ProcessInformation
	flags := uint32(windows.CREATE_NO_WINDOW | windows.CREATE_UNICODE_ENVIRONMENT)
	if err := windows.CreateProcessAsUser(primary, appName, cmdLinePtr, nil, nil, false, flags, environment, nil, &startup, &proc); err != nil {
		return err
	}
	_ = windows.CloseHandle(proc.Thread)
	defer windows.CloseHandle(proc.Process)

	ev, waitErr := windows.WaitForSingleObject(proc.Process, uint32((3*time.Second)/time.Millisecond))
	if waitErr != nil {
		return waitErr
	}
	if ev != windows.WAIT_OBJECT_0 {
		return fmt.Errorf("lock helper did not exit within 3s")
	}
	var exitCode uint32
	if err := windows.GetExitCodeProcess(proc.Process, &exitCode); err == nil && exitCode != 0 {
		return fmt.Errorf("lock helper exited with status %d", exitCode)
	}
	return nil
}

func lockActiveConsoleSessionAsUser() error {
	enableLockPrivileges()

	sessionID := windows.WTSGetActiveConsoleSessionId()
	if sessionID == 0 || sessionID == 0xFFFFFFFF {
		return nil
	}
	var userToken windows.Token
	ok, _, callErr := procWTSQueryToken.Call(uintptr(sessionID), uintptr(unsafe.Pointer(&userToken)))
	if ok == 0 || userToken == 0 {
		return fmt.Errorf("WTSQueryUserToken(session %d): %w", sessionID, callErr)
	}
	defer userToken.Close()

	var primary windows.Token
	if err := windows.DuplicateTokenEx(userToken, windows.TOKEN_ALL_ACCESS, nil, windows.SecurityImpersonation, windows.TokenPrimary, &primary); err != nil {
		return fmt.Errorf("duplicate user token: %w", err)
	}
	defer primary.Close()

	var environment *uint16
	if err := windows.CreateEnvironmentBlock(&environment, primary, false); err != nil {
		return fmt.Errorf("create user environment block: %w", err)
	}
	defer windows.DestroyEnvironmentBlock(environment)

	var firstErr error
	// Strategy 1: invoke our own native `deskpeer-agent lock-screen` subcommand
	// inside the interactive user session so LockWorkStation() runs directly
	// without rundll32.exe signature-mismatch quirks.
	if exe, err := os.Executable(); err == nil && exe != "" {
		base := strings.ToLower(filepath.Base(exe))
		if strings.HasPrefix(base, "deskpeer-agent") {
			if runErr := runAsConsoleUser(primary, environment, exe, `"`+exe+`" lock-screen`); runErr != nil {
				firstErr = fmt.Errorf("agent lock-screen helper (session %d): %w", sessionID, runErr)
			} else if waitUntilSessionLocked(1500 * time.Millisecond) {
				return nil
			} else {
				firstErr = fmt.Errorf("agent lock-screen helper exited 0 but session %d remained unlocked", sessionID)
			}
		}
	}

	// Strategy 2: fallback to rundll32.exe user32.dll,LockWorkStation.
	sysDir, err := windows.GetSystemDirectory()
	if err != nil || sysDir == "" {
		sysDir = `C:\Windows\System32`
	}
	rundllPath := filepath.Join(sysDir, "rundll32.exe")
	if runErr := runAsConsoleUser(primary, environment, rundllPath, `"`+rundllPath+`" user32.dll,LockWorkStation`); runErr != nil {
		if firstErr != nil {
			return fmt.Errorf("%v; fallback rundll32 failed: %w", firstErr, runErr)
		}
		return fmt.Errorf("launch LockWorkStation in session %d: %w", sessionID, runErr)
	}
	if waitUntilSessionLocked(1500 * time.Millisecond) {
		return nil
	}
	if firstErr != nil {
		return fmt.Errorf("%v; fallback rundll32 also left session %d unlocked", firstErr, sessionID)
	}
	return fmt.Errorf("LockWorkStation helper completed but session %d remained unlocked", sessionID)
}
