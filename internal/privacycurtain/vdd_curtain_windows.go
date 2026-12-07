//go:build windows

package privacycurtain

import (
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"syngnat.top/deskpeer/internal/vdd"
)

const (
	vddHotkeyClassName = "DeskPeerVDDPrivacyHotkeyClass"
	hwndMessage        = ^uintptr(2) // (HWND)-3
)

var (
	vddHotkeyClassOnce sync.Once
	vddHotkeyClassErr  error
	vddHotkeyProcPtr   = syscall.NewCallback(vddHotkeyWndProc)
	vddHotkeyInstances sync.Map // hwnd uintptr -> *vddCurtain
)

// vddCurtain implements privacy blackout by switching Windows display output to
// DeskPeer's IddCx 1.2 virtual monitor (disconnecting physical displays) and
// keeping a message-only window registered for Ctrl+Alt+P local escape.
type vddCurtain struct {
	lifecycle vddLifecycle

	hkMu     sync.Mutex
	hkStop   bool
	hwnd     uintptr
	done     chan struct{}
	escapeMu sync.Mutex
	onEscape func()
	escaped  bool
}

func (v *vddCurtain) Active() bool {
	return v.lifecycle.Active()
}

func (v *vddCurtain) Enable(onLocalEscape func()) error {
	v.escapeMu.Lock()
	v.onEscape = onLocalEscape
	v.escaped = false
	v.escapeMu.Unlock()

	return v.lifecycle.Enable(
		func() (stoppableSession, error) {
			return vdd.StartPrivacySession()
		},
		v.startHotkeyLoop,
		v.stopHotkeyLoop,
	)
}

func (v *vddCurtain) Disable() {
	v.lifecycle.Disable(v.stopHotkeyLoop)
}

func (v *vddCurtain) startHotkeyLoop() error {
	ready := make(chan error, 1)
	done := make(chan struct{})

	v.hkMu.Lock()
	v.hkStop = false
	v.done = done
	go v.runHotkeyLoop(ready, done)
	v.hkMu.Unlock()

	return <-ready
}

func (v *vddCurtain) stopHotkeyLoop() {
	v.hkMu.Lock()
	v.hkStop = true
	hwnd := v.hwnd
	done := v.done
	v.hkMu.Unlock()

	if hwnd != 0 {
		_, _, _ = procPostMessageW.Call(hwnd, wmClose, 0, 0)
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(disableWaitTimeout):
		}
	}
	v.hkMu.Lock()
	if v.done == done {
		v.done = nil
		v.hwnd = 0
		v.hkStop = false
	}
	v.hkMu.Unlock()
}

func (v *vddCurtain) triggerLocalEscape() {
	v.escapeMu.Lock()
	if v.escaped {
		v.escapeMu.Unlock()
		return
	}
	v.escaped = true
	cb := v.onEscape
	v.escapeMu.Unlock()

	v.lifecycle.Escape()
	if cb != nil {
		go cb()
	}
}

func (v *vddCurtain) runHotkeyLoop(ready chan<- error, done chan struct{}) {
	defer close(done)
	runtime.LockOSThread()
	taintedGUIThread := false
	defer func() {
		// Once this OS thread touches Win32 window classes or HWNDs it is bound
		// to the current desktop; keep it locked so Go destroys it rather than
		// returning it to the shared pool where SetThreadDesktop can hit ERROR_BUSY.
		if !taintedGUIThread {
			runtime.UnlockOSThread()
		}
	}()

	taintedGUIThread = true
	hInstance, err := registerVDDHotkeyClass()
	if err != nil {
		ready <- err
		return
	}
	classUTF16, err := windows.UTF16PtrFromString(vddHotkeyClassName)
	if err != nil {
		ready <- err
		return
	}
	titleUTF16, err := windows.UTF16PtrFromString("DeskPeer VDD Hotkey")
	if err != nil {
		ready <- err
		return
	}

	hwnd, _, createErr := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(classUTF16)),
		uintptr(unsafe.Pointer(titleUTF16)),
		0,
		0, 0, 0, 0,
		hwndMessage,
		0,
		hInstance,
		0,
	)
	if hwnd == 0 {
		ready <- fmt.Errorf("create VDD hotkey window: %w", createErr)
		return
	}
	vddHotkeyInstances.Store(hwnd, v)
	defer func() {
		vddHotkeyInstances.Delete(hwnd)
		v.hkMu.Lock()
		if v.hwnd == hwnd {
			v.hwnd = 0
		}
		v.hkMu.Unlock()
	}()

	okHotkey, _, _ := procRegisterHotKey.Call(hwnd, hotkeyIDPrimary, modControl|modAlt|modNoRepeat, vkP)
	if okHotkey == 0 {
		_, _, _ = procRegisterHotKey.Call(hwnd, hotkeyIDFallback, modControl|modAlt|modShift|modNoRepeat, vkP)
	}

	v.hkMu.Lock()
	if v.hkStop {
		v.hkMu.Unlock()
		_, _, _ = procDestroyWindow.Call(hwnd)
		ready <- nil
		return
	}
	v.hwnd = hwnd
	v.hkMu.Unlock()

	ready <- nil

	var m msg
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func registerVDDHotkeyClass() (uintptr, error) {
	hInstance, _, _ := procGetModuleHandleW.Call(0)
	vddHotkeyClassOnce.Do(func() {
		classUTF16, err := windows.UTF16PtrFromString(vddHotkeyClassName)
		if err != nil {
			vddHotkeyClassErr = err
			return
		}
		wcx := wndClassExW{
			CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
			LpfnWndProc:   vddHotkeyProcPtr,
			HInstance:     hInstance,
			LpszClassName: classUTF16,
		}
		atom, _, regErr := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wcx)))
		if atom == 0 {
			vddHotkeyClassErr = fmt.Errorf("register VDD hotkey class: %w", regErr)
		}
	})
	return hInstance, vddHotkeyClassErr
}

func vddHotkeyWndProc(hwnd uintptr, uMsg uint32, wParam, lParam uintptr) uintptr {
	switch uMsg {
	case wmHotkey:
		if raw, ok := vddHotkeyInstances.Load(hwnd); ok {
			if ctrl, ok := raw.(*vddCurtain); ok {
				ctrl.triggerLocalEscape()
			}
		}
		_, _, _ = procDestroyWindow.Call(hwnd)
		return 0
	case wmClose:
		_, _, _ = procDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		vddHotkeyInstances.Delete(hwnd)
		_, _, _ = procUnregisterHotKey.Call(hwnd, hotkeyIDPrimary)
		_, _, _ = procUnregisterHotKey.Call(hwnd, hotkeyIDFallback)
		_, _, _ = procPostQuitMessage.Call(0)
		return 0
	default:
		ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(uMsg), wParam, lParam)
		return ret
	}
}
