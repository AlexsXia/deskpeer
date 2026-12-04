//go:build windows

package winlock

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

const (
	desktopReadObjects = 0x0001
	uoiName            = 2
	seeMaskNoCloseProc = 0x00000040
	swHide             = 0
	errorAccessDenied  = windows.ERROR_ACCESS_DENIED
)

var (
	dpapiEntropy = []byte("DeskPeer.WinLock.v1")

	user32               = syscall.NewLazyDLL("user32.dll")
	shell32              = syscall.NewLazyDLL("shell32.dll")
	wtsapi32             = syscall.NewLazyDLL("wtsapi32.dll")
	userenv              = syscall.NewLazyDLL("userenv.dll")
	procOpenInputDesktop = user32.NewProc("OpenInputDesktop")
	procSetThreadDesktop = user32.NewProc("SetThreadDesktop")
	procCloseDesktop     = user32.NewProc("CloseDesktop")
	procGetUserObjInfoW  = user32.NewProc("GetUserObjectInformationW")
	procSendInput        = user32.NewProc("SendInput")
	procShellExecuteExW  = shell32.NewProc("ShellExecuteExW")
	procWTSQueryUserToken      = wtsapi32.NewProc("WTSQueryUserToken")
	procGetUserProfileDirectoryW = userenv.NewProc("GetUserProfileDirectoryW")
)

type shellExecuteInfoW struct {
	CbSize         uint32
	FMask          uint32
	Hwnd           uintptr
	LpVerb         *uint16
	LpFile         *uint16
	LpParameters   *uint16
	LpDirectory    *uint16
	NShow          int32
	HInstApp       uintptr
	LpIDList       uintptr
	LpClass        *uint16
	HkeyClass      uintptr
	DwHotKey       uint32
	HIconOrMonitor uintptr
	HProcess       windows.Handle
}

func Supported() bool { return true }

func CurrentUserSIDString() string {
	tu, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil || tu == nil || tu.User.Sid == nil {
		return ""
	}
	return tu.User.Sid.String()
}

func IsRunningAsSystem() bool {
	sysSID, err := windows.CreateWellKnownSid(windows.WinLocalSystemSid)
	if err != nil {
		return false
	}
	tu, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil || tu == nil || tu.User.Sid == nil {
		return false
	}
	return tu.User.Sid.Equals(sysSID)
}

// ActiveConsoleUserHomeDir resolves the active console user's profile directory.
func ActiveConsoleUserHomeDir() (string, error) {
	sessionID := windows.WTSGetActiveConsoleSessionId()
	if sessionID == 0 || sessionID == 0xFFFFFFFF {
		return "", errors.New("no active Windows console user session")
	}
	var userToken windows.Token
	r1, _, callErr := procWTSQueryUserToken.Call(uintptr(sessionID), uintptr(unsafe.Pointer(&userToken)))
	if r1 == 0 {
		return "", fmt.Errorf("WTSQueryUserToken: %w", callErr)
	}
	defer userToken.Close()

	buf := make([]uint16, 260)
	size := uint32(len(buf))
	ok, _, err := procGetUserProfileDirectoryW.Call(
		uintptr(userToken),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
	)
	if ok == 0 {
		if errors.Is(err, windows.ERROR_INSUFFICIENT_BUFFER) && size > uint32(len(buf)) {
			buf = make([]uint16, size)
			ok, _, err = procGetUserProfileDirectoryW.Call(
				uintptr(userToken),
				uintptr(unsafe.Pointer(&buf[0])),
				uintptr(unsafe.Pointer(&size)),
			)
		}
		if ok == 0 {
			return "", fmt.Errorf("GetUserProfileDirectoryW: %w", err)
		}
	}
	home := strings.TrimSpace(windows.UTF16ToString(buf))
	if home == "" {
		return "", errors.New("empty user profile directory")
	}
	return home, nil
}

func applyLockedFileDACL(path string) error {
	sddl := buildLockedFileSDDL(CurrentUserSIDString())
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return fmt.Errorf("parse locked file SDDL: %w", err)
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return fmt.Errorf("extract locked file DACL: %w", err)
	}
	if err := windows.SetNamedSecurityInfo(
		path,
		windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil,
		nil,
		dacl,
		nil,
	); err != nil {
		return fmt.Errorf("apply locked file DACL: %w", err)
	}
	return nil
}

func SaveCredential(path, secret string) error {
	if err := ValidateCredential(secret); err != nil {
		return err
	}
	if strings.TrimSpace(path) == "" {
		return errors.New("credential path is required")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create credential directory: %w", err)
	}

	plain := []byte(secret)
	defer clear(plain)
	entropy := windows.DataBlob{Size: uint32(len(dpapiEntropy)), Data: &dpapiEntropy[0]}
	in := windows.DataBlob{Size: uint32(len(plain)), Data: &plain[0]}
	var out windows.DataBlob
	flags := uint32(windows.CRYPTPROTECT_UI_FORBIDDEN | windows.CRYPTPROTECT_LOCAL_MACHINE)
	if err := windows.CryptProtectData(&in, nil, &entropy, 0, nil, flags, &out); err != nil {
		return fmt.Errorf("encrypt Windows unlock credential: %w", err)
	}
	defer func() { _, _ = windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data))) }()
	if out.Data == nil || out.Size == 0 {
		return errors.New("encrypt Windows unlock credential returned empty data")
	}
	cipher := append([]byte(nil), unsafe.Slice(out.Data, int(out.Size))...)

	tmp, err := os.CreateTemp(dir, ".unlock-cred-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp credential file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := applyLockedFileDACL(tmpName); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("protect temp credential file: %w", err)
	}
	if _, err := tmp.Write(cipher); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("save unlock credential: %w", err)
	}
	if err := applyLockedFileDACL(path); err != nil {
		return fmt.Errorf("protect unlock credential file: %w", err)
	}
	return nil
}

func LoadCredential(path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", errors.New("credential path is required")
	}
	cipher, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if len(cipher) == 0 {
		return "", errors.New("unlock credential file is empty")
	}
	entropy := windows.DataBlob{Size: uint32(len(dpapiEntropy)), Data: &dpapiEntropy[0]}
	in := windows.DataBlob{Size: uint32(len(cipher)), Data: &cipher[0]}
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(&in, nil, &entropy, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return "", fmt.Errorf("decrypt Windows unlock credential: %w", err)
	}
	defer func() { _, _ = windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data))) }()
	if out.Data == nil || out.Size == 0 {
		return "", errors.New("decrypted unlock credential is empty")
	}
	plain := append([]byte(nil), unsafe.Slice(out.Data, int(out.Size))...)
	secret := string(plain)
	clear(plain)
	return secret, nil
}

func DeleteCredential(path string) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	err := os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func HasCredential(path string) bool {
	if strings.TrimSpace(path) == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && !info.IsDir() && info.Size() > 0
}

func ActiveInputDesktopName() (string, error) {
	hDesk, _, callErr := procOpenInputDesktop.Call(0, 0, uintptr(desktopReadObjects))
	if hDesk == 0 {
		if errno, ok := callErr.(syscall.Errno); ok && errno == errorAccessDenied {
			return "", ErrSecureDesktopDenied
		}
		return "", fmt.Errorf("OpenInputDesktop: %w", callErr)
	}
	defer procCloseDesktop.Call(hDesk)

	var buf [128]uint16
	var needed uint32
	ok, _, err := procGetUserObjInfoW.Call(
		hDesk,
		uoiName,
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)*2),
		uintptr(unsafe.Pointer(&needed)),
	)
	if ok == 0 {
		return "", fmt.Errorf("GetUserObjectInformationW: %w", err)
	}
	return windows.UTF16ToString(buf[:]), nil
}

func IsSessionLocked() bool {
	name, err := ActiveInputDesktopName()
	if errors.Is(err, ErrSecureDesktopDenied) {
		return true
	}
	if err != nil {
		return false
	}
	return strings.EqualFold(name, "Winlogon")
}

func UnlockLockScreen(secret string) error {
	if err := ValidateCredential(secret); err != nil {
		return err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hDesk, _, callErr := procOpenInputDesktop.Call(0, 0, uintptr(windows.MAXIMUM_ALLOWED))
	if hDesk == 0 {
		if errno, ok := callErr.(syscall.Errno); ok && errno == errorAccessDenied {
			return ErrSecureDesktopDenied
		}
		return fmt.Errorf("OpenInputDesktop: %w", callErr)
	}
	defer procCloseDesktop.Call(hDesk)

	if ok, _, err := procSetThreadDesktop.Call(hDesk); ok == 0 {
		if errno, ok := err.(syscall.Errno); ok && errno == errorAccessDenied {
			return ErrSecureDesktopDenied
		}
		return fmt.Errorf("SetThreadDesktop: %w", err)
	}

	name, _ := ActiveInputDesktopName()
	if !strings.EqualFold(name, "Winlogon") {
		return ErrNotLocked
	}

	// Dismiss the Windows lock screen curtain so LogonUI exposes the password/PIN box.
	if err := sendVK(win.VK_SPACE); err != nil {
		return err
	}
	time.Sleep(450 * time.Millisecond)

	units := utf16.Encode([]rune(secret))
	defer clear(units)
	for _, code := range units {
		if err := sendUnicodeUnit(code); err != nil {
			return err
		}
		time.Sleep(15 * time.Millisecond)
	}
	if err := sendVK(win.VK_RETURN); err != nil {
		return err
	}

	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(250 * time.Millisecond)
		if !IsSessionLocked() {
			return nil
		}
	}
	return errors.New("Windows session remained locked after entering credential")
}

func sendVK(vk uint16) error {
	var down win.KEYBD_INPUT
	down.Type = win.INPUT_KEYBOARD
	down.Ki.WVk = vk
	if sent, _, err := procSendInput.Call(1, uintptr(unsafe.Pointer(&down)), unsafe.Sizeof(down)); sent == 0 {
		return fmt.Errorf("SendInput keydown: %w", err)
	}
	var up win.KEYBD_INPUT
	up.Type = win.INPUT_KEYBOARD
	up.Ki.WVk = vk
	up.Ki.DwFlags = win.KEYEVENTF_KEYUP
	if sent, _, err := procSendInput.Call(1, uintptr(unsafe.Pointer(&up)), unsafe.Sizeof(up)); sent == 0 {
		return fmt.Errorf("SendInput keyup: %w", err)
	}
	return nil
}

func sendUnicodeUnit(code uint16) error {
	var down win.KEYBD_INPUT
	down.Type = win.INPUT_KEYBOARD
	down.Ki.WScan = code
	down.Ki.DwFlags = win.KEYEVENTF_UNICODE
	if sent, _, err := procSendInput.Call(1, uintptr(unsafe.Pointer(&down)), unsafe.Sizeof(down)); sent == 0 {
		return fmt.Errorf("SendInput unicode down: %w", err)
	}
	var up win.KEYBD_INPUT
	up.Type = win.INPUT_KEYBOARD
	up.Ki.WScan = code
	up.Ki.DwFlags = win.KEYEVENTF_UNICODE | win.KEYEVENTF_KEYUP
	if sent, _, err := procSendInput.Call(1, uintptr(unsafe.Pointer(&up)), unsafe.Sizeof(up)); sent == 0 {
		return fmt.Errorf("SendInput unicode up: %w", err)
	}
	return nil
}

func QueryServiceStatus() ServiceStatus {
	handle, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return ServiceUnknown
	}
	m := &mgr.Mgr{Handle: handle}
	defer m.Disconnect()

	sHandle, err := windows.OpenService(m.Handle, windows.StringToUTF16Ptr(ServiceName), windows.SERVICE_QUERY_STATUS)
	if err != nil {
		if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
			return ServiceNotInstalled
		}
		return ServiceUnknown
	}
	service := &mgr.Service{Name: ServiceName, Handle: sHandle}
	defer service.Close()

	st, err := service.Query()
	if err != nil {
		return ServiceUnknown
	}
	if st.State == svc.Running {
		return ServiceRunning
	}
	return ServiceStopped
}

func IsServiceRunning() bool {
	return QueryServiceStatus() == ServiceRunning
}

func QueryServiceBinaryConfig() (ServiceBinaryConfig, error) {
	handle, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return ServiceBinaryConfig{}, err
	}
	m := &mgr.Mgr{Handle: handle}
	defer m.Disconnect()

	sHandle, err := windows.OpenService(m.Handle, windows.StringToUTF16Ptr(ServiceName), windows.SERVICE_QUERY_CONFIG)
	if err != nil {
		return ServiceBinaryConfig{}, err
	}
	service := &mgr.Service{Name: ServiceName, Handle: sHandle}
	defer service.Close()

	cfg, err := service.Config()
	if err != nil {
		return ServiceBinaryConfig{}, err
	}
	return ParseServiceBinaryPath(cfg.BinaryPathName), nil
}

func InstallServiceElevated(serviceExe, agentExe, configPath, ownerSID string) error {
	params := fmt.Sprintf(`install --agent "%s" --config "%s"`, agentExe, configPath)
	if strings.TrimSpace(ownerSID) != "" {
		params += fmt.Sprintf(` --owner-sid "%s"`, strings.TrimSpace(ownerSID))
	}
	return runElevatedCommand(serviceExe, params)
}

func UninstallServiceElevated(serviceExe string) error {
	return runElevatedCommand(serviceExe, "uninstall")
}

func runElevatedCommand(exePath, params string) error {
	verbPtr, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return err
	}
	filePtr, err := windows.UTF16PtrFromString(exePath)
	if err != nil {
		return err
	}
	paramPtr, err := windows.UTF16PtrFromString(params)
	if err != nil {
		return err
	}
	dirPtr, _ := windows.UTF16PtrFromString(filepath.Dir(exePath))
	sei := shellExecuteInfoW{
		CbSize:       uint32(unsafe.Sizeof(shellExecuteInfoW{})),
		FMask:        seeMaskNoCloseProc,
		LpVerb:       verbPtr,
		LpFile:       filePtr,
		LpParameters: paramPtr,
		LpDirectory:  dirPtr,
		NShow:        swHide,
	}
	ok, _, callErr := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&sei)))
	if ok == 0 {
		return fmt.Errorf("UAC elevation failed: %w", callErr)
	}
	if sei.HProcess == 0 {
		return nil
	}
	defer windows.CloseHandle(sei.HProcess)
	event, err := windows.WaitForSingleObject(sei.HProcess, 30*1000)
	if err != nil {
		return err
	}
	if event != windows.WAIT_OBJECT_0 {
		return errors.New("elevated service command timed out")
	}
	var code uint32
	if err := windows.GetExitCodeProcess(sei.HProcess, &code); err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("service command exited with status %d", code)
	}
	return nil
}
