//go:build windows

package input

import (
	"errors"
	"fmt"
	"strings"
	"syscall"
	"unicode"
	"unsafe"

	"github.com/lxn/win"
)

type windowsInjector struct{}

func newPlatformInjector() Injector { return windowsInjector{} }

func (windowsInjector) Inject(event Event) error {
	if err := Validate(event); err != nil {
		return err
	}
	switch event.Type {
	case "mouse":
		return injectMouse(event)
	case "key":
		return injectKey(event)
	case "text":
		return injectText(event.Text)
	default:
		return ErrUnsupported
	}
}

func injectMouse(event Event) error {
	dx := int32(event.X * 65535)
	dy := int32(event.Y * 65535)
	var mi win.MOUSE_INPUT
	mi.Type = win.INPUT_MOUSE
	mi.Mi.Dx = dx
	mi.Mi.Dy = dy
	if event.Action == "wheel" {
		mi.Mi.DwFlags = win.MOUSEEVENTF_MOVE | win.MOUSEEVENTF_ABSOLUTE | win.MOUSEEVENTF_VIRTUALDESK | win.MOUSEEVENTF_WHEEL
		mi.Mi.MouseData = uint32(event.Delta)
		return sendInput(unsafe.Pointer(&mi), unsafe.Sizeof(mi))
	}
	switch event.Action {
	case "move":
		mi.Mi.DwFlags = win.MOUSEEVENTF_MOVE | win.MOUSEEVENTF_ABSOLUTE | win.MOUSEEVENTF_VIRTUALDESK
	case "down":
		flag, err := mouseButtonFlag(event.Button, true)
		if err != nil {
			return err
		}
		mi.Mi.DwFlags = win.MOUSEEVENTF_MOVE | win.MOUSEEVENTF_ABSOLUTE | win.MOUSEEVENTF_VIRTUALDESK | flag
	case "up":
		flag, err := mouseButtonFlag(event.Button, false)
		if err != nil {
			return err
		}
		mi.Mi.DwFlags = win.MOUSEEVENTF_MOVE | win.MOUSEEVENTF_ABSOLUTE | win.MOUSEEVENTF_VIRTUALDESK | flag
	}
	return sendInput(unsafe.Pointer(&mi), unsafe.Sizeof(mi))
}

func mouseButtonFlag(button string, down bool) (uint32, error) {
	switch strings.ToLower(button) {
	case "", "left":
		if down {
			return win.MOUSEEVENTF_LEFTDOWN, nil
		}
		return win.MOUSEEVENTF_LEFTUP, nil
	case "right":
		if down {
			return win.MOUSEEVENTF_RIGHTDOWN, nil
		}
		return win.MOUSEEVENTF_RIGHTUP, nil
	case "middle":
		if down {
			return win.MOUSEEVENTF_MIDDLEDOWN, nil
		}
		return win.MOUSEEVENTF_MIDDLEUP, nil
	default:
		return 0, errors.New("unsupported mouse button")
	}
}

func injectKey(event Event) error {
	if event.Code != 0 {
		return injectScanCode(event.Code, event.Action == "up")
	}
	vk, ok := virtualKey(event.Key)
	if !ok {
		return fmt.Errorf("unsupported key %q", event.Key)
	}
	var ki win.KEYBD_INPUT
	ki.Type = win.INPUT_KEYBOARD
	ki.Ki.WVk = vk
	if event.Action == "up" {
		ki.Ki.DwFlags = win.KEYEVENTF_KEYUP
	}
	return sendInput(unsafe.Pointer(&ki), unsafe.Sizeof(ki))
}

func injectText(text string) error {
	for _, r := range text {
		for _, code := range utf16Units(r) {
			var ki win.KEYBD_INPUT
			ki.Type = win.INPUT_KEYBOARD
			ki.Ki.WScan = code
			ki.Ki.DwFlags = win.KEYEVENTF_UNICODE
			if err := sendInput(unsafe.Pointer(&ki), unsafe.Sizeof(ki)); err != nil {
				return err
			}
			ki.Ki.DwFlags = win.KEYEVENTF_UNICODE | win.KEYEVENTF_KEYUP
			if err := sendInput(unsafe.Pointer(&ki), unsafe.Sizeof(ki)); err != nil {
				return err
			}
		}
	}
	return nil
}

const winErrorAccessDenied uint32 = 5

var (
	user32Input   = syscall.NewLazyDLL("user32.dll")
	procSendInput = user32Input.NewProc("SendInput")
)

func sendInput(ptr unsafe.Pointer, size uintptr) error {
	sent, _, callErr := procSendInput.Call(1, uintptr(ptr), size)
	if sent == 0 {
		if errno, ok := callErr.(syscall.Errno); ok && errno != 0 {
			if uint32(errno) == winErrorAccessDenied {
				return errors.New("SendInput blocked by Windows UIPI (elevated window in foreground; run DeskPeer as administrator to control it)")
			}
			return fmt.Errorf("SendInput failed (win32 error %d)", errno)
		}
		return errors.New("SendInput failed")
	}
	return nil
}

func virtualKey(key string) (uint16, bool) {
	key = strings.TrimSpace(key)
	if len([]rune(key)) == 1 {
		r := unicode.ToUpper([]rune(key)[0])
		if r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return uint16(r), true
		}
	}
	keys := map[string]uint16{
		"enter": win.VK_RETURN, "return": win.VK_RETURN,
		"escape": win.VK_ESCAPE, "esc": win.VK_ESCAPE,
		"tab": win.VK_TAB, "backspace": win.VK_BACK,
		"space": win.VK_SPACE,
		"left":  win.VK_LEFT, "right": win.VK_RIGHT,
		"up": win.VK_UP, "down": win.VK_DOWN,
		"home": win.VK_HOME, "end": win.VK_END,
		"delete": win.VK_DELETE, "insert": win.VK_INSERT,
		"ctrl": win.VK_CONTROL, "control": win.VK_CONTROL,
		"shift": win.VK_SHIFT, "alt": win.VK_MENU,
		"meta": win.VK_LWIN, "win": win.VK_LWIN,
		"f1": win.VK_F1, "f2": win.VK_F2, "f3": win.VK_F3, "f4": win.VK_F4,
		"f5": win.VK_F5, "f6": win.VK_F6, "f7": win.VK_F7, "f8": win.VK_F8,
		"f9": win.VK_F9, "f10": win.VK_F10, "f11": win.VK_F11, "f12": win.VK_F12,
	}
	vk, ok := keys[strings.ToLower(key)]
	return vk, ok
}

func utf16Units(r rune) []uint16 {
	if r <= 0xffff {
		return []uint16{uint16(r)}
	}
	r -= 0x10000
	return []uint16{uint16(0xd800 + (r >> 10)), uint16(0xdc00 + (r & 0x3ff))}
}
