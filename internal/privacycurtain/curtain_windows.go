//go:build windows

package privacycurtain

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	curtainClassName = "DeskPeerPrivacyCurtainWindowClass"

	smXVirtualScreen  = 76
	smYVirtualScreen  = 77
	smCXVirtualScreen = 78
	smCYVirtualScreen = 79

	wsPopup         = 0x80000000
	wsExTopMost     = 0x00000008
	wsExTransparent = 0x00000020
	wsExToolWindow  = 0x00000080
	wsExLayered     = 0x00080000
	wsExNoActivate  = 0x08000000

	swShowNoActivate = 4
	swpNoActivate    = 0x0010
	swpShowWindow    = 0x0040
	hwndTopMost      = ^uintptr(0) // (HWND)-1

	lwaAlpha              = 0x00000002
	wdaExcludeFromCapture = 0x00000011

	blackBrush    = 4
	htTransparent = ^uintptr(0) // -1
	maNoActivate  = 3

	wmDestroy       = 0x0002
	wmClose         = 0x0010
	wmEraseBkgnd    = 0x0014
	wmPaint         = 0x000F
	wmMouseActivate = 0x0021
	wmDisplayChange = 0x007E
	wmNcHitTest     = 0x0084
	wmTimer         = 0x0113
	wmHotkey        = 0x0312

	hotkeyIDPrimary  = 1
	hotkeyIDFallback = 2
	modAlt           = 0x0001
	modControl       = 0x0002
	modShift         = 0x0004
	modNoRepeat      = 0x4000
	vkP              = 0x50

	timerIDTopMost       = 1
	topMostSyncInterval  = 1500
	disableWaitTimeout   = 2 * time.Second
	curtainClassIconNull = 0
)

var (
	user32        = windows.NewLazySystemDLL("user32.dll")
	gdi32         = windows.NewLazySystemDLL("gdi32.dll")
	kernel32      = windows.NewLazySystemDLL("kernel32.dll")
	magnification = windows.NewLazySystemDLL("magnification.dll")

	procGetModuleHandleW          = kernel32.NewProc("GetModuleHandleW")
	procGetStockObject            = gdi32.NewProc("GetStockObject")
	procRegisterClassExW          = user32.NewProc("RegisterClassExW")
	procCreateWindowExW           = user32.NewProc("CreateWindowExW")
	procDestroyWindow             = user32.NewProc("DestroyWindow")
	procDefWindowProcW            = user32.NewProc("DefWindowProcW")
	procGetMessageW               = user32.NewProc("GetMessageW")
	procTranslateMessage          = user32.NewProc("TranslateMessage")
	procDispatchMessageW          = user32.NewProc("DispatchMessageW")
	procPostMessageW              = user32.NewProc("PostMessageW")
	procPostQuitMessage           = user32.NewProc("PostQuitMessage")
	procShowWindow                = user32.NewProc("ShowWindow")
	procUpdateWindow              = user32.NewProc("UpdateWindow")
	procSetWindowPos              = user32.NewProc("SetWindowPos")
	procGetSystemMetrics          = user32.NewProc("GetSystemMetrics")
	procSetLayeredWindowAttrs     = user32.NewProc("SetLayeredWindowAttributes")
	procSetWindowDisplayAffinity  = user32.NewProc("SetWindowDisplayAffinity")
	procRegisterHotKey            = user32.NewProc("RegisterHotKey")
	procUnregisterHotKey          = user32.NewProc("UnregisterHotKey")
	procSetTimer                  = user32.NewProc("SetTimer")
	procKillTimer                 = user32.NewProc("KillTimer")
	procBeginPaint                = user32.NewProc("BeginPaint")
	procEndPaint                  = user32.NewProc("EndPaint")
	procFillRect                  = user32.NewProc("FillRect")
	procGetClientRect             = user32.NewProc("GetClientRect")
	procMagInitialize             = magnification.NewProc("MagInitialize")
	procMagUninitialize           = magnification.NewProc("MagUninitialize")
	procMagShowSystemCursor       = magnification.NewProc("MagShowSystemCursor")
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

type point struct {
	X int32
	Y int32
}

type rect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

type msg struct {
	Hwnd     uintptr
	Message  uint32
	WParam   uintptr
	LParam   uintptr
	Time     uint32
	Pt       point
	LPrivate uint32
}

type paintStruct struct {
	Hdc        uintptr
	FErase     int32
	RcPaint    rect
	FRestore   int32
	FIncUpdate int32
	Rgb        [32]byte
}

var (
	curtainClassOnce sync.Once
	curtainClassErr  error
	curtainProcPtr   = syscall.NewCallback(curtainWndProc)
	curtainInstances sync.Map // hwnd uintptr -> *windowsCurtain
)

func Supported() bool {
	return true
}

func New() Controller {
	return &windowsCurtain{}
}

type windowsMagCursor struct {
	availableFn func() bool
	initFn      func() bool
	showFn      func(bool) bool
	uninitFn    func()
	initialized bool
	hidden      bool
}

func defaultWindowsMagCursor() windowsMagCursor {
	return windowsMagCursor{
		availableFn: func() bool {
			return procMagInitialize.Find() == nil &&
				procMagShowSystemCursor.Find() == nil &&
				procMagUninitialize.Find() == nil
		},
		initFn: func() bool {
			ok, _, _ := procMagInitialize.Call()
			return ok != 0
		},
		showFn: func(show bool) bool {
			var flag uintptr
			if show {
				flag = 1
			}
			ok, _, _ := procMagShowSystemCursor.Call(flag)
			return ok != 0
		},
		uninitFn: func() {
			_, _, _ = procMagUninitialize.Call()
		},
	}
}

func (m *windowsMagCursor) hide() {
	if m.availableFn == nil || m.initFn == nil || m.showFn == nil || m.uninitFn == nil {
		*m = defaultWindowsMagCursor()
	}
	if !m.initialized {
		if !m.availableFn() || !m.initFn() {
			return
		}
		m.initialized = true
	}
	if m.showFn(false) {
		m.hidden = true
	}
}

func (m *windowsMagCursor) reassert() {
	if !m.initialized || !m.hidden || m.showFn == nil {
		return
	}
	m.showFn(false)
}

func (m *windowsMagCursor) restore() {
	if !m.initialized {
		return
	}
	if m.hidden && m.showFn != nil {
		m.showFn(true)
	}
	if m.uninitFn != nil {
		m.uninitFn()
	}
	m.hidden = false
	m.initialized = false
}

type windowsCurtain struct {
	mu       sync.Mutex
	active   atomic.Bool
	stopping bool
	hwnd     uintptr
	done     chan struct{}
	onEscape func()
	escapeMu sync.Mutex
	escaped  bool
	cursor   windowsMagCursor
}

func (c *windowsCurtain) Active() bool {
	return c.active.Load()
}

func (c *windowsCurtain) Enable(onLocalEscape func()) error {
	c.mu.Lock()
	if c.active.Load() && c.hwnd != 0 {
		c.stopping = false
		c.escapeMu.Lock()
		c.onEscape = onLocalEscape
		c.escaped = false
		c.escapeMu.Unlock()
		c.mu.Unlock()
		return nil
	}
	c.stopping = false
	c.escapeMu.Lock()
	c.onEscape = onLocalEscape
	c.escaped = false
	c.escapeMu.Unlock()

	ready := make(chan error, 1)
	done := make(chan struct{})
	c.done = done
	go c.runWindowLoop(ready, done)
	c.mu.Unlock()

	err := <-ready
	if err != nil {
		c.mu.Lock()
		if c.done == done {
			c.done = nil
		}
		c.hwnd = 0
		c.active.Store(false)
		c.mu.Unlock()
		return err
	}
	return nil
}

func (c *windowsCurtain) Disable() {
	c.mu.Lock()
	c.stopping = true
	hwnd := c.hwnd
	done := c.done
	c.mu.Unlock()
	if hwnd == 0 && done == nil {
		c.active.Store(false)
		return
	}
	if hwnd != 0 {
		_, _, _ = procPostMessageW.Call(hwnd, wmClose, 0, 0)
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(disableWaitTimeout):
		}
	}
	c.mu.Lock()
	c.stopping = false
	if c.done == done {
		c.done = nil
		c.hwnd = 0
	}
	c.active.Store(false)
	c.mu.Unlock()
}

func (c *windowsCurtain) Close() {
	c.Disable()
}

func (c *windowsCurtain) triggerLocalEscape() {
	c.escapeMu.Lock()
	if c.escaped {
		c.escapeMu.Unlock()
		return
	}
	c.escaped = true
	cb := c.onEscape
	c.escapeMu.Unlock()
	if cb != nil {
		go cb()
	}
}

func (c *windowsCurtain) runWindowLoop(ready chan<- error, done chan struct{}) {
	defer close(done)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hInstance, err := registerCurtainClass()
	if err != nil {
		ready <- err
		return
	}
	classUTF16, err := windows.UTF16PtrFromString(curtainClassName)
	if err != nil {
		ready <- err
		return
	}
	titleUTF16, err := windows.UTF16PtrFromString("DeskPeer Privacy Curtain")
	if err != nil {
		ready <- err
		return
	}

	vx, vy, vw, vh := virtualScreenBounds()
	exStyle := uintptr(wsExTopMost | wsExToolWindow | wsExNoActivate | wsExLayered | wsExTransparent)
	hwnd, _, createErr := procCreateWindowExW.Call(
		exStyle,
		uintptr(unsafe.Pointer(classUTF16)),
		uintptr(unsafe.Pointer(titleUTF16)),
		uintptr(wsPopup),
		uintptr(int32(vx)),
		uintptr(int32(vy)),
		uintptr(int32(vw)),
		uintptr(int32(vh)),
		0,
		0,
		hInstance,
		0,
	)
	if hwnd == 0 {
		ready <- fmt.Errorf("create privacy curtain window: %w", createErr)
		return
	}
	curtainInstances.Store(hwnd, c)
	defer func() {
		curtainInstances.Delete(hwnd)
		c.mu.Lock()
		if c.hwnd == hwnd {
			c.hwnd = 0
		}
		c.active.Store(false)
		c.mu.Unlock()
	}()

	okAttrs, _, attrErr := procSetLayeredWindowAttrs.Call(hwnd, 0, 255, lwaAlpha)
	if okAttrs == 0 {
		_, _, _ = procDestroyWindow.Call(hwnd)
		ready <- fmt.Errorf("configure privacy curtain alpha: %w", attrErr)
		return
	}

	// Exclude the blackout window from desktop duplication and GDI capture BEFORE showing it,
	// so the remote controller continues to see the clean underlying desktop instead of black.
	okAffinity, _, affinityErr := procSetWindowDisplayAffinity.Call(hwnd, wdaExcludeFromCapture)
	if okAffinity == 0 {
		_, _, _ = procDestroyWindow.Call(hwnd)
		ready <- fmt.Errorf("%w: %v", ErrUnsupported, affinityErr)
		return
	}

	// Register Ctrl+Alt+P (with Ctrl+Alt+Shift+P fallback) so the host user can always exit locally.
	okHotkey, _, _ := procRegisterHotKey.Call(hwnd, hotkeyIDPrimary, modControl|modAlt|modNoRepeat, vkP)
	if okHotkey == 0 {
		_, _, _ = procRegisterHotKey.Call(hwnd, hotkeyIDFallback, modControl|modAlt|modShift|modNoRepeat, vkP)
	}
	_, _, _ = procSetTimer.Call(hwnd, timerIDTopMost, topMostSyncInterval, 0)

	c.mu.Lock()
	if c.stopping {
		c.mu.Unlock()
		_, _, _ = procDestroyWindow.Call(hwnd)
		ready <- nil
		return
	}
	c.hwnd = hwnd
	c.active.Store(true)
	c.mu.Unlock()

	_, _, _ = procShowWindow.Call(hwnd, swShowNoActivate)
	_, _, _ = procSetWindowPos.Call(
		hwnd,
		hwndTopMost,
		uintptr(int32(vx)),
		uintptr(int32(vy)),
		uintptr(int32(vw)),
		uintptr(int32(vh)),
		swpNoActivate|swpShowWindow,
	)
	_, _, _ = procUpdateWindow.Call(hwnd)

	// Hide the DWM physical cursor on the host display without altering HCURSOR bitmaps
	// so gdigrab continues capturing the cursor normally for the remote controller.
	c.cursor = defaultWindowsMagCursor()
	c.cursor.hide()
	defer c.cursor.restore()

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

func registerCurtainClass() (uintptr, error) {
	hInstance, _, _ := procGetModuleHandleW.Call(0)
	curtainClassOnce.Do(func() {
		classUTF16, err := windows.UTF16PtrFromString(curtainClassName)
		if err != nil {
			curtainClassErr = err
			return
		}
		brush, _, _ := procGetStockObject.Call(blackBrush)
		wcx := wndClassExW{
			CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
			LpfnWndProc:   curtainProcPtr,
			HInstance:     hInstance,
			HIcon:         curtainClassIconNull,
			HbrBackground: brush,
			LpszClassName: classUTF16,
		}
		atom, _, regErr := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wcx)))
		if atom == 0 {
			curtainClassErr = fmt.Errorf("register privacy curtain class: %w", regErr)
		}
	})
	return hInstance, curtainClassErr
}

func virtualScreenBounds() (x, y, w, h int32) {
	vx, _, _ := procGetSystemMetrics.Call(smXVirtualScreen)
	vy, _, _ := procGetSystemMetrics.Call(smYVirtualScreen)
	vw, _, _ := procGetSystemMetrics.Call(smCXVirtualScreen)
	vh, _, _ := procGetSystemMetrics.Call(smCYVirtualScreen)
	x = int32(vx)
	y = int32(vy)
	w = int32(vw)
	h = int32(vh)
	if w <= 0 {
		w = 1920
	}
	if h <= 0 {
		h = 1080
	}
	return x, y, w, h
}

func fillBlack(hdc uintptr, r *rect) {
	brush, _, _ := procGetStockObject.Call(blackBrush)
	if brush != 0 {
		_, _, _ = procFillRect.Call(hdc, uintptr(unsafe.Pointer(r)), brush)
	}
}

func syncCurtainBoundsAndTopMost(hwnd uintptr) {
	vx, vy, vw, vh := virtualScreenBounds()
	_, _, _ = procSetWindowPos.Call(
		hwnd,
		hwndTopMost,
		uintptr(int32(vx)),
		uintptr(int32(vy)),
		uintptr(int32(vw)),
		uintptr(int32(vh)),
		swpNoActivate|swpShowWindow,
	)
}

func curtainWndProc(hwnd uintptr, uMsg uint32, wParam, lParam uintptr) uintptr {
	switch uMsg {
	case wmNcHitTest:
		return htTransparent
	case wmMouseActivate:
		return maNoActivate
	case wmEraseBkgnd:
		var rc rect
		_, _, _ = procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
		fillBlack(wParam, &rc)
		return 1
	case wmPaint:
		var ps paintStruct
		hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		if hdc != 0 {
			fillBlack(hdc, &ps.RcPaint)
			_, _, _ = procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		}
		return 0
	case wmDisplayChange, wmTimer:
		syncCurtainBoundsAndTopMost(hwnd)
		if raw, ok := curtainInstances.Load(hwnd); ok {
			if ctrl, ok := raw.(*windowsCurtain); ok {
				ctrl.mu.Lock()
				stopping := ctrl.stopping
				ctrl.mu.Unlock()
				if !stopping {
					ctrl.cursor.reassert()
				}
			}
		}
		return 0
	case wmHotkey:
		if raw, ok := curtainInstances.Load(hwnd); ok {
			if ctrl, ok := raw.(*windowsCurtain); ok {
				ctrl.cursor.restore()
				ctrl.triggerLocalEscape()
			}
		}
		_, _, _ = procDestroyWindow.Call(hwnd)
		return 0
	case wmClose:
		_, _, _ = procDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		if raw, ok := curtainInstances.Load(hwnd); ok {
			if ctrl, ok := raw.(*windowsCurtain); ok {
				ctrl.cursor.restore()
			}
		}
		_, _, _ = procKillTimer.Call(hwnd, timerIDTopMost)
		_, _, _ = procUnregisterHotKey.Call(hwnd, hotkeyIDPrimary)
		_, _, _ = procUnregisterHotKey.Call(hwnd, hotkeyIDFallback)
		_, _, _ = procPostQuitMessage.Call(0)
		return 0
	default:
		ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(uMsg), wParam, lParam)
		return ret
	}
}
