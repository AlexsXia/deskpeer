package main

import (
	"encoding/json"
	"image"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/pion/webrtc/v4"

	"syngnat.top/deskpeer/cmd/deskpeer/ui_n4/session"
	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/input"
	"syngnat.top/deskpeer/internal/protocol"
	psession "syngnat.top/deskpeer/internal/session"
)

func TestAndroidDeviceHostModeBadgesAndSessionModeGatingN4And12T(t *testing.T) {
	setupSettingsTestLocale(t, "en")
	isolateThemeHooksForTest(t)

	privAndroid := client.Device{
		ID:           "android-priv",
		Name:         "Pixel 9 Pro",
		Platform:     "android",
		Role:         "target",
		HostMode:     protocol.HostModePrivileged,
		Capabilities: []string{protocol.CapabilityMobileNav, protocol.CapabilityShell, protocol.CapabilityScreenOff},
		Online:       true,
	}
	rootlessAndroid := client.Device{
		ID:           "android-rootless",
		Name:         "Galaxy S25",
		Platform:     "android",
		Role:         "target",
		HostMode:     protocol.HostModeRootless,
		Capabilities: []string{protocol.CapabilityMobileNav},
		Online:       true,
	}
	desktopWin := client.Device{
		ID:       "win-desk",
		Name:     "Studio-PC",
		Platform: "windows",
		Role:     "target",
		Online:   true,
	}

	if got := normalizeSessionKindForDevice(privAndroid, protocol.SessionKindAgent); got != protocol.SessionKindDesktop {
		t.Fatalf("normalizeSessionKindForDevice(privAndroid, agent) = %q, want desktop", got)
	}
	if got := normalizeSessionKindForDevice(privAndroid, protocol.SessionKindShell); got != protocol.SessionKindShell {
		t.Fatalf("normalizeSessionKindForDevice(privAndroid, shell) = %q, want shell", got)
	}
	if got := normalizeSessionKindForDevice(rootlessAndroid, protocol.SessionKindShell); got != protocol.SessionKindDesktop {
		t.Fatalf("normalizeSessionKindForDevice(rootlessAndroid, shell) = %q, want desktop", got)
	}
	if got := normalizeSessionKindForDevice(desktopWin, protocol.SessionKindAgent); got != protocol.SessionKindAgent {
		t.Fatalf("normalizeSessionKindForDevice(desktopWin, agent) = %q, want agent", got)
	}

	// 1. N4 Carousel + List Inspector: Privileged Android target
	a := newSettingsTestApp(appearanceLight)
	a.activeNav = navFleet
	a.user = client.User{ID: "u1", Email: "tester@example.com"}
	a.accountPrefs.ThemePreset = PresetIDN4
	a.devices = []client.Device{privAndroid, rootlessAndroid}
	a.selected = privAndroid.ID
	a.connectSessionKind = 1 // Agent CLI previously chosen; must normalize away on Android

	ttN4 := ui.NewTester(a.view, 1280, 800)
	if !ttN4.HasText("Privileged") {
		t.Fatalf("N4 privileged Android card missing Privileged badge; texts=%v", ttN4.Texts())
	}
	if ttN4.HasText("Agent CLI") {
		t.Fatalf("N4 Android card must hide Agent CLI; texts=%v", ttN4.Texts())
	}
	for _, want := range []string{"Remote Control", "Remote Shell", "File Transfer"} {
		if !ttN4.HasText(want) {
			t.Fatalf("N4 privileged Android card missing %q; texts=%v", want, ttN4.Texts())
		}
	}

	// Switch to Rootless Android in N4 List view: shows Rootless badge, hides Agent CLI and Remote Shell
	a.fleetListView = true
	a.selected = rootlessAndroid.ID
	ttN4.Frame()
	if !ttN4.HasText("Rootless") {
		t.Fatalf("N4 rootless Android inspector missing Rootless badge; texts=%v", ttN4.Texts())
	}
	if ttN4.HasText("Agent CLI") || ttN4.HasText("Remote Shell") {
		t.Fatalf("N4 rootless Android inspector must hide Agent CLI and Remote Shell; texts=%v", ttN4.Texts())
	}
	if !ttN4.HasText("Remote Control") || !ttN4.HasText("File Transfer") {
		t.Fatalf("N4 rootless Android inspector missing Remote Control / File Transfer; texts=%v", ttN4.Texts())
	}

	// 2. Classic 12T Fleet view: Privileged + Rootless badges and mode gating
	a.accountPrefs.ThemePreset = PresetID12T
	a.activeNav = navFleet
	a.selected = privAndroid.ID
	tt12T := ui.NewTester(a.view, 1280, 800)
	if !tt12T.HasText("Privileged") || !tt12T.HasText("Rootless") {
		t.Fatalf("12T Fleet view missing Privileged/Rootless badges; texts=%v", tt12T.Texts())
	}
	if tt12T.HasText("Agent CLI") {
		t.Fatalf("12T Android inspector must hide Agent CLI; texts=%v", tt12T.Texts())
	}
	if !tt12T.HasText("Remote Control") || !tt12T.HasText("Remote Shell") || !tt12T.HasText("File Transfer") {
		t.Fatalf("12T privileged Android inspector missing expected modes; texts=%v", tt12T.Texts())
	}

	a.selected = rootlessAndroid.ID
	tt12T.Frame()
	if tt12T.HasText("Remote Shell") || tt12T.HasText("Agent CLI") {
		t.Fatalf("12T rootless Android inspector must hide Remote Shell and Agent CLI; texts=%v", tt12T.Texts())
	}
}

func TestAndroidControlScreenOffStateAndErrorHandling(t *testing.T) {
	setupSettingsTestLocale(t, "en")

	var mu sync.Mutex
	var sent []protocol.ControlMessage
	cs := &controllerSession{
		targetPlatform: "android",
		permissions:    protocol.AllPermissions(),
		controlSendFn: func(msg protocol.ControlMessage) error {
			mu.Lock()
			sent = append(sent, msg)
			mu.Unlock()
			return nil
		},
	}
	cs.initAndroidSessionDefaults()

	// Blocked before ScreenOffSupported is advertised.
	if cs.toggleAndroidScreenOff(true) {
		t.Fatal("toggleAndroidScreenOff(true) succeeded before screen_off_supported=true")
	}

	// Receive ControlPermissions enabling ScreenOffSupported and privileged actions.
	rawPerms, err := json.Marshal(protocol.ControlMessage{
		Type:               protocol.ControlPermissions,
		Permissions:        &protocol.Permissions{Screen: true, Mouse: true, Keyboard: true, Clipboard: true, Files: true},
		SystemActions:      protocol.SupportedMobileSystemActions(true),
		ScreenOffSupported: true,
		ScreenOffActive:    false,
	})
	if err != nil {
		t.Fatal(err)
	}
	cs.handleControl(rawPerms)

	snap := cs.androidSessionSnapshot()
	if !snap.Active || !snap.ScreenOffSupported || snap.ScreenOffActive || !snap.RotateAvail || !snap.PowerToggleAvail {
		t.Fatalf("unexpected androidSessionSnapshot after ControlPermissions: %+v", snap)
	}

	if !cs.toggleAndroidScreenOff(true) {
		t.Fatal("toggleAndroidScreenOff(true) returned false")
	}
	if !cs.androidControl.screenOffActive.Load() {
		t.Fatal("expected screenOffActive=true after toggle")
	}
	mu.Lock()
	if len(sent) != 1 || sent[0].Type != protocol.ControlScreenOff || sent[0].Enabled == nil || !*sent[0].Enabled {
		mu.Unlock()
		t.Fatalf("sent control messages = %+v, want ControlScreenOff{Enabled:true}", sent)
	}
	mu.Unlock()

	// Non-fatal ControlError(screen_off_unsupported) resets screenOffActive to false.
	rawErr, err := json.Marshal(protocol.ControlMessage{
		Type:    protocol.ControlError,
		Code:    protocol.ErrorCodeScreenOffUnsupported,
		Message: "Device refused display power off",
	})
	if err != nil {
		t.Fatal(err)
	}
	cs.handleControl(rawErr)
	if cs.androidControl.screenOffActive.Load() {
		t.Fatal("expected screenOffActive=false after ErrorCodeScreenOffUnsupported")
	}

	// Host-pushed ControlScreenOff syncs ScreenOffSupported / ScreenOffActive and bumps UI state version.
	verBefore := cs.uiStateVersion.Load()
	enabledTrue := true
	rawHostOn, err := json.Marshal(protocol.ControlMessage{
		Type:               protocol.ControlScreenOff,
		Enabled:            &enabledTrue,
		ScreenOffSupported: true,
		ScreenOffActive:    true,
	})
	if err != nil {
		t.Fatal(err)
	}
	cs.handleControl(rawHostOn)
	if !cs.androidControl.screenOffSupported.Load() || !cs.androidControl.screenOffActive.Load() {
		t.Fatalf("expected screenOffSupported=true screenOffActive=true after host ControlScreenOff(true), got supported=%v active=%v",
			cs.androidControl.screenOffSupported.Load(), cs.androidControl.screenOffActive.Load())
	}
	if cs.uiStateVersion.Load() <= verBefore {
		t.Fatalf("expected uiStateVersion to advance after host ControlScreenOff, before=%d after=%d", verBefore, cs.uiStateVersion.Load())
	}

	// Host wakes display (enabled=false, screen_off_active=false) -> Desktop UI syncs back to false.
	verBeforeWake := cs.uiStateVersion.Load()
	enabledFalse := false
	rawHostOff, err := json.Marshal(protocol.ControlMessage{
		Type:               protocol.ControlScreenOff,
		Enabled:            &enabledFalse,
		ScreenOffSupported: true,
		ScreenOffActive:    false,
	})
	if err != nil {
		t.Fatal(err)
	}
	cs.handleControl(rawHostOff)
	if !cs.androidControl.screenOffSupported.Load() || cs.androidControl.screenOffActive.Load() {
		t.Fatalf("expected screenOffSupported=true screenOffActive=false after host wake, got supported=%v active=%v",
			cs.androidControl.screenOffSupported.Load(), cs.androidControl.screenOffActive.Load())
	}
	if cs.uiStateVersion.Load() <= verBeforeWake {
		t.Fatalf("expected uiStateVersion to advance after host wake ControlScreenOff")
	}

	// Host ControlScreenOff with only ScreenOffActive=true (Enabled omitted) still updates active state.
	rawHostActiveOnly, err := json.Marshal(protocol.ControlMessage{
		Type:            protocol.ControlScreenOff,
		ScreenOffActive: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	cs.handleControl(rawHostActiveOnly)
	if !cs.androidControl.screenOffActive.Load() {
		t.Fatal("expected screenOffActive=true when ControlScreenOff omits Enabled and sets ScreenOffActive=true")
	}
}

func TestAndroidRightClickToBackRoutingAndCursorDefault(t *testing.T) {
	setupSettingsTestLocale(t, "en")
	isolateThemeHooksForTest(t)

	pc, err := webrtc.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatalf("NewPeerConnection: %v", err)
	}
	defer pc.Close()
	inputDC, err := pc.CreateDataChannel(protocol.DataChannelInput, nil)
	if err != nil {
		t.Fatalf("CreateDataChannel: %v", err)
	}

	var ctrlMu sync.Mutex
	var ctrlMsgs []protocol.ControlMessage
	var inputMu sync.Mutex
	var inputMsgs []input.Event

	cs := &controllerSession{
		targetPlatform:    "android",
		bitmap:            ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 1080, 2400))),
		monitors:          []protocol.MonitorInfo{{ID: 0, Width: 1080, Height: 2400, RefreshRate: 60, Primary: true}},
		videoCodecChoices: []protocol.VideoCodec{protocol.VideoCodecAuto, protocol.VideoCodecVP9},
		permissions:       protocol.AllPermissions(),
		channels:          psession.Channels{Input: inputDC},
		inputReady:        true,
		sharpText444:      true,
		heldButtons:       make(map[string]bool),
		controlSendFn: func(msg protocol.ControlMessage) error {
			ctrlMu.Lock()
			ctrlMsgs = append(ctrlMsgs, msg)
			ctrlMu.Unlock()
			return nil
		},
		inputSender: func(ev input.Event) {
			inputMu.Lock()
			inputMsgs = append(inputMsgs, ev)
			inputMu.Unlock()
		},
	}
	cs.initAndroidSessionDefaults()
	cs.firstFrameReady.Store(true)
	cs.applyMonitorDefaults(cs.monitors[0])

	if !cs.showLocalCursor.Load() {
		t.Fatal("Android session must default showLocalCursor=true")
	}
	if vs, ok := cs.currentVideoSettings(); !ok || vs.HideRemoteCursor || vs.ChromaSubsampling != "" {
		t.Fatalf("Android currentVideoSettings = (%+v, %v), want HideRemoteCursor=false and empty ChromaSubsampling", vs, ok)
	}

	a := &app{session: cs}
	a.user.ID = ""
	cs.app = a

	var viewCtx *ui.Context
	tt := ui.NewTester(func(c *ui.Context) {
		viewCtx = c
		a.sessionView(c)
	}, 1280, 800)
	tt.Frame()
	bounds := cs.screen.Bounds(viewCtx)

	// Right-click with rightClickBack=true (default) maps to ControlSystemAction("nav_back") and suppresses mouse right down/up.
	if !cs.handleInput(viewCtx, ui.InputEvent{Kind: ui.InputPointerDown, X: bounds.W / 2, Y: bounds.H / 2, Button: 1}) {
		t.Fatal("right-click down returned false")
	}
	if !cs.handleInput(viewCtx, ui.InputEvent{Kind: ui.InputPointerUp, X: bounds.W / 2, Y: bounds.H / 2, Button: 1}) {
		t.Fatal("right-click up returned false")
	}
	ctrlMu.Lock()
	if len(ctrlMsgs) != 1 || ctrlMsgs[0].Type != protocol.ControlSystemAction || ctrlMsgs[0].Action != protocol.SystemActionNavBack {
		ctrlMu.Unlock()
		t.Fatalf("right-click control messages = %+v, want [system.action nav_back]", ctrlMsgs)
	}
	ctrlMu.Unlock()
	inputMu.Lock()
	if len(inputMsgs) != 0 {
		inputMu.Unlock()
		t.Fatalf("right-click leaked mouse input events while rightClickBack=true: %+v", inputMsgs)
	}
	inputMu.Unlock()

	// Disable rightClickBack -> right-click forwards normal mouse down/up events.
	cs.setAndroidRightClickBack(false)
	cs.handleInput(viewCtx, ui.InputEvent{Kind: ui.InputPointerDown, X: bounds.W / 2, Y: bounds.H / 2, Button: 1})
	cs.handleInput(viewCtx, ui.InputEvent{Kind: ui.InputPointerUp, X: bounds.W / 2, Y: bounds.H / 2, Button: 1})
	inputMu.Lock()
	if len(inputMsgs) != 2 || inputMsgs[0].Button != "right" || inputMsgs[0].Action != "down" || inputMsgs[1].Action != "up" {
		inputMu.Unlock()
		t.Fatalf("right-click with rightClickBack=false sent %+v, want [down, up]", inputMsgs)
	}
	inputMu.Unlock()
}

func TestAndroidRotationPreservesResolutionPresetTier(t *testing.T) {
	cs := &controllerSession{
		targetPlatform:  "android",
		selectedMonitor: 0,
		videoFPSIndex:   -1,
	}
	// Initial portrait 1080x2400 -> [Native 1080x2400, 720p (720x1600)].
	cs.applyMonitorDefaults(protocol.MonitorInfo{ID: 0, Width: 1080, Height: 2400, RefreshRate: 60, Primary: true, Rotation: 0})
	if len(cs.resolutionPresets) != 2 || cs.videoResolutionIndex != 0 {
		t.Fatalf("initial portrait presets = %+v idx=%d", cs.resolutionPresets, cs.videoResolutionIndex)
	}

	// User chooses 720p (index 1 -> 720x1600).
	cs.videoResolutionIndex = 1
	// Rotate to landscape 2400x1080 -> must preserve 720p tier (index 1 -> 1600x720)!
	cs.applyMonitorDefaults(protocol.MonitorInfo{ID: 0, Width: 2400, Height: 1080, RefreshRate: 60, Primary: true, Rotation: 90})
	if cs.videoResolutionIndex != 1 {
		t.Fatalf("after portrait->landscape rotation index = %d, want 1 (presets=%+v)", cs.videoResolutionIndex, cs.resolutionPresets)
	}
	if vs, ok := cs.currentVideoSettings(); !ok || vs.Width != 1600 || vs.Height != 720 {
		t.Fatalf("landscape 720p settings = (%+v, %v), want 1600x720", vs, ok)
	}

	// Rotate back to portrait 1080x2400 -> must preserve 720p tier (720x1600)!
	cs.applyMonitorDefaults(protocol.MonitorInfo{ID: 0, Width: 1080, Height: 2400, RefreshRate: 60, Primary: true, Rotation: 0})
	if vs, ok := cs.currentVideoSettings(); !ok || vs.Width != 720 || vs.Height != 1600 {
		t.Fatalf("portrait 720p settings = (%+v, %v), want 720x1600", vs, ok)
	}

	// High-res portrait 1440x3200 at 1080p rotates to 3200x1440 -> preserves 1080p (2400x1080).
	cs.applyMonitorDefaults(protocol.MonitorInfo{ID: 0, Width: 1440, Height: 3200, RefreshRate: 60, Primary: true})
	cs.videoResolutionIndex = 1 // 1080p
	cs.applyMonitorDefaults(protocol.MonitorInfo{ID: 0, Width: 3200, Height: 1440, RefreshRate: 60, Primary: true, Rotation: 90})
	if vs, ok := cs.currentVideoSettings(); !ok || vs.Width != 2400 || vs.Height != 1080 {
		t.Fatalf("1440p->landscape 1080p tier = (%+v, %v), want 2400x1080", vs, ok)
	}
}

func TestAndroidNavRailAndActionsPopoverBothN4And12T(t *testing.T) {
	setupSettingsTestLocale(t, "en")
	isolateThemeHooksForTest(t)

	for _, preset := range []string{PresetIDN4, PresetID12T} {
		t.Run(preset, func(t *testing.T) {
			var mu sync.Mutex
			var sent []protocol.ControlMessage
			a := newSettingsTestApp(appearanceDark)
			a.user.ID = ""
			a.accountPrefs.ThemePreset = preset
			cs := &controllerSession{
				app:                a,
				targetName:         "Pixel 9 Pro",
				targetPlatform:     "android",
				targetHostMode:     protocol.HostModePrivileged,
				targetCapabilities: []string{protocol.CapabilityMobileNav, protocol.CapabilityScreenOff},
				bitmap:             ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 1080, 2400))),
				monitors:           []protocol.MonitorInfo{{ID: 0, Width: 1080, Height: 2400, RefreshRate: 60, Primary: true}},
				videoCodecChoices:  []protocol.VideoCodec{protocol.VideoCodecAuto, protocol.VideoCodecVP9},
				permissions:        protocol.AllPermissions(),
				controlSendFn: func(msg protocol.ControlMessage) error {
					mu.Lock()
					sent = append(sent, msg)
					mu.Unlock()
					return nil
				},
			}
			cs.initAndroidSessionDefaults()
			cs.setRemoteSystemActions(protocol.SupportedMobileSystemActions(true))
			cs.androidControl.screenOffSupported.Store(true)
			cs.firstFrameReady.Store(true)
			cs.applyMonitorDefaults(cs.monitors[0])
			a.session = cs

			var viewCtx *ui.Context
			tt := ui.NewTester(func(c *ui.Context) {
				viewCtx = c
				a.sessionView(c)
			}, 1280, 800)

			// Verify Nav Rail controls render for privileged Android host.
			for _, want := range []string{"Back", "Home", "Recents", "Notifs", "Vol+", "Vol-", "Power", "Rotate", "Screen Off"} {
				if !tt.HasText(want) {
					t.Fatalf("%s Android nav rail missing %q; texts=%v", preset, want, tt.Texts())
				}
			}

			// Measure stage bounds before & after Screen Off toggle (L-028 layout stability).
			boundsBefore := cs.screen.Bounds(viewCtx)
			if err := tt.Click("Back"); err != nil {
				t.Fatalf("%s click Back on nav rail: %v", preset, err)
			}
			if err := tt.Click("Screen Off"); err != nil {
				t.Fatalf("%s click Screen Off on nav rail: %v", preset, err)
			}
			boundsAfter := cs.screen.Bounds(viewCtx)
			if boundsBefore.W != boundsAfter.W || boundsBefore.H != boundsAfter.H {
				t.Fatalf("%s stage bounds shifted after Screen Off toggle: before=%+v after=%+v", preset, boundsBefore, boundsAfter)
			}

			mu.Lock()
			if len(sent) < 2 || sent[0].Type != protocol.ControlSystemAction || sent[0].Action != protocol.SystemActionNavBack ||
				sent[1].Type != protocol.ControlScreenOff || sent[1].Enabled == nil || !*sent[1].Enabled {
				mu.Unlock()
				t.Fatalf("%s nav rail sent = %+v, want [nav_back, screen.off(true)]", preset, sent)
			}
			mu.Unlock()

			// Actions popover: shows Android controls + Right-click -> Back, hides desktop Ctrl+Alt+Del & Show All Windows.
			cs.actionsPopoverOpen = true
			cs.markUIStateDirty()
			tt.Frame()
			if !tt.HasText("Right-click → Back") || !tt.HasText("Android actions") {
				t.Fatalf("%s Android actions popover missing expected controls; texts=%v", preset, tt.Texts())
			}
			for _, forbid := range []string{"Show All Windows", "Send Ctrl+Alt+Del", "Ctrl + Alt + Del", "Cmd↔Ctrl"} {
				if tt.HasText(forbid) {
					t.Fatalf("%s Android actions popover must hide %q; texts=%v", preset, forbid, tt.Texts())
				}
			}

			// Display popover: hides Sharp Text (4:4:4) on Android.
			cs.actionsPopoverOpen = false
			cs.displayPopoverOpen = true
			cs.markUIStateDirty()
			tt.Frame()
			if tt.HasText("Sharp Text (4:4:4)") {
				t.Fatalf("%s Android display popover must hide Sharp Text (4:4:4); texts=%v", preset, tt.Texts())
			}

			// Rootless host without privileged actions: hides Rotate & Screen Off, shows Lock instead of Power.
			cs.displayPopoverOpen = false
			cs.setRemoteSystemActions(protocol.SupportedMobileSystemActions(false))
			cs.androidControl.screenOffSupported.Store(false)
			cs.androidControl.screenOffActive.Store(false)
			cs.markUIStateDirty()
			tt.Frame()
			if !tt.HasText("Lock") {
				t.Fatalf("%s rootless Android nav rail missing Lock; texts=%v", preset, tt.Texts())
			}
			for _, forbid := range []string{"Power", "Rotate", "Screen Off"} {
				if tt.HasText(forbid) {
					t.Fatalf("%s rootless Android nav rail must hide %q; texts=%v", preset, forbid, tt.Texts())
				}
			}
		})
	}

	// Verify uibridge SessionState carries Android snapshot cleanly.
	var empty uibridge.SessionActions
	safe := empty.Safe()
	safe.Android.SendAction("nav_back")
	safe.Android.ToggleScreenOff(true)
	safe.Android.ToggleRightClickBack(false)
}

func TestAndroidShowLocalCursorConcurrentRaceFree(t *testing.T) {
	setupSettingsTestLocale(t, "en")

	cs := &controllerSession{
		targetPlatform:    "linux",
		monitors:          []protocol.MonitorInfo{{ID: 0, Width: 1080, Height: 2400, RefreshRate: 60, Primary: true}},
		videoCodecChoices: []protocol.VideoCodec{protocol.VideoCodecAuto, protocol.VideoCodecVP9},
		permissions:       protocol.AllPermissions(),
	}
	cs.applyMonitorDefaults(cs.monitors[0])
	cs.firstFrameReady.Store(true)

	rawCursor, err := json.Marshal(protocol.ControlMessage{
		Type:   protocol.ControlCursor,
		Cursor: input.CursorPointer,
	})
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	// Signaling goroutine setting mobile_nav capabilities.
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			cs.androidControl.initialized.Store(false)
			cs.applyAndroidAcceptMetadata(protocol.SessionAcceptPayload{
				HostMode:     protocol.HostModePrivileged,
				Capabilities: []string{protocol.CapabilityMobileNav, protocol.CapabilityScreenOff},
			})
		}
	}()
	// WebRTC DC goroutine receiving permissions & cursor controls.
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			cs.androidControl.initialized.Store(false)
			cs.setRemoteSystemActions(protocol.SupportedMobileSystemActions(true))
			cs.applyAndroidPermissionsControl(protocol.ControlMessage{
				Type:               protocol.ControlPermissions,
				SystemActions:      protocol.SupportedMobileSystemActions(true),
				ScreenOffSupported: true,
				ScreenOffActive:    i%2 == 0,
			})
			cs.handleControl(rawCursor)
		}
	}()
	// UI thread toggling and reading local cursor state.
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			cs.toggleLocalCursor()
			_, _ = cs.activePointerCursor()
			_, _ = cs.currentVideoSettings()
			_ = cs.showLocalCursor.Load()
		}
	}()
	wg.Wait()
}

func TestAndroidN4NavRailHiddenDuringFileManagerTerminalAndAgentOverlays(t *testing.T) {
	setupSettingsTestLocale(t, "en")
	isolateThemeHooksForTest(t)

	baseState := func() uibridge.SessionState {
		return uibridge.SessionState{
			DeviceName:    "Pixel 9 Pro",
			HasVideoFrame: true,
			Android: uibridge.AndroidSessionState{
				Active:             true,
				HostMode:           protocol.HostModePrivileged,
				PowerToggleAvail:   true,
				RotateAvail:        true,
				ScreenOffSupported: true,
				ControlsAllowed:    true,
			},
		}
	}

	// Normal desktop video stage: N4 Android Nav Rail IS visible.
	stNormal := baseState()
	ttNormal := ui.NewTester(func(c *ui.Context) {
		session.RenderWindow(c, stNormal, uibridge.SessionActions{}, func() {
			ui.Box(c).Fill()
		})
	}, 1280, 800)
	if !ttNormal.HasText("Recents") || !ttNormal.HasText("Screen Off") {
		t.Fatalf("expected N4 Android nav rail visible on video stage; texts=%v", ttNormal.Texts())
	}

	// Overlay modes must hide the N4 Android Nav Rail (matching Classic 12T).
	cases := []struct {
		name   string
		mutate func(*uibridge.SessionState)
	}{
		{name: "files_open", mutate: func(s *uibridge.SessionState) { s.Files.Open = true }},
		{name: "files_standalone", mutate: func(s *uibridge.SessionState) { s.Files.Standalone = true; s.Files.Ready = true }},
		{name: "terminal_active", mutate: func(s *uibridge.SessionState) { s.Terminal.Active = true; s.Terminal.Ready = true }},
		{name: "agent_active", mutate: func(s *uibridge.SessionState) { s.Agent.Active = true; s.Agent.Ready = true }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := baseState()
			tc.mutate(&st)
			tt := ui.NewTester(func(c *ui.Context) {
				session.RenderWindow(c, st, uibridge.SessionActions{}, func() {
					ui.Box(c).Fill()
				})
			}, 1280, 800)
			for _, railText := range []string{"Recents", "Notifs", "Vol+", "Screen Off"} {
				if tt.HasText(railText) {
					t.Fatalf("N4 Android nav rail leaked %q during %s; texts=%v", railText, tc.name, tt.Texts())
				}
			}
		})
	}
}
