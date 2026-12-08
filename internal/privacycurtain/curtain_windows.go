//go:build windows

package privacycurtain

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"syngnat.top/deskpeer/internal/vdd"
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
	swpFrameChanged  = 0x0020
	swpNoActivate    = 0x0010
	swpShowWindow    = 0x0040
	swpNoOwnerZOrder = 0x0200
	gwlExStyle       = ^uintptr(19) // (int)-20
	hwndTopMost      = ^uintptr(0)  // (HWND)-1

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
	curtainClassIconNull = 0
)

var (
	user32        = windows.NewLazySystemDLL("user32.dll")
	gdi32         = windows.NewLazySystemDLL("gdi32.dll")
	kernel32      = windows.NewLazySystemDLL("kernel32.dll")
	magnification = windows.NewLazySystemDLL("magnification.dll")

	procGetModuleHandleW         = kernel32.NewProc("GetModuleHandleW")
	procGetStockObject           = gdi32.NewProc("GetStockObject")
	procRegisterClassExW         = user32.NewProc("RegisterClassExW")
	procCreateWindowExW          = user32.NewProc("CreateWindowExW")
	procDestroyWindow            = user32.NewProc("DestroyWindow")
	procDefWindowProcW           = user32.NewProc("DefWindowProcW")
	procGetMessageW              = user32.NewProc("GetMessageW")
	procTranslateMessage         = user32.NewProc("TranslateMessage")
	procDispatchMessageW         = user32.NewProc("DispatchMessageW")
	procPostMessageW             = user32.NewProc("PostMessageW")
	procPostQuitMessage          = user32.NewProc("PostQuitMessage")
	procShowWindow               = user32.NewProc("ShowWindow")
	procUpdateWindow             = user32.NewProc("UpdateWindow")
	procSetWindowPos             = user32.NewProc("SetWindowPos")
	procGetWindowLongW           = user32.NewProc("GetWindowLongW")
	procSetWindowLongW           = user32.NewProc("SetWindowLongW")
	procGetSystemMetrics         = user32.NewProc("GetSystemMetrics")
	procEnumDisplayMonitors      = user32.NewProc("EnumDisplayMonitors")
	procGetMonitorInfoW          = user32.NewProc("GetMonitorInfoW")
	procSetLayeredWindowAttrs    = user32.NewProc("SetLayeredWindowAttributes")
	procSetWindowDisplayAffinity = user32.NewProc("SetWindowDisplayAffinity")
	procGetWindowDisplayAffinity = user32.NewProc("GetWindowDisplayAffinity")
	procRegisterHotKey           = user32.NewProc("RegisterHotKey")
	procUnregisterHotKey         = user32.NewProc("UnregisterHotKey")
	procSetTimer                 = user32.NewProc("SetTimer")
	procKillTimer                = user32.NewProc("KillTimer")
	procBeginPaint               = user32.NewProc("BeginPaint")
	procEndPaint                 = user32.NewProc("EndPaint")
	procFillRect                 = user32.NewProc("FillRect")
	procGetClientRect            = user32.NewProc("GetClientRect")
	procMagInitialize            = magnification.NewProc("MagInitialize")
	procMagUninitialize          = magnification.NewProc("MagUninitialize")
	procMagShowSystemCursor      = magnification.NewProc("MagShowSystemCursor")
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

type monitorInfo struct {
	CbSize    uint32
	RcMonitor rect
	RcWork    rect
	DwFlags   uint32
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
	curtainInstances sync.Map // hwnd uintptr -> *windowsCurtainLoop

	enumCurtainMu     sync.Mutex
	enumCurtainRects  []curtainRect
	enumCurtainCBOnce sync.Once
	enumCurtainCB     uintptr
)

func windowsVersionNumbers() (uint32, uint32) {
	v := windows.RtlGetVersion()
	if v == nil {
		return 0, 0
	}
	return v.MajorVersion, v.BuildNumber
}

func windowsSupportsExcludeFromCapture() bool {
	major, build := windowsVersionNumbers()
	return supportsExcludeFromCapture(major, build)
}

func windowsPreferVDDEnv() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("DESKPEER_PRIVACY_CURTAIN_MODE")), "vdd")
}

func activeWindowsCurtainMode() WindowsCurtainMode {
	major, build := windowsVersionNumbers()
	return chooseWindowsCurtainMode(major, build, vdd.SupportsHostOS() && vdd.IsDriverInstalled(), windowsPreferVDDEnv())
}

func Supported() bool {
	return activeWindowsCurtainMode() != WindowsModeUnsupported
}

// UsesVirtualDisplay reports whether enabling privacy blackout on this Windows
// host will use DeskPeerIddDriver virtual-display switching.
func UsesVirtualDisplay() bool {
	return activeWindowsCurtainMode() == WindowsModeVirtualDisplay
}

// NeedsVirtualDisplayDriver reports whether this Windows host is older than
// Windows 10 2004 (Build 19041) and needs DeskPeerIddDriver installed to support
// privacy blackout (for example Windows 10 Enterprise LTSC 2019 / Build 17763).
func NeedsVirtualDisplayDriver() bool {
	if !vdd.SupportsHostOS() {
		return false
	}
	major, build := windowsVersionNumbers()
	return needsVirtualDisplayDriver(major, build, vdd.IsDriverInstalled())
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
	winCurtainCore
	usingVDD atomic.Bool
	vddCtrl  *vddCurtain
	onEscape func()
	escapeMu sync.Mutex
	escaped  bool
}

// windowsCurtainLoop owns every field touched on a Win32 window-loop OS thread.
// Storing per-loop state in curtainInstances guarantees two OS threads can
// never race on hwnds, primaryHWND, tearingDn, cursor, or class/title pointers.
type windowsCurtainLoop struct {
	ctrl        *windowsCurtain
	gen         uint64
	done        chan struct{}
	hInstance   uintptr
	classUTF16  *uint16
	titleUTF16  *uint16
	primaryHWND uintptr
	hwnds       []uintptr
	tearingDn   bool
	cursor      windowsMagCursor
}

func (c *windowsCurtain) Active() bool {
	return c.active.Load()
}

func (c *windowsCurtain) ChangesDisplayTopology() bool {
	return c.usingVDD.Load()
}

func (c *windowsCurtain) enableVDDLocked(onLocalEscape func()) error {
	c.mu.Lock()
	c.gen++
	myGen := c.gen
	vc := c.vddCtrl
	if vc == nil {
		vc = &vddCurtain{}
		c.vddCtrl = vc
	}
	c.mu.Unlock()

	if err := vc.Enable(func() {
		c.mu.Lock()
		c.active.Store(false)
		c.usingVDD.Store(false)
		c.mu.Unlock()
		if onLocalEscape != nil {
			onLocalEscape()
		}
	}); err != nil {
		return err
	}
	c.mu.Lock()
	if c.gen != myGen || !vc.Active() {
		c.mu.Unlock()
		vc.Disable()
		return nil
	}
	c.usingVDD.Store(true)
	c.active.Store(true)
	c.mu.Unlock()
	return nil
}

func postCurtainClose(hwnd uintptr) {
	if hwnd != 0 {
		_, _, _ = procPostMessageW.Call(hwnd, wmClose, 0, 0)
	}
}

func (c *windowsCurtain) Enable(onLocalEscape func()) error {
	c.opMu.Lock()
	defer c.opMu.Unlock()

	mode := activeWindowsCurtainMode()
	if mode == WindowsModeVirtualDisplay {
		return c.enableVDDLocked(onLocalEscape)
	}
	if mode == WindowsModeUnsupported {
		if NeedsVirtualDisplayDriver() {
			return fmt.Errorf("%w: install DeskPeer Virtual Display Driver (Settings -> Security) to enable privacy blackout on Windows 10 1803-1909 / LTSC 2019", ErrUnsupported)
		}
		return fmt.Errorf("%w: Windows 10 version 2004 (build 19041) or newer is required for privacy blackout", ErrUnsupported)
	}

	c.escapeMu.Lock()
	c.onEscape = onLocalEscape
	c.escaped = false
	c.escapeMu.Unlock()

	alreadyActive, myGen, done := c.beginEnableLocked(postCurtainClose)
	if alreadyActive {
		return nil
	}

	ready := make(chan error, 1)
	go c.runWindowLoop(myGen, ready, done)

	err := <-ready
	if err != nil {
		c.failEnable(done)
		if errors.Is(err, ErrCanceled) || c.isStaleGen(myGen) {
			return ErrCanceled
		}
		// If DWM capture exclusion failed on Win10 2004+/Win11 but the DeskPeer
		// Virtual Display Driver is installed, seamlessly fall back to VDD mode.
		if vdd.IsDriverInstalled() && vdd.SupportsHostOS() {
			if vddErr := c.enableVDDLocked(onLocalEscape); vddErr == nil {
				return nil
			}
		}
		return err
	}
	c.usingVDD.Store(false)
	return nil
}

func (c *windowsCurtain) Disable() {
	// Immediately invalidate any in-flight Enable() generation so a starting
	// window loop aborts before ShowWindow rather than flashing black while
	// waiting for c.opMu.
	c.mu.Lock()
	c.gen++
	c.stopping = true
	c.mu.Unlock()

	c.opMu.Lock()
	defer c.opMu.Unlock()

	c.mu.Lock()
	vc := c.vddCtrl
	wasVDD := c.usingVDD.Swap(false)
	c.mu.Unlock()
	if vc != nil && (wasVDD || vc.Active()) {
		vc.Disable()
	}
	c.disableLocked(postCurtainClose)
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

func applyAndVerifyExcludeAffinity(hwnd uintptr) error {
	okAffinity, _, affinityErr := procSetWindowDisplayAffinity.Call(hwnd, wdaExcludeFromCapture)
	var actual uint32
	okGet, _, getErr := procGetWindowDisplayAffinity.Call(hwnd, uintptr(unsafe.Pointer(&actual)))
	if !verifyDisplayAffinity(okAffinity != 0, okGet != 0, actual, wdaExcludeFromCapture) {
		if okAffinity == 0 {
			return fmt.Errorf("%w: SetWindowDisplayAffinity failed: %v", ErrUnsupported, affinityErr)
		}
		if okGet == 0 {
			return fmt.Errorf("%w: GetWindowDisplayAffinity failed: %v", ErrUnsupported, getErr)
		}
		return fmt.Errorf("%w: DWM downgraded display affinity to 0x%x", ErrUnsupported, actual)
	}
	return nil
}

// verifyOrReapplyExcludeAffinity avoids re-calling SetWindowDisplayAffinity on
// every periodic timer tick when DWM already holds WDA_EXCLUDEFROMCAPTURE.
func verifyOrReapplyExcludeAffinity(hwnd uintptr) error {
	var actual uint32
	okGet, _, _ := procGetWindowDisplayAffinity.Call(hwnd, uintptr(unsafe.Pointer(&actual)))
	if !shouldReapplyDisplayAffinity(okGet != 0, actual, wdaExcludeFromCapture) {
		return nil
	}
	return applyAndVerifyExcludeAffinity(hwnd)
}

func reassertClickThroughExStyle(hwnd uintptr) bool {
	cur, _, _ := procGetWindowLongW.Call(hwnd, gwlExStyle)
	next, changed := ensureClickThroughExStyle(uint32(cur))
	if !changed {
		return false
	}
	_, _, _ = procSetWindowLongW.Call(hwnd, gwlExStyle, uintptr(next))
	return true
}

func (l *windowsCurtainLoop) createMonitorWindow(r curtainRect) (uintptr, error) {
	exStyle := uintptr(curtainWindowExStyle())
	hwnd, _, createErr := procCreateWindowExW.Call(
		exStyle,
		uintptr(unsafe.Pointer(l.classUTF16)),
		uintptr(unsafe.Pointer(l.titleUTF16)),
		uintptr(curtainWindowStyle()),
		uintptr(r.Left),
		uintptr(r.Top),
		uintptr(r.Width()),
		uintptr(r.Height()),
		0,
		0,
		l.hInstance,
		0,
	)
	if hwnd == 0 {
		return 0, fmt.Errorf("create privacy curtain window: %w", createErr)
	}

	okAttrs, _, attrErr := procSetLayeredWindowAttrs.Call(hwnd, 0, 255, lwaAlpha)
	if okAttrs == 0 {
		_, _, _ = procDestroyWindow.Call(hwnd)
		return 0, fmt.Errorf("configure privacy curtain alpha: %w", attrErr)
	}

	// Exclude the blackout window from desktop duplication and GDI capture BEFORE showing it,
	// and verify DWM actually registered WDA_EXCLUDEFROMCAPTURE (not WDA_MONITOR).
	if err := applyAndVerifyExcludeAffinity(hwnd); err != nil {
		_, _, _ = procDestroyWindow.Call(hwnd)
		return 0, err
	}

	// Abort before mapping/showing the window if Disable() or a newer Enable()
	// already invalidated this loop generation.
	if l.ctrl.isStaleGen(l.gen) {
		_, _, _ = procDestroyWindow.Call(hwnd)
		return 0, nil
	}

	curtainInstances.Store(hwnd, l)
	_, _, _ = procShowWindow.Call(hwnd, swShowNoActivate)
	reassertClickThroughExStyle(hwnd)
	_, _, _ = procSetWindowPos.Call(
		hwnd,
		hwndTopMost,
		uintptr(r.Left),
		uintptr(r.Top),
		uintptr(r.Width()),
		uintptr(r.Height()),
		swpNoActivate|swpShowWindow|swpNoOwnerZOrder|swpFrameChanged,
	)
	_, _, _ = procUpdateWindow.Call(hwnd)

	// Re-verify affinity AFTER mapping the window onto its monitor so a driver
	// or compositor downgrade can never leave the remote controller seeing black.
	if err := verifyOrReapplyExcludeAffinity(hwnd); err != nil {
		curtainInstances.Delete(hwnd)
		_, _, _ = procDestroyWindow.Call(hwnd)
		return 0, err
	}
	return hwnd, nil
}

func (l *windowsCurtainLoop) destroyAllWindows() {
	if l.tearingDn {
		return
	}
	l.tearingDn = true
	// Destroy secondary monitor windows first, then primary (which posts WM_QUIT).
	for i := len(l.hwnds) - 1; i >= 0; i-- {
		h := l.hwnds[i]
		if h != 0 {
			_, _, _ = procDestroyWindow.Call(h)
		}
	}
	l.hwnds = nil
}

func (l *windowsCurtainLoop) syncMonitors() {
	if l.tearingDn || len(l.hwnds) == 0 {
		return
	}
	if l.ctrl.isStaleGen(l.gen) {
		l.cursor.restore()
		l.destroyAllWindows()
		return
	}
	rects := enumerateCurtainMonitorRects()
	if len(rects) == 0 {
		return
	}
	for i, r := range rects {
		if i < len(l.hwnds) {
			hwnd := l.hwnds[i]
			posFlags := uintptr(swpNoActivate | swpNoOwnerZOrder)
			if reassertClickThroughExStyle(hwnd) {
				posFlags |= swpFrameChanged
			}
			_, _, _ = procSetWindowPos.Call(
				hwnd,
				hwndTopMost,
				uintptr(r.Left),
				uintptr(r.Top),
				uintptr(r.Width()),
				uintptr(r.Height()),
				posFlags,
			)
			if err := verifyOrReapplyExcludeAffinity(hwnd); err != nil {
				l.cursor.restore()
				l.ctrl.triggerLocalEscape()
				l.destroyAllWindows()
				return
			}
		} else {
			hwnd, err := l.createMonitorWindow(r)
			if err != nil {
				l.cursor.restore()
				l.ctrl.triggerLocalEscape()
				l.destroyAllWindows()
				return
			}
			if hwnd == 0 {
				l.cursor.restore()
				l.destroyAllWindows()
				return
			}
			l.hwnds = append(l.hwnds, hwnd)
		}
	}
	for i := len(l.hwnds) - 1; i >= len(rects); i-- {
		h := l.hwnds[i]
		if h != 0 {
			// Keep h in curtainInstances until wmDestroy runs so wmDestroy
			// recognizes it as a secondary monitor window and does NOT post WM_QUIT.
			_, _, _ = procDestroyWindow.Call(h)
			curtainInstances.Delete(h)
		}
	}
	l.hwnds = l.hwnds[:len(rects)]
}

func (c *windowsCurtain) runWindowLoop(myGen uint64, ready chan<- error, done chan struct{}) {
	defer close(done)
	runtime.LockOSThread()
	taintedGUIThread := false
	defer func() {
		// Once this OS thread touches Win32 window classes, HWNDs, or the
		// Magnification API it becomes a GUI thread bound to the current
		// desktop. Returning it to Go's shared thread pool can cause future
		// SetThreadDesktop(Winlogon) calls on reused threads to fail with
		// ERROR_BUSY (170). Leave it locked so Go destroys the OS thread.
		if !taintedGUIThread {
			runtime.UnlockOSThread()
		}
	}()

	if c.isStaleGen(myGen) {
		c.onLoopExit(0, done)
		ready <- ErrCanceled
		return
	}

	if !windowsSupportsExcludeFromCapture() {
		c.onLoopExit(0, done)
		ready <- fmt.Errorf("%w: Windows 10 version 2004 (build 19041) or newer is required for privacy blackout", ErrUnsupported)
		return
	}

	taintedGUIThread = true
	hInstance, err := registerCurtainClass()
	if err != nil {
		c.onLoopExit(0, done)
		ready <- err
		return
	}
	classUTF16, err := windows.UTF16PtrFromString(curtainClassName)
	if err != nil {
		c.onLoopExit(0, done)
		ready <- err
		return
	}
	titleUTF16, err := windows.UTF16PtrFromString("DeskPeer Privacy Curtain")
	if err != nil {
		c.onLoopExit(0, done)
		ready <- err
		return
	}

	loop := &windowsCurtainLoop{
		ctrl:       c,
		gen:        myGen,
		done:       done,
		hInstance:  hInstance,
		classUTF16: classUTF16,
		titleUTF16: titleUTF16,
	}

	rects := enumerateCurtainMonitorRects()
	created := make([]uintptr, 0, len(rects))
	destroyCreated := func() {
		for i := len(created) - 1; i >= 0; i-- {
			curtainInstances.Delete(created[i])
			_, _, _ = procDestroyWindow.Call(created[i])
		}
	}
	for _, r := range rects {
		hwnd, createErr := loop.createMonitorWindow(r)
		if createErr != nil {
			destroyCreated()
			c.onLoopExit(0, done)
			ready <- createErr
			return
		}
		if hwnd == 0 {
			// Generation became stale before ShowWindow; tear down cleanly.
			destroyCreated()
			c.onLoopExit(0, done)
			ready <- ErrCanceled
			return
		}
		created = append(created, hwnd)
	}
	loop.hwnds = created
	loop.primaryHWND = created[0]
	primaryHWND := loop.primaryHWND

	defer func() {
		loop.destroyAllWindows()
		for _, h := range loop.hwnds {
			curtainInstances.Delete(h)
		}
		curtainInstances.Delete(primaryHWND)
		loop.hwnds = nil
		c.onLoopExit(primaryHWND, done)
	}()

	// Register Ctrl+Alt+P (with Ctrl+Alt+Shift+P fallback) on the primary window
	// so the host user can always exit locally.
	okHotkey, _, _ := procRegisterHotKey.Call(primaryHWND, hotkeyIDPrimary, modControl|modAlt|modNoRepeat, vkP)
	if okHotkey == 0 {
		_, _, _ = procRegisterHotKey.Call(primaryHWND, hotkeyIDFallback, modControl|modAlt|modShift|modNoRepeat, vkP)
	}
	_, _, _ = procSetTimer.Call(primaryHWND, timerIDTopMost, topMostSyncInterval, 0)

	if !c.commitLoop(myGen, primaryHWND, done) {
		loop.destroyAllWindows()
		ready <- ErrCanceled
		return
	}

	// Hide the DWM physical cursor on the host display without altering HCURSOR bitmaps
	// so capture continues capturing the cursor normally for the remote controller.
	loop.cursor = defaultWindowsMagCursor()
	loop.cursor.hide()
	defer loop.cursor.restore()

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

func virtualScreenRect() curtainRect {
	x, y, w, h := virtualScreenBounds()
	return curtainRect{Left: x, Top: y, Right: x + w, Bottom: y + h}
}

func initEnumCurtainMonitorCallback() {
	enumCurtainCB = syscall.NewCallback(func(hMonitor, _ uintptr, _ *rect, _ uintptr) uintptr {
		var mi monitorInfo
		mi.CbSize = uint32(unsafe.Sizeof(mi))
		ok, _, _ := procGetMonitorInfoW.Call(hMonitor, uintptr(unsafe.Pointer(&mi)))
		if ok != 0 {
			enumCurtainRects = append(enumCurtainRects, curtainRect{
				Left:   mi.RcMonitor.Left,
				Top:    mi.RcMonitor.Top,
				Right:  mi.RcMonitor.Right,
				Bottom: mi.RcMonitor.Bottom,
			})
		}
		return 1
	})
}

func enumerateCurtainMonitorRects() []curtainRect {
	enumCurtainCBOnce.Do(initEnumCurtainMonitorCallback)
	enumCurtainMu.Lock()
	enumCurtainRects = nil
	_, _, _ = procEnumDisplayMonitors.Call(0, 0, enumCurtainCB, 0)
	copied := append([]curtainRect(nil), enumCurtainRects...)
	enumCurtainRects = nil
	enumCurtainMu.Unlock()
	return normalizeCurtainRects(copied, virtualScreenRect())
}

func fillBlack(hdc uintptr, r *rect) {
	brush, _, _ := procGetStockObject.Call(blackBrush)
	if brush != 0 {
		_, _, _ = procFillRect.Call(hdc, uintptr(unsafe.Pointer(r)), brush)
	}
}

func curtainWndProc(hwnd uintptr, uMsg uint32, wParam, lParam uintptr) uintptr {
	switch uMsg {
	case wmNcHitTest:
		return htTransparent
	case wmMouseActivate:
		return maNoActivate
	case wmEraseBkgnd:
		if raw, ok := curtainInstances.Load(hwnd); ok {
			if loop, ok := raw.(*windowsCurtainLoop); ok && loop.ctrl.isStaleGen(loop.gen) {
				loop.cursor.restore()
				loop.destroyAllWindows()
				return 0
			}
		}
		var rc rect
		_, _, _ = procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
		fillBlack(wParam, &rc)
		return 1
	case wmPaint:
		if raw, ok := curtainInstances.Load(hwnd); ok {
			if loop, ok := raw.(*windowsCurtainLoop); ok && loop.ctrl.isStaleGen(loop.gen) {
				loop.cursor.restore()
				loop.destroyAllWindows()
				return 0
			}
		}
		var ps paintStruct
		hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		if hdc != 0 {
			fillBlack(hdc, &ps.RcPaint)
			_, _, _ = procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		}
		return 0
	case wmDisplayChange, wmTimer:
		if raw, ok := curtainInstances.Load(hwnd); ok {
			if loop, ok := raw.(*windowsCurtainLoop); ok {
				if loop.ctrl.isStaleGen(loop.gen) {
					loop.cursor.restore()
					loop.destroyAllWindows()
					return 0
				}
				if hwnd == loop.primaryHWND {
					loop.syncMonitors()
					if !loop.tearingDn {
						loop.cursor.reassert()
					}
				}
			}
		}
		return 0
	case wmHotkey:
		if raw, ok := curtainInstances.Load(hwnd); ok {
			if loop, ok := raw.(*windowsCurtainLoop); ok {
				loop.cursor.restore()
				loop.ctrl.triggerLocalEscape()
				loop.destroyAllWindows()
				return 0
			}
		}
		_, _, _ = procDestroyWindow.Call(hwnd)
		return 0
	case wmClose:
		if raw, ok := curtainInstances.Load(hwnd); ok {
			if loop, ok := raw.(*windowsCurtainLoop); ok {
				loop.destroyAllWindows()
				return 0
			}
		}
		_, _, _ = procDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		isPrimary := true
		if raw, ok := curtainInstances.Load(hwnd); ok {
			curtainInstances.Delete(hwnd)
			if loop, ok := raw.(*windowsCurtainLoop); ok {
				isPrimary = loop.primaryHWND == 0 || hwnd == loop.primaryHWND
				if isPrimary {
					loop.cursor.restore()
				}
			}
		}
		if isPrimary {
			_, _, _ = procKillTimer.Call(hwnd, timerIDTopMost)
			_, _, _ = procUnregisterHotKey.Call(hwnd, hotkeyIDPrimary)
			_, _, _ = procUnregisterHotKey.Call(hwnd, hotkeyIDFallback)
			_, _, _ = procPostQuitMessage.Call(0)
		}
		return 0
	default:
		ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(uMsg), wParam, lParam)
		return ret
	}
}
