//go:build windows

package capture

import (
	"context"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	winESContinuous      uintptr = 0x80000000
	winESSystemRequired  uintptr = 0x00000001
	winESDisplayRequired uintptr = 0x00000002

	winInputMouse      uint32 = 0
	winMouseEventMove  uint32 = 0x0001
	winHoldAwakePeriod        = 30 * time.Second
)

var (
	wakeKernel32DLL             = windows.NewLazySystemDLL("kernel32.dll")
	procSetThreadExecutionState = wakeKernel32DLL.NewProc("SetThreadExecutionState")
	procWakeSendInput           = dxgiUser32DLL.NewProc("SendInput")
)

type winMouseInput struct {
	dx          int32
	dy          int32
	mouseData   uint32
	dwFlags     uint32
	time        uint32
	dwExtraInfo uintptr
}

type winInputEvent struct {
	inputType uint32
	_         uint32
	mi        winMouseInput
}

// wakeDisplayPlatform wakes a powered-off Windows monitor (熄屏) and nudges
// DWM on a static LockApp / Winlogon desktop so DXGI Desktop Duplication
// receives a fresh present immediately.
func wakeDisplayPlatform() bool {
	if err := procSetThreadExecutionState.Find(); err == nil {
		_, _, _ = procSetThreadExecutionState.Call(winESDisplayRequired | winESSystemRequired)
	}
	done := make(chan bool, 1)
	go func() {
		runtime.LockOSThread()
		desktopAttached := false
		defer func() {
			if !desktopAttached {
				runtime.UnlockOSThread()
			}
		}()

		origDesk, _, _ := procDXGIGetThreadDesktop.Call(uintptr(windows.GetCurrentThreadId()))
		hDesk, _, _ := procDXGIOpenInputDesktop.Call(0, 0, uintptr(windows.MAXIMUM_ALLOWED))
		if hDesk != 0 {
			if ok, _, _ := procDXGISetThreadDesktop.Call(hDesk); ok != 0 {
				desktopAttached = true
				defer func() {
					if origDesk != 0 && origDesk != hDesk {
						_, _, _ = procDXGISetThreadDesktop.Call(origDesk)
					}
					if ok, _, _ := procDXGICloseDesktop.Call(hDesk); ok == 0 {
						go closeDeferredDXGIDesktop(hDesk)
					}
				}()
			} else {
				_, _, _ = procDXGICloseDesktop.Call(hDesk)
			}
		}

		sent := sendWakeMouseNudge()
		done <- sent
	}()

	select {
	case ok := <-done:
		return ok || procSetThreadExecutionState.Find() == nil
	case <-time.After(250 * time.Millisecond):
		return true
	}
}

func sendWakeMouseNudge() bool {
	if err := procWakeSendInput.Find(); err != nil {
		return false
	}
	ev := winInputEvent{
		inputType: winInputMouse,
		mi: winMouseInput{
			dx:      1,
			dy:      0,
			dwFlags: winMouseEventMove,
		},
	}
	r1, _, _ := procWakeSendInput.Call(1, uintptr(unsafe.Pointer(&ev)), unsafe.Sizeof(ev))
	time.Sleep(15 * time.Millisecond)
	ev.mi.dx = -1
	r2, _, _ := procWakeSendInput.Call(1, uintptr(unsafe.Pointer(&ev)), unsafe.Sizeof(ev))
	return r1 != 0 || r2 != 0
}

// holdDisplayAwakePlatform keeps the Windows display powered on for the life of
// ctx using a dedicated locked OS thread because SetThreadExecutionState is
// per-thread.
func holdDisplayAwakePlatform(ctx context.Context) {
	if err := procSetThreadExecutionState.Find(); err != nil {
		return
	}
	done := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(done)

		flags := winESContinuous | winESDisplayRequired | winESSystemRequired
		_, _, _ = procSetThreadExecutionState.Call(flags)
		defer func() {
			_, _, _ = procSetThreadExecutionState.Call(winESContinuous)
		}()

		ticker := time.NewTicker(winHoldAwakePeriod)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_, _, _ = procSetThreadExecutionState.Call(flags)
			}
		}
	}()
	<-done
	_ = syscall.Errno(0)
}
