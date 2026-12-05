package privacycurtain

import "sort"

// minWindowsBuildForExcludeFromCapture is Windows 10 version 2004 (Build 19041),
// the first Windows build that truly omits WDA_EXCLUDEFROMCAPTURE windows from
// DWM/DXGI/GDI screen captures instead of rendering them as solid black rectangles.
const minWindowsBuildForExcludeFromCapture uint32 = 19041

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
