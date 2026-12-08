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
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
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

	// Collapsed dock must remain clearly legible and easy to click on modern high-DPI displays.
	if hostSessionDockWidth < 48 || hostSessionDockHeight < 96 {
		t.Fatalf("collapsed dock too small (%dx%d); want at least 48x96", hostSessionDockWidth, hostSessionDockHeight)
	}
	if hostSessionPanelWidth < 360 || hostSessionPanelCompactHeight < 168 {
		t.Fatalf("expanded panel too cramped (%dx%d); want at least 360x168", hostSessionPanelWidth, hostSessionPanelCompactHeight)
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

	// 1. Collapsed right dock follows the current light theme by default, and clicking expands it.
	a.appearance = appearanceLight
	a.accountPrefs.ThemePreset = PresetID12T
	ttDockRight := ui.NewTester(a.hostSessionOverlayView, hostSessionDockWidth, hostSessionDockHeight)
	imgRight := ttDockRight.Image()
	if imgRight.Bounds().Dx() != hostSessionDockWidth || imgRight.Bounds().Dy() != hostSessionDockHeight {
		t.Fatalf("unexpected dock image bounds: %v", imgRight.Bounds())
	}
	corner := color.NRGBAModel.Convert(imgRight.At(0, 0)).(color.NRGBA)
	if corner.R < 230 || corner.G < 230 || corner.B < 230 {
		t.Fatalf("expected light dock corner pixel to follow light theme surface, got %+v", corner)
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

func TestHostOverlayFollowsCurrentThemeAndPreset(t *testing.T) {
	stubTestLocale(t, "zh")

	t.Run("native window background follows appearance and preset", func(t *testing.T) {
		a := &app{}
		cases := []struct {
			preset     string
			appearance int
			want       string
		}{
			{PresetID12T, appearanceLight, "#FFFFFF"},
			{PresetID12T, appearanceDark, "#1D1821"},
			{PresetID12T, appearanceSystem, "light-dark(#FFFFFF, #1D1821)"},
			{PresetIDN4, appearanceLight, "#FFFFFF"},
			{PresetIDN4, appearanceDark, "#21252E"},
			{PresetIDN4, appearanceSystem, "light-dark(#FFFFFF, #21252E)"},
		}
		for _, tc := range cases {
			a.accountPrefs.ThemePreset = tc.preset
			a.appearance = tc.appearance
			if got := a.hostOverlayWindowBackgroundColor(); got != tc.want {
				t.Fatalf("preset=%q appearance=%d bg=%q, want %q", tc.preset, tc.appearance, got, tc.want)
			}
		}
	})

	t.Run("rendered dock and expanded panel follow 12T and N4 light/dark themes", func(t *testing.T) {
		baseSession := hostsession.State{
			SessionID:          "sess-theme",
			ControllerName:     "OPPO PME110 (controller)",
			StartedAt:          time.Now().Add(-59 * time.Second).Unix(),
			RTTMs:              28,
			LocalInputPriority: true,
			Permissions:        protocol.AllPermissions(),
		}
		cases := []struct {
			name       string
			preset     string
			appearance int
			wantDark   bool
			wantCool   bool
		}{
			{"12t-light", PresetID12T, appearanceLight, false, false},
			{"12t-dark", PresetID12T, appearanceDark, true, false},
			{"n4-light", PresetIDN4, appearanceLight, false, false},
			{"n4-dark", PresetIDN4, appearanceDark, true, true},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				a := &app{
					appearance:        tc.appearance,
					hostSessionActive: true,
					hostSession:       baseSession,
					hostDockAnchor:    defaultHostOverlayAnchor(),
					hostDockAnchorSet: true,
				}
				a.accountPrefs.ThemePreset = tc.preset

				// Verify both collapsed dock and expanded panel match the active theme surface.
				for _, expanded := range []bool{false, true} {
					a.hostOverlayExpanded = expanded
					w, h := hostOverlaySize(expanded, false)
					tt := ui.NewTester(a.hostSessionOverlayView, w, h)
					img := tt.Image()
					sample := color.NRGBAModel.Convert(img.At(w-2, 2)).(color.NRGBA)
					if tc.wantDark {
						if sample.R > 60 || sample.G > 60 || sample.B > 70 {
							t.Fatalf("expanded=%v expected dark surface pixel, got %+v", expanded, sample)
						}
						if tc.wantCool && sample.B <= sample.R {
							t.Fatalf("expanded=%v expected N4 dark cool slate (B > R), got %+v", expanded, sample)
						}
					} else {
						if sample.R < 225 || sample.G < 225 || sample.B < 225 {
							t.Fatalf("expanded=%v expected light surface pixel, got %+v", expanded, sample)
						}
					}
				}
			})
		}
	})

	t.Run("system appearance follows OS light/dark theme", func(t *testing.T) {
		a := &app{
			appearance:          appearanceSystem,
			hostSessionActive:   true,
			hostOverlayExpanded: true,
			hostSession: hostsession.State{
				SessionID:      "sess-sys",
				ControllerName: "OPPO PME110 (controller)",
				StartedAt:      time.Now().Add(-20 * time.Second).Unix(),
				Permissions:    protocol.AllPermissions(),
			},
			hostDockAnchor:    defaultHostOverlayAnchor(),
			hostDockAnchorSet: true,
		}
		a.accountPrefs.ThemePreset = PresetID12T
		w, h := hostOverlaySize(true, false)

		ttLight := ui.NewTester(func(c *ui.Context) {
			ui.Themed(c, ui.LightTheme()).Fill().Children(func() {
				a.hostSessionOverlayView(c)
			})
		}, w, h)
		pxLight := color.NRGBAModel.Convert(ttLight.Image().At(w-2, 2)).(color.NRGBA)
		if pxLight.R < 225 || pxLight.G < 225 || pxLight.B < 225 {
			t.Fatalf("system light theme expected light panel pixel, got %+v", pxLight)
		}

		ttDark := ui.NewTester(func(c *ui.Context) {
			ui.Themed(c, ui.DarkTheme()).Fill().Children(func() {
				a.hostSessionOverlayView(c)
			})
		}, w, h)
		pxDark := color.NRGBAModel.Convert(ttDark.Image().At(w-2, 2)).(color.NRGBA)
		if pxDark.R > 60 || pxDark.G > 60 || pxDark.B > 70 {
			t.Fatalf("system dark theme expected dark panel pixel, got %+v", pxDark)
		}
	})

	t.Run("expanded and shield controls fit without clipping in zh and en", func(t *testing.T) {
		for _, loc := range []string{"zh", "en"} {
			t.Run(loc, func(t *testing.T) {
				stubTestLocale(t, loc)
				a := &app{
					appearance:          appearanceLight,
					hostSessionActive:   true,
					hostOverlayExpanded: true,
					hostShieldExpanded:  true,
					hostSession: hostsession.State{
						SessionID:          "sess-fit",
						ControllerName:     "OPPO PME110 (controller)",
						StartedAt:          time.Now().Add(-59 * time.Second).Unix(),
						RTTMs:              24,
						LocalInputPriority: true,
						Permissions:        protocol.AllPermissions(),
					},
					hostDockAnchor:    defaultHostOverlayAnchor(),
					hostDockAnchorSet: true,
				}
				a.accountPrefs.ThemePreset = PresetIDN4
				w, h := hostOverlaySize(true, true)
				tt := ui.NewTester(a.hostSessionOverlayView, w, h)
				mustFit := []string{
					tr("Pause Remote Input"),
					tr("Send file…"),
					tr("Collapse Shield"),
					tr("Kill Switch"),
					tr("Local Input Priority"),
					tr("Mouse control"),
					tr("Keyboard input"),
					tr("Clipboard"),
					tr("File transfer"),
					tr("System audio"),
					tr("Session monitored · E2EE active"),
				}
				for _, label := range mustFit {
					rect, ok := tt.Find(label)
					if !ok {
						t.Fatalf("missing %q in %s shield panel; texts=%v", label, loc, tt.Texts())
					}
					if rect.W <= 0 || rect.H <= 0 {
						t.Fatalf("%q has empty bounds %+v", label, rect)
					}
					if rect.X < 0 || rect.X+rect.W > float32(w) {
						t.Fatalf("%q overflows panel width %d: %+v", label, w, rect)
					}
					if rect.Y < 0 || rect.Y+rect.H > float32(h) {
						t.Fatalf("%q overflows panel height %d: %+v", label, h, rect)
					}
				}
			})
		}
	})

	t.Run("N4 overlay palette maintains WCAG contrast across light/dark/high-contrast", func(t *testing.T) {
		for _, dark := range []bool{false, true} {
			for _, hc := range []bool{false, true} {
				p := n4HostOverlayPalette(styles.Resolve(dark, hc))
				checks := []struct {
					label string
					fg    ui.Color
					bg    ui.Color
					min   float64
				}{
					{"text on card", p.Text, p.CardBG, 4.5},
					{"text on flat button", p.Text, p.FlatButtonBG, 4.5},
					{"muted on card", p.TextMuted, p.CardBG, 4.5},
					{"accent text on accent", p.AccentText, p.Accent, 4.5},
					{"success on successSoft", p.Success, p.SuccessSoft, 4.5},
					{"warning on warningSoft", p.Warning, p.WarningSoft, 4.5},
					{"danger on dangerSoft", p.Danger, p.DangerSoft, 4.5},
					{"control border on card", p.ControlBorder, p.CardBG, 3.0},
				}
				for _, chk := range checks {
					if ratio := contrastRatio(chk.fg, chk.bg); ratio < chk.min {
						t.Errorf("dark=%v hc=%v %s: contrast %.2f < %.1f", dark, hc, chk.label, ratio, chk.min)
					}
				}
			}
		}
	})
}

func TestHostOverlayCollapsedDockHoverDoesNotRenderClippedTooltip(t *testing.T) {
	stubTestLocale(t, "zh")

	a := &app{
		appearance:        appearanceDark,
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

	centerX := float32(hostSessionDockWidth) / 2
	// Hover the drag grip at top of the collapsed pill and wait past MyGo tooltip delay.
	tt.Move(centerX, 14)
	tt.Advance(2 * time.Second)
	if got := tt.Texts(); len(got) != len(baseTexts) {
		t.Fatalf("collapsed dock drag grip rendered unexpected tooltip text: base=%v got=%v", baseTexts, got)
	}
	if after := brightPixelCount(); after > baseBright+40 {
		t.Fatalf("collapsed dock drag grip rendered bright tooltip overlay over dark pill: base=%d after=%d", baseBright, after)
	}

	// Hover the main dock button and wait past MyGo tooltip delay.
	tt.Move(centerX, float32(hostSessionDockHeight)/2)
	tt.Advance(2 * time.Second)
	if got := tt.Texts(); len(got) != len(baseTexts) {
		t.Fatalf("collapsed dock button rendered unexpected tooltip text: base=%v got=%v", baseTexts, got)
	}
	if after := brightPixelCount(); after > baseBright+40 {
		t.Fatalf("collapsed dock button rendered bright tooltip overlay over dark pill: base=%d after=%d", baseBright, after)
	}
}
