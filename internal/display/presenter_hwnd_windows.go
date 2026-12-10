//go:build windows

package display

import (
	"fmt"
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

type wndClassExW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type winPoint struct {
	X, Y int32
}

type winMSG struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      winPoint
}

var (
	winClassOnce sync.Once
	winClassName *uint16
	winClassErr  error
)

func ensurePresenterWindowClass() (*uint16, error) {
	winClassOnce.Do(func() {
		name, err := windows.UTF16PtrFromString("DeskPeerDirectDisplayChild")
		if err != nil {
			winClassErr = err
			return
		}
		hInst, _, _ := procGetModuleHandleW.Call(0)
		wc := wndClassExW{
			CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
			LpfnWndProc:   procDefWindowProcW.Addr(),
			HInstance:     hInst,
			LpszClassName: name,
		}
		atom, _, regErr := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		if atom == 0 && regErr != windows.ERROR_CLASS_ALREADY_EXISTS {
			winClassErr = fmt.Errorf("%w: RegisterClassExW failed: %v", ErrPresenterUnavailable, regErr)
			return
		}
		winClassName = name
	})
	return winClassName, winClassErr
}

// childPresenterWindow owns a Win32 child HWND on a dedicated LockOSThread
// goroutine with an active GetMessageW/TranslateMessage/DispatchMessageW loop
// so cross-thread window messages never deadlock the host UI thread.
type childPresenterWindow struct {
	hwnd      uintptr
	threadID  uintptr
	ops       chan func()
	closing   chan struct{}
	exited    chan struct{}
	closeOnce sync.Once
}

func resolvePresenterHostHWND(parent uintptr) uintptr {
	if parent == 0 {
		return 0
	}
	cls, err := windows.UTF16PtrFromString("MyGoSurface")
	if err != nil {
		return parent
	}
	// Attach the direct-display child HWND under MyGo's MyGoSurface child window
	// when present:
	// 1. DWM composites child Flip-model DXGI swapchains above their parent surface,
	//    preventing MyGoSurface from occluding the video with a black stage background.
	// 2. MyGo's title-bar caption buttons and top resize edge stay above MyGoSurface,
	//    so the video window can never cover window controls.
	// 3. Because childHWND carries WS_DISABLED, Win32 routes all mouse/wheel input
	//    directly to its immediate parent (MyGoSurface), keeping pointer/click input working.
	if surfaceHWND, _, _ := procFindWindowExW.Call(parent, 0, uintptr(unsafe.Pointer(cls)), 0); surfaceHWND != 0 {
		return surfaceHWND
	}
	return parent
}

func presenterSetPosParams() (hwndAfter, flags uintptr) {
	// Keep childHWND at HWND_TOP among siblings while staying non-activating and
	// cross-thread deadlock-safe.
	return hwndTop, swpNoActivate | swpAsyncWindowPos
}

func presenterSetVisibleParams(visible bool) (hwndAfter, flags uintptr) {
	if visible {
		return hwndTop, swpNoMove | swpNoSize | swpNoActivate | swpShowWindow | swpAsyncWindowPos
	}
	return 0, swpNoMove | swpNoSize | swpNoZOrder | swpNoActivate | swpHideWindow | swpAsyncWindowPos
}

func newChildPresenterWindow(parent uintptr, w, h int) (*childPresenterWindow, error) {
	if parent == 0 {
		return nil, fmt.Errorf("%w: nil parent HWND", ErrPresenterUnavailable)
	}
	isWin, _, _ := procIsWindow.Call(parent)
	if isWin == 0 {
		return nil, fmt.Errorf("%w: invalid parent HWND", ErrPresenterUnavailable)
	}
	hostParent := resolvePresenterHostHWND(parent)
	clsName, err := ensurePresenterWindowClass()
	if err != nil {
		return nil, err
	}

	cw := &childPresenterWindow{
		ops:     make(chan func(), 16),
		closing: make(chan struct{}),
		exited:  make(chan struct{}),
	}
	type initRes struct {
		hwnd     uintptr
		threadID uintptr
		err      error
	}
	ready := make(chan initRes, 1)

	go func() {
		// Keep this goroutine permanently bound to its Win32 GUI OS thread;
		// when the message loop exits, returning while locked lets the Go
		// runtime terminate the OS thread cleanly.
		runtime.LockOSThread()
		defer close(cw.exited)

		tid, _, _ := procGetCurrentThreadId.Call()
		hInst, _, _ := procGetModuleHandleW.Call(0)
		// Omit WS_VISIBLE so the child surface starts hidden by default.
		hwnd, _, cErr := procCreateWindowExW.Call(
			wsExNoNotify,
			uintptr(unsafe.Pointer(clsName)),
			0,
			wsChild|wsClipSiblings|wsDisabled,
			0, 0, uintptr(w), uintptr(h),
			hostParent,
			0,
			hInst,
			0,
		)
		if hwnd == 0 {
			ready <- initRes{err: fmt.Errorf("%w: CreateWindowExW failed: %v", ErrPresenterUnavailable, cErr)}
			return
		}
		ready <- initRes{hwnd: hwnd, threadID: tid}

		var msg winMSG
		for {
			ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			if int32(ret) <= 0 {
				break
			}
			if uintptr(msg.Message) == wmAppDispatch {
				cw.drainOps()
				continue
			}
			_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
			_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
		}
		cw.drainOps()
	}()

	res := <-ready
	if res.err != nil {
		<-cw.exited
		return nil, res.err
	}
	cw.hwnd = res.hwnd
	cw.threadID = res.threadID
	return cw, nil
}

func (cw *childPresenterWindow) drainOps() {
	for {
		select {
		case fn := <-cw.ops:
			if fn != nil {
				fn()
			}
		default:
			return
		}
	}
}

func (cw *childPresenterWindow) wakeThread() bool {
	if cw.hwnd != 0 {
		ok, _, _ := procPostMessageW.Call(cw.hwnd, wmAppDispatch, 0, 0)
		if ok != 0 {
			return true
		}
	}
	if cw.threadID != 0 {
		ok, _, _ := procPostThreadMessageW.Call(cw.threadID, wmAppDispatch, 0, 0)
		return ok != 0
	}
	return false
}

func (cw *childPresenterWindow) dispatchSync(fn func()) {
	if cw == nil {
		return
	}
	done := make(chan struct{})
	wrapped := func() {
		defer close(done)
		fn()
	}
	select {
	case <-cw.closing:
		return
	case <-cw.exited:
		return
	case cw.ops <- wrapped:
	}
	if !cw.wakeThread() {
		// Thread already gone or invalid; don't block forever.
		select {
		case <-done:
		case <-cw.exited:
		default:
		}
		return
	}
	select {
	case <-done:
	case <-cw.exited:
	}
}

func (cw *childPresenterWindow) SetPos(x, y, w, h int) {
	hwndAfter, flags := presenterSetPosParams()
	cw.dispatchSync(func() {
		if cw.hwnd != 0 {
			_, _, _ = procSetWindowPos.Call(
				cw.hwnd, hwndAfter,
				uintptr(int32(x)), uintptr(int32(y)),
				uintptr(int32(w)), uintptr(int32(h)),
				flags,
			)
		}
	})
}

func (cw *childPresenterWindow) SetVisible(visible bool) {
	hwndAfter, flags := presenterSetVisibleParams(visible)
	cw.dispatchSync(func() {
		if cw.hwnd != 0 {
			_, _, _ = procSetWindowPos.Call(
				cw.hwnd, hwndAfter,
				0, 0, 0, 0,
				flags,
			)
		}
	})
}

func (cw *childPresenterWindow) Close() {
	if cw == nil {
		return
	}
	cw.closeOnce.Do(func() {
		close(cw.closing)
		select {
		case cw.ops <- func() {
			if cw.hwnd != 0 {
				_, _, _ = procShowWindow.Call(cw.hwnd, swHide)
				_, _, _ = procDestroyWindow.Call(cw.hwnd)
				cw.hwnd = 0
			}
			_, _, _ = procPostQuitMessage.Call(0)
		}:
			if !cw.wakeThread() && cw.threadID != 0 {
				_, _, _ = procPostThreadMessageW.Call(cw.threadID, wmQuit, 0, 0)
			}
		case <-cw.exited:
			return
		}
		<-cw.exited
	})
}
