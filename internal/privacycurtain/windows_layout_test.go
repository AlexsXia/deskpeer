package privacycurtain

import "testing"

func TestSupportsExcludeFromCaptureRequiresWin10Build19041(t *testing.T) {
	if supportsExcludeFromCapture(10, 18363) {
		t.Fatal("Windows 10 1909 (18363) must not report WDA_EXCLUDEFROMCAPTURE support")
	}
	if supportsExcludeFromCapture(10, 17763) {
		t.Fatal("Windows 10 LTSC 2019 (17763) must not report WDA_EXCLUDEFROMCAPTURE support")
	}
	if !supportsExcludeFromCapture(10, 19041) {
		t.Fatal("Windows 10 2004 (19041) must support WDA_EXCLUDEFROMCAPTURE")
	}
	if !supportsExcludeFromCapture(10, 22631) {
		t.Fatal("Windows 11 23H2 (22631) must support WDA_EXCLUDEFROMCAPTURE")
	}
	if !supportsExcludeFromCapture(11, 0) {
		t.Fatal("future major version must support WDA_EXCLUDEFROMCAPTURE")
	}
}

func TestVerifyDisplayAffinityRejectsSilentDowngrade(t *testing.T) {
	const wdaExclude uint32 = 0x00000011
	const wdaMonitor uint32 = 0x00000001
	if !verifyDisplayAffinity(true, true, wdaExclude, wdaExclude) {
		t.Fatal("expected exact affinity match to pass")
	}
	if verifyDisplayAffinity(true, true, wdaMonitor, wdaExclude) {
		t.Fatal("silent downgrade to WDA_MONITOR must be rejected so remote capture never turns black")
	}
	if verifyDisplayAffinity(true, false, wdaExclude, wdaExclude) {
		t.Fatal("failed GetWindowDisplayAffinity verification must be rejected")
	}
	if verifyDisplayAffinity(false, true, wdaExclude, wdaExclude) {
		t.Fatal("failed SetWindowDisplayAffinity must be rejected")
	}
}

func TestNormalizeCurtainRectsSplitsMultiMonitorAndPutsPrimaryFirst(t *testing.T) {
	// Display 1 at negative X (left of primary), Display 2 primary at (0,0).
	rects := normalizeCurtainRects([]curtainRect{
		{Left: -1920, Top: 0, Right: 0, Bottom: 1080},
		{Left: 0, Top: 0, Right: 2560, Bottom: 1440},
		{Left: 0, Top: 0, Right: 2560, Bottom: 1440}, // duplicate
		{Left: 10, Top: 10, Right: 10, Bottom: 100},  // empty
	}, curtainRect{Left: -1920, Top: 0, Right: 2560, Bottom: 1440})

	if len(rects) != 2 {
		t.Fatalf("len(rects) = %d, want 2: %+v", len(rects), rects)
	}
	if rects[0] != (curtainRect{Left: 0, Top: 0, Right: 2560, Bottom: 1440}) {
		t.Fatalf("rects[0] = %+v, want primary display at (0,0)", rects[0])
	}
	if rects[1] != (curtainRect{Left: -1920, Top: 0, Right: 0, Bottom: 1080}) {
		t.Fatalf("rects[1] = %+v, want secondary display at (-1920,0)", rects[1])
	}

	fallback := normalizeCurtainRects(nil, curtainRect{Left: 0, Top: 0, Right: 1920, Bottom: 1080})
	if len(fallback) != 1 || fallback[0].Width() != 1920 || fallback[0].Height() != 1080 {
		t.Fatalf("fallback = %+v, want single 1920x1080 rect", fallback)
	}
}

func TestChooseWindowsCurtainModeCoversLTSC2019AndModernWindows(t *testing.T) {
	// Win10 1809 / Enterprise LTSC 2019 (Build 17763): unsupported without VDD,
	// seamlessly switches to VirtualDisplay once DeskPeerIddDriver is installed.
	if got := chooseWindowsCurtainMode(10, 17763, false, false); got != WindowsModeUnsupported {
		t.Fatalf("LTSC 2019 without VDD = %v, want WindowsModeUnsupported", got)
	}
	if !needsVirtualDisplayDriver(10, 17763, false) {
		t.Fatal("LTSC 2019 without VDD must report needsVirtualDisplayDriver=true")
	}
	if got := chooseWindowsCurtainMode(10, 17763, true, false); got != WindowsModeVirtualDisplay {
		t.Fatalf("LTSC 2019 with VDD = %v, want WindowsModeVirtualDisplay", got)
	}
	if needsVirtualDisplayDriver(10, 17763, true) {
		t.Fatal("LTSC 2019 with VDD installed must report needsVirtualDisplayDriver=false")
	}

	// Win10 2004+ / Win11: zero-driver WDA_EXCLUDEFROMCAPTURE by default,
	// optional VDD override when preferVDD && vddInstalled.
	if got := chooseWindowsCurtainMode(10, 19041, false, false); got != WindowsModeExcludeFromCapture {
		t.Fatalf("Win10 2004 default = %v, want WindowsModeExcludeFromCapture", got)
	}
	if got := chooseWindowsCurtainMode(10, 22631, true, false); got != WindowsModeExcludeFromCapture {
		t.Fatalf("Win11 with VDD default = %v, want WindowsModeExcludeFromCapture", got)
	}
	if got := chooseWindowsCurtainMode(10, 22631, true, true); got != WindowsModeVirtualDisplay {
		t.Fatalf("Win11 with preferVDD = %v, want WindowsModeVirtualDisplay", got)
	}
	if needsVirtualDisplayDriver(10, 19041, false) {
		t.Fatal("Win10 2004+ must not require VDD driver")
	}
	if got := chooseWindowsCurtainMode(10, 15063, true, false); got != WindowsModeUnsupported {
		t.Fatalf("Win10 1703 (< IddCx 1.2) = %v, want WindowsModeUnsupported", got)
	}
}

func TestCurtainWindowStylesForceDisabledAndClickThrough(t *testing.T) {
	style := curtainWindowStyle()
	if style&winStylePopup == 0 || style&winStyleDisabled == 0 {
		t.Fatalf("curtainWindowStyle() = 0x%x, want WS_POPUP|WS_DISABLED", style)
	}
	exStyle := curtainWindowExStyle()
	wantEx := winExStyleTopMost | winExStyleToolWindow | winExStyleNoActivate | winExStyleLayered | winExStyleTransparent
	if exStyle&wantEx != wantEx {
		t.Fatalf("curtainWindowExStyle() = 0x%x, missing bits from 0x%x", exStyle, wantEx)
	}
	if next, changed := ensureClickThroughExStyle(exStyle); changed || next != exStyle {
		t.Fatalf("ensureClickThroughExStyle(already set) = (0x%x, %v), want unchanged", next, changed)
	}
	stripped := exStyle &^ winExStyleTransparent
	next, changed := ensureClickThroughExStyle(stripped)
	if !changed || next&winExStyleTransparent == 0 {
		t.Fatalf("ensureClickThroughExStyle(stripped transparent) = (0x%x, %v), want restored", next, changed)
	}
	const wdaExclude uint32 = 0x00000011
	if shouldReapplyDisplayAffinity(true, wdaExclude, wdaExclude) {
		t.Fatal("must not spam SetWindowDisplayAffinity when DWM already holds WDA_EXCLUDEFROMCAPTURE")
	}
	if !shouldReapplyDisplayAffinity(true, 0, wdaExclude) || !shouldReapplyDisplayAffinity(false, wdaExclude, wdaExclude) {
		t.Fatal("must reapply SetWindowDisplayAffinity when DWM affinity is missing or unreadable")
	}
}
