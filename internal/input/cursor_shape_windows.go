//go:build windows

package input

import (
	"sync"
	"unsafe"
)

const winCursorShowing uint32 = 0x00000001

type winCursorInfo struct {
	cbSize      uint32
	flags       uint32
	hCursor     uintptr
	ptScreenPos winPoint
}

var (
	procGetCursorInfo = user32Input.NewProc("GetCursorInfo")
	procLoadCursorW   = user32Input.NewProc("LoadCursorW")

	stdCursorsOnce sync.Once
	stdCursorMap   map[uintptr]string
)

func standardCursorMap() map[uintptr]string {
	stdCursorsOnce.Do(func() {
		entries := []struct {
			id    uintptr
			shape string
		}{
			{32512, CursorDefault},    // IDC_ARROW
			{32513, CursorText},       // IDC_IBEAM
			{32514, CursorWait},       // IDC_WAIT
			{32515, CursorCrosshair},  // IDC_CROSS
			{32642, CursorResizeNWSE}, // IDC_SIZENWSE
			{32643, CursorResizeNESW}, // IDC_SIZENESW
			{32644, CursorResizeEW},   // IDC_SIZEWE
			{32645, CursorResizeNS},   // IDC_SIZENS
			{32646, CursorMove},       // IDC_SIZEALL
			{32648, CursorNotAllowed}, // IDC_NO
			{32649, CursorPointer},    // IDC_HAND
			{32650, CursorProgress},   // IDC_APPSTARTING
			{32651, CursorHelp},       // IDC_HELP
		}
		m := make(map[uintptr]string, len(entries))
		for _, e := range entries {
			h, _, _ := procLoadCursorW.Call(0, e.id)
			if h != 0 {
				m[h] = e.shape
			}
		}
		stdCursorMap = m
	})
	return stdCursorMap
}

// CurrentCursorShapeSupported reports whether the host platform can query the
// active OS cursor shape for synced hardware cursor rendering.
func CurrentCursorShapeSupported() bool {
	return true
}

// CurrentCursorShape queries the active Windows cursor shape token and reports
// whether the query succeeded.
func CurrentCursorShape() (string, bool) {
	if err := procGetCursorInfo.Find(); err != nil {
		return "", false
	}
	var ci winCursorInfo
	ci.cbSize = uint32(unsafe.Sizeof(ci))
	ok, _, _ := procGetCursorInfo.Call(uintptr(unsafe.Pointer(&ci)))
	if ok == 0 {
		return "", false
	}
	return mapCursorHandle(ci.flags&winCursorShowing != 0, ci.hCursor, standardCursorMap()), true
}
