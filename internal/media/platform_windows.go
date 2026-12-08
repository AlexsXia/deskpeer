//go:build windows

package media

import (
	"sync"
	"syscall"
	"unsafe"

	"syngnat.top/deskpeer/internal/winlock"
)

func newPlatformVideoEncoder(cfg EncoderConfig) (VideoEncoder, error) {
	switch cfg.PreferBackend {
	case "nvenc-d3d11":
		return newNVENCEncoder(cfg)
	case "mft-d3d11":
		return newMFTD3D11Encoder(cfg)
	case "", "auto":
		if enc, err := newNVENCEncoder(cfg); err == nil {
			return enc, nil
		}
		return newMFTD3D11Encoder(cfg)
	default:
		return nil, ErrNativeUnavailable
	}
}

func newPlatformVideoDecoder(cfg DecoderConfig) (VideoDecoder, error) {
	switch cfg.PreferBackend {
	case "", "auto", "d3d11va", "mft-d3d11":
		return newD3D11VADecoder(cfg)
	default:
		return nil, ErrNativeUnavailable
	}
}

type monitorInfoExW struct {
	cbSize    uint32
	rcMonitor d3d11Rect
	rcWork    d3d11Rect
	dwFlags   uint32
	szDevice  [32]uint16
}

type enumeratedDisplay struct {
	w, h  int
	scale float64
}

var (
	enumDisplaysMu     sync.Mutex
	enumDisplaysCBOnce sync.Once
	enumDisplaysCB     uintptr
	enumDisplayDriver  *uint16
	enumDisplaysList   []enumeratedDisplay
)

func initEnumDisplaysCallback() {
	enumDisplayDriver, _ = syscall.UTF16PtrFromString("DISPLAY")
	enumDisplaysCB = syscall.NewCallback(func(hMonitor, _ uintptr, _ *d3d11Rect, _ uintptr) uintptr {
		const (
			desktopHorzRes  = 118
			desktopVertRes  = 117
			logPixelsX      = 88
			mdtEffectiveDPI = 0
		)
		var mi monitorInfoExW
		mi.cbSize = uint32(unsafe.Sizeof(mi))
		if ok, _, _ := procGetMonitorInfoW.Call(hMonitor, uintptr(unsafe.Pointer(&mi))); ok == 0 {
			return 1
		}
		w := int(mi.rcMonitor.Right - mi.rcMonitor.Left)
		h := int(mi.rcMonitor.Bottom - mi.rcMonitor.Top)
		scale := 1.0

		if procCreateDCW.Find() == nil && procGetDeviceCaps.Find() == nil && enumDisplayDriver != nil {
			hdc, _, _ := procCreateDCW.Call(
				uintptr(unsafe.Pointer(enumDisplayDriver)),
				uintptr(unsafe.Pointer(&mi.szDevice[0])),
				0, 0,
			)
			if hdc != 0 {
				if pw, _, _ := procGetDeviceCaps.Call(hdc, desktopHorzRes); pw > 0 {
					w = int(pw)
				}
				if ph, _, _ := procGetDeviceCaps.Call(hdc, desktopVertRes); ph > 0 {
					h = int(ph)
				}
				if dpi, _, _ := procGetDeviceCaps.Call(hdc, logPixelsX); dpi > 0 {
					scale = float64(dpi) / 96.0
				}
				_, _, _ = procDeleteDC.Call(hdc)
			}
		}
		if procGetDpiForMonitor.Find() == nil {
			var dpiX, dpiY uint32
			hr, _, _ := procGetDpiForMonitor.Call(hMonitor, mdtEffectiveDPI, uintptr(unsafe.Pointer(&dpiX)), uintptr(unsafe.Pointer(&dpiY)))
			if hresultOK(hr) && dpiX > 0 {
				scale = float64(dpiX) / 96.0
			}
		}
		if w > 0 && h > 0 {
			enumDisplaysList = append(enumDisplaysList, enumeratedDisplay{w: w, h: h, scale: scale})
		}
		return 1
	})
}

func queryPlatformDisplayPixelSize(displayIndex int) (int, int, float64, bool) {
	if procEnumDisplayMonitors.Find() == nil && procGetMonitorInfoW.Find() == nil {
		enumDisplaysCBOnce.Do(initEnumDisplaysCallback)
		enumDisplaysMu.Lock()
		enumDisplaysList = nil
		_, _, _ = procEnumDisplayMonitors.Call(0, 0, enumDisplaysCB, 0)
		items := make([]enumeratedDisplay, len(enumDisplaysList))
		copy(items, enumDisplaysList)
		enumDisplaysList = nil
		enumDisplaysMu.Unlock()

		if len(items) > 0 {
			idx := displayIndex
			if idx < 0 || idx >= len(items) {
				idx = 0
			}
			d := items[idx]
			return d.w, d.h, d.scale, true
		}
	}

	if err := procGetDC.Find(); err != nil {
		return 0, 0, 1.0, false
	}
	if err := procGetDeviceCaps.Find(); err != nil {
		return 0, 0, 1.0, false
	}
	hdc, _, _ := procGetDC.Call(0)
	if hdc == 0 {
		return 0, 0, 1.0, false
	}
	defer procReleaseDC.Call(0, hdc)
	const (
		desktopHorzRes = 118
		desktopVertRes = 117
		logPixelsX     = 88
	)
	w, _, _ := procGetDeviceCaps.Call(hdc, desktopHorzRes)
	h, _, _ := procGetDeviceCaps.Call(hdc, desktopVertRes)
	dpi, _, _ := procGetDeviceCaps.Call(hdc, logPixelsX)
	if w == 0 || h == 0 {
		return 0, 0, 1.0, false
	}
	scale := 1.0
	if dpi > 0 {
		scale = float64(dpi) / 96.0
	}
	return int(w), int(h), scale, true
}

func isPlatformScreenLocked() bool {
	return winlock.IsSessionLocked()
}
