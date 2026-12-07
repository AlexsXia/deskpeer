package main

import (
	"image/color"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/hostsession"
	"syngnat.top/deskpeer/internal/protocol"
)

func stubTestLocale(t *testing.T, loc string) {
	t.Helper()
	origLocale, origChosen, origSet := appLocale, appChosenLocale, appSetLocale
	t.Cleanup(func() {
		appLocale = origLocale
		appChosenLocale = origChosen
		appSetLocale = origSet
	})
	appLocale = func() string { return loc }
	appChosenLocale = func() string { return loc }
	appSetLocale = func(string) {}
}

func TestHostOverlayBoundsAndAnchorGeometry(t *testing.T) {
	workArea := mygo.Rectangle{X: 100, Y: 40, Width: 1920, Height: 1000}

	// Platform-aligned window corner radii prevent DWM corner-wedge mismatch on Windows 11.
	if got := hostOverlayWindowCornerRadiusForOS("windows"); got != 8 {
		t.Fatalf("windows corner radius = %d, want 8", got)
	}
	if got := hostOverlayWindowCornerRadiusForOS("darwin"); got != 14 {
		t.Fatalf("darwin corner radius = %d, want 14", got)
	}
	if got := hostOverlayWindowCornerRadiusForOS("linux"); got != 0 {
		t.Fatalf("linux corner radius = %d, want 0", got)
	}

	// Collapsed right dock at default anchor
	defAnchor := defaultHostOverlayAnchor()
	if !defAnchor.OnRight || math.Abs(defAnchor.YFraction-hostSessionDefaultYFraction) > 1e-9 {
		t.Fatalf("unexpected defaultHostOverlayAnchor: %+v", defAnchor)
	}
	dockR := hostOverlayBounds(workArea, defAnchor, false, false)
	if dockR.Width != hostSessionDockWidth || dockR.Height != hostSessionDockHeight {
		t.Fatalf("collapsed dock size = %dx%d, want %dx%d", dockR.Width, dockR.Height, hostSessionDockWidth, hostSessionDockHeight)
	}
	if dockR.X != workArea.X+workArea.Width-hostSessionDockWidth-hostSessionEdgeMargin {
		t.Fatalf("right dock X = %d, want %d", dockR.X, workArea.X+workArea.Width-hostSessionDockWidth-hostSessionEdgeMargin)
	}

	// Collapsed left dock at top/bottom extreme fractions stays inside workArea
	for _, yFrac := range []float64{-0.5, 0.0, 0.5, 1.0, 1.5} {
		leftDock := hostOverlayBounds(workArea, hostOverlayAnchor{OnRight: false, YFraction: yFrac}, false, false)
		if leftDock.X != workArea.X+hostSessionEdgeMargin {
			t.Fatalf("left dock X = %d, want %d", leftDock.X, workArea.X+hostSessionEdgeMargin)
		}
		if leftDock.Y < workArea.Y+hostSessionEdgeMargin || leftDock.Y+leftDock.Height > workArea.Y+workArea.Height-hostSessionEdgeMargin {
			t.Fatalf("left dock Y out of bounds for yFrac=%v: %+v", yFrac, leftDock)
		}

		// Expanded compact & shield panels on both edges never overflow workArea
		for _, shield := range []bool{false, true} {
			for _, onRight := range []bool{false, true} {
				panel := hostOverlayBounds(workArea, hostOverlayAnchor{OnRight: onRight, YFraction: yFrac}, true, shield)
				wantW, wantH := hostOverlaySize(true, shield)
				if panel.Width != wantW || panel.Height != wantH {
					t.Fatalf("panel size = %dx%d, want %dx%d", panel.Width, panel.Height, wantW, wantH)
				}
				if panel.X < workArea.X || panel.X+panel.Width > workArea.X+workArea.Width {
					t.Fatalf("panel horizontal overflow for onRight=%v yFrac=%v: %+v", onRight, yFrac, panel)
				}
				if panel.Y < workArea.Y || panel.Y+panel.Height > workArea.Y+workArea.Height {
					t.Fatalf("panel vertical overflow for onRight=%v yFrac=%v shield=%v: %+v", onRight, yFrac, shield, panel)
				}
			}
		}
	}

	// hostOverlayAnchorFromBounds detects left vs right half & clamps YFraction
	leftDerived := hostOverlayAnchorFromBounds(workArea, mygo.Rectangle{X: 120, Y: 0, Width: hostSessionDockWidth, Height: hostSessionDockHeight})
	if leftDerived.OnRight || leftDerived.YFraction != 0 {
		t.Fatalf("expected left edge with YFraction=0, got %+v", leftDerived)
	}
	rightDerived := hostOverlayAnchorFromBounds(workArea, mygo.Rectangle{X: 1950, Y: 1200, Width: hostSessionDockWidth, Height: hostSessionDockHeight})
	if !rightDerived.OnRight || rightDerived.YFraction != 1 {
		t.Fatalf("expected right edge with YFraction=1, got %+v", rightDerived)
	}
}

func TestHostOverlayDockLifecycleAndBlurGuards(t *testing.T) {
	stubTestLocale(t, "en")

	showCalls := 0
	destroyCalls := 0
	a := &app{
		showHostOverlayFn:    func() { showCalls++ },
		destroyHostOverlayFn: func() { destroyCalls++ },
	}

	// Connecting starts collapsed by default (never pops open wide banner)
	s1 := hostsession.State{
		SessionID:      "sess-1",
		ControllerName: "MacBook-Pro",
		StartedAt:      time.Now().Unix(),
		Permissions:    protocol.AllPermissions(),
	}
	a.hostOverlayExpanded = true
	a.hostShieldExpanded = true
	a.applyHostSessionState(s1, true)
	if !a.hostOverlayVisible {
		t.Fatal("expected side dock visible on active session")
	}
	if a.hostOverlayExpanded || a.hostShieldExpanded {
		t.Fatalf("expected new session to default to collapsed dock, got expanded=%v shield=%v", a.hostOverlayExpanded, a.hostShieldExpanded)
	}
	if showCalls != 1 {
		t.Fatalf("showHostOverlayFn calls = %d, want 1", showCalls)
	}

	// Expand & toggle shield
	a.expandHostSessionOverlay()
	if !a.hostOverlayExpanded {
		t.Fatal("expected expandHostSessionOverlay to expand panel")
	}
	a.toggleHostShieldExpanded()
	if !a.hostShieldExpanded {
		t.Fatal("expected toggleHostShieldExpanded to open shield section")
	}

	// Blur is ignored while resizing or file picker is open
	a.hostOverlayResizing = true
	a.handleHostOverlayBlur()
	if !a.hostOverlayExpanded {
		t.Fatal("expected handleHostOverlayBlur ignored while resizing")
	}
	a.hostOverlayResizing = false

	a.hostFilePickerOpen = true
	a.handleHostOverlayBlur()
	if !a.hostOverlayExpanded {
		t.Fatal("expected handleHostOverlayBlur ignored while file picker is open")
	}
	a.hostFilePickerOpen = false

	// Normal blur collapses expanded panel + shield back to side dock
	a.handleHostOverlayBlur()
	if a.hostOverlayExpanded || a.hostShieldExpanded {
		t.Fatalf("expected blur to collapse panel & shield, got expanded=%v shield=%v", a.hostOverlayExpanded, a.hostShieldExpanded)
	}

	// Hide completely & verify subsequent ticks stay hidden until restored
	a.expandHostSessionOverlay()
	a.hideCurrentHostSessionOverlay()
	if a.hostOverlayVisible || a.hostSessionOverlayHiddenID != "sess-1" || a.hostOverlayExpanded {
		t.Fatalf("unexpected hidden state: visible=%v hiddenID=%q expanded=%v", a.hostOverlayVisible, a.hostSessionOverlayHiddenID, a.hostOverlayExpanded)
	}
	a.applyHostSessionState(s1, true)
	if showCalls != 1 {
		t.Fatalf("expected hidden dock not to reopen on state tick, showCalls=%d", showCalls)
	}

	// Restoring clears hidden ID & expands panel for immediate control
	a.restoreHostSessionOverlay()
	if a.hostSessionOverlayHiddenID != "" || !a.hostOverlayVisible || !a.hostOverlayExpanded {
		t.Fatalf("unexpected restored state: hiddenID=%q visible=%v expanded=%v", a.hostSessionOverlayHiddenID, a.hostOverlayVisible, a.hostOverlayExpanded)
	}

	// New session ID resets back to collapsed dock
	s2 := s1
	s2.SessionID = "sess-2"
	a.applyHostSessionState(s2, true)
	if a.hostOverlayExpanded || a.hostShieldExpanded {
		t.Fatal("expected new session ID to reset to collapsed dock")
	}

	// Ending session destroys overlay cleanly
	a.applyHostSessionState(hostsession.State{}, false)
	if destroyCalls != 1 || a.hostOverlayVisible {
		t.Fatalf("expected destroy on session end, destroyCalls=%d visible=%v", destroyCalls, a.hostOverlayVisible)
	}
}

func TestHostOverlayDockViewsRenderAndEscapeCollapses(t *testing.T) {
	stubTestLocale(t, "zh")

	a := &app{
		hostSessionActive: true,
		hostSession: hostsession.State{
			SessionID:          "sess-ui",
			ControllerName:     "macmini.local (controller)",
			StartedAt:          time.Now().Add(-39 * time.Second).Unix(),
			RTTMs:              24,
			LocalInputPriority: true,
			Permissions:        protocol.AllPermissions(),
		},
		hostDockAnchor:    hostOverlayAnchor{OnRight: true, YFraction: 0.42},
		hostDockAnchorSet: true,
	}

	// 1. Collapsed right dock renders obsidian surface even in light mode, and clicking expands it.
	ttDockRight := ui.NewTester(a.hostSessionOverlayView, hostSessionDockWidth, hostSessionDockHeight)
	imgRight := ttDockRight.Image()
	if imgRight.Bounds().Dx() != hostSessionDockWidth || imgRight.Bounds().Dy() != hostSessionDockHeight {
		t.Fatalf("unexpected dock image bounds: %v", imgRight.Bounds())
	}
	corner := color.NRGBAModel.Convert(imgRight.At(0, 0)).(color.NRGBA)
	if corner.R > 60 || corner.G > 60 || corner.B > 60 {
		t.Fatalf("expected dark obsidian corner pixel to match window background %s, got %+v", hostOverlaySurfaceHex, corner)
	}

	// Paused & disconnecting status states also render cleanly.
	a.hostSession.Paused = true
	_ = ui.NewTester(a.hostSessionOverlayView, hostSessionDockWidth, hostSessionDockHeight).Image()
	a.hostSession.Paused = false
	a.hostSessionDisconnecting = true
	_ = ui.NewTester(a.hostSessionOverlayView, hostSessionDockWidth, hostSessionDockHeight).Image()
	a.hostSessionDisconnecting = false

	// Clicking the dock capsule expands the control panel.
	if err := ttDockRight.Click(tr("Open remote session controls")); err != nil {
		t.Fatalf("click dock button: %v", err)
	}
	if !a.hostOverlayExpanded {
		t.Fatal("expected clicking dock button to expand control panel")
	}

	// 2. Collapsed left dock
	a.hostOverlayExpanded = false
	a.hostDockAnchor.OnRight = false
	ttDockLeft := ui.NewTester(a.hostSessionOverlayView, hostSessionDockWidth, hostSessionDockHeight)
	if img := ttDockLeft.Image(); img.Bounds().Dx() != hostSessionDockWidth || img.Bounds().Dy() != hostSessionDockHeight {
		t.Fatalf("unexpected left dock image bounds: %v", img.Bounds())
	}

	// 3. Expanded compact panel
	a.hostOverlayExpanded = true
	ttExpanded := ui.NewTester(a.hostSessionOverlayView, hostSessionPanelWidth, hostSessionPanelCompactHeight)
	if img := ttExpanded.Image(); img.Bounds().Dx() != hostSessionPanelWidth || img.Bounds().Dy() != hostSessionPanelCompactHeight {
		t.Fatalf("unexpected expanded panel bounds: %v", img.Bounds())
	}

	// 4. Expanded shield panel + Escape collapses back to side dock
	a.hostShieldExpanded = true
	ttShield := ui.NewTester(a.hostSessionOverlayView, hostSessionPanelWidth, hostSessionPanelShieldHeight)
	if img := ttShield.Image(); img.Bounds().Dx() != hostSessionPanelWidth || img.Bounds().Dy() != hostSessionPanelShieldHeight {
		t.Fatalf("unexpected shield panel bounds: %v", img.Bounds())
	}
	ttShield.Key(0, ui.KeyEscape)
	if a.hostOverlayExpanded || a.hostShieldExpanded {
		t.Fatalf("expected Escape key to collapse expanded panel, got expanded=%v shield=%v", a.hostOverlayExpanded, a.hostShieldExpanded)
	}
}

func TestHostOverlayCollapsedDockHoverDoesNotRenderClippedTooltip(t *testing.T) {
	stubTestLocale(t, "zh")

	a := &app{
		hostSessionActive: true,
		hostSession: hostsession.State{
			SessionID:      "sess-hover",
			ControllerName: "controller",
			StartedAt:      time.Now().Unix(),
			Permissions:    protocol.AllPermissions(),
		},
		hostDockAnchor:    hostOverlayAnchor{OnRight: true, YFraction: 0.42},
		hostDockAnchorSet: true,
	}

	tt := ui.NewTester(a.hostSessionOverlayView, hostSessionDockWidth, hostSessionDockHeight)
	baseTexts := append([]string(nil), tt.Texts()...)
	brightPixelCount := func() int {
		img := tt.Image()
		b := img.Bounds()
		bright := 0
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				px := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
				if px.R > 210 && px.G > 210 && px.B > 210 {
					bright++
				}
			}
		}
		return bright
	}
	baseBright := brightPixelCount()

	// Hover the drag grip at top of the 32x72 pill and wait past MyGo tooltip delay.
	tt.Move(16, 10)
	tt.Advance(2 * time.Second)
	if got := tt.Texts(); len(got) != len(baseTexts) {
		t.Fatalf("collapsed dock drag grip rendered unexpected tooltip text: base=%v got=%v", baseTexts, got)
	}
	if after := brightPixelCount(); after > baseBright+40 {
		t.Fatalf("collapsed dock drag grip rendered bright tooltip overlay over obsidian pill: base=%d after=%d", baseBright, after)
	}

	// Hover the main dock button and wait past MyGo tooltip delay.
	tt.Move(16, 38)
	tt.Advance(2 * time.Second)
	if got := tt.Texts(); len(got) != len(baseTexts) {
		t.Fatalf("collapsed dock button rendered unexpected tooltip text: base=%v got=%v", baseTexts, got)
	}
	if after := brightPixelCount(); after > baseBright+40 {
		t.Fatalf("collapsed dock button rendered bright tooltip overlay over obsidian pill: base=%d after=%d", baseBright, after)
	}
}
