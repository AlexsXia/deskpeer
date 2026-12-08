//go:build windows

package capture

import (
	"image"
	"sync"
	"syscall"
	"unsafe"

	"github.com/lxn/win"
)

type monitorInfoExW struct {
	cbSize    uint32
	rcMonitor win.RECT
	rcWork    win.RECT
	dwFlags   uint32
	szDevice  [win.CCHDEVICENAME]uint16
}

type enumeratedMonitor struct {
	bounds      image.Rectangle
	refreshRate int
}

var (
	user32CaptureDLL       = syscall.NewLazyDLL("user32.dll")
	procEnumDisplayMon     = user32CaptureDLL.NewProc("EnumDisplayMonitors")
	procGetMonitorInfoWCap = user32CaptureDLL.NewProc("GetMonitorInfoW")

	enumMonitorsMu     sync.Mutex
	enumDisplayDriver  *uint16
	enumMonitorItems   []enumeratedMonitor
	enumMonitorCBOnce  sync.Once
	enumMonitorCB      uintptr
)

func initEnumMonitorCallback() {
	enumDisplayDriver, _ = syscall.UTF16PtrFromString("DISPLAY")
	enumMonitorCB = syscall.NewCallback(func(hMonitor, _ uintptr, _ *win.RECT, _ uintptr) uintptr {
		var mi monitorInfoExW
		mi.cbSize = uint32(unsafe.Sizeof(mi))
		ok, _, _ := procGetMonitorInfoWCap.Call(hMonitor, uintptr(unsafe.Pointer(&mi)))
		if ok == 0 {
			return 1
		}
		hdc := win.CreateDC(enumDisplayDriver, &mi.szDevice[0], nil, nil)
		rate := 0
		if hdc != 0 {
			rate = int(win.GetDeviceCaps(hdc, int32(win.VREFRESH)))
			win.DeleteDC(hdc)
		}
		enumMonitorItems = append(enumMonitorItems, enumeratedMonitor{
			bounds: image.Rect(
				int(mi.rcMonitor.Left),
				int(mi.rcMonitor.Top),
				int(mi.rcMonitor.Right),
				int(mi.rcMonitor.Bottom),
			),
			refreshRate: snapWindowsRefreshRate(rate),
		})
		return 1
	})
}

func enumerateMonitorRefreshRates() []enumeratedMonitor {
	enumMonitorCBOnce.Do(initEnumMonitorCallback)
	enumMonitorsMu.Lock()
	defer enumMonitorsMu.Unlock()
	enumMonitorItems = nil
	_, _, _ = procEnumDisplayMon.Call(0, 0, enumMonitorCB, 0)
	out := make([]enumeratedMonitor, len(enumMonitorItems))
	copy(out, enumMonitorItems)
	enumMonitorItems = nil
	return out
}

func snapWindowsRefreshRate(rate int) int {
	switch rate {
	case 59:
		return 60
	case 119:
		return 120
	case 143:
		return 144
	case 164:
		return 165
	case 239:
		return 240
	default:
		return rate
	}
}

func displayRefreshRates(count int) []int {
	rates := make([]int, count)
	items := enumerateMonitorRefreshRates()
	for i := 0; i < count && i < len(items); i++ {
		if items[i].refreshRate > 0 {
			rates[i] = items[i].refreshRate
		}
	}
	return rates
}

func displayRefreshRatesForMonitors(monitors []Monitor) []int {
	rates := make([]int, len(monitors))
	items := enumerateMonitorRefreshRates()
	for i, mon := range monitors {
		for _, item := range items {
			if item.bounds == mon.Bounds && item.refreshRate > 0 {
				rates[i] = item.refreshRate
				break
			}
		}
		if rates[i] == 0 && i < len(items) && items[i].refreshRate > 0 {
			rates[i] = items[i].refreshRate
		}
	}
	return rates
}
