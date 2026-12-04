package main

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/pion/webrtc/v4"

	uin4 "syngnat.top/deskpeer/cmd/deskpeer/ui_n4"
	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/input"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/session"
)

func newConnectedSessionChannels(t *testing.T) (session.Channels, <-chan protocol.ControlMessage, <-chan input.Event) {
	t.Helper()
	pc1, err := webrtc.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatalf("NewPeerConnection pc1: %v", err)
	}
	pc2, err := webrtc.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		pc1.Close()
		t.Fatalf("NewPeerConnection pc2: %v", err)
	}
	t.Cleanup(func() {
		_ = pc1.Close()
		_ = pc2.Close()
	})

	ctrlMsgs := make(chan protocol.ControlMessage, 16)
	inputMsgs := make(chan input.Event, 32)
	ctrlOpen := make(chan struct{}, 1)
	inputOpen := make(chan struct{}, 1)

	ctrlDC, err := pc1.CreateDataChannel(protocol.DataChannelControl, nil)
	if err != nil {
		t.Fatalf("CreateDataChannel control: %v", err)
	}
	ctrlDC.OnOpen(func() {
		select {
		case ctrlOpen <- struct{}{}:
		default:
		}
	})
	inputDC, err := pc1.CreateDataChannel(protocol.DataChannelInput, nil)
	if err != nil {
		t.Fatalf("CreateDataChannel input: %v", err)
	}
	inputDC.OnOpen(func() {
		select {
		case inputOpen <- struct{}{}:
		default:
		}
	})

	pc2.OnDataChannel(func(dc *webrtc.DataChannel) {
		switch dc.Label() {
		case protocol.DataChannelControl:
			dc.OnMessage(func(msg webrtc.DataChannelMessage) {
				var cm protocol.ControlMessage
				if err := json.Unmarshal(msg.Data, &cm); err == nil {
					ctrlMsgs <- cm
				}
			})
		case protocol.DataChannelInput:
			dc.OnMessage(func(msg webrtc.DataChannelMessage) {
				var ev input.Event
				if err := json.Unmarshal(msg.Data, &ev); err == nil {
					inputMsgs <- ev
				}
			})
		}
	})

	offer, err := pc1.CreateOffer(nil)
	if err != nil {
		t.Fatalf("CreateOffer: %v", err)
	}
	gather1 := webrtc.GatheringCompletePromise(pc1)
	if err := pc1.SetLocalDescription(offer); err != nil {
		t.Fatalf("pc1.SetLocalDescription: %v", err)
	}
	<-gather1
	if err := pc2.SetRemoteDescription(*pc1.LocalDescription()); err != nil {
		t.Fatalf("pc2.SetRemoteDescription: %v", err)
	}
	answer, err := pc2.CreateAnswer(nil)
	if err != nil {
		t.Fatalf("CreateAnswer: %v", err)
	}
	gather2 := webrtc.GatheringCompletePromise(pc2)
	if err := pc2.SetLocalDescription(answer); err != nil {
		t.Fatalf("pc2.SetLocalDescription: %v", err)
	}
	<-gather2
	if err := pc1.SetRemoteDescription(*pc2.LocalDescription()); err != nil {
		t.Fatalf("pc1.SetRemoteDescription: %v", err)
	}

	timeout := time.After(5 * time.Second)
	for _, ch := range []chan struct{}{ctrlOpen, inputOpen} {
		select {
		case <-ch:
		case <-timeout:
			t.Fatal("timed out waiting for data channels to open")
		}
	}

	return session.Channels{Control: ctrlDC, Input: inputDC}, ctrlMsgs, inputMsgs
}

func TestRemoteSystemActionHintByPlatform(t *testing.T) {
	if got := remoteSystemActionHint("windows", protocol.SystemActionShowAllWindows); got != "Win+Tab" {
		t.Fatalf("windows all windows hint = %q, want Win+Tab", got)
	}
	if got := remoteSystemActionHint("windows", protocol.SystemActionShowDesktop); got != "Win+D" {
		t.Fatalf("windows show desktop hint = %q, want Win+D", got)
	}
	if got := remoteSystemActionHint("darwin", protocol.SystemActionShowAllWindows); got != "⌃↑" {
		t.Fatalf("darwin all windows hint = %q, want ⌃↑", got)
	}
	if got := remoteSystemActionHint("darwin", protocol.SystemActionShowDesktop); got != "F11" {
		t.Fatalf("darwin show desktop hint = %q, want F11", got)
	}
	if got := remoteSystemActionHint("linux", protocol.SystemActionShowAllWindows); got != "Super" {
		t.Fatalf("linux all windows hint = %q, want Super", got)
	}
	if got := remoteSystemActionHint("linux", protocol.SystemActionShowDesktop); got != "Super+D" {
		t.Fatalf("linux show desktop hint = %q, want Super+D", got)
	}
}

func TestTriggerRemoteSystemActionUsesControlWhenAdvertisedAndFallsBackToKeys(t *testing.T) {
	channels, ctrlMsgs, inputMsgs := newConnectedSessionChannels(t)
	cs := &controllerSession{
		targetPlatform: "windows",
		permissions:    protocol.AllPermissions(),
		channels:       channels,
		inputReady:     true,
	}

	// 1. Legacy agent (no SystemActions advertised) -> falls back to Windows key sequence.
	if !cs.triggerRemoteSystemAction(protocol.SystemActionShowAllWindows) {
		t.Fatal("expected fallback ShowAllWindows to succeed")
	}
	var gotEvents []input.Event
	for i := 0; i < 4; i++ {
		select {
		case ev := <-inputMsgs:
			gotEvents = append(gotEvents, ev)
		case <-time.After(3 * time.Second):
			t.Fatalf("timed out waiting for fallback input event %d", i)
		}
	}
	wantWinTab, _ := input.SystemActionKeySequence("windows", protocol.SystemActionShowAllWindows)
	if !reflect.DeepEqual(gotEvents, wantWinTab) {
		t.Fatalf("fallback input events = %#v, want %#v", gotEvents, wantWinTab)
	}

	// 2. New agent advertises SystemActions via ControlPermissions -> sends ControlSystemAction.
	perms := protocol.AllPermissions()
	rawPerm, err := json.Marshal(protocol.ControlMessage{
		Type:          protocol.ControlPermissions,
		Permissions:   &perms,
		SystemActions: protocol.SupportedSystemActions(),
	})
	if err != nil {
		t.Fatal(err)
	}
	cs.handleControl(rawPerm)
	if !cs.supportsRemoteSystemAction(protocol.SystemActionShowDesktop) {
		t.Fatal("expected ControlPermissions to register supported system actions")
	}

	if !cs.triggerRemoteSystemAction(protocol.SystemActionShowDesktop) {
		t.Fatal("expected ControlSystemAction ShowDesktop to succeed")
	}
	select {
	case msg := <-ctrlMsgs:
		if msg.Type != protocol.ControlSystemAction || msg.Action != protocol.SystemActionShowDesktop {
			t.Fatalf("control msg = %#v, want system.action show_desktop", msg)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for ControlSystemAction message")
	}

	// 3. Keyboard permission off -> blocked cleanly.
	cs.setPermissions(protocol.Permissions{Screen: true, Mouse: true, Keyboard: false})
	if cs.triggerRemoteSystemAction(protocol.SystemActionShowAllWindows) {
		t.Fatal("expected system action blocked when keyboard permission is false")
	}
}

func TestN4SessionActionsPopoverTriggersAndRespectsKeyboardPermission(t *testing.T) {
	allWindowsCalls := 0
	showDesktopCalls := 0
	keyboardAllowed := true

	render := func(c *ui.Context) {
		uin4.RenderSessionWindow(c, uibridge.SessionState{
			Dark:            true,
			DeviceName:      "Office-Win11",
			Connected:       true,
			HasVideoFrame:   true,
			KeyboardAllowed: keyboardAllowed,
			OpenPopover:     "actions",
		}, uibridge.SessionActions{
			SendShowAllWindows: func() { allWindowsCalls++ },
			SendShowDesktop:    func() { showDesktopCalls++ },
		}, nil)
	}

	tt := ui.NewTester(render, 1200, 720)
	if err := tt.Click("Show All Windows"); err != nil {
		t.Fatalf("click N4 Show All Windows: %v", err)
	}
	if err := tt.Click("Show Desktop"); err != nil {
		t.Fatalf("click N4 Show Desktop: %v", err)
	}
	if allWindowsCalls != 1 || showDesktopCalls != 1 {
		t.Fatalf("callbacks = (allWindows:%d, showDesktop:%d), want (1, 1)", allWindowsCalls, showDesktopCalls)
	}

	keyboardAllowed = false
	tt.Frame()
	_ = tt.Click("Show All Windows")
	_ = tt.Click("Show Desktop")
	if allWindowsCalls != 1 || showDesktopCalls != 1 {
		t.Fatalf("disabled buttons should not fire callbacks, got (allWindows:%d, showDesktop:%d)", allWindowsCalls, showDesktopCalls)
	}
}
