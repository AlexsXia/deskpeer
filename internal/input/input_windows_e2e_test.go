//go:build windows

package input

import (
	"fmt"
	"os"
	"runtime"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/lxn/win"
)

const (
	esMultiline   = 0x0004
	esAutoVScroll = 0x0040
	esAutoHScroll = 0x0080
	wmGetText     = 13
)

var e2eEdit win.HWND

var (
	inputTestUser32   = syscall.NewLazyDLL("user32.dll")
	procLoadKeyboard  = inputTestUser32.NewProc("LoadKeyboardLayoutW")
	procActivateKeybd = inputTestUser32.NewProc("ActivateKeyboardLayout")
	inputTestImm32    = syscall.NewLazyDLL("imm32.dll")
	procImmDisableIME = inputTestImm32.NewProc("ImmDisableIME")
)

func activateUSKeyboardLayout() {
	_, _, _ = procImmDisableIME.Call(0)
	name, _ := syscall.UTF16PtrFromString("00000409")
	hkl, _, _ := procLoadKeyboard.Call(uintptr(unsafe.Pointer(name)), 1)
	if hkl != 0 {
		_, _, _ = procActivateKeybd.Call(hkl, 0)
	}
}

func TestWindowsInputInjectionE2E(t *testing.T) {
	if os.Getenv("DESKPEER_INPUT_E2E") != "1" {
		t.Skip("set DESKPEER_INPUT_E2E=1 to run the interactive SendInput test")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	activateUSKeyboardLayout()

	hwnd, edit := createInputTestWindow()
	if hwnd == 0 || edit == 0 {
		t.Fatal("could not create test window")
	}
	defer win.DestroyWindow(hwnd)
	activateInputWindow(hwnd, edit)
	time.Sleep(200 * time.Millisecond)
	t.Logf("foreground=%v hwnd=%v focus=%v edit=%v", win.GetForegroundWindow(), hwnd, win.GetFocus(), edit)

	result := make(chan string, 1)
	go func() {
		time.Sleep(250 * time.Millisecond)
		injector := New()
		if err := injector.Inject(Event{Type: "text", Text: "DeskPeerText"}); err != nil {
			result <- "ERR: " + err.Error()
			win.PostMessage(hwnd, win.WM_CLOSE, 0, 0)
			return
		}
		if err := injector.Inject(Event{Type: "key", Action: "down", Key: "c"}); err != nil {
			result <- "ERR: " + err.Error()
			win.PostMessage(hwnd, win.WM_CLOSE, 0, 0)
			return
		}
		if err := injector.Inject(Event{Type: "key", Action: "up", Key: "c"}); err != nil {
			result <- "ERR: " + err.Error()
			win.PostMessage(hwnd, win.WM_CLOSE, 0, 0)
			return
		}
		for _, code := range []uint32{0x04, 0x05} {
			if err := injector.Inject(Event{Type: "key", Action: "down", Code: code}); err != nil {
				result <- "ERR: " + err.Error()
				win.PostMessage(hwnd, win.WM_CLOSE, 0, 0)
				return
			}
			if err := injector.Inject(Event{Type: "key", Action: "up", Code: code}); err != nil {
				result <- "ERR: " + err.Error()
				win.PostMessage(hwnd, win.WM_CLOSE, 0, 0)
				return
			}
		}
		time.Sleep(350 * time.Millisecond)
		buffer := make([]uint16, 256)
		count := win.SendMessage(edit, wmGetText, uintptr(len(buffer)), uintptr(unsafe.Pointer(&buffer[0])))
		result <- syscall.UTF16ToString(buffer[:count])
		win.PostMessage(hwnd, win.WM_CLOSE, 0, 0)
	}()

	var msg win.MSG
	for win.GetMessage(&msg, 0, 0, 0) > 0 {
		win.TranslateMessage(&msg)
		win.DispatchMessage(&msg)
	}
	got := <-result
	if got != "DeskPeerTextcab" {
		t.Fatalf("edit text = %q, want %q", got, "DeskPeerTextcab")
	}
}

func activateInputWindow(hwnd, edit win.HWND) {
	foreground := win.GetForegroundWindow()
	foregroundThread := int32(0)
	if foreground != 0 {
		foregroundThread = int32(win.GetWindowThreadProcessId(foreground, nil))
	}
	currentThread := int32(win.GetCurrentThreadId())
	attached := false
	if foregroundThread != 0 && foregroundThread != currentThread {
		attached = win.AttachThreadInput(currentThread, foregroundThread, true)
	}
	win.ShowWindow(hwnd, win.SW_RESTORE)
	win.UpdateWindow(hwnd)
	win.BringWindowToTop(hwnd)
	win.SetForegroundWindow(hwnd)
	win.SetActiveWindow(hwnd)
	win.SetFocus(edit)
	if attached {
		win.AttachThreadInput(currentThread, foregroundThread, false)
	}
}
func createInputTestWindow() (win.HWND, win.HWND) {
	className := fmt.Sprintf("DeskPeerInputE2E-%d", time.Now().UnixNano())
	classPtr, _ := syscall.UTF16PtrFromString(className)
	titlePtr, _ := syscall.UTF16PtrFromString("DeskPeer input E2E")
	editClass, _ := syscall.UTF16PtrFromString("EDIT")
	instance := win.GetModuleHandle(nil)
	wc := win.WNDCLASSEX{
		CbSize:        uint32(unsafe.Sizeof(win.WNDCLASSEX{})),
		LpfnWndProc:   syscall.NewCallback(inputTestWndProc),
		HInstance:     instance,
		HbrBackground: win.HBRUSH(win.COLOR_WINDOW + 1),
		LpszClassName: classPtr,
	}
	if win.RegisterClassEx(&wc) == 0 {
		return 0, 0
	}
	hwnd := win.CreateWindowEx(0, classPtr, titlePtr, uint32(win.WS_OVERLAPPEDWINDOW|win.WS_VISIBLE), 200, 200, 640, 360, 0, 0, instance, nil)
	if hwnd == 0 {
		return 0, 0
	}
	e2eEdit = win.CreateWindowEx(0, editClass, nil, uint32(win.WS_CHILD|win.WS_VISIBLE|win.WS_BORDER|win.WS_VSCROLL|esMultiline|esAutoVScroll|esAutoHScroll), 10, 10, 600, 300, hwnd, 0, instance, nil)
	if e2eEdit == 0 {
		win.DestroyWindow(hwnd)
		return 0, 0
	}
	return hwnd, e2eEdit
}

func inputTestWndProc(hwnd win.HWND, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case win.WM_SETFOCUS:
		if e2eEdit != 0 {
			win.SetFocus(e2eEdit)
		}
		return 0
	case win.WM_DESTROY:
		win.PostQuitMessage(0)
		return 0
	default:
		return win.DefWindowProc(hwnd, msg, wParam, lParam)
	}
}
