package main

import (
	"encoding/json"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"syngnat.top/deskpeer/internal/display"
	"syngnat.top/deskpeer/internal/input"
	"syngnat.top/deskpeer/internal/protocol"
)

func TestDirectDisplayFastPathBypassesWindowInvalidateAndRespectsOcclusion(t *testing.T) {
	setupSettingsTestLocale(t, "en")
	isolateThemeHooksForTest(t)
	a, _ := makeTestAppWithUpdateQueue(t, appearanceLight)

	mockPres := display.NewMockPresenter()
	if err := mockPres.Init(1, 1920, 1080, true); err != nil {
		t.Fatalf("mockPres.Init: %v", err)
	}
	mockPres.SetVisible(true)

	var invalidates atomic.Int32
	cs := &controllerSession{
		app:         a,
		id:          "sess-fastpath-test",
		permissions: protocol.AllPermissions(),
		done:        make(chan struct{}),
	}
	cs.firstFrameReady.Store(true)
	cs.remoteVideoWidth.Store(1920)
	cs.remoteVideoHeight.Store(1080)
	cs.videoPresent.invalidateFn = func() { invalidates.Add(1) }
	cs.presenterBridge.presenter = mockPres
	cs.presenterBridge.visible = true
	cs.presenterBridge.needsPresent = false
	a.session = cs

	var firstSurf *fakeDecodedSurface
	for i := 1; i <= 5; i++ {
		surf := &fakeDecodedSurface{id: i}
		if i == 1 {
			firstSurf = surf
		}
		df := &decodedVideoFrame{
			nativeSurface: surf,
			onRecycle:     surf.Release,
			sourceWidth:   1920,
			sourceHeight:  1080,
		}
		if !cs.tryPresentNativeFastPath(df, "") {
			t.Fatalf("frame %d: expected tryPresentNativeFastPath to succeed directly", i)
		}
	}

	if got := invalidates.Load(); got != 0 {
		t.Fatalf("direct fast path triggered %d window Invalidates, want 0", got)
	}
	if got := cs.renderedFrameCount.Load(); got != 5 {
		t.Fatalf("renderedFrameCount = %d, want 5", got)
	}
	if got := mockPres.Stats().PresentedFrames; got != 5 {
		t.Fatalf("presenter PresentedFrames = %d, want 5", got)
	}
	if !firstSurf.released.Load() {
		t.Fatal("expected retired frame #1 surface to be released after newer frames presented")
	}

	// Occlusion (popover or file drag-over) must disable fast path so MyGo renders overlays cleanly.
	cs.fileDragOver.Store(true)
	occSurf := &fakeDecodedSurface{id: 99}
	occDF := &decodedVideoFrame{nativeSurface: occSurf, onRecycle: occSurf.Release, sourceWidth: 1920, sourceHeight: 1080}
	if cs.tryPresentNativeFastPath(occDF, "") {
		t.Fatal("expected fast path to bail out while occluded by fileDragOver")
	}
	cs.fileDragOver.Store(false)

	// Resolution change must bail out so commitPendingVideoFrame can update aspect ratio.
	resSurf := &fakeDecodedSurface{id: 100}
	resDF := &decodedVideoFrame{nativeSurface: resSurf, onRecycle: resSurf.Release, sourceWidth: 2560, sourceHeight: 1440}
	if cs.tryPresentNativeFastPath(resDF, "") {
		t.Fatal("expected fast path to bail out on resolution change")
	}
}

func TestQueuePointerMoveLeadingEdgeImmediateAndFastMarshal(t *testing.T) {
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

	// First move after idle dispatches promptly via non-blocking pointerSendLoop.
	cs.queuePointerMove(0.25, 0.75)
	deadline := time.Now().Add(200 * time.Millisecond)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(sent)
		mu.Unlock()
		if n >= 1 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	mu.Lock()
	afterFirst := len(sent)
	mu.Unlock()
	if afterFirst != 1 {
		t.Fatalf("expected prompt leading-edge send on first move, got %d events", afterFirst)
	}

	// Rapid follow-up moves inside cadence window coalesce to trailing edge.
	cs.queuePointerMove(0.30, 0.75)
	cs.queuePointerMove(0.35, 0.80)
	deadline = time.Now().Add(200 * time.Millisecond)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(sent)
		mu.Unlock()
		if n >= 2 {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	mu.Lock()
	if len(sent) < 2 || sent[len(sent)-1].X != 0.35 || sent[len(sent)-1].Y != 0.80 {
		t.Fatalf("expected coalesced trailing move (0.35, 0.80), got %+v", sent)
	}
	mu.Unlock()

	// Verify fast mouse/move JSON serializer round-trips cleanly.
	ev := input.Event{Type: "mouse", Action: "move", X: 0.123456, Y: 0.987654, Seq: 42}
	raw, err := marshalInputEvent(ev)
	if err != nil {
		t.Fatalf("marshalInputEvent: %v", err)
	}
	var decoded input.Event
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("json.Unmarshal(%q): %v", string(raw), err)
	}
	if decoded.Type != "mouse" || decoded.Action != "move" || decoded.Seq != 42 || decoded.X != 0.123456 || decoded.Y != 0.987654 {
		t.Fatalf("decoded = %+v, want %+v", decoded, ev)
	}
}
