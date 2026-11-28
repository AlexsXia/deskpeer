//go:build windows

package clipboard

import (
	"errors"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"github.com/lxn/win"
)

const cfUnicodeText = 13

var (
	user32                 = syscall.NewLazyDLL("user32.dll")
	kernel32               = syscall.NewLazyDLL("kernel32.dll")
	procRegisterFormat     = user32.NewProc("RegisterClipboardFormatW")
	procGlobalSize         = kernel32.NewProc("GlobalSize")
	procGlobalFree         = kernel32.NewProc("GlobalFree")
	clipboardMu            sync.Mutex
	sharedClipboardBackend = windowsBackend{}
)

type windowsBackend struct{}

func newPlatformBackend() Backend { return sharedClipboardBackend }

func (windowsBackend) Read() (Kind, []byte, error) {
	clipboardMu.Lock()
	defer clipboardMu.Unlock()
	if err := openClipboard(); err != nil {
		return 0, nil, err
	}
	defer win.CloseClipboard()

	pngFormat := registerFormat("PNG")
	if pngFormat != 0 && win.IsClipboardFormatAvailable(pngFormat) {
		if data, err := readClipboardBytes(pngFormat); err == nil && len(data) > 0 {
			return KindPNG, data, nil
		}
	}
	if win.IsClipboardFormatAvailable(cfUnicodeText) {
		handle := win.GetClipboardData(cfUnicodeText)
		if handle == 0 {
			return 0, nil, errors.New("clipboard text is unavailable")
		}
		global := win.HGLOBAL(handle)
		ptr := win.GlobalLock(global)
		if ptr == nil {
			return 0, nil, errors.New("clipboard text cannot be locked")
		}
		defer win.GlobalUnlock(global)
		size := globalSize(global)
		if size == 0 || size > MaxBytes*2 {
			return 0, nil, errors.New("clipboard text has invalid size")
		}
		units := unsafe.Slice((*uint16)(ptr), size/2)
		if n := len(units); n > 0 && units[n-1] == 0 {
			units = units[:n-1]
		}
		text := string(utf16.Decode(units))
		if len(text) > MaxBytes {
			return 0, nil, errors.New("clipboard text exceeds 8 MiB")
		}
		return KindText, []byte(text), nil
	}
	return 0, nil, errors.New("clipboard has no supported content")
}

func (windowsBackend) Write(kind Kind, data []byte) error {
	if err := Validate(kind, data); err != nil {
		return err
	}
	clipboardMu.Lock()
	defer clipboardMu.Unlock()
	if err := openClipboard(); err != nil {
		return err
	}
	defer win.CloseClipboard()
	if !win.EmptyClipboard() {
		return errors.New("could not empty clipboard")
	}
	switch kind {
	case KindText:
		buffer := append(utf16.Encode([]rune(string(data))), 0)
		handle := win.GlobalAlloc(win.GMEM_MOVEABLE, uintptr(len(buffer))*2)
		if handle == 0 {
			return errors.New("could not allocate clipboard text")
		}
		ptr := win.GlobalLock(handle)
		if ptr == nil {
			globalFree(handle)
			return errors.New("could not lock clipboard text")
		}
		copy(unsafe.Slice((*uint16)(ptr), len(buffer)), buffer)
		win.GlobalUnlock(handle)
		if win.SetClipboardData(cfUnicodeText, win.HANDLE(handle)) == 0 {
			globalFree(handle)
			return errors.New("could not set clipboard text")
		}
	case KindPNG:
		format := registerFormat("PNG")
		if format == 0 {
			return errors.New("could not register PNG clipboard format")
		}
		handle := win.GlobalAlloc(win.GMEM_MOVEABLE, uintptr(len(data)))
		if handle == 0 {
			return errors.New("could not allocate clipboard image")
		}
		ptr := win.GlobalLock(handle)
		if ptr == nil {
			globalFree(handle)
			return errors.New("could not lock clipboard image")
		}
		copy(unsafe.Slice((*byte)(ptr), len(data)), data)
		win.GlobalUnlock(handle)
		if win.SetClipboardData(format, win.HANDLE(handle)) == 0 {
			globalFree(handle)
			return errors.New("could not set clipboard image")
		}
	}
	return nil
}

func readClipboardBytes(format uint32) ([]byte, error) {
	handle := win.GetClipboardData(format)
	if handle == 0 {
		return nil, errors.New("clipboard data is unavailable")
	}
	global := win.HGLOBAL(handle)
	ptr := win.GlobalLock(global)
	if ptr == nil {
		return nil, errors.New("clipboard data cannot be locked")
	}
	defer win.GlobalUnlock(global)
	size := globalSize(global)
	if size == 0 || size > MaxBytes {
		return nil, errors.New("clipboard data has invalid size")
	}
	return append([]byte(nil), unsafe.Slice((*byte)(ptr), size)...), nil
}

func globalSize(handle win.HGLOBAL) uintptr {
	size, _, _ := procGlobalSize.Call(uintptr(handle))
	return size
}

func globalFree(handle win.HGLOBAL) {
	_, _, _ = procGlobalFree.Call(uintptr(handle))
}

func registerFormat(name string) uint32 {
	ptr, _ := syscall.UTF16PtrFromString(name)
	format, _, _ := procRegisterFormat.Call(uintptr(unsafe.Pointer(ptr)))
	return uint32(format)
}

func openClipboard() error {
	for attempt := 0; attempt < 5; attempt++ {
		if win.OpenClipboard(0) {
			return nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	return errors.New("clipboard is busy")
}
