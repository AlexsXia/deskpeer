//go:build windows

package screenlock

import (
	"fmt"
	"path/filepath"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"syngnat.top/deskpeer/internal/winlock"
)

var (
	user32             = windows.NewLazySystemDLL("user32.dll")
	wtsapi32           = windows.NewLazySystemDLL("wtsapi32.dll")
	procLockWorkStation = user32.NewProc("LockWorkStation")
	procWTSQueryToken   = wtsapi32.NewProc("WTSQueryUserToken")
)

func lockScreen() error {
	if winlock.IsSessionLocked() {
		return nil
	}
	if winlock.IsRunningAsSystem() {
		if locked, err := lockActiveConsoleSessionAsUser(); locked {
			return err
		}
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

func lockActiveConsoleSessionAsUser() (bool, error) {
	sessionID := windows.WTSGetActiveConsoleSessionId()
	if sessionID == 0 || sessionID == 0xFFFFFFFF {
		return true, nil
	}
	var userToken windows.Token
	ok, _, err := procWTSQueryToken.Call(uintptr(sessionID), uintptr(unsafe.Pointer(&userToken)))
	if ok == 0 || userToken == 0 {
		return false, err
	}
	defer userToken.Close()

	var primary windows.Token
	if err := windows.DuplicateTokenEx(userToken, windows.TOKEN_ALL_ACCESS, nil, windows.SecurityImpersonation, windows.TokenPrimary, &primary); err != nil {
		return false, fmt.Errorf("duplicate user token: %w", err)
	}
	defer primary.Close()

	var environment *uint16
	if err := windows.CreateEnvironmentBlock(&environment, primary, false); err != nil {
		return false, fmt.Errorf("create user environment block: %w", err)
	}
	defer windows.DestroyEnvironmentBlock(environment)

	sysDir, err := windows.GetSystemDirectory()
	if err != nil || sysDir == "" {
		sysDir = `C:\Windows\System32`
	}
	rundllPath := filepath.Join(sysDir, "rundll32.exe")
	appName, err := windows.UTF16PtrFromString(rundllPath)
	if err != nil {
		return false, err
	}
	cmdLine, err := windows.UTF16PtrFromString(`"` + rundllPath + `" user32.dll,LockWorkStation`)
	if err != nil {
		return false, err
	}
	desktop, err := windows.UTF16PtrFromString(`winsta0\default`)
	if err != nil {
		return false, err
	}

	startup := windows.StartupInfo{
		Cb:      uint32(unsafe.Sizeof(windows.StartupInfo{})),
		Desktop: desktop,
	}
	var proc windows.ProcessInformation
	flags := uint32(windows.CREATE_NO_WINDOW | windows.CREATE_UNICODE_ENVIRONMENT)
	if err := windows.CreateProcessAsUser(primary, appName, cmdLine, nil, nil, false, flags, environment, nil, &startup, &proc); err != nil {
		return false, fmt.Errorf("launch LockWorkStation in session %d: %w", sessionID, err)
	}
	_ = windows.CloseHandle(proc.Thread)
	defer windows.CloseHandle(proc.Process)

	_, _ = windows.WaitForSingleObject(proc.Process, uint32((3*time.Second)/time.Millisecond))
	return true, nil
}
