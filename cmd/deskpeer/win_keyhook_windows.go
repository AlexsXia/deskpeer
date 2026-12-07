//go:build windows

package main

import (
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"github.com/egoist/mygo/ui"
)

const (
	whKeyboardLL  = 13
	wmKeyDown     = 0x0100
	wmKeyUp       = 0x0101
	wmSysKeyDown  = 0x0104
	wmSysKeyUp    = 0x0105
	wmQuit        = 0x0012
	llkhfExtended = 0x01
	llkhfInjected = 0x10
)

var (
	winKeyUser32              = syscall.NewLazyDLL("user32.dll")
	winKeyKernel32            = syscall.NewLazyDLL("kernel32.dll")
	procSetWindowsHookExW     = winKeyUser32.NewProc("SetWindowsHookExW")
	procUnhookWindowsHookEx   = winKeyUser32.NewProc("UnhookWindowsHookEx")
	procCallNextHookEx        = winKeyUser32.NewProc("CallNextHookEx")
	procGetMessageW           = winKeyUser32.NewProc("GetMessageW")
	procPostThreadMessageW    = winKeyUser32.NewProc("PostThreadMessageW")
	procGetForegroundWindow   = winKeyUser32.NewProc("GetForegroundWindow")
	procGetWindowThreadProcID = winKeyUser32.NewProc("GetWindowThreadProcessId")
	procGetCurrentThreadID    = winKeyKernel32.NewProc("GetCurrentThreadId")

	winKeyHookCBOnce  sync.Once
	winKeyHookCBPtr   uintptr
	activeWinKeyHook  atomic.Pointer[winKeyHook]
)

type kbdLLHookStruct struct {
	vkCode      uint32
	scanCode    uint32
	flags       uint32
	time        uint32
	dwExtraInfo uintptr
}

type win32Msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	ptX     int32
	ptY     int32
}

type winKeyHook struct {
	target   atomic.Pointer[controllerSession]
	pid      uint32
	state    winKeyHookState
	events   chan ui.InputEvent
	threadID atomic.Uint32
	ready    chan struct{}
	stopOnce sync.Once
	done     chan struct{}
}

func winKeyNativePtr(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}

func ensureWinKeyHookCallback() uintptr {
	winKeyHookCBOnce.Do(func() {
		winKeyHookCBPtr = syscall.NewCallback(func(nCode, wParam, lParam uintptr) uintptr {
			if int32(nCode) >= 0 && lParam != 0 {
				if h := activeWinKeyHook.Load(); h != nil {
					kb := (*kbdLLHookStruct)(winKeyNativePtr(lParam))
					if kb.flags&llkhfInjected == 0 {
						var down, valid bool
						switch wParam {
						case wmKeyDown, wmSysKeyDown:
							down, valid = true, true
						case wmKeyUp, wmSysKeyUp:
							down, valid = false, true
						}
						if valid {
							active := h.isForegroundSessionActive()
							extended := kb.flags&llkhfExtended != 0
							if intercept, ev := h.state.process(kb.vkCode, uint16(kb.scanCode), extended, down, active); intercept {
								select {
								case h.events <- ev:
								default:
								}
								return 1
							}
						}
					}
				}
			}
			r, _, _ := procCallNextHookEx.Call(0, nCode, wParam, lParam)
			return r
		})
	})
	return winKeyHookCBPtr
}

func (h *winKeyHook) isForegroundSessionActive() bool {
	if h == nil {
		return false
	}
	cs := h.target.Load()
	if cs == nil || !cs.isActiveTab() || !cs.canCaptureWinKey() {
		return false
	}
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 {
		return false
	}
	var fgPID uint32
	_, _, _ = procGetWindowThreadProcID.Call(hwnd, uintptr(unsafe.Pointer(&fgPID)))
	return fgPID == h.pid
}

func (h *winKeyHook) resetState() {
	if h != nil {
		h.state.reset()
	}
}

func (a *app) syncWinKeyHookTarget() {
	if a == nil {
		return
	}
	var target *controllerSession
	if cur := a.session; cur != nil && !cur.closed.Load() && !cur.ended.Load() && !cur.isNonDesktopMode() {
		target = cur
	}
	a.winKeyHookMu.Lock()
	h := a.appWinKeyHook
	if target == nil {
		if h != nil {
			h.target.Store(nil)
			h.resetState()
		}
		a.winKeyHookMu.Unlock()
		return
	}
	if h == nil {
		h = &winKeyHook{
			pid:    uint32(os.Getpid()),
			events: make(chan ui.InputEvent, 64),
			ready:  make(chan struct{}),
			done:   make(chan struct{}),
		}
		h.target.Store(target)
		a.appWinKeyHook = h
		activeWinKeyHook.Store(h)
		a.winKeyHookMu.Unlock()
		target.winKeyHook = h
		go func() {
			for ev := range h.events {
				curTarget := h.target.Load()
				if curTarget == nil || curTarget.closed.Load() || !curTarget.isActiveTab() {
					continue
				}
				curTarget.handleKey(ev)
			}
		}()
		go func() {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			defer close(h.done)

			tid, _, _ := procGetCurrentThreadID.Call()
			h.threadID.Store(uint32(tid))

			cb := ensureWinKeyHookCallback()
			hookHandle, _, _ := procSetWindowsHookExW.Call(whKeyboardLL, cb, 0, 0)
			close(h.ready)
			if hookHandle == 0 {
				h.target.Store(nil)
				activeWinKeyHook.CompareAndSwap(h, nil)
				a.winKeyHookMu.Lock()
				if a.appWinKeyHook == h {
					a.appWinKeyHook = nil
				}
				a.winKeyHookMu.Unlock()
				h.stopOnce.Do(func() {
					close(h.events)
				})
				return
			}
			defer func() {
				activeWinKeyHook.CompareAndSwap(h, nil)
				_, _, _ = procUnhookWindowsHookEx.Call(hookHandle)
			}()

			var msg win32Msg
			for {
				r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
				if int32(r) <= 0 {
					break
				}
			}
		}()
		return
	}
	prev := h.target.Swap(target)
	if prev != target {
		h.resetState()
	}
	target.winKeyHook = h
	a.winKeyHookMu.Unlock()
}

func (a *app) stopAppWinKeyHook() {
	if a == nil {
		return
	}
	a.winKeyHookMu.Lock()
	h := a.appWinKeyHook
	a.appWinKeyHook = nil
	a.winKeyHookMu.Unlock()
	if h == nil {
		return
	}
	h.stopOnce.Do(func() {
		h.target.Store(nil)
		activeWinKeyHook.CompareAndSwap(h, nil)
		h.state.reset()
		<-h.ready
		if tid := h.threadID.Load(); tid != 0 {
			_, _, _ = procPostThreadMessageW.Call(uintptr(tid), wmQuit, 0, 0)
		}
		<-h.done
		close(h.events)
	})
}

func (cs *controllerSession) startWinKeyHook() {
	if cs != nil && cs.app != nil {
		cs.app.syncWinKeyHookTarget()
	}
}

func (cs *controllerSession) stopWinKeyHook() {
	if cs == nil {
		return
	}
	cs.winKeyHook = nil
	if cs.app != nil {
		cs.app.syncWinKeyHookTarget()
	}
}
