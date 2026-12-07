package privacycurtain

import (
	"sort"

	"syngnat.top/deskpeer/internal/vdd"
)

// minWindowsBuildForExcludeFromCapture is Windows 10 version 2004 (Build 19041),
// the first Windows build that truly omits WDA_EXCLUDEFROMCAPTURE windows from
// DWM/DXGI/GDI screen captures instead of rendering them as solid black rectangles.
const minWindowsBuildForExcludeFromCapture uint32 = 19041

// WindowsCurtainMode describes which mechanism Windows uses for local privacy blackout.
type WindowsCurtainMode int

const (
	WindowsModeUnsupported WindowsCurtainMode = iota
	WindowsModeExcludeFromCapture
	WindowsModeVirtualDisplay
)

// chooseWindowsCurtainMode selects the Windows privacy blackout strategy:
//   - Windows 10 2004+ (Build 19041+) uses zero-driver WDA_EXCLUDEFROMCAPTURE by
//     default, unless preferVDD is set and DeskPeerIddDriver is installed.
//   - Windows 10 1803–1909 (including Enterprise LTSC 2019 Build 17763) uses
//     DeskPeerIddDriver virtual-display switching once installed.
func chooseWindowsCurtainMode(major, build uint32, vddInstalled, preferVDD bool) WindowsCurtainMode {
	if preferVDD && vddInstalled && vdd.SupportsOS(major, build) {
		return WindowsModeVirtualDisplay
	}
	if supportsExcludeFromCapture(major, build) {
		return WindowsModeExcludeFromCapture
	}
	if vddInstalled && vdd.SupportsOS(major, build) {
		return WindowsModeVirtualDisplay
	}
	return WindowsModeUnsupported
}

func needsVirtualDisplayDriver(major, build uint32, vddInstalled bool) bool {
	return !supportsExcludeFromCapture(major, build) && vdd.SupportsOS(major, build) && !vddInstalled
}

type curtainRect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

func (r curtainRect) Width() int32 {
	return r.Right - r.Left
}

func (r curtainRect) Height() int32 {
	return r.Bottom - r.Top
}

func (r curtainRect) Empty() bool {
	return r.Width() <= 0 || r.Height() <= 0
}

func supportsExcludeFromCapture(major, build uint32) bool {
	if major > 10 {
		return true
	}
	return major == 10 && build >= minWindowsBuildForExcludeFromCapture
}

const (
	winStylePopup    uint32 = 0x80000000
	winStyleDisabled uint32 = 0x08000000

	winExStyleTopMost     uint32 = 0x00000008
	winExStyleTransparent uint32 = 0x00000020
	winExStyleToolWindow  uint32 = 0x00000080
	winExStyleLayered     uint32 = 0x00080000
	winExStyleNoActivate  uint32 = 0x08000000
)

// curtainWindowStyle returns the Win32 window style for the blackout overlay.
// Including WS_DISABLED guarantees Win32k/DWM never routes mouse or keyboard
// input to or activates the curtain window, even across desktop transitions.
func curtainWindowStyle() uint32 {
	return winStylePopup | winStyleDisabled
}

// curtainWindowExStyle returns the required extended Win32 styles for a
// topmost, non-activating, click-through layered blackout overlay.
func curtainWindowExStyle() uint32 {
	return winExStyleTopMost | winExStyleToolWindow | winExStyleNoActivate | winExStyleLayered | winExStyleTransparent
}

// ensureClickThroughExStyle adds any missing click-through / non-activating
// extended style bits without clearing unrelated DWM bits.
func ensureClickThroughExStyle(current uint32) (next uint32, changed bool) {
	required := curtainWindowExStyle()
	next = current | required
	return next, next != current
}

// shouldReapplyDisplayAffinity reports whether SetWindowDisplayAffinity must
// be called again instead of leaving the already-verified DWM affinity alone.
func shouldReapplyDisplayAffinity(getOK bool, actualAffinity, wantAffinity uint32) bool {
	return !getOK || actualAffinity != wantAffinity
}

func verifyDisplayAffinity(setOK, getOK bool, actualAffinity, wantAffinity uint32) bool {
	return setOK && getOK && actualAffinity == wantAffinity
}

// normalizeCurtainRects validates, deduplicates, and deterministically orders
// per-monitor blackout rectangles so each physical display gets its own
// top-level HWND instead of one giant virtual-screen layered window spanning
// negative coordinates, mixed DPI, or multiple GPUs.
func normalizeCurtainRects(monitors []curtainRect, fallback curtainRect) []curtainRect {
	seen := make(map[curtainRect]struct{}, len(monitors))
	out := make([]curtainRect, 0, len(monitors))
	for _, r := range monitors {
		if r.Empty() {
			continue
		}
		if _, dup := seen[r]; dup {
			continue
		}
		seen[r] = struct{}{}
		out = append(out, r)
	}
	if len(out) == 0 {
		if fallback.Empty() {
			fallback = curtainRect{Left: 0, Top: 0, Right: 1920, Bottom: 1080}
		}
		return []curtainRect{fallback}
	}
	sort.Slice(out, func(i, j int) bool {
		// Keep the primary display (origin 0,0) in slot 0 when present so the
		// primary window stays stable across display topology updates.
		iPrimary := out[i].Left == 0 && out[i].Top == 0
		jPrimary := out[j].Left == 0 && out[j].Top == 0
		if iPrimary != jPrimary {
			return iPrimary
		}
		if out[i].Left != out[j].Left {
			return out[i].Left < out[j].Left
		}
		if out[i].Top != out[j].Top {
			return out[i].Top < out[j].Top
		}
		if out[i].Right != out[j].Right {
			return out[i].Right < out[j].Right
		}
		return out[i].Bottom < out[j].Bottom
	})
	return out
}
