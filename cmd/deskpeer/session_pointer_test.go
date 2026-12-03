package main

import (
	"encoding/json"
	"image"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/pion/webrtc/v4"

	"syngnat.top/deskpeer/internal/input"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/session"
)

func newLoopbackPointerChannels(t *testing.T) (sender *webrtc.DataChannel, receiver <-chan input.Event, cleanup func()) {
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

	ordered := true
	dc1, err := pc1.CreateDataChannel(protocol.DataChannelPointer, &webrtc.DataChannelInit{Ordered: &ordered})
	if err != nil {
		pc1.Close()
		pc2.Close()
		t.Fatalf("CreateDataChannel: %v", err)
	}

	openCh := make(chan struct{})
	var openOnce sync.Once
	dc1.OnOpen(func() {
		openOnce.Do(func() { close(openCh) })
	})

	events := make(chan input.Event, 64)
	pc2.OnDataChannel(func(dc *webrtc.DataChannel) {
		dc.OnMessage(func(msg webrtc.DataChannelMessage) {
			var ev input.Event
			if err := json.Unmarshal(msg.Data, &ev); err == nil {
				select {
				case events <- ev:
				default:
				}
			}
		})
	})

	offer, err := pc1.CreateOffer(nil)
	if err != nil {
		pc1.Close()
		pc2.Close()
		t.Fatalf("CreateOffer: %v", err)
	}
	if err := pc1.SetLocalDescription(offer); err != nil {
		pc1.Close()
		pc2.Close()
		t.Fatalf("pc1 SetLocalDescription: %v", err)
	}
	<-webrtc.GatheringCompletePromise(pc1)

	if err := pc2.SetRemoteDescription(*pc1.LocalDescription()); err != nil {
		pc1.Close()
		pc2.Close()
		t.Fatalf("pc2 SetRemoteDescription: %v", err)
	}
	answer, err := pc2.CreateAnswer(nil)
	if err != nil {
		pc1.Close()
		pc2.Close()
		t.Fatalf("CreateAnswer: %v", err)
	}
	if err := pc2.SetLocalDescription(answer); err != nil {
		pc1.Close()
		pc2.Close()
		t.Fatalf("pc2 SetLocalDescription: %v", err)
	}
	<-webrtc.GatheringCompletePromise(pc2)

	if err := pc1.SetRemoteDescription(*pc2.LocalDescription()); err != nil {
		pc1.Close()
		pc2.Close()
		t.Fatalf("pc1 SetRemoteDescription: %v", err)
	}

	select {
	case <-openCh:
	case <-time.After(5 * time.Second):
		pc1.Close()
		pc2.Close()
		t.Fatal("loopback DataChannel did not open")
	}

	return dc1, events, func() {
		_ = dc1.Close()
		_ = pc1.Close()
		_ = pc2.Close()
	}
}

func TestPointerSendLoopCoalescesAndOrdersMonotonicSeq(t *testing.T) {
	dc, events, cleanup := newLoopbackPointerChannels(t)
	defer cleanup()

	done := make(chan struct{})
	defer close(done)

	cs := &controllerSession{
		permissions:  protocol.AllPermissions(),
		channels:     session.Channels{Pointer: dc, Input: dc},
		inputReady:   true,
		pointerReady: true,
		done:         done,
	}

	// Rapid burst of moves should send immediately and coalesce intermediate moves
	// while keeping strictly monotonic sequence numbers.
	for i := 1; i <= 20; i++ {
		cs.queuePointerMove(float64(i)/20.0, float64(i)/40.0)
	}

	var received []input.Event
	deadline := time.After(2 * time.Second)
	for {
		select {
		case ev := <-events:
			received = append(received, ev)
			if ev.X == 1.0 && ev.Y == 0.5 {
				goto verify
			}
		case <-deadline:
			t.Fatalf("timed out waiting for final coalesced move; received=%d last=%+v", len(received), received)
		}
	}

verify:
	if len(received) == 0 {
		t.Fatal("expected at least one pointer event")
	}
	if len(received) >= 20 {
		t.Fatalf("expected burst coalescing (<20 events), got %d", len(received))
	}
	last := received[len(received)-1]
	if last.X != 1.0 || last.Y != 0.5 {
		t.Fatalf("final event = %+v, want (1.0, 0.5)", last)
	}
	var prevSeq uint64
	for i, ev := range received {
		if ev.Seq <= prevSeq {
			t.Fatalf("received[%d].Seq = %d <= prevSeq %d", i, ev.Seq, prevSeq)
		}
		prevSeq = ev.Seq
	}
}

func TestSyncedNativeCursorShapeAndFallbackMode(t *testing.T) {
	setupSettingsTestLocale(t, "en")

	pc, err := webrtc.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatalf("NewPeerConnection: %v", err)
	}
	defer pc.Close()
	dc, err := pc.CreateDataChannel(protocol.DataChannelInput, nil)
	if err != nil {
		t.Fatalf("CreateDataChannel: %v", err)
	}

	cs := &controllerSession{
		bitmap:            ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 1920, 1080))),
		monitors:          []protocol.MonitorInfo{{ID: 0, Name: "Display 1", Width: 1920, Height: 1080, RefreshRate: 60, Primary: true}},
		selectedMonitor:   0,
		videoCodecChoices: []protocol.VideoCodec{protocol.VideoCodecAuto, protocol.VideoCodecVP8},
		permissions:       protocol.AllPermissions(),
		channels:          session.Channels{Input: dc},
		inputReady:        true,
	}
	cs.firstFrameReady.Store(true)
	cs.applyMonitorDefaults(cs.monitors[0])
	a := &app{session: cs}
	cs.app = a

	tt := ui.NewTester(func(c *ui.Context) {
		a.sessionView(c)
	}, 1280, 800)

	// Legacy / non-Windows agent (HideRemoteCursor=false): hides local cursor.
	statusFallback, err := json.Marshal(protocol.ControlMessage{
		Type:  protocol.ControlVideoStatus,
		Video: &protocol.VideoSettings{FPS: 60, Width: 1920, Height: 1080, HideRemoteCursor: false},
	})
	if err != nil {
		t.Fatal(err)
	}
	cs.handleControl(statusFallback)
	tt.Frame()
	tt.Move(640, 450)
	if got := tt.Cursor(); got != ui.CursorNone {
		t.Fatalf("legacy HideRemoteCursor=false cursor = %v, want ui.CursorNone", got)
	}

	// Windows host with HideRemoteCursor=true: renders native synced cursor shape.
	statusHidden, err := json.Marshal(protocol.ControlMessage{
		Type:  protocol.ControlVideoStatus,
		Video: &protocol.VideoSettings{FPS: 60, Width: 1920, Height: 1080, HideRemoteCursor: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	cs.handleControl(statusHidden)
	tt.Frame()
	tt.Move(641, 450)
	if got := tt.Cursor(); got != ui.CursorDefault {
		t.Fatalf("HideRemoteCursor=true default cursor = %v, want ui.CursorDefault", got)
	}

	for token, want := range map[string]ui.Cursor{
		input.CursorText:       ui.CursorText,
		input.CursorPointer:    ui.CursorPointer,
		input.CursorResizeNWSE: ui.CursorResizeNWSE,
		input.CursorNone:       ui.CursorNone,
	} {
		msg, err := json.Marshal(protocol.ControlMessage{Type: protocol.ControlCursor, Cursor: token})
		if err != nil {
			t.Fatal(err)
		}
		cs.handleControl(msg)
		tt.Frame()
		tt.Move(642, 450)
		if got := tt.Cursor(); got != want {
			t.Fatalf("ControlCursor(%q) rendered %v, want %v", token, got, want)
		}
	}
}
