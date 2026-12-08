package main

import (
	"context"
	"errors"
	"image"
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/pion/rtp"

	"syngnat.top/deskpeer/internal/display"
	"syngnat.top/deskpeer/internal/input"
	"syngnat.top/deskpeer/internal/media"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/videostream"
)

type customPixelSurfaceStub struct {
	w, h    int
	fmt     media.PixelFormat
	planes  [][]byte
	strides []int
}

func (s *customPixelSurfaceStub) Size() (int, int)              { return s.w, s.h }
func (s *customPixelSurfaceStub) Format() media.PixelFormat     { return s.fmt }
func (s *customPixelSurfaceStub) Timestamp() time.Duration      { return 0 }
func (s *customPixelSurfaceStub) DirtyRects() []media.DirtyRect { return nil }
func (s *customPixelSurfaceStub) NativeHandle() uintptr         { return 0xBEEF }
func (s *customPixelSurfaceStub) TextureHandle() uintptr        { return 0xBEEF }
func (s *customPixelSurfaceStub) CPUPlanes() ([][]byte, []int, bool) {
	return s.planes, s.strides, true
}
func (s *customPixelSurfaceStub) Release() {}

func TestNativePresenterLazyAllocAndBorderlessFullscreen(t *testing.T) {
	origFactory := newVideoPresenterFn
	t.Cleanup(func() { newVideoPresenterFn = origFactory })

	var allocCount atomic.Int32
	newVideoPresenterFn = func() display.VideoPresenter {
		allocCount.Add(1)
		return display.NewMockPresenter()
	}

	a := &app{}
	cs := &controllerSession{
		app:    a,
		id:     "sess-lazy-vp9",
		bitmap: ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 16, 16))),
	}
	cs.activeTab.Store(true)
	stageRect := ui.Rect{X: 0, Y: 0, W: 800, H: 600}

	// 1. Connecting screen (firstFrameReady == false, presented == nil): must never allocate presenter.
	if cs.nativeStageDrawHook(stageRect, stageRect, 1920, 1080, 1.0, sessionFitContain, 0.5, 0.5) {
		t.Fatal("expected nativeStageDrawHook == false during connecting screen")
	}
	if allocCount.Load() != 0 || cs.presenterBridge.presenter != nil {
		t.Fatalf("connecting screen allocated presenter: allocCount=%d presenter=%v", allocCount.Load(), cs.presenterBridge.presenter)
	}

	// 2. VP8/VP9/FFmpeg-AV1 frame (nativeSurface == nil): must never allocate or show presenter.
	cs.firstFrameReady.Store(true)
	swFrame := &decodedVideoFrame{
		rgba:         image.NewRGBA(image.Rect(0, 0, 16, 16)),
		sourceWidth:  1920,
		sourceHeight: 1080,
	}
	cs.videoPresent.mu.Lock()
	cs.videoPresent.presented = swFrame
	cs.videoPresent.mu.Unlock()

	if cs.nativePresentFrameHook(swFrame) {
		t.Fatal("expected nativePresentFrameHook == false for software/FFmpeg frame")
	}
	if cs.nativeStageDrawHook(stageRect, stageRect, 1920, 1080, 1.0, sessionFitContain, 0.5, 0.5) {
		t.Fatal("expected nativeStageDrawHook == false for software/FFmpeg frame")
	}
	if allocCount.Load() != 0 || cs.presenterBridge.presenter != nil {
		t.Fatalf("VP8/VP9/FFmpeg-AV1 session allocated native presenter: allocCount=%d", allocCount.Load())
	}
	if cs.directDisplayActive() {
		t.Fatal("expected directDisplayActive() == false for software/FFmpeg frame")
	}

	// 3. P2-17: Borderless fullscreen (fullscreenChromeHidden=true, fullscreenChromePeek=false) is NOT occluded.
	a.fullscreenChromeHidden = true
	a.fullscreenChromePeek = false
	if isVideoStageOccluded(cs) {
		t.Fatal("expected borderless fullscreen (fullscreenChromeHidden=true, peek=false) NOT to occlude Direct-to-Display")
	}
	a.fullscreenChromePeek = true
	if !isVideoStageOccluded(cs) {
		t.Fatal("expected fullscreenChromePeek=true to occlude Direct-to-Display")
	}
}

func TestNativePresenterImmediatelyHiddenOnModeSwitchesAndRenderGuards(t *testing.T) {
	setupSettingsTestLocale(t, "en")
	isolateThemeHooksForTest(t)

	newActiveSession := func(id string) (*app, *controllerSession, *display.MockPresenter) {
		mockP := display.NewMockPresenter()
		if err := mockP.Init(0x1234, 1280, 720, true); err != nil {
			t.Fatal(err)
		}
		mockP.SetVisible(true)
		a := newSettingsTestApp(appearanceLight)
		cs := &controllerSession{
			app:        a,
			id:         id,
			targetName: "Host-PC",
			bitmap:     ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 16, 16))),
			permissions: protocol.Permissions{
				Screen:   true,
				Mouse:    true,
				Keyboard: true,
				Files:    true,
				Terminal: true,
			},
			done: make(chan struct{}),
		}
		cs.activeTab.Store(true)
		cs.firstFrameReady.Store(true)
		cs.mediaConnected.Store(true)
		cs.presenterBridge.presenter = mockP
		cs.presenterBridge.initAttempted = true
		cs.presenterBridge.visible = true
		cs.presenterBridge.directActive.Store(true)
		a.session = cs
		return a, cs, mockP
	}

	// 1. toggleFileManager (opening) hides active presenter immediately.
	_, cs1, p1 := newActiveSession("s-files-toggle")
	cs1.toggleFileManager()
	if p1.Visible() || cs1.directDisplayActive() {
		t.Fatalf("toggleFileManager did not hide presenter: visible=%v direct=%v", p1.Visible(), cs1.directDisplayActive())
	}

	// 2. enableFilesMode hides active presenter immediately.
	_, cs2, p2 := newActiveSession("s-files-mode")
	cs2.enableFilesMode()
	if p2.Visible() || cs2.directDisplayActive() {
		t.Fatalf("enableFilesMode did not hide presenter: visible=%v direct=%v", p2.Visible(), cs2.directDisplayActive())
	}

	// 3. handleTerminalModeControl hides active presenter immediately.
	_, cs3, p3 := newActiveSession("s-term-mode")
	enabled := true
	cs3.handleTerminalModeControl(protocol.ControlMessage{Type: protocol.ControlTerminalMode, Enabled: &enabled})
	if p3.Visible() || cs3.directDisplayActive() {
		t.Fatalf("handleTerminalModeControl did not hide presenter: visible=%v direct=%v", p3.Visible(), cs3.directDisplayActive())
	}

	// 4. handleAgentModeControl hides active presenter immediately.
	_, cs4, p4 := newActiveSession("s-agent-mode")
	cs4.handleAgentModeControl(protocol.ControlMessage{Type: protocol.ControlAgentMode, Enabled: &enabled})
	if p4.Visible() || cs4.directDisplayActive() {
		t.Fatalf("handleAgentModeControl did not hide presenter: visible=%v direct=%v", p4.Visible(), cs4.directDisplayActive())
	}

	// 5. Top-level renderN4SessionView and sessionView guards hide presenter when occluded.
	a5, cs5, p5 := newActiveSession("s-n4-guard")
	a5.accountPrefs.ThemePreset = PresetIDN4
	cs5.ensureFileManager().open.Store(true)
	_ = ui.NewTesterWith(a5.renderN4SessionView, 1280, 800, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true},
	})
	if p5.Visible() || cs5.directDisplayActive() {
		t.Fatalf("renderN4SessionView top-level guard did not hide presenter: visible=%v direct=%v", p5.Visible(), cs5.directDisplayActive())
	}

	a6, cs6, p6 := newActiveSession("s-12t-guard")
	a6.accountPrefs.ThemePreset = PresetID12T
	cs6.ensureFileManager().open.Store(true)
	_ = ui.NewTesterWith(a6.sessionView, 1280, 800, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true},
	})
	if p6.Visible() || cs6.directDisplayActive() {
		t.Fatalf("sessionView top-level guard did not hide presenter: visible=%v direct=%v", p6.Visible(), cs6.directDisplayActive())
	}
}

func TestPopulateFrameFromDecodedSurfaceY444AndAYUV(t *testing.T) {
	// 3x2 frame with padded strides:
	// Pixel (0,0): BT.709 limited white  (Y=235, U=128, V=128) -> (255, 255, 255, 255)
	// Pixel (1,0): BT.709 limited black  (Y=16,  U=128, V=128) -> (0, 0, 0, 255)
	// Pixel (2,0): BT.709 limited red    (Y=63,  U=102, V=240) -> (255, <=2, <=2, 255)
	// Pixel (0,1): BT.709 limited blue   (Y=32,  U=240, V=118) -> (<=2, <=2, 255, 255)
	const w, h = 3, 2

	t.Run("Y444_biplanar", func(t *testing.T) {
		yStride, uvStride := 8, 12
		yPlane := make([]byte, yStride*h)
		uvPlane := make([]byte, uvStride*h)
		setY444 := func(x, y int, yv, u, v byte) {
			yPlane[y*yStride+x] = yv
			uvPlane[y*uvStride+x*2] = u
			uvPlane[y*uvStride+x*2+1] = v
		}
		setY444(0, 0, 235, 128, 128)
		setY444(1, 0, 16, 128, 128)
		setY444(2, 0, 63, 102, 240)
		setY444(0, 1, 32, 240, 118)
		setY444(1, 1, 16, 128, 128)
		setY444(2, 1, 235, 128, 128)

		surf := &customPixelSurfaceStub{
			w: w, h: h, fmt: media.PixelFormatY444,
			planes: [][]byte{yPlane, uvPlane}, strides: []int{yStride, uvStride},
		}
		df := &decodedVideoFrame{}
		if !populateFrameFromDecodedSurface(df, surf) || df.rgba == nil {
			t.Fatal("populateFrameFromDecodedSurface failed for PixelFormatY444")
		}
		assertRGBA := func(x, y int, wr, wg, wb byte, tol int) {
			t.Helper()
			c := df.rgba.RGBAAt(x, y)
			absDiff := func(a, b byte) int {
				if a > b {
					return int(a - b)
				}
				return int(b - a)
			}
			if absDiff(c.R, wr) > tol || absDiff(c.G, wg) > tol || absDiff(c.B, wb) > tol || c.A != 255 {
				t.Fatalf("Y444 pixel (%d,%d) = %+v, want ~(%d,%d,%d,255) tol=%d", x, y, c, wr, wg, wb, tol)
			}
		}
		assertRGBA(0, 0, 255, 255, 255, 0)
		assertRGBA(1, 0, 0, 0, 0, 0)
		assertRGBA(2, 0, 255, 0, 0, 2)
		assertRGBA(0, 1, 0, 0, 255, 2)
	})

	t.Run("AYUV_packed_VUYA", func(t *testing.T) {
		stride := 16 // padded > w*4 (12)
		ayuv := make([]byte, stride*h)
		setAYUV := func(x, y int, yv, u, v byte) {
			off := y*stride + x*4
			ayuv[off+0] = v
			ayuv[off+1] = u
			ayuv[off+2] = yv
			ayuv[off+3] = 255
		}
		setAYUV(0, 0, 235, 128, 128)
		setAYUV(1, 0, 16, 128, 128)
		setAYUV(2, 0, 63, 102, 240)
		setAYUV(0, 1, 32, 240, 118)
		setAYUV(1, 1, 16, 128, 128)
		setAYUV(2, 1, 235, 128, 128)

		surf := &customPixelSurfaceStub{
			w: w, h: h, fmt: media.PixelFormatAYUV,
			planes: [][]byte{ayuv}, strides: []int{stride},
		}
		df := &decodedVideoFrame{}
		if !populateFrameFromDecodedSurface(df, surf) || df.rgba == nil {
			t.Fatal("populateFrameFromDecodedSurface failed for PixelFormatAYUV")
		}
		assertRGBA := func(x, y int, wr, wg, wb byte, tol int) {
			t.Helper()
			c := df.rgba.RGBAAt(x, y)
			absDiff := func(a, b byte) int {
				if a > b {
					return int(a - b)
				}
				return int(b - a)
			}
			if absDiff(c.R, wr) > tol || absDiff(c.G, wg) > tol || absDiff(c.B, wb) > tol || c.A != 255 {
				t.Fatalf("AYUV pixel (%d,%d) = %+v, want ~(%d,%d,%d,255) tol=%d", x, y, c, wr, wg, wb, tol)
			}
		}
		assertRGBA(0, 0, 255, 255, 255, 0)
		assertRGBA(1, 0, 0, 0, 0, 0)
		assertRGBA(2, 0, 255, 0, 0, 2)
		assertRGBA(0, 1, 0, 0, 255, 2)
	})
}

func TestRunVideoRTPIngestDoubleReleaseSafety(t *testing.T) {
	// Drain pool to avoid pre-existing entries masking a duplicate put.
	for i := 0; i < 16; i++ {
		_ = ivfFrameBufPool.Get()
	}

	cs := &controllerSession{id: "sess-double-release"}
	// Single H.264 keyframe with SPS(7), PPS(8), IDR(5)
	pkts := []*rtp.Packet{
		{Header: rtp.Header{Version: 2, SequenceNumber: 1, Timestamp: 90000}, Payload: []byte{0x67, 0x42, 0x00, 0x1f}},
		{Header: rtp.Header{Version: 2, SequenceNumber: 2, Timestamp: 90000}, Payload: []byte{0x68, 0xce, 0x3c, 0x80}},
		{Header: rtp.Header{Version: 2, SequenceNumber: 3, Timestamp: 90000, Marker: true}, Payload: []byte{0x65, 0x88, 0x84, 0x21}},
	}
	idx := 0
	unblock := make(chan struct{})
	var unblockOnce atomic.Bool
	setDeadline := func(d time.Time) error {
		if !d.IsZero() && unblockOnce.CompareAndSwap(false, true) {
			close(unblock)
		}
		return nil
	}
	readRTP := func() (*rtp.Packet, error) {
		if idx < len(pkts) {
			p := pkts[idx]
			idx++
			return p, nil
		}
		<-unblock
		return nil, io.EOF
	}

	wantErr := errors.New("decode failure after release")
	var cbCalls int
	err := cs.runVideoRTPIngestStream(
		context.Background(), nil, readRTP, setDeadline, nil,
		protocol.VideoCodecH264, true, nil,
		func(au VideoAccessUnit) error {
			cbCalls++
			// Caller releases au AND returns an error so runVideoRTPIngestStream
			// also invokes au.Release() on its error teardown path.
			au.Release()
			return wantErr
		},
	)
	if !errors.Is(err, wantErr) {
		t.Fatalf("runVideoRTPIngestStream err = %v, want %v", err, wantErr)
	}
	if cbCalls != 1 {
		t.Fatalf("onAccessUnit calls = %d, want 1", cbCalls)
	}

	// Acquire two buffers immediately: if bp had been double-put, both Get()s
	// would return the exact same pointer!
	b1 := acquireIVFFrameBuf()
	b2 := acquireIVFFrameBuf()
	if b1 == b2 {
		t.Fatalf("ivfFrameBufPool returned aliased pointer %p after double au.Release()", b1)
	}
}

func TestInitialKeyframeRequiresParameterSetsForH264AndHEVC(t *testing.T) {
	// H.264: IDR-only rejected before initial keyframe, accepted after.
	h264IDROnly := []*rtp.Packet{
		{Header: rtp.Header{SequenceNumber: 1, Timestamp: 1000, Marker: true}, Payload: []byte{0x65, 0x88, 0x84}},
	}
	if isKeyframeFrameWithSeq(protocol.VideoCodecH264, h264IDROnly, false) {
		t.Fatal("H.264 IDR without SPS+PPS must be rejected as initial keyframe")
	}
	if !isKeyframeFrameWithSeq(protocol.VideoCodecH264, h264IDROnly, true) {
		t.Fatal("H.264 IDR without SPS+PPS should be accepted after initial keyframe")
	}
	h264Full := []*rtp.Packet{
		{Header: rtp.Header{SequenceNumber: 2, Timestamp: 2000}, Payload: []byte{0x67, 0x42, 0x00}},
		{Header: rtp.Header{SequenceNumber: 3, Timestamp: 2000}, Payload: []byte{0x68, 0xce, 0x3c}},
		{Header: rtp.Header{SequenceNumber: 4, Timestamp: 2000, Marker: true}, Payload: []byte{0x65, 0x88, 0x84}},
	}
	if !isKeyframeFrameWithSeq(protocol.VideoCodecH264, h264Full, false) {
		t.Fatal("H.264 SPS+PPS+IDR must be accepted as initial keyframe")
	}

	// HEVC: IRAP-only or missing VPS rejected before initial keyframe; VPS+SPS+PPS+IRAP accepted.
	hevcNAL := func(nalType byte) []byte { return []byte{nalType << 1, 0x01, 0xAA, 0xBB} }
	hevcIRAPOnly := []*rtp.Packet{
		{Header: rtp.Header{SequenceNumber: 10, Timestamp: 3000, Marker: true}, Payload: hevcNAL(19)},
	}
	if isKeyframeFrameWithSeq(protocol.VideoCodecHEVC, hevcIRAPOnly, false) {
		t.Fatal("HEVC IRAP without VPS+SPS+PPS must be rejected as initial keyframe")
	}
	if !isKeyframeFrameWithSeq(protocol.VideoCodecHEVC, hevcIRAPOnly, true) {
		t.Fatal("HEVC IRAP should be accepted after initial keyframe")
	}
	hevcMissingVPS := []*rtp.Packet{
		{Header: rtp.Header{SequenceNumber: 11, Timestamp: 4000}, Payload: hevcNAL(33)},
		{Header: rtp.Header{SequenceNumber: 12, Timestamp: 4000}, Payload: hevcNAL(34)},
		{Header: rtp.Header{SequenceNumber: 13, Timestamp: 4000, Marker: true}, Payload: hevcNAL(19)},
	}
	if isKeyframeFrameWithSeq(protocol.VideoCodecHEVC, hevcMissingVPS, false) {
		t.Fatal("HEVC SPS+PPS+IRAP without VPS must be rejected as initial keyframe")
	}
	hevcFull := []*rtp.Packet{
		{Header: rtp.Header{SequenceNumber: 14, Timestamp: 5000}, Payload: hevcNAL(32)},
		{Header: rtp.Header{SequenceNumber: 15, Timestamp: 5000}, Payload: hevcNAL(33)},
		{Header: rtp.Header{SequenceNumber: 16, Timestamp: 5000}, Payload: hevcNAL(34)},
		{Header: rtp.Header{SequenceNumber: 17, Timestamp: 5000, Marker: true}, Payload: hevcNAL(19)},
	}
	if !isKeyframeFrameWithSeq(protocol.VideoCodecHEVC, hevcFull, false) {
		t.Fatal("HEVC VPS+SPS+PPS+IRAP must be accepted as initial keyframe")
	}
}

func TestVideoFECReceiverLargeJumpLateArrivalMarkerAndFrameID(t *testing.T) {
	// 1. LastBlock flag (Reserved & 0x01) preserves Marker even when k == MaxFECDataShards (240).
	t.Run("k240_last_block_marker", func(t *testing.T) {
		enc := videostream.NewFECEncoder()
		const k = videostream.MaxFECDataShards
		shards := make([][]byte, k)
		for i := 0; i < k; i++ {
			shards[i] = []byte{byte(i), byte(i ^ 0x5A), 0x11, 0x22}
		}
		parDst := make([][]byte, 2)
		for i := range parDst {
			parDst[i] = make([]byte, 0, 128)
		}
		nPar, err := enc.EncodeRawInto(7, 1000, shards, 0.0, parDst)
		if err != nil || nPar == 0 {
			t.Fatalf("EncodeRawInto failed: nPar=%d err=%v", nPar, err)
		}

		// Case A: LastBlock flag set (0x01) -> recovering shard 239 MUST have Marker=true.
		rxLast := &videoFECReceiver{decoder: videostream.NewFECDecoder()}
		for i := 0; i < k-1; i++ {
			rxLast.recordPrimary(&rtp.Packet{
				Header:  rtp.Header{SequenceNumber: uint16(1000 + i), Timestamp: 90000},
				Payload: shards[i],
			})
		}
		hdr, err := videostream.ParseFECPacketHeader(parDst[0])
		if err != nil {
			t.Fatal(err)
		}
		hdr.Reserved = fecFlagLastBlock
		rxLast.onFECPacket(hdr, parDst[0][videostream.FECHeaderSize:])
		rec, ok := rxLast.tryRecoverSeq(uint16(1000 + k - 1))
		if !ok {
			t.Fatal("failed to recover shard 239 of k=240 LastBlock")
		}
		if !rec.Marker {
			t.Fatal("expected Marker=true for recovered last shard of k=240 block with LastBlock flag")
		}

		// Case B: Non-last block (Reserved=0, k=240) -> Marker MUST be false.
		rxMid := &videoFECReceiver{decoder: videostream.NewFECDecoder()}
		for i := 0; i < k-1; i++ {
			rxMid.recordPrimary(&rtp.Packet{
				Header:  rtp.Header{SequenceNumber: uint16(1000 + i), Timestamp: 90000},
				Payload: shards[i],
			})
		}
		hdr.Reserved = 0
		rxMid.onFECPacket(hdr, parDst[0][videostream.FECHeaderSize:])
		recMid, ok := rxMid.tryRecoverSeq(uint16(1000 + k - 1))
		if !ok {
			t.Fatal("failed to recover shard 239 of k=240 non-last block")
		}
		if recMid.Marker {
			t.Fatal("expected Marker=false for k=240 non-last block with Reserved=0")
		}
	})

	// 2. Large sequence jump (diff > 32) flushes FEC rings & advances expectedSeq cleanly,
	//    and out-of-order late arrival (diff < 0) removes arrived seq from missing.
	t.Run("large_jump_and_late_arrival", func(t *testing.T) {
		rx := &videoFECReceiver{decoder: videostream.NewFECDecoder()}
		enc := videostream.NewFECEncoder()

		// Feed packets: 10, 12 (missing 11), 11 (late arrival -> removed from missing),
		// then jump to 200 (diff > 32 -> flushes rings, advances expectedSeq to 201),
		// then 202 with FEC parity for [200, 201, 202] -> recovers 201 cleanly!
		shards200 := [][]byte{{1, 2, 3}, {4, 5, 6}, {7, 8, 9}}
		parDst := [][]byte{make([]byte, 0, 64)}
		if _, err := enc.EncodeRawInto(42, 200, shards200, 0.0, parDst); err != nil {
			t.Fatal(err)
		}
		hdr200, _ := videostream.ParseFECPacketHeader(parDst[0])
		hdr200.Reserved = fecFlagLastBlock

		stream := []*rtp.Packet{
			{Header: rtp.Header{SequenceNumber: 10, Timestamp: 100}, Payload: []byte{0xAA}},
			{Header: rtp.Header{SequenceNumber: 12, Timestamp: 100}, Payload: []byte{0xCC}},
			{Header: rtp.Header{SequenceNumber: 11, Timestamp: 100}, Payload: []byte{0xBB}},
			{Header: rtp.Header{SequenceNumber: 200, Timestamp: 200}, Payload: shards200[0]},
			{Header: rtp.Header{SequenceNumber: 202, Timestamp: 200, Marker: true}, Payload: shards200[2]},
		}
		idx := 0
		readWrapped := wrapPacketReaderWithFEC(rx, func() bool { return true }, func() (*rtp.Packet, error) {
			if idx == 4 {
				// Deliver FEC parity after jump to 200 so ring flush has already occurred.
				rx.onFECPacket(hdr200, parDst[0][videostream.FECHeaderSize:])
			}
			if idx >= len(stream) {
				return nil, io.EOF
			}
			p := stream[idx]
			idx++
			return p, nil
		})

		var gotSeqs []uint16
		for {
			p, err := readWrapped()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			gotSeqs = append(gotSeqs, p.SequenceNumber)
		}
		// Expect: 10, 12, 11, 200, recovered 201, 202 (no stall after diff>32 jump, no duplicate 11).
		want := []uint16{10, 12, 11, 200, 201, 202}
		if len(gotSeqs) != len(want) {
			t.Fatalf("got seqs %v, want %v", gotSeqs, want)
		}
		for i := range want {
			if gotSeqs[i] != want[i] {
				t.Fatalf("got seqs %v, want %v", gotSeqs, want)
			}
		}
	})

	// 3. FrameID mismatch on same BaseSeq invalidates stale block.
	t.Run("frame_id_consistency", func(t *testing.T) {
		rx := &videoFECReceiver{decoder: videostream.NewFECDecoder()}
		enc := videostream.NewFECEncoder()
		par1 := [][]byte{make([]byte, 0, 64)}
		par2 := [][]byte{make([]byte, 0, 64)}
		_, _ = enc.EncodeRawInto(1, 50, [][]byte{{1, 1}, {2, 2}}, 0.0, par1)
		_, _ = enc.EncodeRawInto(2, 50, [][]byte{{9, 9}, {8, 8}}, 0.0, par2)
		h1, _ := videostream.ParseFECPacketHeader(par1[0])
		h2, _ := videostream.ParseFECPacketHeader(par2[0])

		rx.onFECPacket(h1, par1[0][videostream.FECHeaderSize:])
		rx.onFECPacket(h2, par2[0][videostream.FECHeaderSize:])
		rx.recordPrimary(&rtp.Packet{Header: rtp.Header{SequenceNumber: 50, Timestamp: 500}, Payload: []byte{9, 9}})

		rec, ok := rx.tryRecoverSeq(51)
		if !ok || len(rec.Payload) != 2 || rec.Payload[0] != 8 || rec.Payload[1] != 8 {
			t.Fatalf("recovered payload = %v (ok=%v), want [8 8] from FrameID=2", rec, ok)
		}
	})

	// 4. Large keyframe (> 64 packets) retains missing seqs past age 64, recovers
	//    2-packet burst drops with RS parity, and wakes immediately on parity
	//    arrival for lost tail (Marker=true) packets without waiting for next frame.
	t.Run("large_keyframe_window_and_parity_wake_tail_recovery", func(t *testing.T) {
		rx := &videoFECReceiver{decoder: videostream.NewFECDecoder()}
		notify := rx.parityNotify()
		enc := videostream.NewFECEncoder()
		pool := videostream.NewPacketPool(512)

		const k = 200
		const baseSeq uint16 = 500
		orig := make([]*videostream.PooledPacket, k)
		origPayloads := make([][]byte, k)
		for i := 0; i < k; i++ {
			p := pool.Acquire()
			p.Header.SequenceNumber = baseSeq + uint16(i)
			p.Header.Timestamp = 900000
			p.Header.Marker = (i == k-1)
			p.PayloadLen = 16
			for b := 0; b < 16; b++ {
				p.Buf[b] = byte((i*17 + b*31) & 0xff)
			}
			orig[i] = p
			origPayloads[i] = append([]byte(nil), p.Payload()...)
		}
		parityPkts, err := enc.EncodeBlockInto(77, baseSeq, orig, true, 0.0, 4, pool, nil)
		if err != nil || len(parityPkts) != 4 {
			t.Fatalf("EncodeBlockInto(minParity=4) = (%d, %v), want 4 RS shards", len(parityPkts), err)
		}
		defer videostream.ReleaseAll(orig)
		defer videostream.ReleaseAll(parityPkts)

		// Drop a 2-packet burst near the start (idx 2, 3) AND the very last tail packet (idx 199, Marker=true).
		var primaryStream []*rtp.Packet
		for i := 0; i < k-1; i++ {
			if i == 2 || i == 3 {
				continue
			}
			primaryStream = append(primaryStream, &rtp.Packet{
				Header:  rtp.Header{SequenceNumber: baseSeq + uint16(i), Timestamp: 900000},
				Payload: origPayloads[i],
			})
		}
		idx := 0
		readWrapped := wrapPacketReaderWithFEC(rx, func() bool { return true }, func() (*rtp.Packet, error) {
			if idx >= len(primaryStream) {
				return nil, io.EOF
			}
			p := primaryStream[idx]
			idx++
			return p, nil
		})
		for {
			_, rerr := readWrapped()
			if errors.Is(rerr, io.EOF) {
				break
			}
			if rerr != nil {
				t.Fatal(rerr)
			}
		}

		// Now parity arrives AFTER all 197 primary packets (missing age = 197 > old 64)
		// and with NO next primary packet arriving for tail idx 199!
		for i := 0; i < 3; i++ {
			hdr, perr := videostream.ParseFECPacketHeader(parityPkts[i].Payload())
			if perr != nil {
				t.Fatal(perr)
			}
			rx.onFECPacket(hdr, parityPkts[i].Payload()[videostream.FECHeaderSize:])
		}
		select {
		case <-notify:
		default:
			t.Fatal("expected onFECPacket to wake parityNotify channel")
		}
		recovered := rx.drainRecoverable()
		if len(recovered) != 3 {
			t.Fatalf("drainRecoverable recovered %d packets, want 3 (idx 2, 3, 199)", len(recovered))
		}
		wantSeqs := []uint16{baseSeq + 2, baseSeq + 3, baseSeq + 199}
		for i, wantSeq := range wantSeqs {
			if recovered[i].SequenceNumber != wantSeq {
				t.Fatalf("recovered[%d].Seq = %d, want %d", i, recovered[i].SequenceNumber, wantSeq)
			}
			wantPayload := origPayloads[int(wantSeq-baseSeq)]
			if string(recovered[i].Payload) != string(wantPayload) {
				t.Fatalf("recovered payload mismatch for seq %d", wantSeq)
			}
		}
		if !recovered[2].Marker {
			t.Fatal("recovered tail packet (idx 199) lost Marker=true")
		}
		// Calling drainRecoverable again must not re-emit already-recovered packets.
		if again := rx.drainRecoverable(); len(again) != 0 {
			t.Fatalf("second drainRecoverable emitted %d duplicate packets", len(again))
		}
	})

	// 5. Parity arriving BEFORE the final arriving primary packet (jitter/reordering
	//    across video/FEC tracks): initial drainRecoverable sees too many missing
	//    packets, then the arriving primary packet MUST wake parityNotify so the
	//    lost tail packet (Marker=true) recovers immediately without waiting for
	//    the next frame.
	t.Run("early_parity_arrival_before_final_primary_wakes_tail_recovery", func(t *testing.T) {
		rx := &videoFECReceiver{decoder: videostream.NewFECDecoder()}
		notify := rx.parityNotify()
		enc := videostream.NewFECEncoder()
		pool := videostream.NewPacketPool(64)

		const k = 10
		const baseSeq uint16 = 900
		orig := make([]*videostream.PooledPacket, k)
		origPayloads := make([][]byte, k)
		for i := 0; i < k; i++ {
			p := pool.Acquire()
			p.Header.SequenceNumber = baseSeq + uint16(i)
			p.Header.Timestamp = 123456
			p.Header.Marker = (i == k-1)
			p.PayloadLen = 16
			for b := 0; b < 16; b++ {
				p.Buf[b] = byte((i*23 + b*7) & 0xff)
			}
			orig[i] = p
			origPayloads[i] = append([]byte(nil), p.Payload()...)
		}
		parityPkts, err := enc.EncodeBlockInto(88, baseSeq, orig, true, 0.0, 1, pool, nil)
		if err != nil || len(parityPkts) != 1 {
			t.Fatalf("EncodeBlockInto(minParity=1) = (%d, %v), want 1", len(parityPkts), err)
		}
		defer videostream.ReleaseAll(orig)
		defer videostream.ReleaseAll(parityPkts)

		// Deliver packets 0..7 first; 8 is delayed in flight, 9 (Marker=true) is lost.
		for i := 0; i < k-2; i++ {
			rx.recordPrimary(&rtp.Packet{
				Header:  rtp.Header{SequenceNumber: baseSeq + uint16(i), Timestamp: 123456},
				Payload: origPayloads[i],
			})
		}
		// Parity arrives BEFORE delayed packet 8.
		hdr, perr := videostream.ParseFECPacketHeader(parityPkts[0].Payload())
		if perr != nil {
			t.Fatal(perr)
		}
		rx.onFECPacket(hdr, parityPkts[0].Payload()[videostream.FECHeaderSize:])
		select {
		case <-notify:
			t.Fatal("onFECPacket with 2 missing and 1 parity should not spuriously wake parityNotify before quorum")
		default:
		}
		if got := rx.drainRecoverable(); len(got) != 0 {
			t.Fatalf("drainRecoverable with 2 missing and 1 parity = %d, want 0", len(got))
		}

		// Now delayed packet 8 arrives: recordPrimary MUST wake parityNotify so
		// lost tail packet 9 recovers immediately!
		rx.recordPrimary(&rtp.Packet{
			Header:  rtp.Header{SequenceNumber: baseSeq + uint16(k-2), Timestamp: 123456},
			Payload: origPayloads[k-2],
		})
		select {
		case <-notify:
		default:
			t.Fatal("expected recordPrimary completing FEC quorum to wake parityNotify")
		}
		recovered := rx.drainRecoverable()
		if len(recovered) != 1 || recovered[0].SequenceNumber != baseSeq+uint16(k-1) || !recovered[0].Marker {
			t.Fatalf("drainRecoverable after delayed primary = %+v, want seq=%d Marker=true", recovered, baseSeq+uint16(k-1))
		}
		if string(recovered[0].Payload) != string(origPayloads[k-1]) {
			t.Fatal("recovered tail payload mismatch")
		}
	})
}

func TestRelativeMouseLockUXFailClosedAndInPlaceClicks(t *testing.T) {
	// 1. Fail closed when cs.app != nil and no session window/handle exists.
	var ctrlMsgs []protocol.ControlMessage
	a := &app{}
	csNoWin := &controllerSession{
		app: a,
		id:  "sess-no-win",
		permissions: protocol.Permissions{
			Screen: true, Mouse: true, Keyboard: true,
		},
		controlSendFn: func(msg protocol.ControlMessage) error {
			ctrlMsgs = append(ctrlMsgs, msg)
			return nil
		},
	}
	csNoWin.setRelativeMouseLocked(true)
	if csNoWin.isRelativeMouseLocked() {
		t.Fatal("expected setRelativeMouseLocked(true) to fail closed when app != nil and sessionWin == nil")
	}
	if len(ctrlMsgs) != 0 {
		t.Fatalf("expected no ControlMouseLock sent when failing closed, got %+v", ctrlMsgs)
	}
	if strings.TrimSpace(csNoWin.sessionToastText) == "" {
		t.Fatal("expected unavailable toast when failing closed")
	}

	// 2. Locking closes popovers, requests screen focus, and marks down/up/wheel with Relative=true.
	var sentEvents []input.Event
	cs := &controllerSession{
		id:                 "sess-inplace",
		bitmap:             ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 100, 100))),
		actionsPopoverOpen: true,
		permissions: protocol.Permissions{
			Screen: true, Mouse: true, Keyboard: true,
		},
		inputSender: func(ev input.Event) {
			sentEvents = append(sentEvents, ev)
		},
	}
	cs.activeTab.Store(true)
	cs.setRelativeMouseLocked(true)
	if !cs.isRelativeMouseLocked() {
		t.Fatal("expected relative mouse locked in headless unit test (app == nil)")
	}
	if cs.actionsPopoverOpen {
		t.Fatal("expected setRelativeMouseLocked(true) to close all session popovers")
	}
	if !cs.relMouse.focusScreenPending.Load() {
		t.Fatal("expected setRelativeMouseLocked(true) to schedule screen focus")
	}

	// Render a minimal screen widget to get a valid ui.Context for handlePointerInput.
	var viewCtx *ui.Context
	_ = ui.NewTester(func(c *ui.Context) {
		viewCtx = c
		ui.Image(c, cs.bitmap).Size(100, 100).Bind(&cs.screen)
	}, 200, 200)

	cs.handlePointerInput(viewCtx, ui.InputEvent{Kind: ui.InputPointerDown, Button: 0, X: 10, Y: 10})
	cs.handlePointerInput(viewCtx, ui.InputEvent{Kind: ui.InputPointerUp, Button: 0, X: 10, Y: 10})
	cs.handlePointerInput(viewCtx, ui.InputEvent{Kind: ui.InputScroll, X: 10, Y: 10, DY: -120})
	cs.queueScroll(0.5, 0.5, 0, -60)
	cs.flushScroll()

	if len(sentEvents) < 4 {
		t.Fatalf("expected at least 4 mouse events while locked, got %d: %+v", len(sentEvents), sentEvents)
	}
	for i, ev := range sentEvents {
		if !ev.Relative {
			t.Fatalf("event[%d] (%s/%s) had Relative=false while locked: %+v", i, ev.Type, ev.Action, ev)
		}
		if err := ev.Validate(); err != nil {
			t.Fatalf("event[%d] invalid: %v", i, err)
		}
	}

	// 3. Unconditional Ctrl+Alt+G and Escape shortcuts work even when custom Shortcuts.Enabled == false.
	disabled := false
	aShortcut := newSettingsTestApp(appearanceLight)
	aShortcut.localPrefs.Shortcuts.Enabled = &disabled
	csShort := &controllerSession{
		id: "sess-shortcuts",
		permissions: protocol.Permissions{
			Screen: true, Mouse: true, Keyboard: true,
		},
	}
	csShort.activeTab.Store(true)
	aShortcut.session = csShort
	tt := ui.NewTester(func(c *ui.Context) {
		aShortcut.registerCachedSessionWindowShortcuts(c, csShort)
		ui.Box(c).Fill()
	}, 400, 300)
	tt.Key(ui.Ctrl|ui.Alt, ui.KeyG)
	if !csShort.isRelativeMouseLocked() {
		t.Fatal("expected Ctrl+Alt+G window shortcut to toggle relative mouse ON even when Shortcuts.Enabled=false")
	}
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	if csShort.isRelativeMouseLocked() {
		t.Fatal("expected Escape window shortcut to unlock relative mouse even when Shortcuts.Enabled=false")
	}
}

func TestChineseDecoderFallbackTranslationsExist(t *testing.T) {
	for _, key := range []string{
		"%s native hardware decoding is unavailable on this PC.",
		"%s FFmpeg decoding is disabled.",
	} {
		if v, ok := zhHansMessages[key]; !ok || strings.TrimSpace(v) == "" {
			t.Fatalf("zhHansMessages missing Chinese translation for %q", key)
		}
	}
}
