package main

import (
	"math"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/pion/webrtc/v4"

	"syngnat.top/deskpeer/internal/audio"
	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/clipboard"
	"syngnat.top/deskpeer/internal/input"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/session"
)

type stubAudioPlayer struct {
	mu    sync.Mutex
	muted bool
}

func (p *stubAudioPlayer) Write(audio.PCM) error { return nil }
func (p *stubAudioPlayer) SetMuted(m bool) {
	p.mu.Lock()
	p.muted = m
	p.mu.Unlock()
}
func (p *stubAudioPlayer) Close() error { return nil }
func (p *stubAudioPlayer) Err() error   { return nil }
func (p *stubAudioPlayer) isMuted() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.muted
}

type stubTabClipboard struct {
	mu     sync.Mutex
	writes int
	last   string
}

func (c *stubTabClipboard) Read() (clipboard.Kind, []byte, error) {
	return clipboard.KindText, nil, nil
}
func (c *stubTabClipboard) Write(_ clipboard.Kind, data []byte) error {
	c.mu.Lock()
	c.writes++
	c.last = string(data)
	c.mu.Unlock()
	return nil
}

func newTestTabSession(a *app, id, targetID, targetName, kind string) *controllerSession {
	cs := &controllerSession{
		app:                    a,
		id:                     id,
		targetID:               targetID,
		targetName:             targetName,
		targetPlatform:         "windows",
		status:                 "Connected",
		permissions:            protocol.AllPermissions(),
		agent:                  newSessionAgentStateForKind(kind),
		term:                   newSessionTerminalStateForKind(kind, ""),
		fileMgr:                newSessionFileManager(kind == protocol.SessionKindFiles),
		heldKeys:               make(map[heldKey]bool),
		heldButtons:            make(map[string]bool),
		textKeys:               make(map[uint32]bool),
		suppressedShortcutKeys: make(map[uint32]bool),
		videoTracks:            make(map[protocol.VideoCodec]*webrtc.TrackRemote),
		videoReceivers:         make(map[protocol.VideoCodec]*webrtc.RTPReceiver),
		clipboardWakeCh:        make(chan struct{}, 1),
		done:                   make(chan struct{}),
	}
	cs.mediaConnected.Store(true)
	if kind == protocol.SessionKindDesktop {
		cs.audioSystemOn.Store(true)
		cs.clipboardSyncEnabled.Store(true)
	}
	return cs
}

func TestAccountSignalMuxDispatchesConcurrentSessionsWithoutEviction(t *testing.T) {
	a := &app{
		devices: []client.Device{{ID: "dev-1", Name: "PC-1", Online: false}},
	}
	mux := newAccountSignalMux(a)
	inboxA, _ := mux.Register("sess-a")
	inboxB, _ := mux.Register("sess-b")

	envA, err := protocol.NewEnvelope(protocol.TypeSessionAccept, "sess-a", "dev-1", "ctrl-1", protocol.SessionAcceptPayload{Accepted: true})
	if err != nil {
		t.Fatalf("new envA: %v", err)
	}
	envB, err := protocol.NewEnvelope(protocol.TypeSignalICE, "sess-b", "dev-2", "ctrl-1", protocol.ICEPayload{Candidate: "cand-b"})
	if err != nil {
		t.Fatalf("new envB: %v", err)
	}
	pres, err := protocol.NewEnvelope(protocol.TypePresenceUpdate, "", "dev-1", "", protocol.PresencePayload{DeviceID: "dev-1", Online: true})
	if err != nil {
		t.Fatalf("new presence: %v", err)
	}

	mux.dispatchEnvelope(envA)
	mux.dispatchEnvelope(envB)
	mux.dispatchEnvelope(pres)

	select {
	case got := <-inboxA:
		if got.SessionID != "sess-a" || got.Type != protocol.TypeSessionAccept {
			t.Fatalf("inboxA got unexpected envelope: %+v", got)
		}
	default:
		t.Fatal("expected envA delivered to inboxA")
	}
	select {
	case got := <-inboxB:
		if got.SessionID != "sess-b" || got.Type != protocol.TypeSignalICE {
			t.Fatalf("inboxB got unexpected envelope: %+v", got)
		}
	default:
		t.Fatal("expected envB delivered to inboxB")
	}
	if !a.devices[0].Online {
		t.Fatal("expected shared signal mux to deliver presence.update to app")
	}

	// Unregistering sess-a must leave sess-b active.
	mux.Unregister("sess-a")
	mux.dispatchEnvelope(envB)
	select {
	case got := <-inboxB:
		if got.SessionID != "sess-b" {
			t.Fatalf("inboxB got %q, want sess-b", got.SessionID)
		}
	default:
		t.Fatal("expected sess-b to keep receiving after sess-a unregistered")
	}
}

func TestMultiTabPolicyLimitsAndSameHostFallback(t *testing.T) {
	setupSettingsTestLocale(t, "en")
	a := &app{}
	devA := client.Device{ID: "dev-a", Name: "Host Alpha", Platform: "windows", Online: true}

	deskA := newTestTabSession(a, "t-desk-a", devA.ID, devA.Name, protocol.SessionKindDesktop)
	a.addSessionTab(deskA, "")

	// Duplicate desktop on same host focuses existing desktop tab.
	focus, blocked, warn := a.checkNewTabPolicy(devA, protocol.SessionKindDesktop)
	if focus != deskA || blocked != "" || warn != "" {
		t.Fatalf("duplicate desktop policy = (%v, %q, %q), want focus deskA", focus, blocked, warn)
	}

	// Same-host Remote Shell when host lacks multi_session capability focuses existing tab + advises upgrade.
	focus, blocked, _ = a.checkNewTabPolicy(devA, protocol.SessionKindShell)
	if focus != deskA || blocked == "" {
		t.Fatalf("legacy same-host shell = (%v, %q), want focus deskA + upgrade notice", focus, blocked)
	}

	// Once host advertises multi_session, same-host Shell/Agent/Files are allowed concurrently.
	a.recordPeerCapabilities(devA.ID, []string{protocol.CapabilityMultiSession, protocol.CapabilityVideoPause})
	focus, blocked, warn = a.checkNewTabPolicy(devA, protocol.SessionKindShell)
	if focus != nil || blocked != "" || warn != "" {
		t.Fatalf("upgraded same-host shell = (%v, %q, %q), want allowed", focus, blocked, warn)
	}

	// Add 3 more distinct desktop tabs (total 4 desktop tabs -> no warning yet).
	for i := 0; i < 3; i++ {
		id := "dev-extra-" + string(rune('1'+i))
		a.addSessionTab(newTestTabSession(a, "t-"+id, id, "PC "+id, protocol.SessionKindDesktop), "")
	}
	// 5th desktop tab triggers performance advisory warning while still allowed.
	dev5 := client.Device{ID: "dev-5", Name: "PC 5", Platform: "windows", Online: true}
	focus, blocked, warn = a.checkNewTabPolicy(dev5, protocol.SessionKindDesktop)
	if focus != nil || blocked != "" || warn == "" {
		t.Fatalf("5th desktop tab policy = (%v, %q, %q), want advisory warning", focus, blocked, warn)
	}

	// Fill up to maxConcurrentSessionTabs (8) with shell tabs, then verify 9th tab is blocked.
	for len(a.sessions) < maxConcurrentSessionTabs {
		idx := len(a.sessions)
		a.addSessionTab(newTestTabSession(a, "t-shell-"+string(rune('a'+idx)), devA.ID, devA.Name, protocol.SessionKindShell), "")
	}
	dev9 := client.Device{ID: "dev-9", Name: "PC 9", Platform: "windows", Online: true}
	focus, blocked, _ = a.checkNewTabPolicy(dev9, protocol.SessionKindShell)
	if focus != nil || blocked == "" {
		t.Fatalf("9th tab policy = (%v, %q), want hard cap blocked", focus, blocked)
	}
}

func TestMultiTabSwitchingIsolatesClipboardAudioVideoAndHeldKeys(t *testing.T) {
	a := &app{}
	a.sessionWinFocused.Store(true)

	clip1 := &stubTabClipboard{}
	clip2 := &stubTabClipboard{}
	player1 := &stubAudioPlayer{}
	player2 := &stubAudioPlayer{}

	var releasedEvents []input.Event
	var ctrlMsgs1 []protocol.ControlMessage

	tab1 := newTestTabSession(a, "tab-1", "dev-1", "Host A", protocol.SessionKindDesktop)
	tab1.clipboardBackend = clip1
	tab1.systemPlayer = player1
	tab1.peerVideoPause.Store(true)
	tab1.inputSender = func(ev input.Event) { releasedEvents = append(releasedEvents, ev) }
	tab1.controlSendFn = func(msg protocol.ControlMessage) error {
		ctrlMsgs1 = append(ctrlMsgs1, msg)
		return nil
	}
	tab1.heldKeys[heldKey{Code: uint32(ui.CodeKeyA), Key: "a"}] = true

	tab2 := newTestTabSession(a, "tab-2", "dev-2", "Host B", protocol.SessionKindDesktop)
	tab2.clipboardBackend = clip2
	tab2.systemPlayer = player2

	a.addSessionTab(tab1, "")
	if !tab1.isActiveTab() || player1.isMuted() {
		t.Fatalf("tab1 should be active and unmuted initially (active=%v muted=%v)", tab1.isActiveTab(), player1.isMuted())
	}

	// Open & activate tab2: tab1 must release held key 'a', auto-mute audio, and ignore remote clipboard writes.
	a.addSessionTab(tab2, "")
	if tab1.isActiveTab() || !tab2.isActiveTab() {
		t.Fatal("expected tab2 active and tab1 inactive")
	}
	if len(releasedEvents) == 0 || releasedEvents[0].Action != "up" || releasedEvents[0].Key != "a" {
		t.Fatalf("expected held key 'a' released on tab switch, got %+v", releasedEvents)
	}
	if !player1.isMuted() || tab1.effectiveAudioAudible() {
		t.Fatal("expected background tab1 audio auto-muted")
	}
	if player2.isMuted() || !tab2.effectiveAudioAudible() {
		t.Fatal("expected active tab2 audio unmuted")
	}

	// Background tab1 manual speaker toggle pins audio audible in background, then mutes again.
	tab1.toggleTabAudioMute()
	if !tab1.effectiveAudioAudible() || player1.isMuted() {
		t.Fatal("expected background tab1 unmuted after explicit speaker toggle")
	}
	tab1.toggleTabAudioMute()
	if tab1.effectiveAudioAudible() || !player1.isMuted() {
		t.Fatal("expected background tab1 muted on second speaker toggle")
	}

	// Clipboard isolation: remote clipboard from inactive tab1 must NOT write locally; active tab2 DOES write.
	frame1 := session.EncodeFrame(byte(clipboard.KindText), []byte("from-host-a"))
	frame2 := session.EncodeFrame(byte(clipboard.KindText), []byte("from-host-b"))
	tab1.handleClipboard(frame1)
	tab2.handleClipboard(frame2)
	if clip1.writes != 0 {
		t.Fatalf("inactive tab1 wrote to local clipboard %d times (cross-host ping-pong risk)", clip1.writes)
	}
	if clip2.writes != 1 || clip2.last != "from-host-b" {
		t.Fatalf("active tab2 clipboard writes=%d last=%q, want 1 / from-host-b", clip2.writes, clip2.last)
	}

	// Background video pause sends ControlVideoPause(true); switching back sends ControlVideoPause(false).
	tab1.pauseBackgroundVideoNow()
	if !tab1.bgVideoPaused.Load() {
		t.Fatal("expected tab1 bgVideoPaused=true")
	}
	if len(ctrlMsgs1) != 1 || ctrlMsgs1[0].Type != protocol.ControlVideoPause || ctrlMsgs1[0].Enabled == nil || !*ctrlMsgs1[0].Enabled {
		t.Fatalf("expected ControlVideoPause(true) on pause, got %+v", ctrlMsgs1)
	}

	a.activateSessionTab(tab1.id)
	if tab1.bgVideoPaused.Load() {
		t.Fatal("expected tab1 bgVideoPaused=false after switch-back")
	}
	if len(ctrlMsgs1) != 2 || ctrlMsgs1[1].Type != protocol.ControlVideoPause || ctrlMsgs1[1].Enabled == nil || *ctrlMsgs1[1].Enabled {
		t.Fatalf("expected ControlVideoPause(false) on switch-back, got %+v", ctrlMsgs1)
	}
}

func TestMultiTabFailureIsolationAndCycling(t *testing.T) {
	setupSettingsTestLocale(t, "en")
	a := &app{}
	tab1 := newTestTabSession(a, "tab-1", "dev-1", "Host A", protocol.SessionKindDesktop)
	tab2 := newTestTabSession(a, "tab-2", "dev-2", "Host B", protocol.SessionKindShell)
	tab3 := newTestTabSession(a, "tab-3", "dev-3", "Host C", protocol.SessionKindFiles)
	a.addSessionTab(tab1, "")
	a.addSessionTab(tab2, "")
	a.addSessionTab(tab3, "")

	// Tab cycling wraps cleanly in both directions.
	if a.session != tab3 {
		t.Fatalf("active = %v, want tab3", a.session)
	}
	a.cycleSessionTab(1)
	if a.session != tab1 {
		t.Fatalf("cycle(+1) = %v, want tab1", a.session)
	}
	a.cycleSessionTab(-1)
	if a.session != tab3 {
		t.Fatalf("cycle(-1) = %v, want tab3", a.session)
	}
	a.selectSessionTabByIndex(1)
	if a.session != tab2 {
		t.Fatalf("select(1) = %v, want tab2", a.session)
	}

	// Failing tab2 while 3 tabs are open keeps tab1/tab3 untouched and shows inline end overlay on tab2.
	tab2.failActiveSession("Peer disconnected", "Closed by peer")
	if len(a.sessions) != 3 {
		t.Fatalf("sessions len after multi-tab failure = %d, want 3", len(a.sessions))
	}
	if !tab2.ended.Load() || tab2.endReason != "Peer disconnected" {
		t.Fatalf("tab2 ended=%v reason=%q, want ended with reason", tab2.ended.Load(), tab2.endReason)
	}
	if tab1.closed.Load() || tab3.closed.Load() {
		t.Fatal("failing tab2 closed sibling tabs")
	}

	// Closing tab2 activates neighbor tab3; closing remaining tabs clears session cleanly.
	a.closeSessionTab(tab2.id)
	if len(a.sessions) != 2 || a.session != tab3 {
		t.Fatalf("after closing tab2: len=%d active=%v, want 2/tab3", len(a.sessions), a.session)
	}
	a.closeAllSessions()
	if len(a.sessions) != 0 || a.session != nil {
		t.Fatalf("after closeAllSessions: len=%d active=%v, want 0/nil", len(a.sessions), a.session)
	}
}

func TestMultiTabSessionViewLayoutStabilityAndInteractionsIn12TAndN4(t *testing.T) {
	setupSettingsTestLocale(t, "en")

	for _, preset := range []string{"12t", "n4"} {
		t.Run(preset, func(t *testing.T) {
			a := &app{
				accountPrefs: client.AccountPreferences{ThemePreset: preset},
			}
			tab1 := newTestTabSession(a, "tab-alpha", "dev-1", "Host Alpha", protocol.SessionKindDesktop)
			tab2 := newTestTabSession(a, "tab-beta", "dev-2", "Host Beta", protocol.SessionKindShell)
			tab3 := newTestTabSession(a, "tab-gamma", "dev-3", "Host Gamma", protocol.SessionKindFiles)
			a.addSessionTab(tab1, "")
			a.addSessionTab(tab2, "")
			a.addSessionTab(tab3, "")
			a.activateSessionTab(tab1.id)

			tt := ui.NewTesterWith(a.sessionView, 1280, 800, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})

			// All 3 tabs and '+' New tab button must be visible inside window bounds (L-027).
			bAlphaBefore, okAlpha := tt.Find("Host Alpha")
			bBetaBefore, okBeta := tt.Find("Host Beta")
			bNewTab, okNew := tt.Find("New tab")
			if !okAlpha || !okBeta || !okNew {
				t.Fatalf("%s: expected tab pills and New tab button rendered (alpha=%v beta=%v new=%v)", preset, okAlpha, okBeta, okNew)
			}
			if bNewTab.X+bNewTab.W > 1280 {
				t.Fatalf("%s: New tab button clipped outside 1280px window: %+v", preset, bNewTab)
			}

			// Click Host Beta and assert sibling tab X/Y/Width stay rock-steady (L-028).
			if err := tt.Click("Host Beta"); err != nil {
				t.Fatalf("%s: click Host Beta: %v", preset, err)
			}
			if a.session != tab2 {
				t.Fatalf("%s: active session after clicking Host Beta = %v, want tab2", preset, a.session)
			}
			bAlphaAfter, _ := tt.Find("Host Alpha")
			bBetaAfter, _ := tt.Find("Host Beta")
			if math.Abs(float64(bAlphaAfter.Y-bAlphaBefore.Y)) > 0.5 || math.Abs(float64(bAlphaAfter.W-bAlphaBefore.W)) > 0.5 {
				t.Fatalf("%s: L-028 layout shift on Host Alpha tab: before=%+v after=%+v", preset, bAlphaBefore, bAlphaAfter)
			}
			if math.Abs(float64(bBetaAfter.Y-bBetaBefore.Y)) > 0.5 || math.Abs(float64(bBetaAfter.W-bBetaBefore.W)) > 0.5 {
				t.Fatalf("%s: L-028 layout shift on Host Beta tab: before=%+v after=%+v", preset, bBetaBefore, bBetaAfter)
			}

			// Clicking close button on Host Alpha closes ONLY Host Alpha.
			if err := tt.Click("Close tab Host Alpha"); err != nil {
				t.Fatalf("%s: click Close tab Host Alpha: %v", preset, err)
			}
			if len(a.sessions) != 2 || a.session != tab2 {
				t.Fatalf("%s: after closing Host Alpha, len=%d active=%v, want 2/tab2", preset, len(a.sessions), a.session)
			}

			// Close-all prompt modal opens and Cancel dismisses without closing tabs.
			a.sessionClosePromptOpen = true
			a.tabsVersion.Add(1)
			tt.Frame()
			if _, ok := tt.Find("Close all"); !ok {
				t.Fatalf("%s: expected Close all confirmation modal button", preset)
			}
			if err := tt.Click("Cancel"); err != nil {
				t.Fatalf("%s: click Cancel on close-all modal: %v", preset, err)
			}
			if a.sessionClosePromptOpen || len(a.sessions) != 2 {
				t.Fatalf("%s: expected modal dismissed and 2 tabs preserved", preset)
			}

			// Marking active tab ended renders inline Reconnect overlay.
			tab2.failActiveSession("Remote host offline", "Closed by peer")
			tt.Frame()
			if _, ok := tt.Find("Reconnect"); !ok {
				t.Fatalf("%s: expected inline Reconnect button on ended tab overlay", preset)
			}
		})
	}
}

func TestMultiTabWorkbenchLiveBadgesSpeakerToggleAndShortcuts(t *testing.T) {
	for _, preset := range []string{"12t", "n4"} {
		t.Run(preset, func(t *testing.T) {
			a := newTestWorkbenchApp(t, "zh-Hans")
			a.accountPrefs.ThemePreset = preset

			player1 := &stubAudioPlayer{}
			tab1 := newTestTabSession(a, "tab-1", "dev-win-1", "DESKTOP-P68O8P6", protocol.SessionKindDesktop)
			tab1.systemPlayer = player1
			tab2 := newTestTabSession(a, "tab-2", "dev-mac-2", "MacMini", protocol.SessionKindShell)
			a.addSessionTab(tab1, "")
			a.addSessionTab(tab2, "")

			// Workbench at 1060x700 in zh-Hans must show Sessions (2) pill AND preserve top navigation menus.
			wb := ui.NewTesterWith(a.view, 1060, 700, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
			jumpRect, okJump := wb.Find("会话窗口 (2)")
			if !okJump {
				t.Fatalf("%s: workbench missing '会话窗口 (2)' jump button; texts=%v", preset, wb.Texts())
			}
			if jumpRect.X < 0 || jumpRect.X+jumpRect.W > 1060 {
				t.Fatalf("%s: '会话窗口 (2)' overflows 1060px width: %+v", preset, jumpRect)
			}
			if preset == "12t" {
				for _, navLabel := range []string{"工作台", "我的设备", "远控码", "设置"} {
					if _, ok := wb.Find(navLabel); !ok {
						t.Fatalf("12t workbench missing top navigation tab %q; texts=%v", navLabel, wb.Texts())
					}
				}
			}

			// Session window: clicking background tab1 speaker button unmutes it in background.
			st := ui.NewTesterWith(a.sessionView, 1060, 700, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
			if tab1.effectiveAudioAudible() {
				t.Fatalf("%s: expected background tab1 muted before clicking speaker button", preset)
			}
			if err := st.Click("后台自动静音（点击可保持后台出声）"); err != nil {
				t.Fatalf("%s: click background tab speaker button: %v", preset, err)
			}
			if !tab1.effectiveAudioAudible() || player1.isMuted() {
				t.Fatalf("%s: expected background tab1 audible after clicking speaker button", preset)
			}

			// Keyboard shortcut Ctrl+Tab cycles tab2 -> tab1.
			if !tab2.tryHandleTabNavigationKeyEvent(ui.InputEvent{
				Kind: ui.InputKeyDown,
				Key:  ui.KeyTab,
				Mods: ui.Ctrl,
			}) {
				t.Fatalf("%s: expected Ctrl+Tab to be handled as tab switch", preset)
			}
			if a.session != tab1 {
				t.Fatalf("%s: active session after Ctrl+Tab = %v, want tab1", preset, a.session)
			}
		})
	}
}
