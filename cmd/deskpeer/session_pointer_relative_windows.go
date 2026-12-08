//go:build windows

package main

import (
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"
)

const (
	wmDestroy   = 0x0002
	wmKillFocus = 0x0008
	wmInput     = 0x00FF
	wmAppUnhook = 0x8000 + 72

	ridInput          = 0x10000003
	rimTypeMouse      = 0
	ridevRemove       = 0x00000001
	ridevInputSink    = 0x00000100
	mouseMoveAbsolute = 0x0001
)

var (
	relUser32                 = syscall.NewLazyDLL("user32.dll")
	procGetWindowLongPtrW     = relUser32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtrW     = relUser32.NewProc("SetWindowLongPtrW")
	procCallWindowProcW       = relUser32.NewProc("CallWindowProcW")
	procDefWindowProcRelW     = relUser32.NewProc("DefWindowProcW")
	procGetClientRect         = relUser32.NewProc("GetClientRect")
	procClientToScreen        = relUser32.NewProc("ClientToScreen")
	procClipCursor            = relUser32.NewProc("ClipCursor")
	procShowCursor            = relUser32.NewProc("ShowCursor")
	procRegisterRawInputDevs  = relUser32.NewProc("RegisterRawInputDevices")
	procGetRawInputData       = relUser32.NewProc("GetRawInputData")
	procIsWindowRel           = relUser32.NewProc("IsWindow")
	procSendMessageTimeoutW   = relUser32.NewProc("SendMessageTimeoutW")
	procGetForegroundWinRel   = relUser32.NewProc("GetForegroundWindow")
	procGetWinThreadProcIDRel = relUser32.NewProc("GetWindowThreadProcessId")
	procGetCurrentThreadIDRel = syscall.NewLazyDLL("kernel32.dll").NewProc("GetCurrentThreadId")

	relWndProcOnce sync.Once
	relWndProcPtr  uintptr
	winRelMu       sync.Mutex
	winRelHooks    = make(map[uintptr]*winRelativeMouseLock)
	winOrigWndProc = make(map[uintptr]uintptr)
)

const smtoAbortIfHung = 0x0002

type winRect struct {
	Left, Top, Right, Bottom int32
}

type winPoint struct {
	X, Y int32
}

type rawInputDevice struct {
	UsagePage uint16
	Usage     uint16
	Flags     uint32
	Target    uintptr
}

type rawInputHeader struct {
	Type   uint32
	Size   uint32
	Device uintptr
	WParam uintptr
}

type rawMouse struct {
	Flags            uint16
	Pad              uint16
	Buttons          uint32
	RawButtons       uint32
	LastX            int32
	LastY            int32
	ExtraInformation uint32
}

type winRelativeMouseLock struct {
	mu           sync.Mutex
	hwnd         uintptr
	hookGen      uint64
	hooked       bool
	cursorHidden bool
	active       atomic.Bool
	onDelta      func(dx, dy float64)
	onAutoUnlock func()
}

func newPlatformRelativeMouseLock() relativeMouseLock {
	return &winRelativeMouseLock{}
}

func gwlpWndProcIndex() uintptr {
	idx := -4
	return uintptr(idx)
}

func ensureRelMouseWndProc() uintptr {
	relWndProcOnce.Do(func() {
		relWndProcPtr = syscall.NewCallback(winRelMouseWndProc)
	})
	return relWndProcPtr
}

func restoreOrigWndProcIfIdle(hwnd uintptr, destroy bool) {
	if hwnd == 0 {
		return
	}
	wndProc := ensureRelMouseWndProc()
	winRelMu.Lock()
	_, active := winRelHooks[hwnd]
	orig := winOrigWndProc[hwnd]
	if !active && orig != 0 && orig != wndProc {
		cur, _, _ := procGetWindowLongPtrW.Call(hwnd, gwlpWndProcIndex())
		if cur == wndProc {
			_, _, _ = procSetWindowLongPtrW.Call(hwnd, gwlpWndProcIndex(), orig)
			delete(winOrigWndProc, hwnd)
		} else if destroy {
			delete(winOrigWndProc, hwnd)
		}
	} else if !active && destroy {
		delete(winOrigWndProc, hwnd)
	}
	winRelMu.Unlock()
}

func winRelMouseWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	winRelMu.Lock()
	lk := winRelHooks[hwnd]
	orig := winOrigWndProc[hwnd]
	winRelMu.Unlock()

	callOrig := func() uintptr {
		if orig == 0 || orig == ensureRelMouseWndProc() {
			ret, _, _ := procDefWindowProcRelW.Call(hwnd, msg, wParam, lParam)
			return ret
		}
		ret, _, _ := procCallWindowProcW.Call(orig, hwnd, msg, wParam, lParam)
		return ret
	}

	if msg == wmAppUnhook {
		if lk != nil {
			lk.cleanupOnWindowThread(uint64(wParam))
		} else {
			restoreOrigWndProcIfIdle(hwnd, false)
		}
		return 0
	}
	if lk == nil {
		if msg == wmDestroy {
			restoreOrigWndProcIfIdle(hwnd, true)
		}
		return callOrig()
	}

	switch msg {
	case wmInput:
		if lk.active.Load() {
			fg, _, _ := procGetForegroundWinRel.Call()
			if fg == hwnd {
				lk.handleWMInput(lParam)
			}
		}
	case wmKillFocus:
		if lk.active.Load() {
			lk.mu.Lock()
			cb := lk.onAutoUnlock
			lk.mu.Unlock()
			if cb != nil {
				go cb()
			}
		}
	case wmDestroy:
		lk.cleanupOnWindowThread(0)
		restoreOrigWndProcIfIdle(hwnd, true)
	}
	return callOrig()
}

func (w *winRelativeMouseLock) handleWMInput(lParam uintptr) {
	var size uint32
	hdrSize := unsafe.Sizeof(rawInputHeader{})
	r, _, _ := procGetRawInputData.Call(lParam, ridInput, 0, uintptr(unsafe.Pointer(&size)), hdrSize)
	if int32(r) != 0 || size < uint32(hdrSize+unsafe.Sizeof(rawMouse{})) || size > 4096 {
		return
	}
	var stackBuf [256]byte
	buf := stackBuf[:]
	if int(size) > len(buf) {
		buf = make([]byte, size)
	}
	copied, _, _ := procGetRawInputData.Call(lParam, ridInput, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), hdrSize)
	if int32(copied) < int32(hdrSize+unsafe.Sizeof(rawMouse{})) {
		return
	}
	hdr := (*rawInputHeader)(unsafe.Pointer(&buf[0]))
	if hdr.Type != rimTypeMouse {
		return
	}
	rm := (*rawMouse)(unsafe.Pointer(&buf[hdrSize]))
	if rm.Flags&mouseMoveAbsolute != 0 {
		return
	}
	if rm.LastX == 0 && rm.LastY == 0 {
		return
	}
	w.mu.Lock()
	fn := w.onDelta
	w.mu.Unlock()
	if fn != nil {
		fn(float64(rm.LastX), float64(rm.LastY))
	}
}

func (w *winRelativeMouseLock) Start(nativeHandle uintptr, onDelta func(dx, dy float64), onAutoUnlock func()) error {
	if nativeHandle == 0 {
		return ErrRelativeMouseUnavailable
	}
	isWin, _, _ := procIsWindowRel.Call(nativeHandle)
	if isWin == 0 {
		return ErrRelativeMouseUnavailable
	}

	w.mu.Lock()
	if w.active.Load() {
		w.mu.Unlock()
		return nil
	}
	if w.hwnd != 0 && w.hwnd != nativeHandle {
		old := w.hwnd
		w.mu.Unlock()
		w.Stop()
		w.mu.Lock()
		if w.hwnd == old && old != nativeHandle {
			w.cleanupLocked(0)
		}
	}
	w.hookGen++
	w.hwnd = nativeHandle
	w.onDelta = onDelta
	w.onAutoUnlock = onAutoUnlock

	wndProc := ensureRelMouseWndProc()
	winRelMu.Lock()
	winRelHooks[nativeHandle] = w
	orig := winOrigWndProc[nativeHandle]
	curProc, _, _ := procGetWindowLongPtrW.Call(nativeHandle, gwlpWndProcIndex())
	if curProc != wndProc {
		prev, _, _ := procSetWindowLongPtrW.Call(nativeHandle, gwlpWndProcIndex(), wndProc)
		if prev == 0 {
			if winRelHooks[nativeHandle] == w {
				delete(winRelHooks, nativeHandle)
			}
			winRelMu.Unlock()
			w.hwnd = 0
			w.mu.Unlock()
			return ErrRelativeMouseUnavailable
		}
		if prev != wndProc {
			winOrigWndProc[nativeHandle] = prev
			orig = prev
		}
	}
	if orig == 0 || orig == wndProc {
		if winRelHooks[nativeHandle] == w {
			delete(winRelHooks, nativeHandle)
		}
		winRelMu.Unlock()
		w.hwnd = 0
		w.mu.Unlock()
		return ErrRelativeMouseUnavailable
	}
	w.hooked = true
	winRelMu.Unlock()

	rid := rawInputDevice{
		UsagePage: 0x01,
		Usage:     0x02,
		Flags:     ridevInputSink,
		Target:    nativeHandle,
	}
	ok, _, _ := procRegisterRawInputDevs.Call(uintptr(unsafe.Pointer(&rid)), 1, unsafe.Sizeof(rid))
	if ok == 0 {
		winRelMu.Lock()
		if winRelHooks[nativeHandle] == w {
			delete(winRelHooks, nativeHandle)
		}
		winRelMu.Unlock()
		restoreOrigWndProcIfIdle(nativeHandle, false)
		w.hooked = false
		w.hwnd = 0
		w.mu.Unlock()
		return ErrRelativeMouseUnavailable
	}

	var rc winRect
	if got, _, _ := procGetClientRect.Call(nativeHandle, uintptr(unsafe.Pointer(&rc))); got != 0 {
		tl := winPoint{X: rc.Left, Y: rc.Top}
		br := winPoint{X: rc.Right, Y: rc.Bottom}
		_, _, _ = procClientToScreen.Call(nativeHandle, uintptr(unsafe.Pointer(&tl)))
		_, _, _ = procClientToScreen.Call(nativeHandle, uintptr(unsafe.Pointer(&br)))
		clip := winRect{Left: tl.X, Top: tl.Y, Right: br.X, Bottom: br.Y}
		_, _, _ = procClipCursor.Call(uintptr(unsafe.Pointer(&clip)))
	}

	if !w.cursorHidden {
		_, _, _ = procShowCursor.Call(0)
		w.cursorHidden = true
	}
	w.active.Store(true)
	w.mu.Unlock()
	return nil
}

func (w *winRelativeMouseLock) cleanupOnWindowThread(expectedGen uint64) {
	w.mu.Lock()
	w.cleanupLocked(expectedGen)
	w.mu.Unlock()
}

func (w *winRelativeMouseLock) cleanupLocked(expectedGen uint64) {
	if expectedGen != 0 && w.hookGen != expectedGen {
		return
	}
	w.active.Store(false)
	_, _, _ = procClipCursor.Call(0)
	hwnd, hidden := w.hwnd, w.cursorHidden
	w.cursorHidden, w.hwnd, w.hooked = false, 0, false
	w.onDelta, w.onAutoUnlock = nil, nil

	if hidden {
		_, _, _ = procShowCursor.Call(1)
	}
	rid := rawInputDevice{UsagePage: 0x01, Usage: 0x02, Flags: ridevRemove, Target: 0}
	_, _, _ = procRegisterRawInputDevs.Call(uintptr(unsafe.Pointer(&rid)), 1, unsafe.Sizeof(rid))
	if hwnd != 0 {
		winRelMu.Lock()
		if winRelHooks[hwnd] == w {
			delete(winRelHooks, hwnd)
		}
		winRelMu.Unlock()
		restoreOrigWndProcIfIdle(hwnd, false)
	}
}

func (w *winRelativeMouseLock) Stop() {
	w.active.Store(false)
	_, _, _ = procClipCursor.Call(0)

	w.mu.Lock()
	hwnd := w.hwnd
	w.hookGen++
	gen := w.hookGen
	w.mu.Unlock()
	if hwnd == 0 {
		return
	}

	winTID, _, _ := procGetWinThreadProcIDRel.Call(hwnd, 0)
	curTID, _, _ := procGetCurrentThreadIDRel.Call()
	if winTID != 0 && winTID == curTID {
		w.cleanupOnWindowThread(gen)
		return
	}
	isWin, _, _ := procIsWindowRel.Call(hwnd)
	if isWin != 0 {
		var result uintptr
		sent, _, _ := procSendMessageTimeoutW.Call(
			hwnd,
			wmAppUnhook,
			uintptr(gen),
			0,
			smtoAbortIfHung,
			1000,
			uintptr(unsafe.Pointer(&result)),
		)
		if sent != 0 {
			return
		}
	}
	w.cleanupOnWindowThread(gen)
}
