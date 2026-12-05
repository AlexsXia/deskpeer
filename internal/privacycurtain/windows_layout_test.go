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
