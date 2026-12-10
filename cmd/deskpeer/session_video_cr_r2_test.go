package main

import (
	"bytes"
	"context"
	"image"
	"io"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/pion/rtp"

	"syngnat.top/deskpeer/internal/input"
	"syngnat.top/deskpeer/internal/protocol"
)

// --- P0-1: Per-decoder decodedFrames watchdog tests ---

func TestIndependentWatchdogUsesPerDecoderDecodedFramesNotUIRendered(t *testing.T) {
	t.Run("window_minimized_ui_rendered_zero_never_false_stalls", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		var counters videoFeedCounters
		var decodedFrames atomic.Int64
		var uiRenderedFrames atomic.Int64 // stays 0 (window minimized/occluded)
		var cancelled atomic.Bool

		// Advance decodedFrames every 15ms while writing frames continuously;
		// UI renderedFrameCount remains 0 the entire time.
		stopFeeder := make(chan struct{})
		go func() {
			ticker := time.NewTicker(15 * time.Millisecond)
			defer ticker.Stop()
			for {
				select {
				case <-stopFeeder:
					return
				case <-ticker.C:
					counters.noteFrameSubmitted(time.Now())
					decodedFrames.Add(1)
				}
			}
		}()

		watchdogDone := make(chan struct{})
		go func() {
			defer close(watchdogDone)
			runVideoDecoderWatchdog(ctx, &counters, videoWatchdogConfig{
				hardware:           true,
				tickInterval:       10 * time.Millisecond,
				startupTimeout:     50 * time.Millisecond,
				outputTimeout:      70 * time.Millisecond,
				pliWaitingInterval: 30 * time.Millisecond,
				pliIdleInterval:    50 * time.Millisecond,
				firstFrameReady:    func() bool { return decodedFrames.Load() > 0 },
				decodedCount:       decodedFrames.Load,
				cancel: func() {
					cancelled.Store(true)
					cancel()
				},
			})
		}()

		// Wait well past both startupTimeout (50ms) and outputTimeout (70ms).
		time.Sleep(180 * time.Millisecond)
		close(stopFeeder)
		cancel()

		select {
		case <-watchdogDone:
		case <-time.After(time.Second):
			t.Fatal("watchdog did not exit on context cancel")
		}
		if uiRenderedFrames.Load() != 0 {
			t.Fatalf("unexpected uiRenderedFrames = %d", uiRenderedFrames.Load())
		}
		if cancelled.Load() || counters.err() != nil {
			t.Fatalf("watchdog false-stalled while decodedFrames=%d advanced with UI rendered=0: cancelled=%v err=%v",
				decodedFrames.Load(), cancelled.Load(), counters.err())
		}
	})

	t.Run("mid_session_restart_startup_hang_still_triggers_hardware_timeout", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		// Session-global UI state already has firstFrameReady=true and 500 rendered frames
		// from the prior decoder, while the newly restarted decoder has decodedFrames == 0.
		cs := &controllerSession{}
		cs.firstFrameReady.Store(true)
		cs.renderedFrameCount.Store(500)

		var counters videoFeedCounters
		var decodedFrames atomic.Int64 // per-decoder counter starts at 0 on restart
		for i := 0; i < videoDecoderStallMinFrames; i++ {
			counters.noteFrameSubmitted(time.Now())
		}

		watchdogDone := make(chan struct{})
		go func() {
			defer close(watchdogDone)
			runVideoDecoderWatchdog(ctx, &counters, videoWatchdogConfig{
				hardware:           true,
				tickInterval:       10 * time.Millisecond,
				startupTimeout:     50 * time.Millisecond,
				outputTimeout:      500 * time.Millisecond,
				pliWaitingInterval: 30 * time.Millisecond,
				pliIdleInterval:    50 * time.Millisecond,
				firstFrameReady:    func() bool { return decodedFrames.Load() > 0 },
				decodedCount:       decodedFrames.Load,
				cancel:             cancel,
			})
		}()

		select {
		case <-watchdogDone:
		case <-time.After(350 * time.Millisecond):
			t.Fatal("mid-session restarted HW decoder did not trigger startup stall timeout (masked by session-global firstFrameReady?)")
		}
		if err := counters.err(); err == nil || !strings.Contains(err.Error(), "hardware decoder produced no output") {
			t.Fatalf("mid-session restart stall err = %v, want hardware startup stall error", err)
		}
	})

	t.Run("frame_readers_increment_per_decoder_decodedFrames", func(t *testing.T) {
		cs := &controllerSession{
			videoFrames: make(chan *decodedVideoFrame, 4),
			videoFree:   make(chan []byte, 4),
		}
		var nv12Count atomic.Int64
		nv12 := []byte{16, 32, 64, 128, 90, 210, 200, 210, 220, 230, 100, 150}
		if err := cs.readRawNV12FramesScaled(context.Background(), bytes.NewReader(nv12), 2, 2, 3840, 2160, &nv12Count); err != nil {
			t.Fatalf("readRawNV12FramesScaled: %v", err)
		}
		if nv12Count.Load() != 2 {
			t.Fatalf("nv12 decodedFrames = %d, want 2", nv12Count.Load())
		}
		f := <-cs.videoFrames
		if f.sourceWidth != 3840 || f.sourceHeight != 2160 {
			t.Fatalf("nv12 source dims = %dx%d, want 3840x2160", f.sourceWidth, f.sourceHeight)
		}
		<-cs.videoFrames

		var rgbaCount atomic.Int64
		rgba := make([]byte, 2*1*4)
		if err := cs.readRawRGBAFramesScaled(context.Background(), bytes.NewReader(rgba), 2, 1, 1920, 1080, &rgbaCount); err != nil {
			t.Fatalf("readRawRGBAFramesScaled: %v", err)
		}
		if rgbaCount.Load() != 1 {
			t.Fatalf("rgba decodedFrames = %d, want 1", rgbaCount.Load())
		}
		<-cs.videoFrames

		var y4mCount atomic.Int64
		var y4m bytes.Buffer
		y4m.WriteString("YUV4MPEG2 W2 H2 F30:1 Ip A1:1 C420mpeg2\nFRAME\n")
		y4m.Write([]byte{16, 32, 64, 128, 90, 210})
		y4m.WriteString("YUV4MPEG2 W2 H2 F30:1 C444 XCOLORRANGE=LIMITED\nFRAME\n")
		y4m.Write(make([]byte, 12))
		if err := cs.readY4MFramesWithCounter(context.Background(), &y4m, &y4mCount); err != nil {
			t.Fatalf("readY4MFramesWithCounter: %v", err)
		}
		if y4mCount.Load() != 2 {
			t.Fatalf("y4m decodedFrames = %d, want 2", y4mCount.Load())
		}
	})
}

// --- P0-2: feedVideoRTP shutdown deadlock regression tests ---

func TestVideoFeedRTPUnblocksBlockedStdinOnReaderExitAndEncodeErr(t *testing.T) {
	runBlockedStdinCase := func(t *testing.T, codec protocol.VideoCodec, pkts []*rtp.Packet, terminalErr error) {
		t.Helper()
		pr, pw := io.Pipe()
		defer pr.Close()
		defer pw.Close()

		// Drain only the 32-byte IVF header, then stop reading so the very first
		// encoded frame write inside runVideoIVFStdinWriter blocks in pw.Write.
		headerRead := make(chan struct{})
		go func() {
			var hdr [ivfFileHeaderSize]byte
			_, _ = io.ReadFull(pr, hdr[:])
			close(headerRead)
		}()

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		cs := &controllerSession{id: "test-feed-unblock"}
		pktIdx := 0
		readRTP := func() (*rtp.Packet, error) {
			if pktIdx == 1 {
				// Let the first keyframe reach runVideoIVFStdinWriter and block in pw.Write.
				time.Sleep(20 * time.Millisecond)
			}
			if pktIdx < len(pkts) {
				p := pkts[pktIdx]
				pktIdx++
				return p, nil
			}
			return nil, terminalErr
		}

		done := make(chan error, 1)
		go func() {
			_, feedErr := superviseDecoderPipes(
				ctx,
				pw,
				func() { _ = pr.Close() },
				nil,
				func() error {
					var dec atomic.Int64
					return cs.feedVideoRTPStream(ctx, cancel, readRTP, nil, nil, pw, codec, 640, 360, false, &dec)
				},
				func() error {
					<-ctx.Done()
					return ctx.Err()
				},
			)
			done <- feedErr
		}()

		select {
		case <-headerRead:
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for IVF header write")
		}

		select {
		case err := <-done:
			if err == nil {
				t.Fatal("expected non-nil feed error on shutdown")
			}
		case <-time.After(2 * time.Second):
			t.Fatal("feedVideoRTP deadlocked waiting on <-writerDone while stdin.Write blocked")
		}
	}

	t.Run("reader_eof_unblocks_blocked_stdin", func(t *testing.T) {
		vp8Key := &rtp.Packet{
			Header:  rtp.Header{SequenceNumber: 1, Timestamp: 9000, Marker: true},
			Payload: []byte{0x10, 0x00, 0x00, 0x9d, 0x01, 0x2a},
		}
		runBlockedStdinCase(t, protocol.VideoCodecVP8, []*rtp.Packet{vp8Key}, io.EOF)
	})

	t.Run("encode_err_unblocks_blocked_stdin", func(t *testing.T) {
		// Packet 1: valid AV1 keyframe (N=1, W=1, OBUSequenceHeader) -> blocks in pw.Write.
		av1Key := &rtp.Packet{
			Header:  rtp.Header{SequenceNumber: 1, Timestamp: 9000, Marker: true},
			Payload: []byte{0x18, 0x0a, 0x01, 0xaa},
		}
		// Packet 2: truncated LEB128 OBU size in W=2 aggregation header -> AV1Depacketizer.Unmarshal returns error -> encodeErr!
		av1Bad := &rtp.Packet{
			Header:  rtp.Header{SequenceNumber: 2, Timestamp: 12000, Marker: true},
			Payload: []byte{0x20, 0xff},
		}
		runBlockedStdinCase(t, protocol.VideoCodecAV1, []*rtp.Packet{av1Key, av1Bad}, io.EOF)
	})
}

// --- Frame-driven .Draw() + p.Scale() with zero PointerMove rebuild storm ---

func TestVideoStagePartialRepaintAnimationFrameIdleAndPainterScale(t *testing.T) {
	invalidations := 0
	cs := &controllerSession{
		bitmap:    ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 2, 2))),
		videoFree: make(chan []byte, 8),
		startedAt: time.Now(),
	}
	cs.videoPresent.invalidateFn = func() { invalidations++ }

	viewBuilds := 0
	tt := ui.NewTester(func(c *ui.Context) {
		viewBuilds++
		cs.renderVideoStageImage(c, true)
	}, 640, 360)
	tt.SetScale(2.0)

	// p.Scale() recorded directly into painterScaleBits without OS Displays().
	if got := cs.displayScaleFactor(); math.Abs(got-2.0) > 1e-4 {
		t.Fatalf("displayScaleFactor() from p.Scale() = %.2f, want 2.0", got)
	}
	if cs.videoDrawActive.Load() || tt.FramePending() {
		t.Fatalf("expected idle video stage before first frame: active=%v pending=%v", cs.videoDrawActive.Load(), tt.FramePending())
	}

	makeFrame := func(tag byte) *decodedVideoFrame {
		buf := []byte{tag, tag, tag, tag, 128, 128}
		return &decodedVideoFrame{
			image: &ui.YUVImage{
				Format:  ui.NV12,
				Width:   2,
				Height:  2,
				Planes:  [3][]byte{buf[:4], buf[4:], nil},
				Strides: [3]int{2, 2, 0},
				Matrix:  ui.BT709,
			},
			buffer: buf,
		}
	}

	// Each staged decoded frame triggers a coalesced Invalidate(), renders
	// cleanly, and does NOT keep p.AnimationFrame() spinning on empty VSync ticks.
	for i := byte(1); i <= 4; i++ {
		cs.stageVideoFrame(makeFrame(i), "", nil)
		if invalidations != int(i) {
			t.Fatalf("frame %d invalidations = %d, want %d", i, invalidations, i)
		}
		tt.Frame()
		if cs.renderedFrameCount.Load() != int64(i) {
			t.Fatalf("after frame %d: renderedFrameCount = %d, want %d", i, cs.renderedFrameCount.Load(), i)
		}
		if cs.videoDrawActive.Load() || tt.FramePending() {
			t.Fatalf("frame %d left AnimationFrame spinning idle: active=%v pending=%v", i, cs.videoDrawActive.Load(), tt.FramePending())
		}
	}

	// Regression for v0.0.70 mouse-move lag: moving the pointer across an
	// interactive video stage must NOT leave AnimationFrame pending or trigger
	// empty VSync full-tree rebuilds during subsequent display ticks.
	// Note: ui.Tester.Move() always runs 1 synchronous settle frame in tests, so
	// we assert FramePending()==false and zero rebuilds across tt.Advance().
	tt.Move(220, 160)
	if tt.FramePending() {
		t.Fatal("PointerMove over idle video stage left a pending AnimationFrame")
	}
	buildsAfterMove := viewBuilds
	tt.Advance(200 * time.Millisecond)
	if viewBuilds != buildsAfterMove {
		t.Fatalf("idle display ticks after PointerMove triggered %d unexpected full UI rebuilds (want 0)", viewBuilds-buildsAfterMove)
	}

	// Multiple frames staged before VSync coalesce into a single Invalidate().
	cs.stageVideoFrame(makeFrame(5), "", nil)
	cs.stageVideoFrame(makeFrame(6), "", nil)
	if invalidations != 5 {
		t.Fatalf("coalesced frames invalidations = %d, want 5", invalidations)
	}
	tt.Frame()
	if cs.renderedFrameCount.Load() != 5 {
		t.Fatalf("renderedFrameCount after coalesced commit = %d, want 5", cs.renderedFrameCount.Load())
	}

	// Sharp Text (4:4:4) is grayed out while 4:2:0-only AV1 is selected (never
	// silently hijacking AV1 away), and takes effect cleanly when VP9 is selected.
	cs.sharpText444 = true
	cs.videoFPSIndex = 1
	cs.videoResolutionIndex = 0
	cs.resolutionPresets = []protocol.ResolutionPreset{{Name: "1080p", Width: 1920, Height: 1080}}
	cs.negotiatedVideoCodecs = []protocol.VideoCodec{protocol.VideoCodecAV1, protocol.VideoCodecVP9}
	cs.videoCodecChoices = allDesktopUIVideoCodecs()
	cs.setVideoCodecIndex(uiVideoCodecIndex(protocol.VideoCodecAV1))
	if cs.effectiveSharpText444() {
		t.Fatal("effectiveSharpText444() = true while AV1 is selected, want false")
	}
	if settings, ok := cs.currentVideoSettings(); !ok || settings.Codec != protocol.VideoCodecAV1 || settings.ChromaSubsampling != "" {
		t.Fatalf("AV1 currentVideoSettings = (%+v, %v), want codec=av1 chroma=\"\"", settings, ok)
	}
	cs.toggleSharpText444()
	if cs.effectiveSharpText444() || cs.currentVideoCodecPreference() != protocol.VideoCodecAV1 {
		t.Fatalf("toggleSharpText444 while disabled on AV1 = (effective=%v, pref=%s), want (false, av1)", cs.effectiveSharpText444(), cs.currentVideoCodecPreference())
	}
	cs.applyVideoCodecChoice(uiVideoCodecIndex(protocol.VideoCodecVP9))
	if !cs.effectiveSharpText444() || cs.currentVideoCodecPreference() != protocol.VideoCodecVP9 {
		t.Fatalf("switching to VP9 with sharpText444=true = (effective=%v, pref=%s), want (true, vp9)", cs.effectiveSharpText444(), cs.currentVideoCodecPreference())
	}
}

// --- P1-2: 4:2:0 prescaling + direct software NV12 rawvideo ---

func TestComputePrescaleTargetAnd420RawNV12DecoderArgs(t *testing.T) {
	// Generalized desiredDecoderOutputSizeLocked works for 4:2:0 (videoChroma444Active == false).
	cs := &controllerSession{}
	cs.viewportPhysW.Store(1440)
	cs.viewportPhysH.Store(810)
	cs.fitModeAtomic.Store(sessionFitContain)
	outW, outH := cs.desiredDecoderOutputSizeLocked(3840, 2160)
	if outW != 1440 || outH != 810 {
		t.Fatalf("4:2:0 desiredDecoderOutputSizeLocked(3840,2160) = %dx%d, want 1440x810", outW, outH)
	}

	// Hardware 4:2:0 prescaled uses Lanczos.
	hwPrescaled := strings.Join(videoDecoderArgsForOptions(videoDecoderOptions{
		Codec:          protocol.VideoCodecAV1,
		HardwareDevice: "d3d11va",
		Width:          3840,
		Height:         2160,
		OutWidth:       1440,
		OutHeight:      810,
		UseRawVideo:    true,
	}), " ")
	if !strings.Contains(hwPrescaled, "-vf hwdownload,format=nv12,scale=1440:810:flags=lanczos -threads 1 -flush_packets 1 -f rawvideo -pix_fmt nv12 pipe:1") {
		t.Fatalf("HW 4:2:0 prescaled args mismatch: %s", hwPrescaled)
	}

	// Software 4:2:0 native uses direct rawvideo NV12 (eliminates Y4M + interleaveChromaNV12).
	swNative := strings.Join(videoDecoderArgsForOptions(videoDecoderOptions{
		Codec:       protocol.VideoCodecVP9,
		Width:       1920,
		Height:      1080,
		UseRawVideo: true,
	}), " ")
	if !strings.Contains(swNative, "-vf scale=1920:1080:flags=fast_bilinear:in_color_matrix=bt709:out_color_matrix=bt709,format=nv12 -threads 1 -flush_packets 1 -f rawvideo -pix_fmt nv12 pipe:1") {
		t.Fatalf("SW 4:2:0 native NV12 args mismatch: %s", swNative)
	}
	if strings.Contains(swNative, "yuv4mpegpipe") {
		t.Fatalf("SW 4:2:0 rawvideo unexpectedly contains yuv4mpegpipe: %s", swNative)
	}

	// Software 4:2:0 prescaled uses Lanczos + NV12 rawvideo.
	swPrescaled := strings.Join(videoDecoderArgsForOptions(videoDecoderOptions{
		Codec:       protocol.VideoCodecVP9,
		Width:       3840,
		Height:      2160,
		OutWidth:    1440,
		OutHeight:   810,
		UseRawVideo: true,
	}), " ")
	if !strings.Contains(swPrescaled, "-vf scale=1440:810:flags=lanczos:in_color_matrix=bt709:out_color_matrix=bt709,format=nv12 -threads 1 -flush_packets 1 -f rawvideo -pix_fmt nv12 pipe:1") {
		t.Fatalf("SW 4:2:0 prescaled NV12 args mismatch: %s", swPrescaled)
	}

	// Software 4:2:0 fallback when !UseRawVideo keeps Y4M.
	swFallback := strings.Join(videoDecoderArgsForOptions(videoDecoderOptions{
		Codec:       protocol.VideoCodecVP9,
		Width:       1920,
		Height:      1080,
		UseRawVideo: false,
	}), " ")
	if !strings.Contains(swFallback, "-f yuv4mpegpipe pipe:1") || strings.Contains(swFallback, "rawvideo") {
		t.Fatalf("SW 4:2:0 Y4M fallback args mismatch: %s", swFallback)
	}
}

// --- P1-3: enqueueIVFFrame immediate assembler reset on non-keyframe drop ---

func TestEnqueueIVFFrameOverflowImmediatelyResetsAssemblerInSameBatch(t *testing.T) {
	vp8Key := func(seq uint16, ts uint32) *rtp.Packet {
		return &rtp.Packet{Header: rtp.Header{SequenceNumber: seq, Timestamp: ts, Marker: true}, Payload: []byte{0x10, 0x00}}
	}
	vp8P := func(seq uint16, ts uint32) *rtp.Packet {
		return &rtp.Packet{Header: rtp.Header{SequenceNumber: seq, Timestamp: ts, Marker: true}, Payload: []byte{0x10, 0x01}}
	}

	assembler := newRTPFrameAssembler(protocol.VideoCodecVP8)
	var emittedSeqs []uint16
	if !assembler.pushBatch([]*rtp.Packet{vp8Key(1, 1000)}, false, func(pkts []*rtp.Packet) error {
		emittedSeqs = append(emittedSeqs, pkts[0].SequenceNumber)
		return nil
	}) {
		t.Fatal("initial keyframe pushBatch failed")
	}

	// Single batch [P2, P3, P4]: P2 overflows -> immediately resets assembler so
	// orphan P3 and P4 in the SAME batch are NOT emitted, while pushBatch returns true.
	emittedSeqs = nil
	ok := assembler.pushBatch([]*rtp.Packet{vp8P(2, 2000), vp8P(3, 3000), vp8P(4, 4000)}, false, func(pkts []*rtp.Packet) error {
		emittedSeqs = append(emittedSeqs, pkts[0].SequenceNumber)
		if pkts[0].SequenceNumber == 2 {
			assembler.requestKeyframeReset()
			return errIVFQueueOverflow
		}
		return nil
	})
	if !ok {
		t.Fatal("pushBatch returned false on errIVFQueueOverflow; expected true so feed stays alive")
	}
	if len(emittedSeqs) != 1 || emittedSeqs[0] != 2 {
		t.Fatalf("emitted seqs on overflow batch = %v, want only [2] (orphan P3/P4 suppressed)", emittedSeqs)
	}
	if !assembler.waitingForKeyframe() {
		t.Fatal("expected assembler.waitingForKeyframe() == true after non-keyframe overflow")
	}

	// Batch containing [K5, P6, P7, K8]: P6 overflows -> P7 suppressed, K8 recovers immediately!
	emittedSeqs = nil
	ok = assembler.pushBatch([]*rtp.Packet{vp8Key(5, 5000), vp8P(6, 6000), vp8P(7, 7000), vp8Key(8, 8000)}, false, func(pkts []*rtp.Packet) error {
		emittedSeqs = append(emittedSeqs, pkts[0].SequenceNumber)
		if pkts[0].SequenceNumber == 6 {
			assembler.requestKeyframeReset()
			return errIVFQueueOverflow
		}
		return nil
	})
	if !ok {
		t.Fatal("recovery batch pushBatch returned false")
	}
	if len(emittedSeqs) != 3 || emittedSeqs[0] != 5 || emittedSeqs[1] != 6 || emittedSeqs[2] != 8 {
		t.Fatalf("recovery batch emitted seqs = %v, want [5 6 8] (P7 suppressed, K8 recovered)", emittedSeqs)
	}
	if assembler.waitingForKeyframe() {
		t.Fatal("expected assembler.waitingForKeyframe() == false after K8 recovery")
	}
}

// --- P1-5: 1:1 physical-pixel snap + dead-zone outer 10% edge pan + instant un-prescale ---

func TestActualFitPixelSnapDeadZoneEdgePanAndInstantUnprescale(t *testing.T) {
	// 1. Physical-pixel snapping on 125%, 150%, and 200% DPI.
	for _, dpr := range []float64{1.25, 1.5, 2.0} {
		offX, offY := computeActualPixelPlacementSnapped(1001, 703, 960, 540, 0.37, 0.61, dpr)
		pxX := float64(offX) * dpr
		pxY := float64(offY) * dpr
		if math.Abs(pxX-math.Round(pxX)) > 1e-3 || math.Abs(pxY-math.Round(pxY)) > 1e-3 {
			t.Fatalf("dpr=%.2f unsnapped placement: off=(%.4f,%.4f) phys=(%.4f,%.4f)", dpr, offX, offY, pxX, pxY)
		}
	}

	// 2. Dead-zone outer 10% edge pan leaves center 80% rock-solid.
	const span float32 = 1000
	for _, x := range []float32{100, 250, 500, 750, 900} {
		if got := edgePanStep(0.5, x, span); got != 0.5 {
			t.Fatalf("center dead-zone x=%.0f drifted pan from 0.5 to %.4f", x, got)
		}
	}
	if got := edgePanStep(0.5, 20, span); got >= 0.5 {
		t.Fatalf("left outer 10%% band x=20 should pan left (< 0.5), got %.4f", got)
	}
	if got := edgePanStep(0.5, 980, span); got <= 0.5 {
		t.Fatalf("right outer 10%% band x=980 should pan right (> 0.5), got %.4f", got)
	}

	// 3. Panning while videoDrawActive == true does NOT trigger full UI Invalidate().
	invalidations := 0
	cs := &controllerSession{
		bitmap:         ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 2560, 1440))),
		fitMode:        sessionFitActual,
		actualPanX:     0.5,
		actualPanY:     0.5,
		displayScaleFn: func() float64 { return 1.0 },
	}
	cs.videoPresent.invalidateFn = func() { invalidations++ }
	cs.videoDrawActive.Store(true)
	var ctx *ui.Context
	ui.NewTester(func(c *ui.Context) {
		ctx = c
		cs.renderVideoStageImage(c, false)
	}, 1000, 700)
	cs.updateActualPanOnPointer(ctx, 10, 350)
	if cs.actualPanX >= 0.5 {
		t.Fatalf("expected actualPanX to pan left from 0.5, got %.4f", cs.actualPanX)
	}
	if invalidations != 1 {
		t.Fatalf("1:1 pan triggered %d invalidations, want 1", invalidations)
	}

	// 4. Switching to 1:1 immediately cancels any pending 350ms prescale debounce timer.
	cs.fitMode = sessionFitContain
	cs.schedulePrescaleSync()
	cs.setFitMode(sessionFitActual)
	cs.prescaleMu.Lock()
	timerAfterActual := cs.prescaleTimer
	cs.prescaleMu.Unlock()
	if timerAfterActual != nil {
		t.Fatal("expected setFitMode(sessionFitActual) to cancel pending 350ms prescale debounce timer")
	}
}

// --- P2-1: discardPartial resets av1Depacketizer ---

func TestIVFStreamWriterDiscardPartialResetsAV1Depacketizer(t *testing.T) {
	var buf bytes.Buffer
	w, err := newVideoIVFWriter(&buf, protocol.VideoCodecAV1, 640, 360)
	if err != nil {
		t.Fatalf("newVideoIVFWriter: %v", err)
	}
	// Fragmented AV1 packet (Y=1, W=1) starts an OBU fragment inside w.av1Depacketizer,
	// without Marker -> EncodeRTPFrame calls discardPartial().
	partial := &rtp.Packet{
		Header:  rtp.Header{SequenceNumber: 1, Timestamp: 9000, Marker: false},
		Payload: []byte{0x58, 0x0a, 0x01},
	}
	if _, err := w.EncodeRTPFrame([]*rtp.Packet{partial}); err != nil {
		t.Fatalf("EncodeRTPFrame(partial): %v", err)
	}
	if w.av1Depacketizer != nil {
		t.Fatal("expected discardPartial() to reset w.av1Depacketizer = nil")
	}

	// Subsequent clean AV1 keyframe encodes properly with a fresh depacketizer.
	goodKey := &rtp.Packet{
		Header:  rtp.Header{SequenceNumber: 2, Timestamp: 12000, Marker: true},
		Payload: []byte{0x18, 0x0a, 0x01, 0xbb},
	}
	encoded, err := w.EncodeRTPFrame([]*rtp.Packet{goodKey})
	if err != nil || encoded == nil {
		t.Fatalf("EncodeRTPFrame(goodKey) after discardPartial = (%v, %v), want non-nil frame", encoded != nil, err)
	}
	releaseIVFFrameBuf(encoded)
}

// --- P2-2: N4 cache keys & FillBox renderScaleSnapshot ---

func TestN4SessionStateCacheInvalidatesOnDiagnosticsViewportAndFileTransferSeq(t *testing.T) {
	setupSettingsTestLocale(t, "en")
	isolateThemeHooksForTest(t)

	a := newSettingsTestApp(appearanceDark)
	a.accountPrefs.ThemePreset = PresetIDN4
	cs := &controllerSession{
		app:               a,
		targetName:        "Studio",
		bitmap:            ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 1920, 1080))),
		activeVideoCodec:  protocol.VideoCodecVP9,
		videoCodecChoices: []protocol.VideoCodec{protocol.VideoCodecAuto, protocol.VideoCodecVP9},
		permissions:       protocol.AllPermissions(),
		startedAt:         time.Now(),
	}
	cs.firstFrameReady.Store(true)
	fakeNow := time.Unix(1_700_000_000, 0)
	cs.n4Cache.nowFn = func() time.Time { return fakeNow }
	a.session = cs

	tt := ui.NewTester(a.renderN4SessionView, 1280, 800)

	// With diagnostics closed, viewportPhysW change does NOT cause extra rebuilds.
	builds0 := cs.n4Cache.builds
	cs.viewportPhysW.Store(1111)
	cs.viewportPhysH.Store(625)
	tt.Frame()
	if cs.n4Cache.builds != builds0 {
		t.Fatalf("diagnostics closed rebuilt N4 cache on viewport change: %d -> %d", builds0, cs.n4Cache.builds)
	}

	// With diagnostics open, viewportPhysW/H change invalidates N4 cache immediately.
	cs.diagnosticsOpen.Store(true)
	tt.Frame()
	// Settle the initial post-drawer viewport size, then verify steady-state hits cache.
	tt.Frame()
	buildsDiag := cs.n4Cache.builds
	tt.Frame()
	if cs.n4Cache.builds != buildsDiag {
		t.Fatalf("steady-state diagnostics open should hit cache: builds=%d, want %d", cs.n4Cache.builds, buildsDiag)
	}
	cs.viewportPhysW.Store(1440)
	cs.viewportPhysH.Store(810)
	tt.Frame()
	if cs.n4Cache.builds <= buildsDiag {
		t.Fatalf("diagnostics open did not invalidate N4 cache on viewport change: builds=%d, want > %d", cs.n4Cache.builds, buildsDiag)
	}
	// Settle back to steady state before testing fileTransferSeq.
	tt.Frame()

	// File transfer sequence bump invalidates N4 cache even without manual uiStateVersion bump.
	buildsFT := cs.n4Cache.builds
	cs.fileTransfer.mu.Lock()
	cs.fileTransfer.seq++
	cs.fileTransfer.visible = true
	cs.fileTransfer.name = "demo.zip"
	cs.fileTransfer.mu.Unlock()
	tt.Frame()
	if cs.n4Cache.builds <= buildsFT {
		t.Fatalf("fileTransferSeq change did not invalidate N4 cache: builds=%d, want > %d", cs.n4Cache.builds, buildsFT)
	}
}

func TestRenderScaleSnapshotFillModeUsesMinScaleAndPhysicalViewport(t *testing.T) {
	cs := &controllerSession{
		bitmap:         ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 1920, 1080))),
		fitMode:        sessionFitFill,
		displayScaleFn: func() float64 { return 1.0 },
	}
	var ctx *ui.Context
	ui.NewTester(func(c *ui.Context) {
		ctx = c
		cs.renderVideoStageImage(c, false)
	}, 1000, 800)

	// Fill mode stretches edge-to-edge to 1000x800 physical pixels; min scale = 1000/1920 = 52%.
	pct, drawW, drawH := cs.renderScaleSnapshot(ctx)
	if pct != 52 || drawW != 1000 || drawH != 800 {
		t.Fatalf("FillBox renderScaleSnapshot = (%d%%, %dx%d), want (52%%, 1000x800)", pct, drawW, drawH)
	}
}

// --- P2-3: Leading-edge queueScroll & InputScroll preserving dragState ---

func TestQueueScrollLeadingEdgeThrottleAndInputScrollPreservesDragState(t *testing.T) {
	if got := scrollCoalesceCadence(60); got != 8*time.Millisecond {
		t.Fatalf("scrollCoalesceCadence(60) = %s, want 8ms", got)
	}
	if got := scrollCoalesceCadence(120); got != 4*time.Millisecond {
		t.Fatalf("scrollCoalesceCadence(120) = %s, want 4ms", got)
	}

	var mu sync.Mutex
	var events []input.Event
	cs := &controllerSession{
		bitmap:      ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 1920, 1080))),
		permissions: protocol.AllPermissions(),
		inputSender: func(ev input.Event) {
			mu.Lock()
			events = append(events, ev)
			mu.Unlock()
		},
	}
	cs.targetVideoFPSAtomic.Store(120)

	// 1. First scroll event sends IMMEDIATELY on leading edge (0ms wait).
	cs.queueScroll(0.5, 0.5, 0, -10)
	mu.Lock()
	leadingCount := len(events)
	mu.Unlock()
	if leadingCount != 1 || events[0].Action != "wheel" || events[0].Delta != -10 {
		t.Fatalf("leading-edge queueScroll events = %+v, want immediate 1 event Delta=-10", events)
	}

	// 2. Two follow-up scrolls within 4ms coalesce into 1 trailing event.
	cs.queueScroll(0.5, 0.5, 0, -15)
	cs.queueScroll(0.5, 0.5, 0, -25)
	time.Sleep(20 * time.Millisecond)
	mu.Lock()
	gotEvents := append([]input.Event(nil), events...)
	mu.Unlock()
	if len(gotEvents) != 2 || gotEvents[1].Delta != -40 {
		t.Fatalf("coalesced follow-up scroll events = %+v, want 2 events with second Delta=-40", gotEvents)
	}

	// 3. InputScroll while dragging (heldMouseButtonsCount > 0) flushes pending drag move
	// and preserves cs.dragState instead of wiping it.
	inDC, _, cleanup := newLoopbackPointerChannels(t)
	defer cleanup()
	cs.channels.Input = inDC
	cs.bindAtomicInputChannels()
	cs.setInputReady(true)

	var ctx *ui.Context
	ui.NewTester(func(c *ui.Context) {
		ctx = c
		cs.renderVideoStageImage(c, false)
	}, 1000, 562)

	mu.Lock()
	events = nil
	mu.Unlock()
	cs.cancelPendingScroll()
	cs.heldMouseButtonsCount.Store(1)
	cs.pointerMu.Lock()
	cs.dragState = dragPointerState{
		pending:    true,
		pendingX:   0.33,
		pendingY:   0.44,
		hasSent:    true,
		lastSentX:  0.20,
		lastSentY:  0.20,
		lastSentAt: time.Now(),
	}
	cs.pointerMu.Unlock()

	if cs.handleInput(ctx, ui.InputEvent{Kind: ui.InputScroll, X: 500, Y: 280, DY: 10, Precise: false}) {
		t.Fatal("handleInput(InputScroll) returned true, want false")
	}

	cs.pointerMu.Lock()
	dragAfter := cs.dragState
	cs.pointerMu.Unlock()
	if !dragAfter.hasSent || dragAfter.lastSentX != 0.33 || dragAfter.lastSentY != 0.44 {
		t.Fatalf("InputScroll wiped dragState: got %+v, want hasSent=true at (0.33,0.44)", dragAfter)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(events) != 2 || events[0].Action != "move" || events[1].Action != "wheel" || events[0].Seq >= events[1].Seq {
		t.Fatalf("drag+scroll event order = %+v, want [move, wheel] with strictly increasing Seq", events)
	}
}
