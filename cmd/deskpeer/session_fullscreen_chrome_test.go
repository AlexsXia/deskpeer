package main

import (
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/protocol"
)

func newFullscreenChromeTestApp(t *testing.T, preset string, fullscreen *bool) (*app, *controllerSession) {
	t.Helper()
	setupSettingsTestLocale(t, "en")
	isolateThemeHooksForTest(t)

	a := newSettingsTestApp(appearanceDark)
	a.user.ID = ""
	a.accountPrefs.ThemePreset = preset

	cs := &controllerSession{
		id:                     "tab-fs",
		app:                    a,
		targetName:             "DESKTOP-HME4T6D",
		status:                 "Connected",
		bitmap:                 ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 1280, 720))),
		monitors:               []protocol.MonitorInfo{{ID: 0, Width: 1920, Height: 1080, RefreshRate: 60, Primary: true}},
		selectedMonitor:        0,
		resolutionPresets:      []protocol.ResolutionPreset{{Name: "Native", Width: 1920, Height: 1080}},
		videoFPSIndex:          1,
		videoResolutionIndex:   0,
		videoCodecChoices:      []protocol.VideoCodec{protocol.VideoCodecAuto, protocol.VideoCodecVP9},
		videoFree:              make(chan []byte, 4),
		permissions:            protocol.AllPermissions(),
		heldKeys:               make(map[heldKey]bool),
		suppressedShortcutKeys: make(map[uint32]bool),
		startedAt:              time.Now(),
	}
	cs.mediaConnected.Store(true)
	cs.firstFrameReady.Store(true)
	cs.n4Cache.fullscreenFn = func() bool { return *fullscreen }
	a.session = cs
	a.sessions = []*controllerSession{cs}
	a.activeSessionID = cs.id
	return a, cs
}

func TestFullscreenChromeHideAndRevealIn12TAndN4(t *testing.T) {
	for _, preset := range []string{PresetID12T, PresetIDN4} {
		t.Run(preset, func(t *testing.T) {
			fs := true
			a, cs := newFullscreenChromeTestApp(t, preset, &fs)

			tester := ui.NewTester(a.sessionView, 1280, 800)

			// 1. In fullscreen initially, docked toolbar shows "Hide top bar" and "Disconnect".
			if !tester.HasText("Hide top bar") {
				t.Fatalf("%s: expected Hide top bar button in fullscreen", preset)
			}
			if !tester.HasText("Disconnect") {
				t.Fatalf("%s: expected Disconnect button in fullscreen", preset)
			}

			// 2. Click "Hide top bar" -> tab bar & toolbar collapse, top-center "Show top bar" handle appears.
			if err := tester.Click("Hide top bar"); err != nil {
				t.Fatalf("%s: failed clicking Hide top bar: %v", preset, err)
			}
			if !a.fullscreenChromeHidden || a.fullscreenChromePeek {
				t.Fatalf("%s: expected hidden=true peek=false, got hidden=%v peek=%v", preset, a.fullscreenChromeHidden, a.fullscreenChromePeek)
			}
			if tester.HasText("Disconnect") {
				t.Fatalf("%s: Disconnect toolbar button should be hidden while collapsed", preset)
			}
			if !tester.HasText("Show top bar") {
				t.Fatalf("%s: always-visible Show top bar grab handle must be present when hidden", preset)
			}
			if handle, ok := tester.Find("Show top bar"); !ok || handle.Y > 4 {
				t.Fatalf("%s: grab handle should be anchored at top edge, got ok=%v rect=%+v", preset, ok, handle)
			}

			// 3. Click "Show top bar" handle -> floating chrome peeks with "Pin top bar", "Exit fullscreen", "Disconnect".
			if err := tester.Click("Show top bar"); err != nil {
				t.Fatalf("%s: failed clicking Show top bar handle: %v", preset, err)
			}
			if !a.fullscreenChromePeek {
				t.Fatalf("%s: expected fullscreenChromePeek=true after clicking handle", preset)
			}
			if !tester.HasText("Pin top bar") {
				t.Fatalf("%s: expected Pin top bar button while peeking", preset)
			}
			if !tester.HasText("Disconnect") {
				t.Fatalf("%s: expected Disconnect button reachable while peeking", preset)
			}
			if _, ok := tester.Find("Exit fullscreen"); !ok {
				t.Fatalf("%s: expected Exit fullscreen button reachable while peeking", preset)
			}

			// 4. Moving pointer below threshold hides peek back to grab handle.
			tester.Move(640, 240)
			a.handleFullscreenChromePointerMove(cs, 240, false)
			tester.Frame()
			if a.fullscreenChromePeek {
				t.Fatalf("%s: expected peek to auto-hide when pointer moves away", preset)
			}
			if !tester.HasText("Show top bar") {
				t.Fatalf("%s: expected grab handle after peek auto-hides", preset)
			}

			// 5. Dragging to top edge (heldButton=true) must NOT accidentally reveal bar;
			// hovering top edge (heldButton=false) MUST reveal it.
			a.handleFullscreenChromePointerMove(cs, 2, true)
			if a.fullscreenChromePeek {
				t.Fatalf("%s: dragging to top edge must not accidentally pop floating top bar", preset)
			}
			a.handleFullscreenChromePointerMove(cs, 4, false)
			tester.Frame()
			if !a.fullscreenChromePeek {
				t.Fatalf("%s: hovering top edge (y<=8) must reveal floating top bar", preset)
			}

			// 6. Open popover keeps floating top bar open even when pointer moves down.
			cs.displayPopoverOpen = true
			a.handleFullscreenChromePointerMove(cs, 300, false)
			if !a.fullscreenChromePeek {
				t.Fatalf("%s: floating top bar must stay open while a popover is open", preset)
			}
			cs.displayPopoverOpen = false

			// 7. Clicking "Pin top bar" restores permanent docked chrome.
			if err := tester.Click("Pin top bar"); err != nil {
				t.Fatalf("%s: failed clicking Pin top bar: %v", preset, err)
			}
			if a.fullscreenChromeHidden || a.fullscreenChromePeek {
				t.Fatalf("%s: Pin top bar should restore docked chrome, got hidden=%v peek=%v", preset, a.fullscreenChromeHidden, a.fullscreenChromePeek)
			}
			if !tester.HasText("Hide top bar") {
				t.Fatalf("%s: expected Hide top bar button again after pinning", preset)
			}

			// 8. Hiding again then exiting fullscreen MUST automatically restore top bar (never trapped).
			a.setFullscreenChromeHidden(cs, true)
			fs = false
			tester.Frame()
			if a.fullscreenChromeHidden || a.fullscreenChromePeek {
				t.Fatalf("%s: exiting fullscreen must clear hidden/peek state", preset)
			}
			if !tester.HasText("Disconnect") {
				t.Fatalf("%s: Disconnect button must be visible after exiting fullscreen", preset)
			}
		})
	}
}
