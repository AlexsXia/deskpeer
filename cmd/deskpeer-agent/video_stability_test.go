package main

import (
	"context"
	"encoding/binary"
	"errors"
	"image"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/pion/rtp"

	"syngnat.top/deskpeer/internal/capture"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/videostream"
)

// Field log (2026-12-04, macOS host, AV1/libsvtav1, P2P 1080p60, 100 Mbps
// cap): every session logged "sustained PLI storm ... restarting video
// encoder" 2.3–2.9 s after "video encoder started" — the controller PLIs
// while it waits for the first keyframe. Each restart emitted another
// keyframe burst and halved the bitrate.
func TestStartupPLIsDoNotTriggerStormRestart(t *testing.T) {
	session := &liveSession{videoChanged: make(chan struct{}, 1)}
	session.videoBitrateScale.Store(100)
	session.videoFrameSent.Store(true)
	session.videoSettings.Store(&protocol.VideoSettings{Width: 1920, Height: 1080, FPS: 60, MaxBitrateKbps: 100_000})
	// The current encoder run delivered its first frame 2.3 s ago.
	session.videoFrameAt.Store(time.Now().Add(-2300 * time.Millisecond).UnixNano())

	for i := 0; i < rtcpPLIStormThreshold+1; i++ {
		session.lastKeyframeRequest.Store(time.Now().Add(-2 * time.Second).UnixNano())
		session.requestKeyframe()
	}
	select {
	case <-session.videoChanged:
		t.Fatal("PLIs during the first keyframe of an encoder run restarted the encoder")
	default:
	}
	if got := int(session.videoBitrateScale.Load()); got != 100 {
		t.Fatalf("startup PLIs changed bitrate scale to %d, want 100", got)
	}
}

// After a congestion episode the old controller needed 60 s and 12 clean
// reports per +20 step, so a session crushed to 15% stayed blurry for
// minutes. Three upscale cooldowns of clean reports must restore a usable
// bitrate.
func TestBitrateRecoversWithinThreeCooldowns(t *testing.T) {
	session := &liveSession{videoChanged: make(chan struct{}, 1)}
	session.videoBitrateScale.Store(15)
	session.videoFrameSent.Store(true)
	session.videoFrameAt.Store(time.Now().Add(-time.Minute).UnixNano())
	for step := 0; step < 3; step++ {
		session.lastBitrateChange.Store(time.Now().Add(-16 * time.Second).UnixNano())
		for i := 0; i < 12; i++ {
			session.adjustVideoBitrate(0)
		}
		select {
		case <-session.videoChanged:
		default:
		}
	}
	if got := int(session.videoBitrateScale.Load()); got < 30 {
		t.Fatalf("scale after 3 clean cooldowns = %d, want >= 30", got)
	}
}

func newMonitorTestSession(monitors []capture.Monitor) *liveSession {
	s := &liveSession{
		agent:        &agent{log: slog.New(slog.NewTextHandler(io.Discard, nil))},
		videoChanged: make(chan struct{}, 1),
		monitors:     monitors,
		monitorsAt:   time.Now(),
	}
	return s
}

// Two identical 1920x1080@60 monitors normalize to identical VideoSettings.
// applyVideoSettings returned early on equal settings, so selecting the other
// monitor never signalled videoChanged: video stayed on the old monitor while
// input was already mapped to the new one ("切换显示器没有效果").
func TestSelectSameModeMonitorRestartsCapture(t *testing.T) {
	monitors := []capture.Monitor{
		{ID: 0, Bounds: image.Rect(0, 0, 1920, 1080), RefreshRate: 60, Primary: true},
		{ID: 1, Bounds: image.Rect(1920, 0, 3840, 1080), RefreshRate: 60},
	}
	s := newMonitorTestSession(monitors)
	s.monitorID.Store(0)
	s.applyVideoSettings(&protocol.VideoSettings{FPS: 60})
	select {
	case <-s.videoChanged:
	default:
	}

	// Same path as handleControl(ControlSelectMonitor).
	s.monitorID.Store(1)
	s.applyVideoSettings(&protocol.VideoSettings{FPS: 60})
	select {
	case <-s.videoChanged:
	default:
		t.Fatal("switching to a same-mode monitor did not request an encoder restart")
	}
	if monitor, ok := s.currentMonitor(); !ok || monitor.ID != 1 {
		t.Fatalf("current monitor = %+v (ok=%v), want ID 1", monitor, ok)
	}

	// Re-applying identical settings on the same monitor stays a no-op.
	s.applyVideoSettings(&protocol.VideoSettings{FPS: 60})
	select {
	case <-s.videoChanged:
		t.Fatal("identical settings on the same monitor restarted the encoder")
	default:
	}
}

func TestSettleVideoReconfigureCoalescesBursts(t *testing.T) {
	prevQuiet, prevMax := videoReconfigureQuiet, videoReconfigureMaxDelay
	videoReconfigureQuiet, videoReconfigureMaxDelay = 30*time.Millisecond, 400*time.Millisecond
	t.Cleanup(func() { videoReconfigureQuiet, videoReconfigureMaxDelay = prevQuiet, prevMax })

	s := &liveSession{videoChanged: make(chan struct{}, 1)}
	stop := make(chan struct{})
	go func() {
		// A slider drag: five changes 10 ms apart.
		for i := 0; i < 5; i++ {
			time.Sleep(10 * time.Millisecond)
			s.requestVideoReconfigure()
		}
		close(stop)
	}()
	start := time.Now()
	s.settleVideoReconfigure(context.Background(), make(chan error))
	elapsed := time.Since(start)
	<-stop
	if elapsed < 50*time.Millisecond {
		t.Fatalf("settle returned after %s, before the burst ended", elapsed)
	}
	if elapsed > videoReconfigureMaxDelay+100*time.Millisecond {
		t.Fatalf("settle took %s, beyond max delay", elapsed)
	}
	select {
	case <-s.videoChanged:
		t.Fatal("burst left a pending reconfigure token that would cause a second restart")
	default:
	}
}

func TestSettleVideoReconfigureReturnsWhenEncoderExits(t *testing.T) {
	prevQuiet := videoReconfigureQuiet
	videoReconfigureQuiet = time.Second
	t.Cleanup(func() { videoReconfigureQuiet = prevQuiet })
	s := &liveSession{videoChanged: make(chan struct{}, 1)}
	done := make(chan error, 1)
	done <- nil
	start := time.Now()
	s.settleVideoReconfigure(context.Background(), done)
	if time.Since(start) > 200*time.Millisecond {
		t.Fatal("settle kept waiting after the encoder exited")
	}
}

func TestSettleVideoReconfigureUrgentPLISkipsQuietDelay(t *testing.T) {
	prevQuiet, prevMax := videoReconfigureQuiet, videoReconfigureMaxDelay
	videoReconfigureQuiet, videoReconfigureMaxDelay = time.Second, 2*time.Second
	t.Cleanup(func() { videoReconfigureQuiet, videoReconfigureMaxDelay = prevQuiet, prevMax })

	// 1) Urgent PLI set before entering settle returns immediately.
	s := &liveSession{videoChanged: make(chan struct{}, 1)}
	s.requestUrgentVideoReconfigure()
	<-s.videoChanged
	start := time.Now()
	urgent, exitErr, exited := s.settleVideoReconfigure(context.Background(), make(chan error))
	if elapsed := time.Since(start); elapsed > 100*time.Millisecond {
		t.Fatalf("urgent PLI settle waited %s, want immediate bypass", elapsed)
	}
	if !urgent || exitErr != nil || exited {
		t.Fatalf("urgent PLI settle = (urgent=%v, exitErr=%v, exited=%v), want (true, nil, false)", urgent, exitErr, exited)
	}

	// 2) Urgent PLI arriving while waiting in settle wakes up immediately.
	go func() {
		time.Sleep(15 * time.Millisecond)
		s.requestUrgentVideoReconfigure()
	}()
	start = time.Now()
	urgent, exitErr, exited = s.settleVideoReconfigure(context.Background(), make(chan error))
	if elapsed := time.Since(start); elapsed > 150*time.Millisecond {
		t.Fatalf("mid-settle urgent PLI waited %s, want prompt wake", elapsed)
	}
	if !urgent || exitErr != nil || exited {
		t.Fatalf("mid-settle urgent PLI = (urgent=%v, exitErr=%v, exited=%v), want (true, nil, false)", urgent, exitErr, exited)
	}
}

func TestVideoEncoderFingerprintDedupsTransientFileTransferToggle(t *testing.T) {
	s := newMonitorTestSession([]capture.Monitor{
		{ID: 0, Bounds: image.Rect(0, 0, 1920, 1080), RefreshRate: 60, Primary: true},
	})
	s.monitorID.Store(0)
	s.videoBitrateScale.Store(100)
	s.setVideoCodec(protocol.VideoCodecVP9)
	s.applyVideoSettings(&protocol.VideoSettings{Width: 1920, Height: 1080, FPS: 60, Codec: protocol.VideoCodecVP9})

	fpBefore, ok := s.currentVideoEncoderFingerprint()
	if !ok {
		t.Fatal("expected valid initial fingerprint")
	}

	// File transfer starts -> fingerprint changes (fps & bitrate drop).
	s.setIncomingFileActive(true)
	fpDuring, ok := s.currentVideoEncoderFingerprint()
	if !ok || fpDuring == fpBefore {
		t.Fatalf("expected fingerprint to differ while file transfer is active: before=%+v during=%+v", fpBefore, fpDuring)
	}

	// File transfer finishes within the 200ms quiet window -> fingerprint returns to fpBefore (no restart needed).
	s.setIncomingFileActive(false)
	fpAfter, ok := s.currentVideoEncoderFingerprint()
	if !ok || fpAfter != fpBefore {
		t.Fatalf("expected fingerprint to match after transient file transfer ended: before=%+v after=%+v", fpBefore, fpAfter)
	}
}

func TestRawPipeKeepaliveMatchesNominalRateEncoders(t *testing.T) {
	for _, tc := range []struct {
		encoder string
		fps     int
		want    time.Duration
	}{
		{"libsvtav1", 60, time.Second / 60},
		{"libsvtav1", 30, time.Second / 30},
		{"av1_nvenc", 60, time.Second / 60},
		{"av1_qsv", 120, time.Second / 120},
		{"libvpx-vp9", 60, time.Second / 60},
		{"libvpx", 30, time.Second / 30},
	} {
		if got := rawPipeKeepaliveInterval(tc.encoder, tc.fps); got != tc.want {
			t.Errorf("rawPipeKeepaliveInterval(%s, %d) = %s, want %s", tc.encoder, tc.fps, got, tc.want)
		}
	}
	now := time.Now()
	if !keepaliveDue(now.Add(-16500*time.Microsecond), time.Second/60, now) {
		t.Fatal("keepalive slipped a frame interval due to sub-ms timer jitter")
	}
	if keepaliveDue(now.Add(-5*time.Millisecond), time.Second/60, now) {
		t.Fatal("keepalive fired far before the frame interval")
	}
}

func TestRawFramePacerSustains60FPSWithoutDriftOrOverfeed(t *testing.T) {
	interval := time.Second / 60
	t0 := time.Unix(1_700_000_000, 0)

	// 1. Static screen over 3 seconds: must emit ~180 frames (60.0 fps) without
	// accumulating per-frame timer drift or double-wait slippage.
	pStatic := newRawFramePacer(interval)
	now := t0
	emitted := 0
	// Initial frame arrives at t=0.
	if !pStatic.shouldEmit(now, true) {
		t.Fatal("first frame must emit immediately")
	}
	pStatic.markEmitted(now)
	emitted++
	for now.Sub(t0) < 3*time.Second {
		ms := pStatic.readTimeoutMs(now, 33)
		now = now.Add(time.Duration(max(ms, 1)) * time.Millisecond)
		if pStatic.shouldEmit(now, false) {
			pStatic.markEmittedRepeat(now)
			emitted++
		}
	}
	if emitted < 178 || emitted > 182 {
		t.Fatalf("static 60fps pacer emitted %d frames in 3s (%.1f fps), want 178..182", emitted, float64(emitted)/3.0)
	}

	// 2. 144 Hz monitor presenting every 7ms into a 60 fps encoder must pace to
	// ~60 fps rather than over-feeding 144 fps.
	p144 := newRawFramePacer(interval)
	now = t0
	emitted144 := 0
	for now.Sub(t0) < 2*time.Second {
		if p144.shouldEmit(now, true) {
			p144.markEmitted(now)
			emitted144++
		}
		now = now.Add(7 * time.Millisecond)
	}
	if emitted144 < 115 || emitted144 > 125 {
		t.Fatalf("144Hz->60fps pacer emitted %d frames in 2s, want 115..125", emitted144)
	}

	// 3. Long pause (e.g. UAC stall) re-anchors without bursting catch-up frames.
	pStall := newRawFramePacer(interval)
	pStall.markEmitted(t0)
	afterPause := t0.Add(250 * time.Millisecond)
	if !pStall.shouldEmit(afterPause, false) {
		t.Fatal("expected emit after pause")
	}
	pStall.markEmitted(afterPause)
	if pStall.shouldEmit(afterPause.Add(2*time.Millisecond), false) {
		t.Fatal("pacer must re-anchor after long pause instead of bursting catch-up frames")
	}
}

func TestRawFramePacerZeroHoldAfterRepeatAndWaitUntilReady(t *testing.T) {
	interval := time.Second / 60 // ~16.666ms; minReady is 70% (~11.666ms)
	t0 := time.Unix(1_700_000_000, 0)

	// 1) After a fresh frame, an early fresh frame arriving at +2ms must NOT emit
	// yet and waitUntilReady must report the remaining time until minReady (~9.67ms),
	// NOT the full time until nextTick (~14.67ms).
	p := newRawFramePacer(interval)
	p.markEmitted(t0)
	early := t0.Add(2 * time.Millisecond)
	if p.shouldEmit(early, true) {
		t.Fatal("early fresh frame at +2ms after fresh frame should wait until minReady")
	}
	wait := p.waitUntilReady(early)
	wantWait := p.minReadyAt().Sub(early)
	if wait != wantWait || wait <= 0 || wait >= 11*time.Millisecond {
		t.Fatalf("waitUntilReady(+2ms) = %v, want %v (strictly < nextTick-now)", wait, wantWait)
	}
	readyAt := early.Add(wait)
	if !p.shouldEmit(readyAt, true) {
		t.Fatal("fresh frame at minReady must emit immediately")
	}
	if got := p.waitUntilReady(readyAt); got != 0 {
		t.Fatalf("waitUntilReady(at minReady) = %v, want 0", got)
	}

	// 2) After a keepalive repeatLatest() duplicate frame (e.g. 59.94 Hz display
	// jitter where real frame lands 1ms after repeat), the next fresh frame MUST
	// emit immediately with 0ms hold and re-anchor nextTick = now + interval.
	pRep := newRawFramePacer(interval)
	pRep.markEmitted(t0)
	repTime := t0.Add(interval)
	pRep.markEmittedRepeat(repTime)

	freshAfterRepeat := repTime.Add(1 * time.Millisecond)
	if got := pRep.waitUntilReady(freshAfterRepeat); got != 0 {
		t.Fatalf("waitUntilReady after repeat = %v, want 0", got)
	}
	if !pRep.shouldEmit(freshAfterRepeat, true) {
		t.Fatal("fresh frame 1ms after repeatLatest must emit immediately (0ms hold)")
	}
	pRep.markEmitted(freshAfterRepeat)

	// Re-anchored schedule prevents bursting another frame 2ms later.
	if pRep.shouldEmit(freshAfterRepeat.Add(2*time.Millisecond), true) {
		t.Fatal("pacer must re-anchor nextTick after immediate post-repeat fresh emit")
	}
	if !pRep.shouldEmit(freshAfterRepeat.Add(interval*7/10+time.Millisecond), true) {
		t.Fatal("subsequent fresh frame after re-anchor minReady must emit")
	}
}

func TestRawFramePacerTightensMinReadyWhenRefreshExceedsFPS(t *testing.T) {
	interval := time.Second / 60 // ~16.666ms
	t0 := time.Unix(1_700_000_000, 0)

	// 120Hz monitor pushing 60fps: minReadyAt tightens to nextTick - min(2ms, interval/8) (~14.67ms).
	pHigh := newRawFramePacerForRefresh(interval, 120, 60)
	pHigh.markEmitted(t0)
	wantMinReady := pHigh.nextTick.Add(-min(2*time.Millisecond, interval/8))
	if got := pHigh.minReadyAt(); got != wantMinReady {
		t.Fatalf("120Hz->60fps minReadyAt = %v, want %v", got, wantMinReady)
	}
	// A 120Hz frame arriving at +12ms (earlier than tightened minReady) must wait.
	if pHigh.shouldEmit(t0.Add(12*time.Millisecond), true) {
		t.Fatal("120Hz->60fps frame at +12ms should wait for tightened minReadyAt")
	}
	if !pHigh.shouldEmit(wantMinReady, true) {
		t.Fatal("120Hz->60fps frame at tightened minReadyAt should emit")
	}

	// 60Hz monitor pushing 60fps keeps the standard 70% minReadyAt.
	pSame := newRawFramePacerForRefresh(interval, 60, 60)
	pSame.markEmitted(t0)
	if !pSame.shouldEmit(t0.Add(12*time.Millisecond), true) {
		t.Fatal("60Hz->60fps frame at +12ms should emit at standard 70% minReadyAt")
	}
}

func TestRawFramePacerEliminatesPreVSyncDUPResonance(t *testing.T) {
	const targetFPS = 60
	interval := time.Second / targetFPS
	t0 := time.Unix(1_700_000_000, 0)

	// Verify maxReadTimeoutMs rounds UP past interval + repeatGrace (never truncating 16.67ms -> 16ms).
	pCheck := newRawFramePacer(interval)
	if got := pCheck.maxReadTimeoutMs(40); got < 20 {
		t.Fatalf("60fps maxReadTimeoutMs = %d, want >= 20 (past 16.67ms + 3ms repeatGrace)", got)
	}

	// Simulate active continuous motion across 59.94 / 60 / 75 / 120 / 144 Hz
	// monitors while 125 Hz (8 ms) mouse-move wakes poke AcquireNextFrame
	// (gotNewFrame=false) every 8 ms. Must produce ZERO premature DUPs and a
	// smooth ~59.9-60.0 fps cadence!
	for _, tc := range []struct {
		name     string
		periodNs int64
		minFresh int
		maxFresh int
	}{
		{"59.94Hz", 16_683_350, 118, 121},
		{"60Hz", 16_666_667, 118, 121},
		{"75Hz", 13_333_333, 117, 122},
		{"120Hz", 8_333_333, 117, 122},
		{"144Hz", 6_944_444, 117, 122},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newRawFramePacer(interval)
			maxTO := p.maxReadTimeoutMs(40)
			const dur = 2 * time.Second
			now := t0
			nextVSync := t0
			nextMouseWake := t0.Add(8 * time.Millisecond)

			freshCount := 0
			dupCount := 0
			var lastEmit time.Time
			var maxDt time.Duration
			hasPending := false

			for now.Sub(t0) < dur {
				var wakeAt time.Time
				if hasPending {
					wakeAt = now.Add(p.waitUntilReady(now))
				} else {
					toMs := p.readTimeoutMs(now, maxTO)
					toAt := now.Add(time.Duration(max(toMs, 1)) * time.Millisecond)
					wakeAt = minTime(toAt, minTime(nextVSync, nextMouseWake))
				}
				if wakeAt.After(now) {
					now = wakeAt
				}
				if !now.Before(nextVSync) {
					hasPending = true
					for !nextVSync.After(now) {
						nextVSync = nextVSync.Add(time.Duration(tc.periodNs))
					}
				}
				for !nextMouseWake.After(now) {
					nextMouseWake = nextMouseWake.Add(8 * time.Millisecond)
				}
				if !p.shouldEmit(now, hasPending) {
					continue
				}
				if !lastEmit.IsZero() {
					if dt := now.Sub(lastEmit); dt > maxDt {
						maxDt = dt
					}
				}
				lastEmit = now
				if hasPending {
					hasPending = false
					p.markEmitted(now)
					freshCount++
				} else {
					p.markEmittedRepeat(now)
					dupCount++
				}
			}
			if dupCount != 0 {
				t.Fatalf("%s + 125Hz mouse wakes triggered %d premature DUPs (fresh=%d)", tc.name, dupCount, freshCount)
			}
			if freshCount < tc.minFresh || freshCount > tc.maxFresh {
				t.Fatalf("%s fresh emits in 2s = %d, want [%d, %d]", tc.name, freshCount, tc.minFresh, tc.maxFresh)
			}
			if maxDt > 22*time.Millisecond {
				t.Fatalf("%s max inter-frame gap = %v, want <= 22ms", tc.name, maxDt)
			}
		})
	}
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

type slowCheckWriter struct {
	delay  time.Duration
	writes int
	failAt int
	err    error
}

func (w *slowCheckWriter) Write(p []byte) (int, error) {
	if len(p) > 0 {
		// Verify buffer wasn't mutated concurrently while Write is running!
		expected := p[0]
		for _, b := range p {
			if b != expected {
				return 0, io.ErrShortWrite
			}
		}
	}
	if w.delay > 0 {
		time.Sleep(w.delay)
	}
	w.writes++
	if w.failAt > 0 && w.writes >= w.failAt {
		return 0, w.err
	}
	return len(p), nil
}

func TestAsyncRawPipeWriterTripleBufferRaceFreeAndPropagatesErrors(t *testing.T) {
	dst := &slowCheckWriter{delay: 500 * time.Microsecond}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	w := newAsyncRawPipeWriter(ctx, 4096, dst)
	for i := 1; i <= 40; i++ {
		slot, buf, err := w.captureBuffer()
		if err != nil {
			t.Fatalf("captureBuffer(%d): %v", i, err)
		}
		val := byte(i)
		for j := range buf {
			buf[j] = val
		}
		if err := w.submitFresh(slot); err != nil {
			t.Fatalf("submitFresh(%d): %v", i, err)
		}
		if i%3 == 0 {
			if _, err := w.repeatLatest(); err != nil {
				t.Fatalf("repeatLatest(%d): %v", i, err)
			}
		}
	}
	if err := w.close(); err != nil {
		t.Fatalf("writer close returned unexpected error (corruption or race): %v", err)
	}
	if dst.writes == 0 {
		t.Fatal("expected asyncRawPipeWriter to deliver frames")
	}

	// Verify write error propagation.
	boom := io.ErrClosedPipe
	failDst := &slowCheckWriter{failAt: 2, err: boom}
	w2 := newAsyncRawPipeWriter(ctx, 128, failDst)
	for i := 0; i < 10; i++ {
		slot, buf, err := w2.captureBuffer()
		if err != nil {
			break
		}
		for j := range buf {
			buf[j] = byte(i)
		}
		if err := w2.submitFresh(slot); err != nil {
			break
		}
		time.Sleep(1 * time.Millisecond)
	}
	if err := w2.close(); err != boom {
		t.Fatalf("failed writer close err = %v, want %v", err, boom)
	}
}

func TestSettleVideoReconfigureReturnsFatalExitError(t *testing.T) {
	prevQuiet := videoReconfigureQuiet
	videoReconfigureQuiet = time.Second
	t.Cleanup(func() { videoReconfigureQuiet = prevQuiet })

	s := &liveSession{videoChanged: make(chan struct{}, 1)}
	done := make(chan error, 1)
	fatalErr := errors.New("nvenc device lost")
	done <- fatalErr
	urgent, exitErr, exited := s.settleVideoReconfigure(context.Background(), done)
	if urgent || !exited || !errors.Is(exitErr, fatalErr) {
		t.Fatalf("settleVideoReconfigure = (urgent=%v, exitErr=%v, exited=%v), want (false, %v, true)", urgent, exitErr, exited, fatalErr)
	}
}

func TestVideoEncoderFingerprintIncludesMonitorBoundsAndDrainClearsUrgent(t *testing.T) {
	s := newMonitorTestSession([]capture.Monitor{
		{ID: 0, Bounds: image.Rect(0, 0, 1920, 1080), RefreshRate: 60, Primary: true},
	})
	s.monitorID.Store(0)
	s.videoBitrateScale.Store(100)
	s.setVideoCodec(protocol.VideoCodecVP9)
	s.applyVideoSettings(&protocol.VideoSettings{Width: 1920, Height: 1080, FPS: 60, Codec: protocol.VideoCodecVP9})

	fp1, ok := s.currentVideoEncoderFingerprint()
	if !ok {
		t.Fatal("expected valid fingerprint")
	}

	// Display geometry change with identical monitor.ID must change fingerprint!
	s.monitorsMu.Lock()
	s.monitors = []capture.Monitor{{ID: 0, Bounds: image.Rect(1920, 0, 3840, 1080), RefreshRate: 60, Primary: true}}
	s.monitorsMu.Unlock()
	fp2, ok := s.currentVideoEncoderFingerprint()
	if !ok || fp2 == fp1 {
		t.Fatalf("monitor bounds change did not alter fingerprint: fp1=%+v fp2=%+v", fp1, fp2)
	}

	// Draining s.videoChanged must clear any stale urgentVideoRestart flag.
	s.requestUrgentVideoReconfigure()
	if !s.drainVideoChanged() {
		t.Fatal("expected drainVideoChanged to consume queued signal")
	}
	if s.urgentVideoRestart.Load() {
		t.Fatal("drainVideoChanged left stale urgentVideoRestart=true")
	}
}

func TestPacerBackpressureClockConcurrentMonotonic(t *testing.T) {
	var clk pacerBackpressureClock
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			clk.begin()
			time.Sleep(100 * time.Microsecond)
			clk.end()
		}
		close(done)
	}()

	var prev time.Duration
	for {
		select {
		case <-done:
			wg.Wait()
			if clk.total() <= 0 {
				t.Fatal("expected positive cumulative backpressure duration")
			}
			return
		default:
			cur := clk.total()
			if cur < prev {
				t.Fatalf("pacerBackpressureClock regressed: prev=%v cur=%v", prev, cur)
			}
			prev = cur
		}
	}
}

func writeTestIVFHeader(w io.Writer, fourCC string) error {
	hdr := make([]byte, 32)
	copy(hdr[0:4], "DKIF")
	binary.LittleEndian.PutUint16(hdr[6:8], 32)
	copy(hdr[8:12], fourCC)
	binary.LittleEndian.PutUint16(hdr[12:14], 320)
	binary.LittleEndian.PutUint16(hdr[14:16], 180)
	binary.LittleEndian.PutUint32(hdr[16:20], 30)
	binary.LittleEndian.PutUint32(hdr[20:24], 1)
	_, err := w.Write(hdr)
	return err
}

func writeTestIVFFrame(w io.Writer, payload []byte, pts uint64) error {
	hdr := make([]byte, 12)
	binary.LittleEndian.PutUint32(hdr[0:4], uint32(len(payload)))
	binary.LittleEndian.PutUint64(hdr[4:12], pts)
	if _, err := w.Write(hdr); err != nil {
		return err
	}
	_, err := w.Write(payload)
	return err
}

func TestIVFToRTPPipelineStampsFramesAheadOfPacerBackpressure(t *testing.T) {
	pr, pw := io.Pipe()
	packetizer, err := videostream.NewPacketizer(protocol.VideoCodecVP8, 30)
	if err != nil {
		t.Fatal(err)
	}
	rtpSendQueue := make(chan []*rtp.Packet, 1)
	done := make(chan error, 2)
	var bp pacerBackpressureClock

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	go runIVFToRTPPipeline(ctx, pr, protocol.VideoCodecVP8, packetizer, rtpSendQueue, &bp, nil, done)

	// Producer writes 6 IVF frames 30ms apart while the consumer stalls for 220ms
	// on frame #0 (simulating a tight-TURN keyframe pacing stall).
	go func() {
		defer pw.Close()
		_ = writeTestIVFHeader(pw, "VP80")
		frame := []byte{0x82, 0x49, 0x83, 0x42, 0x00, 0x01}
		for i := 0; i < 6; i++ {
			_ = writeTestIVFFrame(pw, frame, uint64(i))
			time.Sleep(30 * time.Millisecond)
		}
	}()

	var timestamps []uint32
	for pkts := range rtpSendQueue {
		if len(timestamps) == 0 {
			// Stall consumer 220ms after receiving frame #0 so rtpSendQueue fills up!
			time.Sleep(220 * time.Millisecond)
		}
		timestamps = append(timestamps, pkts[0].Timestamp)
	}
	if len(timestamps) != 6 {
		t.Fatalf("received %d frames, want 6", len(timestamps))
	}
	// Each consecutive frame delta must stay close to ~30ms (2700 ticks) and
	// NEVER suffer a 200ms+ (18000+ tick) artificial timestamp jump from pacer stall!
	for i := 1; i < len(timestamps); i++ {
		delta := timestamps[i] - timestamps[i-1]
		if delta > 9000 { // > 100ms
			t.Fatalf("artificial RTP timestamp jump between frame %d and %d: delta=%d ticks (%.1fms), timestamps=%v",
				i-1, i, delta, float64(delta)/90.0, timestamps)
		}
		if delta < 900 { // < 10ms (clustered collapse after unblock)
			t.Fatalf("clustered RTP timestamp collapse between frame %d and %d: delta=%d ticks (%.1fms), timestamps=%v",
				i-1, i, delta, float64(delta)/90.0, timestamps)
		}
	}
}
