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

func TestPointerMoveCadenceAdaptiveAndFallback(t *testing.T) {
	if got := pointerMoveCadence(true, 60); got != 8*time.Millisecond {
		t.Fatalf("pointer 60fps cadence = %s, want 8ms", got)
	}
	if got := pointerMoveCadence(true, 90); got != 4*time.Millisecond {
		t.Fatalf("pointer 90fps cadence = %s, want 4ms", got)
	}
	if got := pointerMoveCadence(true, 120); got != 4*time.Millisecond {
		t.Fatalf("pointer 120fps cadence = %s, want 4ms", got)
	}
	if got := pointerMoveCadence(false, 60); got != 16*time.Millisecond {
		t.Fatalf("reliable Input fallback 60fps cadence = %s, want 16ms", got)
	}
	if got := pointerMoveCadence(false, 120); got != 16*time.Millisecond {
		t.Fatalf("reliable Input fallback 120fps cadence = %s, want 16ms", got)
	}
}

func TestPointerMoveDeduplicatesSameRemotePixel(t *testing.T) {
	if !sameRemotePointerPixel(0.5000, 0.5000, 0.5001, 0.5001, 1920, 1080) {
		t.Fatal("expected sub-pixel jitter within same 1080p pixel to deduplicate")
	}
	if sameRemotePointerPixel(0.5000, 0.5000, 0.5020, 0.5000, 1920, 1080) {
		t.Fatal("expected multi-pixel move not to deduplicate")
	}

	done := make(chan struct{})
	defer close(done)
	var mu sync.Mutex
	var sent []input.Event
	cs := &controllerSession{
		permissions: protocol.AllPermissions(),
		done:        done,
		inputSender: func(ev input.Event) {
			mu.Lock()
			sent = append(sent, ev)
			mu.Unlock()
		},
	}
	cs.remoteVideoWidth.Store(1920)
	cs.remoteVideoHeight.Store(1080)

	cs.queuePointerMove(0.5000, 0.5000)
	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(sent)
		mu.Unlock()
		if n == 1 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	// Sub-pixel jitter on same remote pixel (960, 540) must NOT emit another move.
	cs.queuePointerMove(0.50005, 0.50005)
	time.Sleep(25 * time.Millisecond)
	mu.Lock()
	afterDup := len(sent)
	mu.Unlock()
	if afterDup != 1 {
		t.Fatalf("sub-pixel duplicate sent %d events, want 1", afterDup)
	}

	// Genuine move to a distinct pixel must emit.
	cs.queuePointerMove(0.5100, 0.5000)
	deadline = time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(sent)
		mu.Unlock()
		if n >= 2 {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("expected distinct pixel move to emit")
}

func TestPointerHotPathIsLockFreeOfSessionMutex(t *testing.T) {
	dc, _, cleanup := newLoopbackPointerChannels(t)
	defer cleanup()

	done := make(chan struct{})
	defer close(done)
	cs := &controllerSession{
		permissions: protocol.AllPermissions(),
		channels:    session.Channels{Pointer: dc, Input: dc},
		done:        done,
	}
	cs.bindAtomicInputChannels()
	cs.setInputReady(true)
	cs.setPointerReady(true)
	cs.firstFrameReady.Store(true)
	cs.remoteCursorHiddenAtomic.Store(true)
	cs.remoteCursorUIAtomic.Store(int32(ui.CursorPointer))
	cs.remoteCursorBound.Store(true)

	// Hold cs.mu across all hot-path operations; any cs.mu.Lock() would deadlock.
	cs.mu.Lock()
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		if !cs.inputChannelOpen() {
			t.Error("inputChannelOpen() = false")
		}
		ch, usePtr := cs.pointerMoveChannel()
		if ch != dc || !usePtr {
			t.Errorf("pointerMoveChannel = (%v, %v), want (dc, true)", ch, usePtr)
		}
		cur, ok := cs.activePointerCursor()
		if !ok || cur != ui.CursorPointer {
			t.Errorf("activePointerCursor = (%v, %v), want (CursorPointer, true)", cur, ok)
		}
		cs.queuePointerMove(0.25, 0.75)
	}()
	select {
	case <-finished:
		cs.mu.Unlock()
	case <-time.After(time.Second):
		cs.mu.Unlock()
		t.Fatal("pointer hot path deadlocked on cs.mu")
	}
}

func TestOrderedAsyncInputPreservesFIFOOffUIThread(t *testing.T) {
	dc, events, cleanup := newLoopbackPointerChannels(t)
	defer cleanup()

	done := make(chan struct{})
	defer close(done)
	cs := &controllerSession{
		permissions: protocol.AllPermissions(),
		channels:    session.Channels{Pointer: dc, Input: dc},
		done:        done,
	}
	cs.bindAtomicInputChannels()
	cs.setInputReady(true)

	want := []input.Event{
		{Type: "mouse", Action: "down", X: 0.4, Y: 0.5, Button: "left"},
		{Type: "key", Action: "down", Key: "a"},
		{Type: "key", Action: "up", Key: "a"},
		{Type: "mouse", Action: "up", X: 0.4, Y: 0.5, Button: "left"},
	}
	for _, ev := range want {
		cs.sendInput(ev)
	}
	for i, w := range want {
		select {
		case got := <-events:
			if got.Type != w.Type || got.Action != w.Action || got.Key != w.Key || got.Button != w.Button {
				t.Fatalf("event[%d] = %+v, want %+v", i, got, w)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for ordered input event %d", i)
		}
	}
}

func TestControlCursorSuppressesNoOpRedraws(t *testing.T) {
	redraws := 0
	cs := &controllerSession{
		remoteCursorHidden: true,
	}
	cs.remoteCursorHiddenAtomic.Store(true)
	cs.remoteCursorBound.Store(true)
	cs.videoPresent.invalidateFn = func() {
		redraws++
		// Simulate UI consuming the invalidation so subsequent real changes can trigger again.
		cs.videoPresent.redrawQueued.Store(false)
	}

	sendCursor := func(shape string) {
		raw, _ := json.Marshal(protocol.ControlMessage{Type: protocol.ControlCursor, Cursor: shape})
		cs.handleControl(raw)
	}
	// "" and "default" both map to ui.CursorDefault: must NOT trigger a redraw.
	sendCursor("default")
	if redraws != 0 {
		t.Fatalf("no-op default cursor caused %d redraws, want 0", redraws)
	}
	// Changing to text triggers 1 redraw; duplicate text triggers 0 more.
	sendCursor(input.CursorText)
	sendCursor(input.CursorText)
	if redraws != 1 {
		t.Fatalf("text cursor redraws = %d, want 1", redraws)
	}
}

func TestOrderedInputQueueNeverDropsReleaseEventsUnderSaturation(t *testing.T) {
	// Case 1: 260 wheel events + down + release events -> wheels coalesce/evict,
	// release events (key/up, mouse/up) are NEVER dropped and stay in FIFO order.
	var q orderedInputQueue
	for i := 0; i < 260; i++ {
		q.push(input.Event{Type: "mouse", Action: "wheel", Delta: 10})
	}
	if !q.push(input.Event{Type: "key", Action: "down", Key: "shift"}) {
		t.Fatal("expected key/down to evict stateless wheel when queue is full of wheels")
	}
	if !q.push(input.Event{Type: "key", Action: "up", Key: "shift"}) {
		t.Fatal("expected key/up to be accepted under wheel saturation")
	}
	if !q.push(input.Event{Type: "mouse", Action: "up", Button: "left"}) {
		t.Fatal("expected mouse/up to be accepted under wheel saturation")
	}
	var gotReleases []string
	for {
		ev, ok := q.pop()
		if !ok {
			break
		}
		if ev.Action == "up" {
			gotReleases = append(gotReleases, ev.Type+"/"+ev.Key+ev.Button)
		}
	}
	if len(gotReleases) != 2 || gotReleases[0] != "key/shift" || gotReleases[1] != "mouse/left" {
		t.Fatalf("releases after wheel saturation = %v, want [key/shift mouse/left]", gotReleases)
	}

	// Case 2: Saturate beyond softCap (256) with non-wheel key/down events, then
	// push key/up + mouse/up; both releases MUST be preserved above softCap up to hardCap.
	for i := 0; i < orderedInputQueueSoftCap+40; i++ {
		q.push(input.Event{Type: "key", Action: "down", Key: "a"})
	}
	if !q.push(input.Event{Type: "key", Action: "up", Key: "a"}) {
		t.Fatal("key/up dropped when queue exceeded softCap")
	}
	if !q.push(input.Event{Type: "mouse", Action: "up", Button: "right"}) {
		t.Fatal("mouse/up dropped when queue exceeded softCap")
	}
	gotReleases = nil
	for {
		ev, ok := q.pop()
		if !ok {
			break
		}
		if ev.Action == "up" {
			gotReleases = append(gotReleases, ev.Type+"/"+ev.Key+ev.Button)
		}
	}
	if len(gotReleases) != 2 || gotReleases[0] != "key/a" || gotReleases[1] != "mouse/right" {
		t.Fatalf("releases after non-wheel saturation = %v, want [key/a mouse/right]", gotReleases)
	}
}
