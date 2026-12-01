//go:build windows

package capture

import (
	"image"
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
)

func enumerateMonitorRefreshRates() []enumeratedMonitor {
	driver, _ := syscall.UTF16PtrFromString("DISPLAY")
	var items []enumeratedMonitor
	cb := syscall.NewCallback(func(hMonitor, _ uintptr, _ *win.RECT, _ uintptr) uintptr {
		var mi monitorInfoExW
		mi.cbSize = uint32(unsafe.Sizeof(mi))
		ok, _, _ := procGetMonitorInfoWCap.Call(hMonitor, uintptr(unsafe.Pointer(&mi)))
		if ok == 0 {
			return 1
		}
		hdc := win.CreateDC(driver, &mi.szDevice[0], nil, nil)
		rate := 0
		if hdc != 0 {
			rate = int(win.GetDeviceCaps(hdc, int32(win.VREFRESH)))
			win.DeleteDC(hdc)
		}
		items = append(items, enumeratedMonitor{
			bounds: image.Rect(
				int(mi.rcMonitor.Left),
				int(mi.rcMonitor.Top),
				int(mi.rcMonitor.Right),
				int(mi.rcMonitor.Bottom),
			),
			refreshRate: rate,
		})
		return 1
	})
	_, _, _ = procEnumDisplayMon.Call(0, 0, cb, 0)
	return items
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
