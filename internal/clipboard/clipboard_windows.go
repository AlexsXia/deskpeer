//go:build windows

package clipboard

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"github.com/lxn/win"
)

const (
	cfUnicodeText = 13
	cfHDrop       = 15
	dropFilesSize = 20
)

var (
	user32                       = syscall.NewLazyDLL("user32.dll")
	kernel32                     = syscall.NewLazyDLL("kernel32.dll")
	shell32                      = syscall.NewLazyDLL("shell32.dll")
	procGetClipboardSequenceNumber = user32.NewProc("GetClipboardSequenceNumber")
	procRegisterFormat           = user32.NewProc("RegisterClipboardFormatW")
	procDragQueryFile            = shell32.NewProc("DragQueryFileW")
	procGlobalSize               = kernel32.NewProc("GlobalSize")
	procGlobalFree               = kernel32.NewProc("GlobalFree")
	clipboardMu                  sync.Mutex
	sharedClipboardBackend       = windowsBackend{}
)

type windowsBackend struct{}

func newPlatformBackend() Backend { return sharedClipboardBackend }

func (windowsBackend) ChangeCount() (uint64, bool) {
	r1, _, _ := procGetClipboardSequenceNumber.Call()
	if r1 == 0 {
		return 0, false
	}
	return uint64(r1), true
}

func (windowsBackend) Read() (Kind, []byte, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	clipboardMu.Lock()
	defer clipboardMu.Unlock()
	if err := openClipboard(); err != nil {
		return 0, nil, err
	}
	defer win.CloseClipboard()

	if win.IsClipboardFormatAvailable(cfHDrop) {
		handle := win.GetClipboardData(cfHDrop)
		if handle != 0 {
			if paths, err := readClipboardFileList(win.HANDLE(handle)); err == nil && len(paths) > 0 {
				if data, err := EncodeFiles(paths); err == nil {
					return KindFiles, data, nil
				}
			}
		}
	}
	pngFormat := registerFormat("PNG")
	if pngFormat != 0 && win.IsClipboardFormatAvailable(pngFormat) {
		if data, err := readClipboardBytes(pngFormat); err == nil && len(data) > 0 {
			return KindPNG, trimPNGIEND(data), nil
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
		text := syscall.UTF16ToString(units)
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
	var paths []string
	var err error
	if kind == KindFiles {
		paths, err = DecodeFiles(data)
		if err != nil {
			return err
		}
		for _, path := range paths {
			if err := validateClipboardFile(path); err != nil {
				return err
			}
		}
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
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
		return writeClipboardText(data)
	case KindPNG:
		return writeClipboardPNG(data)
	case KindFiles:
		return writeClipboardFiles(paths)
	default:
		return errors.New("unknown clipboard content kind")
	}
}

func writeClipboardText(data []byte) error {
	buffer := append(utf16.Encode([]rune(string(data))), 0)
	handle := win.GlobalAlloc(win.GMEM_MOVEABLE|win.GMEM_ZEROINIT, uintptr(len(buffer))*2)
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
	return nil
}

func writeClipboardPNG(data []byte) error {
	format := registerFormat("PNG")
	if format == 0 {
		return errors.New("could not register PNG clipboard format")
	}
	handle := win.GlobalAlloc(win.GMEM_MOVEABLE|win.GMEM_ZEROINIT, uintptr(len(data)))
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
	return nil
}

func writeClipboardFiles(paths []string) error {
	buffer := encodeDropFiles(paths)
	handle := win.GlobalAlloc(win.GMEM_MOVEABLE|win.GMEM_ZEROINIT, uintptr(len(buffer)))
	if handle == 0 {
		return errors.New("could not allocate clipboard files")
	}
	ptr := win.GlobalLock(handle)
	if ptr == nil {
		globalFree(handle)
		return errors.New("could not lock clipboard files")
	}
	copy(unsafe.Slice((*byte)(ptr), len(buffer)), buffer)
	win.GlobalUnlock(handle)
	if win.SetClipboardData(cfHDrop, win.HANDLE(handle)) == 0 {
		globalFree(handle)
		return errors.New("could not set clipboard files")
	}
	return nil
}

func validateClipboardFile(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return errors.New("clipboard file is unavailable")
	}
	if !info.Mode().IsRegular() {
		return errors.New("clipboard file must be a regular file")
	}
	return nil
}

func encodeDropFiles(paths []string) []byte {
	var units []uint16
	for _, path := range paths {
		units = append(units, utf16.Encode([]rune(filepath.Clean(path)))...)
		units = append(units, 0)
	}
	units = append(units, 0)
	buffer := make([]byte, dropFilesSize+len(units)*2)
	binary.LittleEndian.PutUint32(buffer[0:4], dropFilesSize)
	binary.LittleEndian.PutUint32(buffer[16:20], 1)
	for i, unit := range units {
		binary.LittleEndian.PutUint16(buffer[dropFilesSize+i*2:], unit)
	}
	return buffer
}

func readClipboardFileList(handle win.HANDLE) ([]string, error) {
	count, _, _ := procDragQueryFile.Call(uintptr(handle), 0xFFFFFFFF, 0, 0)
	if count == 0 {
		return nil, errors.New("clipboard file list is empty")
	}
	if count > MaxFiles {
		return nil, errors.New("clipboard has too many files")
	}
	paths := make([]string, 0, int(count))
	for index := uintptr(0); index < count; index++ {
		length, _, _ := procDragQueryFile.Call(uintptr(handle), index, 0, 0)
		if length == 0 || length > MaxPathLength {
			return nil, errors.New("clipboard file path has invalid length")
		}
		buffer := make([]uint16, int(length)+1)
		copied, _, _ := procDragQueryFile.Call(uintptr(handle), index, uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)))
		if copied == 0 {
			return nil, errors.New("could not read clipboard file path")
		}
		paths = append(paths, syscall.UTF16ToString(buffer[:copied]))
	}
	return normalizeFilePaths(paths)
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
